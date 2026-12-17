import Combine
import CoreAudio
import ServiceManagement
import SwiftUI

final class Session: ObservableObject {
  let routes = Routing()
  @Published var split = false
  @Published var devices = [Output]()
  @Published var selection = Set<String>()
  @Published var group: UInt32?
  @Published var note = ""
  @Published var primary: UInt32 = 0
  private let settings = UserDefaults.standard
  private var previous = ""
  private var live = Set<String>()
  var count: Int { selection.count }
  var running: Bool { group != nil }

  func launch() {
    previous = settings.string(forKey: "previous") ?? ""
    if let id = Audio.existing {
      live = Set(settings.stringArray(forKey: "choices") ?? [])
      group = id
      stop()
    }
    refresh()
    selection = Set(settings.stringArray(forKey: "choices") ?? []).intersection(devices.map(\.id))
    if selection.isEmpty, let d = devices.first(where: { $0.object == primary }) {
      selection.insert(d.id)
    }
  }
  func refresh() {
    let list = Audio.outputs()
    let ids = Set(list.map(\.id))
    var current = Audio.current
    if let id = group {
      if current != id || !live.isSubset(of: ids)
        || Audio.objects(id, kAudioAggregateDevicePropertyActiveSubDeviceList).count < live.count
      {
        stop()
        current = Audio.current
        if !running { note = "设备断开或系统输出已改变，同听已停止。" }
      } else {
        return
      }
    }
    if routes.active { routes.refresh(list) }
    if list != devices { devices = list }
    if primary != current { primary = current }
    if !selection.isSubset(of: ids) { selection.formIntersection(ids) }
  }
  func toggle(_ d: Output) {
    guard !running else { return }
    note = ""
    if !selection.insert(d.id).inserted { selection.remove(d.id) }
  }
  func start() {
    note = ""
    refresh()
    guard !running, count >= 2 else { return }
    previous = Audio.string(Audio.current, kAudioDevicePropertyDeviceUID)
    guard !previous.isEmpty, previous != Audio.uid else {
      note = "请先在系统设置中选择声音输出。"
      return
    }
    settings.set(previous, forKey: "previous")
    settings.set(Array(selection), forKey: "choices")
    do {
      let chosen = devices.filter { selection.contains($0.id) }
      let id = try Audio.create(chosen)
      group = id
      live = selection
      try Audio.setDefault(id)
    } catch {
      if running { stop() }
      if !running { note = error.localizedDescription }
    }
  }
  func stop() {
    guard let id = group else { return }
    do {
      if Audio.current == id {
        let old = Audio.devices.first {
          Audio.string($0, kAudioDevicePropertyDeviceUID) == previous && Audio.channels($0) > 0
        }
        guard let restore = old ?? Audio.outputs().first(where: { live.contains($0.id) })?.object
        else {
          throw Failure("请在系统设置中选择另一输出，再点击停止。")
        }
        try Audio.setDefault(restore)
      }
      if Audio.existing == id && AudioHardwareDestroyAggregateDevice(id) != 0 {
        throw Failure("输出组未能移除，请重试停止。")
      }
      group = nil
      live.removeAll()
      note = ""
    } catch { note = error.localizedDescription }
  }
}
let ink = Color(red: 0.09, green: 0.14, blue: 0.22)
let muted = Color(red: 0.34, green: 0.40, blue: 0.47)
let teal = Color(red: 0.0, green: 0.44, blue: 0.39)
let pale = Color(red: 0.90, green: 0.97, blue: 0.95)

struct Panel: View {
  @ObservedObject var model: Session
  @ObservedObject var routing: Routing
  init(model: Session) {
    self.model = model
    self.routing = model.routes
  }
  var busy: Bool { model.running || routing.active }
  var body: some View {
    VStack(alignment: .leading, spacing: 18) {
      HStack(spacing: 14) {
        HStack(spacing: 3) {
          ForEach([12, 23, 34, 18, 27, 12].indices, id: \.self) { i in
            Capsule().fill(i == 2 ? Color.mint : Color.white).frame(
              width: 4, height: CGFloat([12, 23, 34, 18, 27, 12][i]))
          }
        }.frame(width: 58, height: 58).background(ink, in: RoundedRectangle(cornerRadius: 17))
        VStack(alignment: .leading, spacing: 3) {
          Text("同听").font(.system(size: 25, weight: .bold))
          Text(model.split ? "让不同应用分别在指定耳机播放" : "让多副耳机播放同一段声音").font(.system(size: 13))
            .foregroundColor(muted)
        }
        Spacer()
        HStack(spacing: 6) {
          Circle().fill(busy ? teal : muted).frame(width: 7, height: 7)
          Text(routing.active ? "分流中" : model.running ? "同听中" : "待连接").font(
            .system(size: 12, weight: .medium))
        }.padding(.horizontal, 12).padding(.vertical, 7).foregroundColor(
          busy ? teal : muted
        )
        .background(busy ? pale : Color.black.opacity(0.045), in: Capsule())
      }

      HStack(spacing: 4) {
        ForEach([false, true], id: \.self) { split in
          Button {
            model.split = split
            model.refresh()
            if split { routing.refresh(model.devices) }
          } label: {
            Text(split ? "应用分流" : "多人同听").font(.system(size: 14, weight: .semibold)).frame(
              maxWidth: .infinity
            ).frame(height: 31)
              .foregroundColor(model.split == split ? teal : muted)
              .background(
                model.split == split ? Color.white : Color.clear,
                in: RoundedRectangle(cornerRadius: 8))
          }.buttonStyle(.plain)
        }
      }.padding(4).background(ink.opacity(0.055), in: RoundedRectangle(cornerRadius: 11)).disabled(
        busy)
      if model.split {
        RouteView(session: model, routes: routing)
      } else {
        HStack {
          Text("输出设备").font(.system(size: 15, weight: .semibold))
          Text("\(model.devices.count)").font(.system(size: 13)).foregroundColor(muted)
          Spacer()
          Button {
            model.note = ""
            model.refresh()
          } label: {
            Label("刷新", systemImage: "arrow.clockwise").font(.system(size: 13)).foregroundColor(
              teal)
          }.buttonStyle(.plain).disabled(model.running)
        }.padding(.top, 8)
        let rows = VStack(spacing: 8) {
          if model.devices.isEmpty {
            Text("请先连接耳机，然后刷新设备列表。").foregroundColor(muted).padding(.top, 60)
          }
          ForEach(model.devices) { d in row(d) }
        }.padding(1)
        Group {
          if model.devices.count <= 3 { rows } else { ScrollView { rows } }
        }.frame(maxWidth: .infinity, alignment: .topLeading).frame(height: 226, alignment: .top)
        HStack(alignment: .top, spacing: 9) {
          Image(systemName: model.note.isEmpty ? "info.circle" : "exclamationmark.triangle")
          Text(model.note.isEmpty ? "开始前请调低各设备音量。蓝牙耳机可能有延迟差，停止后会恢复原来的输出。" : model.note)
            .lineSpacing(3).fixedSize(horizontal: false, vertical: true)
        }.font(.system(size: 13)).foregroundColor(model.note.isEmpty ? muted : .red).frame(
          minHeight: 40, alignment: .top)
        Divider()
        HStack {
          VStack(alignment: .leading, spacing: 4) {
            Text("已选 \(model.count) 台设备").font(.system(size: 16, weight: .semibold))
            Text(model.running ? "正在共享系统声音" : model.count < 2 ? "至少选择两台" : "可以开始同听").font(
              .system(size: 12)
            ).foregroundColor(muted)
          }
          Spacer()
          Button {
            if model.running {
              model.stop()
              model.refresh()
            } else {
              model.start()
            }
          } label: {
            Label(
              model.running ? "停止同听" : "开始同听",
              systemImage: model.running ? "stop.fill" : "play.fill"
            )
            .font(.system(size: 15, weight: .semibold)).foregroundColor(.white)
            .frame(width: 154, height: 46).background(
              model.running ? ink : model.count >= 2 ? teal : muted,
              in: RoundedRectangle(cornerRadius: 13))
          }.buttonStyle(.plain).disabled(!model.running && model.count < 2)
        }
      }
    }.padding(26).frame(width: 490, height: 620).foregroundColor(ink)
      .background(Color(red: 0.968, green: 0.976, blue: 0.982)).environment(\.colorScheme, .light)
  }
  func row(_ d: Output) -> some View {
    let chosen = model.selection.contains(d.id)
    return Button {
      model.toggle(d)
    } label: {
      HStack(spacing: 13) {
        Image(systemName: d.kind.0).font(.system(size: 19, weight: .medium)).frame(width: 34)
          .foregroundColor(chosen ? teal : muted)
        VStack(alignment: .leading, spacing: 5) {
          Text(d.name).font(.system(size: 15, weight: .semibold)).lineLimit(1).truncationMode(
            .middle)
          Text(d.info + (d.object == model.primary ? "  ·  系统默认" : ""))
            .font(.system(size: 12)).foregroundColor(muted)
        }
        Spacer()
        Image(systemName: chosen ? "checkmark.circle.fill" : "circle").font(.system(size: 21))
          .foregroundColor(chosen ? teal : muted.opacity(0.5))
      }.padding(.horizontal, 16).frame(height: 68)
        .background(chosen ? pale : .white, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(chosen ? teal : ink.opacity(0.11)))
        .contentShape(Rectangle())
    }.buttonStyle(.plain).help(d.name)
  }
}
final class Delegate: NSObject, NSApplicationDelegate, NSWindowDelegate, NSMenuDelegate {
  let session = Session()
  private var window: NSWindow?
  private var status: NSStatusItem?
  private var monitor: Timer?
  private var observer: AnyCancellable?
  private var initialized = false
  private let login = SMAppService.mainApp

  func applicationDidFinishLaunching(_ notification: Notification) {
    let icon = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
    status = icon
    let menu = NSMenu()
    menu.delegate = self
    icon.menu = menu
    observer = session.$group.combineLatest(session.routes.$active)
      .map { $0 != nil || $1 }.removeDuplicates()
      .sink { [weak self] busy in self?.watch(busy) }
    let launchedAtLogin =
      NSAppleEventManager.shared().currentAppleEvent?
      .paramDescriptor(forKeyword: AEKeyword(keyAEPropData))?.enumCodeValue
      == keyAELaunchedAsLogInItem
    if !launchedAtLogin && login.status != .enabled
      && !CommandLine.arguments.contains("--menu-only")
    {
      openPanel()
    }
  }

  private func watch(_ busy: Bool) {
    let symbol = busy ? "waveform.circle.fill" : "headphones"
    status?.button?.image = NSImage(systemSymbolName: symbol, accessibilityDescription: "同听")
    status?.button?.toolTip = busy ? "同听 · 正在传送声音" : "同听"
    monitor?.invalidate()
    monitor = nil
    if busy {
      let timer = Timer(timeInterval: 2, repeats: true) { [weak self] _ in self?.session.refresh() }
      timer.tolerance = 0.4
      RunLoop.main.add(timer, forMode: .common)
      monitor = timer
    }
  }
  func menuNeedsUpdate(_ menu: NSMenu) {
    menu.removeAllItems()
    func add(_ title: String, _ action: Selector) -> NSMenuItem {
      let item = menu.addItem(withTitle: title, action: action, keyEquivalent: "")
      item.target = self
      return item
    }
    _ = add("打开同听", #selector(openPanel))
    if session.running || session.routes.active {
      _ = add(session.running ? "停止同听" : "停止分流", #selector(endAudio))
    } else {
      _ = add("应用分流", #selector(openRoutes))
    }
    menu.addItem(.separator())
    let toggle = add("登录时启动", #selector(toggleLogin))
    toggle.state =
      login.status == .enabled ? .on : login.status == .requiresApproval ? .mixed : .off
    if login.status == .requiresApproval {
      _ = add("前往系统设置批准登录项", #selector(loginSettings))
    }
    _ = add("系统声音设置", #selector(soundSettings))
    menu.addItem(.separator())
    _ = add("退出同听", #selector(quit)).keyEquivalent = "q"
  }
  @objc private func toggleLogin() {
    do {
      switch login.status {
      case .enabled, .requiresApproval: try login.unregister()
      default:
        try login.register()
        if login.status == .requiresApproval { loginSettings() }
      }
    } catch {
      let alert = NSAlert()
      alert.messageText = "无法修改登录项"
      alert.informativeText = "请先把同听移到“应用程序”文件夹，再在系统设置中检查登录项。\n" + error.localizedDescription
      alert.runModal()
    }
  }
  @objc private func loginSettings() { SMAppService.openSystemSettingsLoginItems() }
  @objc private func soundSettings() {
    if let u = URL(string: "x-apple.systempreferences:com.apple.Sound-Settings.extension") {
      NSWorkspace.shared.open(u)
    }
  }
  @objc private func openRoutes() {
    session.split = true
    openPanel()
  }
  @objc private func openPanel() {
    if !initialized {
      session.launch()
      initialized = true
    } else {
      session.refresh()
    }
    if session.split && !session.routes.active { session.routes.refresh(session.devices) }
    if window == nil {
      let w = NSWindow(contentViewController: NSHostingController(rootView: Panel(model: session)))
      w.title = "同听"
      w.styleMask = [.titled, .closable, .miniaturizable]
      w.isReleasedWhenClosed = false
      w.delegate = self
      w.center()
      window = w
    }
    NSApp.activate(ignoringOtherApps: true)
    if window?.isMiniaturized == true { window?.deminiaturize(nil) }
    window?.makeKeyAndOrderFront(nil)
  }
  func windowWillClose(_ notification: Notification) { window = nil }
  @objc private func endAudio() {
    session.routes.stop()
    session.stop()
    if session.running { openPanel() }
  }
  @objc private func quit() { NSApp.terminate(nil) }
  func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool
  {
    openPanel()
    return true
  }
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }
  func applicationWillTerminate(_ notification: Notification) {
    monitor?.invalidate()
    session.routes.stop()
    session.stop()
    if let status { NSStatusBar.system.removeStatusItem(status) }
  }
}
#if !PREVIEW
  @main struct Together {
    static func main() {
      let app = NSApplication.shared
      let delegate = Delegate()
      app.delegate = delegate
      app.run()
      withExtendedLifetime(delegate) {}
    }
  }

#endif
