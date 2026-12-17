import AVFoundation
import AppKit
import CoreAudio

enum Mix: String, CaseIterable {
  case stereo = "立体声"
  case mono = "单声道"
  case swap = "左右互换"
  case left = "仅取左声道"
  case right = "仅取右声道"
  func pair(_ l: Float, _ r: Float) -> SIMD2<Float> {
    switch self {
    case .stereo: return SIMD2(l, r)
    case .mono: return SIMD2(repeating: (l + r) * 0.5)
    case .swap: return SIMD2(r, l)
    case .left: return SIMD2(repeating: l)
    case .right: return SIMD2(repeating: r)
    }
  }
}

struct Source: Identifiable, Equatable {
  let id: UInt32
  let pid: UInt32
  let name: String
  static func scan() -> [Source] {
    guard #available(macOS 14.2, *) else { return [] }
    return Audio.objects(Audio.system, kAudioHardwarePropertyProcessObjectList).compactMap {
      obj -> Source? in
      let pid = Audio.number(obj, kAudioProcessPropertyPID)
      guard pid > 0, pid != UInt32(getpid()),
        Audio.number(obj, kAudioProcessPropertyIsRunningOutput) == 1
      else { return nil }
      let app = NSRunningApplication(processIdentifier: pid_t(pid))
      let bundle = Audio.string(obj, kAudioProcessPropertyBundleID)
      let name = app?.localizedName ?? (bundle.isEmpty ? "音频进程" : bundle)
      return Source(id: obj, pid: pid, name: name)
    }.sorted { ($0.name, $0.pid) < ($1.name, $1.pid) }
  }
}

struct Plan: Equatable {
  var output = ""
  var mix = Mix.stereo
  var gain = 0.8
}

// One bounded ring per process. Neither the input nor output callback waits
// for the other. AVAudioEngine converts the source rate to the target rate.
final class Pipe {
  private let lock = NSLock()
  private let capacity: Int
  private var frames: [SIMD2<Float>]
  private var read = 0, count = 0
  private var primed = false
  private let plan: Plan
  init(rate: Double, plan: Plan) {
    self.plan = plan
    capacity = max(8192, Int(rate / 5))
    frames = .init(repeating: .zero, count: capacity)
  }
  func push(_ input: UnsafePointer<AudioBufferList>) {
    let buffers = UnsafeMutableAudioBufferListPointer(UnsafeMutablePointer(mutating: input))
    guard buffers.count > 0, let raw = buffers[0].mData else { return }
    let stride = Int(buffers[0].mNumberChannels)
    guard stride == 1 || stride == 2 else { return }
    let l = raw.assumingMemoryBound(to: Float.self)
    let n = Int(buffers[0].mDataByteSize) / 4 / stride
    var r = l
    if stride == 2 {
      r = l.advanced(by: 1)
    } else if buffers.count > 1 {
      guard let other = buffers[1].mData, Int(buffers[1].mDataByteSize) >= 4 * n else { return }
      r = other.assumingMemoryBound(to: Float.self)
    }
    guard n > 0, lock.try() else { return }
    defer { lock.unlock() }
    for i in max(0, n - capacity)..<n {
      if count == capacity {
        read = (read + 1) % capacity
        count -= 1
      }
      frames[(read + count) % capacity] =
        plan.mix.pair(l[i * stride], r[i * stride]) * Float(plan.gain)
      count += 1
    }
  }
  func pull(_ output: UnsafeMutablePointer<AudioBufferList>, _ n: Int) {
    let b = UnsafeMutableAudioBufferListPointer(output)
    for item in b { if let p = item.mData { memset(p, 0, Int(item.mDataByteSize)) } }
    guard b.count == 2, let left = b[0].mData, let right = b[1].mData,
      Int(b[0].mDataByteSize) >= 4 * n, Int(b[1].mDataByteSize) >= 4 * n, lock.try()
    else { return }
    defer { lock.unlock() }
    if !primed && count < min(capacity / 2, max(n, capacity / 8)) { return }
    primed = true
    let l = left.assumingMemoryBound(to: Float.self)
    let r = right.assumingMemoryBound(to: Float.self)
    let steps = min(n, count)
    for i in 0..<steps {
      let f = frames[read]
      l[i] = f.x
      r[i] = f.y
      read = (read + 1) % capacity
    }
    count -= steps
    if steps < n { primed = false }
    // Trim accumulated clock drift without growing the playback delay.
    if count > capacity / 2 {
      read = (read + 1) % capacity
      count -= 1
    }
  }
}

@available(macOS 14.2, *)
final class Route {
  private var tap: UInt32 = 0, aggregate: UInt32 = 0
  private var proc: AudioDeviceIOProcID?
  private let engine = AVAudioEngine()
  let target: Output
  let source: Source
  var connected: Bool {
    engine.outputNode.auAudioUnit.deviceID == target.object && engine.isRunning
  }
  init(_ source: Source, _ target: Output, _ plan: Plan) throws {
    self.target = target
    self.source = source
    do { try setup(plan) } catch {
      stop()
      throw error
    }
  }
  private func setup(_ plan: Plan) throws {
    guard Audio.number(source.id, kAudioProcessPropertyPID) == source.pid else {
      throw Failure("应用已退出，请刷新。")
    }
    let desc = CATapDescription(stereoMixdownOfProcesses: [source.id])
    desc.name = "同听 · " + source.name
    desc.isPrivate = true
    desc.muteBehavior = .mutedWhenTapped
    try check(AudioHardwareCreateProcessTap(desc, &tap), "无法接入应用音频，请检查系统音频录制权限")
    var format = AudioStreamBasicDescription()
    var size = UInt32(MemoryLayout.size(ofValue: format))
    var key = Audio.address(kAudioTapPropertyFormat)
    try check(AudioObjectGetPropertyData(tap, &key, 0, nil, &size, &format), "无法读取音频格式")
    guard format.mFormatID == kAudioFormatLinearPCM,
      format.mFormatFlags & kAudioFormatFlagIsFloat != 0, format.mBitsPerChannel == 32,
      format.mSampleRate >= 8000, format.mSampleRate <= 384000,
      let audioFormat = AVAudioFormat(standardFormatWithSampleRate: format.mSampleRate, channels: 2)
    else {
      throw Failure("此应用的声音格式暂不支持。")
    }
    let spec: [String: Any] = [
      kAudioAggregateDeviceNameKey: "同听 · 应用分流",
      kAudioAggregateDeviceUIDKey: UUID().uuidString,
      kAudioAggregateDeviceIsPrivateKey: 1,
      kAudioAggregateDeviceIsStackedKey: 0,
      kAudioAggregateDeviceTapAutoStartKey: 1,
      kAudioAggregateDeviceTapListKey: [
        [kAudioSubTapUIDKey: desc.uuid.uuidString, kAudioSubTapDriftCompensationKey: 1]
      ],
    ]
    try check(AudioHardwareCreateAggregateDevice(spec as CFDictionary, &aggregate), "无法建立音频通道")
    let pipe = Pipe(rate: format.mSampleRate, plan: plan)
    try engine.outputNode.auAudioUnit.setDeviceID(target.object)
    let node = AVAudioSourceNode(format: audioFormat) { _, _, n, output in
      pipe.pull(output, Int(n))
      return noErr
    }
    engine.attach(node)
    engine.connect(node, to: engine.mainMixerNode, format: audioFormat)
    try engine.start()
    guard connected else { throw Failure("目标耳机不可用，请重新连接。") }
    try check(
      AudioDeviceCreateIOProcIDWithBlock(&proc, aggregate, nil) { _, input, _, _, _ in
        pipe.push(input)
      }, "无法建立音频回调")
    guard let proc else { throw Failure("未能创建音频回调。") }
    try check(AudioDeviceStart(aggregate, proc), "请在系统设置中允许同听录制系统音频")
  }
  private func check(_ status: OSStatus, _ text: String) throws {
    if status != noErr { throw Failure("\(text)（\(status)）") }
  }
  func stop() {
    if let proc {
      AudioDeviceStop(aggregate, proc)
      AudioDeviceDestroyIOProcID(aggregate, proc)
      self.proc = nil
    }
    engine.stop()
    if aggregate != 0 {
      AudioHardwareDestroyAggregateDevice(aggregate)
      aggregate = 0
    }
    if tap != 0 {
      AudioHardwareDestroyProcessTap(tap)
      tap = 0
    }
  }
  deinit { stop() }
}

final class Routing: ObservableObject {
  @Published var apps: [Source] = []
  @Published var plans: [UInt32: Plan] = [:]
  @Published var message = ""
  @Published var active = false
  private var shutdown: (() -> Void)?
  private var healthy: (([Output]) -> Bool)?
  var count: Int { apps.filter { !(plans[$0.id]?.output ?? "").isEmpty }.count }
  func refresh(_ outputs: [Output]) {
    if active {
      if healthy?(outputs) != true {
        stop()
        message = "应用、设备或音频通道已改变，分流已停止。"
      } else {
        return
      }
    }
    guard #available(macOS 14.2, *) else {
      message = "应用分流需要 macOS 14.2 或更高版本。"
      return
    }
    let current = Source.scan()
    plans = plans.filter { key, plan in
      current.contains { src in src.id == key && apps.contains(src) }
        && outputs.contains { $0.id == plan.output }
    }
    apps = current
  }
  func start(_ outputs: [Output]) {
    guard #available(macOS 14.2, *), !active else { return }
    var running = [Route]()
    message = ""
    do {
      for app in apps {
        guard let plan = plans[app.id], !plan.output.isEmpty else { continue }
        guard let target = outputs.first(where: { $0.id == plan.output }) else {
          throw Failure("找不到目标耳机，请刷新。")
        }
        running.append(try Route(app, target, plan))
      }
      guard !running.isEmpty else { throw Failure("请先为应用选择输出。") }
      healthy = { list in
        running.allSatisfy { r in
          list.contains(where: { $0.id == r.target.id && $0.object == r.target.object })
            && Audio.number(r.source.id, kAudioProcessPropertyPID) == r.source.pid && r.connected
        }
      }
      shutdown = { running.forEach { $0.stop() } }
      active = true
    } catch {
      running.forEach { $0.stop() }
      message = error.localizedDescription
    }
  }
  func stop() {
    shutdown?()
    shutdown = nil
    healthy = nil
    active = false
  }
}
