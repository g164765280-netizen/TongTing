import AppKit

let icon = NSImage(size: NSSize(width: 1024, height: 1024))
icon.lockFocus()
NSColor(srgbRed: 0.09, green: 0.14, blue: 0.22, alpha: 1).setFill()
NSBezierPath(roundedRect: NSRect(x: 72, y: 72, width: 880, height: 880), xRadius: 208, yRadius: 208)
  .fill()
for (i, h) in [174, 350, 524, 264, 402, 178].enumerated() {
  (i == 2 ? NSColor(srgbRed: 0, green: 0.81, blue: 0.7, alpha: 1) : .white).setFill()
  NSBezierPath(
    roundedRect: NSRect(x: 212 + i * 107, y: 512 - h / 2, width: 65, height: h), xRadius: 32,
    yRadius: 32
  ).fill()
}
icon.unlockFocus()
for n in [16, 32, 128, 256, 512] {
  for scale in [1, 2] {
    let side = n * scale
    let rep = NSBitmapImageRep(
      bitmapDataPlanes: nil, pixelsWide: side, pixelsHigh: side, bitsPerSample: 8,
      samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
      bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    NSGraphicsContext.current?.imageInterpolation = .high
    icon.draw(in: NSRect(x: 0, y: 0, width: side, height: side))
    NSGraphicsContext.restoreGraphicsState()
    let path = "build/AppIcon.iconset/icon_\(n)x\(n)" + (scale == 2 ? "@2x" : "") + ".png"
    try rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: path))
  }
}
