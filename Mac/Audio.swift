import CoreAudio
import Foundation

struct Output: Identifiable, Equatable {
  let id: String
  let object: AudioDeviceID
  let name: String
  let transport: UInt32
  let channels: Int
  var rate: Double = 0
  var info: String {
    let suffix = rate > 0 ? String(format: " · %g kHz", rate / 1000) : ""
    return "\(kind.1) · \(channels) 声道" + suffix
  }
  var kind: (String, String) {
    switch transport {
    case kAudioDeviceTransportTypeBluetooth, kAudioDeviceTransportTypeBluetoothLE:
      return ("headphones", "蓝牙")
    case kAudioDeviceTransportTypeUSB: return ("cable.connector", "USB")
    case kAudioDeviceTransportTypeBuiltIn: return ("hifispeaker", "内建")
    case kAudioDeviceTransportTypeHDMI, kAudioDeviceTransportTypeDisplayPort:
      return ("display", "显示器")
    case kAudioDeviceTransportTypeAirPlay: return ("airplayaudio", "AirPlay")
    case kAudioDeviceTransportTypeVirtual: return ("waveform", "虚拟设备")
    default: return ("speaker.wave.2", "音频设备")
    }
  }
}
struct Failure: LocalizedError {
  let errorDescription: String?
  init(_ message: String) { errorDescription = message }
}
enum Audio {
  static let system = AudioObjectID(kAudioObjectSystemObject)
  static let uid = "local.tongting.shared-output.v1"
  static let defaultKey = kAudioHardwarePropertyDefaultOutputDevice
  static func address(_ key: UInt32, _ scope: UInt32 = kAudioObjectPropertyScopeGlobal)
    -> AudioObjectPropertyAddress
  {
    .init(mSelector: key, mScope: scope, mElement: 0)
  }
  static func number(_ device: UInt32, _ key: UInt32) -> UInt32 {
    var a = address(key)
    var n: UInt32 = 0
    var size: UInt32 = 4
    return AudioObjectGetPropertyData(device, &a, 0, nil, &size, &n) == 0 ? n : 0
  }
  static func string(_ device: UInt32, _ key: UInt32) -> String {
    var a = address(key)
    var value: Unmanaged<CFString>?
    var size = UInt32(MemoryLayout.size(ofValue: value))
    guard AudioObjectGetPropertyData(device, &a, 0, nil, &size, &value) == 0, let value else {
      return ""
    }
    return value.takeRetainedValue() as String
  }
  static func objects(_ object: UInt32, _ key: UInt32) -> [UInt32] {
    var a = address(key)
    var size: UInt32 = 0
    guard AudioObjectGetPropertyDataSize(object, &a, 0, nil, &size) == 0, size > 0 else {
      return []
    }
    var ids = [UInt32](repeating: 0, count: Int(size) / 4)
    guard AudioObjectGetPropertyData(object, &a, 0, nil, &size, &ids) == 0 else { return [] }
    return Array(ids.prefix(Int(size) / 4))
  }
  static func channels(_ id: UInt32) -> Int {
    var a = address(kAudioDevicePropertyStreamConfiguration, kAudioDevicePropertyScopeOutput)
    var size: UInt32 = 0
    guard AudioObjectGetPropertyDataSize(id, &a, 0, nil, &size) == 0, size > 0 else { return 0 }
    let buffer = UnsafeMutableRawPointer.allocate(
      byteCount: Int(size), alignment: MemoryLayout<AudioBufferList>.alignment)
    defer { buffer.deallocate() }
    guard AudioObjectGetPropertyData(id, &a, 0, nil, &size, buffer) == 0 else { return 0 }
    return UnsafeMutableAudioBufferListPointer(buffer.assumingMemoryBound(to: AudioBufferList.self))
      .reduce(0) { $0 + Int($1.mNumberChannels) }
  }
  static var devices: [UInt32] { objects(system, kAudioHardwarePropertyDevices) }
  static var current: UInt32 { number(system, defaultKey) }
  static var existing: UInt32? {
    devices.first { string($0, kAudioDevicePropertyDeviceUID) == uid }
  }
  static func outputs() -> [Output] {
    let main = current
    return devices.compactMap { id -> Output? in
      let n = channels(id)
      let type = number(id, kAudioDevicePropertyTransportType)
      guard n > 0, type != kAudioDeviceTransportTypeAggregate,
        number(id, kAudioDevicePropertyDeviceIsAlive) != 0
      else { return nil }
      let u = string(id, kAudioDevicePropertyDeviceUID)
      guard !u.isEmpty, u != uid else { return nil }
      var rate: Float64 = 0
      var size = UInt32(MemoryLayout<Float64>.size)
      var key = address(kAudioDevicePropertyNominalSampleRate)
      if AudioObjectGetPropertyData(id, &key, 0, nil, &size, &rate) != 0 { rate = 0 }
      return Output(
        id: u, object: id, name: string(id, kAudioObjectPropertyName), transport: type, channels: n,
        rate: rate)
    }.sorted { a, b in a.object == main ? b.object != main : (b.object != main && a.name < b.name) }
  }
  static func setDefault(_ id: UInt32) throws {
    var a = address(defaultKey)
    var value = id
    let status = AudioObjectSetPropertyData(system, &a, 0, nil, 4, &value)
    guard status == 0 else { throw Failure("无法切换输出（\(status)），请检查系统声音设置。") }
    for _ in 0..<40 {
      if current == id { return }
      Thread.sleep(forTimeInterval: 0.025)
    }
    throw Failure("系统没有切换到所选设备，请检查声音设置。")
  }
  static func create(_ devices: [Output], testing: Bool = false) throws -> UInt32 {
    guard devices.count >= 2, Set(devices.map(\.id)).count == devices.count else {
      throw Failure("请至少选择两台不同设备。")
    }
    let main = devices[0].id
    let subs: [[String: Any]] = devices.map {
      [kAudioSubDeviceUIDKey: $0.id, kAudioSubDeviceDriftCompensationKey: $0.id == main ? 0 : 1]
    }
    let spec: [String: Any] = [
      kAudioAggregateDeviceNameKey: "同听 · 多设备输出",
      kAudioAggregateDeviceUIDKey: testing ? UUID().uuidString : uid,
      kAudioAggregateDeviceIsPrivateKey: testing ? 1 : 0,
      kAudioAggregateDeviceIsStackedKey: 1,
      kAudioAggregateDeviceMainSubDeviceKey: main,
      kAudioAggregateDeviceSubDeviceListKey: subs,
    ]
    var id: UInt32 = 0
    let status = AudioHardwareCreateAggregateDevice(spec as CFDictionary, &id)
    guard status == 0 else { throw Failure("无法组合设备（\(status)），请检查耳机连接或采样率。") }
    for _ in 0..<60 {
      let active = objects(id, kAudioAggregateDevicePropertyActiveSubDeviceList)
      if active.count == devices.count && channels(id) > 0 { return id }
      Thread.sleep(forTimeInterval: 0.025)
    }
    AudioHardwareDestroyAggregateDevice(id)
    throw Failure("部分设备未就绪，请重新连接后再试。")
  }
  static func probe() throws {
    let before = current
    let list = outputs()
    for d in list { print(d.name, d.channels, d.object == before ? "default" : "") }
    guard list.count >= 2 else { throw Failure("测试需要两个输出") }
    let pair = Array(list.filter { $0.transport != kAudioDeviceTransportTypeVirtual }.prefix(2))
    print("testing", pair.map(\.name))
    let id = try create(pair, testing: true)
    let count = channels(id)
    print(
      "private group channels:", count, "members:",
      objects(id, kAudioAggregateDevicePropertyActiveSubDeviceList).count)
    let rc = AudioHardwareDestroyAggregateDevice(id)
    guard rc == 0, current == before, count == pair[0].channels else { throw Failure("组合测试异常") }
    print("PASS: private output removed, default unchanged")
  }
}
