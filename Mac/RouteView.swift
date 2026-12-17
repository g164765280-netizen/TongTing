import SwiftUI

struct RouteView: View {
  @ObservedObject var session: Session
  @ObservedObject var routes: Routing
  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      HStack {
        Text("正在播放的应用").font(.system(size: 15, weight: .semibold))
        Spacer()
        Button {
          session.refresh()
          routes.message = ""
          routes.refresh(session.devices)
        } label: {
          Label("刷新", systemImage: "arrow.clockwise").foregroundColor(teal)
        }.buttonStyle(.plain).disabled(routes.active)
      }
      Group {
        if routes.apps.isEmpty {
          VStack(spacing: 12) {
            Image(systemName: "music.note.list").font(.system(size: 32)).foregroundColor(teal)
            Text("请先播放音乐或视频，再点刷新").foregroundColor(muted)
          }.frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if routes.apps.count <= 2 {
          rows
        } else {
          ScrollView { rows }
        }
      }.frame(height: 256, alignment: .top)
      Text(
        routes.message.isEmpty
          ? (routes.active
            ? "正在本机转播所选应用。停止后，声音会回到原来的输出设备。" : "每个应用可指定一副耳机。其他应用保持原输出。首次开始时请允许系统音频录制。")
          : routes.message
      )
      .font(.system(size: 13)).foregroundColor(routes.message.isEmpty ? muted : .red).lineLimit(3)
      .lineSpacing(3).frame(maxWidth: .infinity, minHeight: 50, alignment: .leading)
      Divider()
      HStack {
        Text("已分配 \(routes.count) 个应用").font(.system(size: 16, weight: .semibold))
        Spacer()
        Button {
          if routes.active { routes.stop() } else { routes.start(session.devices) }
        } label: {
          Label(
            routes.active ? "停止分流" : "开始分流", systemImage: routes.active ? "stop.fill" : "play.fill"
          )
          .font(.system(size: 15, weight: .semibold)).foregroundColor(.white).frame(
            width: 154, height: 46
          )
          .background(
            routes.active ? ink : routes.count > 0 ? teal : muted,
            in: RoundedRectangle(cornerRadius: 13))
        }.buttonStyle(.plain).disabled(routes.count == 0 && !routes.active)
      }
    }
  }
  var rows: some View {
    VStack(spacing: 10) {
      ForEach(routes.apps) { app in
        routeRow(app)
      }
    }.padding(1).disabled(routes.active)
  }
  func routeRow(_ app: Source) -> some View {
    let plan = Binding<Plan>(
      get: { routes.plans[app.id] ?? Plan() }, set: { routes.plans[app.id] = $0 })
    let enabled = !plan.wrappedValue.output.isEmpty
    let device = session.devices.first { $0.id == plan.wrappedValue.output }
    return VStack(spacing: 9) {
      HStack {
        Image(systemName: "waveform").foregroundColor(enabled ? teal : muted)
        Text(app.name).font(.system(size: 15, weight: .semibold)).lineLimit(1).help(app.name)
        Spacer()
        Text("PID \(String(app.pid))").foregroundColor(muted).font(.system(size: 11))
      }
      selectors(plan, device: device, enabled: enabled)
      volume(plan, enabled: enabled)
    }.padding(.horizontal, 16).frame(height: 120)
      .background(enabled ? pale : .white, in: RoundedRectangle(cornerRadius: 14))
      .overlay(RoundedRectangle(cornerRadius: 14).stroke(enabled ? teal : ink.opacity(0.1)))

  }
  func selectors(_ plan: Binding<Plan>, device: Output?, enabled: Bool) -> some View {
    HStack(spacing: 12) {
      Button {
        let items =
          ["保持原输出"] + session.devices.map { "\($0.name) · \($0.info)" }
        let ids = [""] + session.devices.map(\.id)
        if let n = Choices.shared.pick(
          items, selected: ids.firstIndex(of: plan.wrappedValue.output))
        {
          plan.output.wrappedValue = ids[n]
        }
      } label: {
        menuTitle(device?.name ?? "保持原输出", "headphones")
      }.buttonStyle(.plain)
      Button {
        if let n = Choices.shared.pick(
          Mix.allCases.map(\.rawValue),
          selected: Mix.allCases.firstIndex(of: plan.wrappedValue.mix))
        {
          plan.mix.wrappedValue = Mix.allCases[n]
        }
      } label: {
        menuTitle(plan.wrappedValue.mix.rawValue, "speaker.wave.2")
      }.buttonStyle(.plain).frame(width: 140).disabled(!enabled)
    }

  }
  func volume(_ plan: Binding<Plan>, enabled: Bool) -> some View {
    HStack {
      Text("音量").font(.system(size: 12))
      GeometryReader { geo in
        let width: CGFloat = max(1, geo.size.width - 16)
        let fill = width * CGFloat(plan.wrappedValue.gain)
        ZStack(alignment: .leading) {
          Capsule().fill(muted.opacity(0.2)).frame(height: 5)
          Capsule().fill(teal).frame(width: 8 + fill, height: 5)
          Circle().fill(.white).overlay(Circle().stroke(teal, lineWidth: 1.5)).frame(
            width: 16, height: 16
          ).offset(x: fill)
        }.frame(height: 22).contentShape(Rectangle()).gesture(
          DragGesture(minimumDistance: 0).onChanged { g in
            if enabled && !routes.active {
              let percentage = (Double((g.location.x - 8) / width) * 100).rounded()
              plan.gain.wrappedValue = max(0.0, min(1.0, percentage / 100.0))
            }
          })
      }.frame(height: 22).opacity(enabled ? 1 : 0.4)
      Text("\(Int((plan.wrappedValue.gain*100).rounded()))%").font(.system(size: 12)).frame(
        width: 38, alignment: .trailing)
    }.foregroundColor(muted)
  }
  func menuTitle(_ text: String, _ icon: String) -> some View {
    HStack {
      Image(systemName: icon)
      Text(text).lineLimit(1).truncationMode(.middle)
      Spacer()
      Image(systemName: "chevron.down").font(.system(size: 10))
    }.padding(.horizontal, 8).frame(height: 28).background(
      Color.white, in: RoundedRectangle(cornerRadius: 7)
    ).foregroundColor(ink)
  }
}

final class Choices: NSObject {
  static let shared = Choices()
  private var selection: Int?
  @objc func take(_ item: NSMenuItem) { selection = item.tag }
  func pick(_ titles: [String], selected: Int?) -> Int? {
    selection = nil
    let menu = NSMenu()
    for (i, title) in titles.enumerated() {
      let item = menu.addItem(withTitle: title, action: #selector(take(_:)), keyEquivalent: "")
      item.tag = i
      item.target = self
      if i == selected { item.state = .on }
    }
    menu.popUp(positioning: nil, at: NSEvent.mouseLocation, in: nil)
    return selection
  }
}
