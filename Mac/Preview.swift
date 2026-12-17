import CoreAudio
import SwiftUI

@main struct Preview {
  @MainActor static func main() throws {
    let m = Session()
    m.devices = [
      Output(
        id: "1", object: 1, name: "AirPods Pro", transport: kAudioDeviceTransportTypeBluetooth,
        channels: 2, rate: 48000),
      Output(
        id: "2", object: 2, name: "WH-1000XM5", transport: kAudioDeviceTransportTypeBluetooth,
        channels: 2, rate: 48000),
      Output(
        id: "3", object: 3, name: "MacBook Air 扬声器", transport: kAudioDeviceTransportTypeBuiltIn,
        channels: 2, rate: 48000),
    ]
    m.primary = 1
    m.selection = ["1", "2"]
    if CommandLine.arguments.contains("--split") {
      m.split = true
      m.routes.apps = [
        Source(id: 4, pid: 1292, name: "音乐"), Source(id: 5, pid: 3956, name: "Safari"),
      ]
      m.routes.plans = [
        4: Plan(output: "1", gain: 0.6), 5: Plan(output: "2", mix: .mono, gain: 0.7),
      ]
    }
    let render = ImageRenderer(content: Panel(model: m))
    render.scale = 2
    let image = NSBitmapImageRep(cgImage: render.cgImage!)
    try image.representation(using: .png, properties: [:])!.write(
      to: URL(fileURLWithPath: m.split ? "build/split.png" : "build/preview.png"))
  }
}
