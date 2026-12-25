import CoreGraphics
import Foundation
import ImageIO

// "Every pixel is at least member of one of the slots." / "For example, this breaks axiom"
// 「[Opus 5.6] Whether a text leaves its slot: slots.swift <x> <y> <drawn.png>…, the island's own corner at x, y in pixels,」
// 「[Opus 5.6] three to a point. The line over a slot is one grey, 80 of 255, and 112 where a line down slot 4 meets it, in」
// 「[Opus 5.6] every picture agreed to (agreed/); a letter drawn over it is not. The lines are 57, 87 and 117 points down;」
// 「[Opus 5.6] where two slots are one there is none between them.」
// 「[Opus 5.6] Exit 0 where every text is in its slot, 1 where one is not, 2 where a picture could not be read.」
let said = CommandLine.arguments
guard said.count > 3, let x = Int(said[1]), let y = Int(said[2]) else {
  print("slots.swift <x> <y> <drawn.png>…")
  exit(2)
}
var left = false
for path in said[3...] {
  guard let source = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
    let image = CGImageSourceCreateImageAtIndex(source, 0, nil), let space = CGColorSpace(name: CGColorSpace.sRGB)
  else {
    print("\(path) could not be read")
    exit(2)
  }
  let wide = image.width, high = image.height
  var bytes = [UInt8](repeating: 0, count: wide * high * 4)
  guard
    let context = CGContext(
      data: &bytes, width: wide, height: high, bitsPerComponent: 8, bytesPerRow: wide * 4, space: space,
      bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
  else {
    print("\(path) could not be drawn")
    exit(2)
  }
  context.draw(image, in: CGRect(x: 0, y: 0, width: wide, height: high))
  // 「[Opus 5.6] From 18 points in, clear of the island's round corners, to 18 from its other edge.」
  let across = (x + 54)..<(x + 1065)
  guard x >= 0, y >= 0, across.upperBound <= wide, y + 480 <= high else {
    print("\(path) is \(wide)x\(high), and no island is at \(x),\(y) in it")
    exit(2)
  }
  var lines: [Int] = []
  var over: [Int] = []
  for down in [57, 87, 117] {
    let row = y + down * 3 + 1
    let greys = across.map { Int(bytes[(row * wide + $0) * 4]) }
    guard abs(greys.sorted()[greys.count / 2] - 80) <= 8 else { continue }
    lines.append(down)
    if greys.contains(where: { $0 < 60 || $0 > 130 }) { over.append(down) }
  }
  // 「[Opus 5.6] The line over slot 2 is always there: none is a picture with no island in it.」
  guard lines.contains(57) else {
    print("\(path): no line over slot 2, so no island was seen")
    exit(2)
  }
  print("\(path): lines at \(lines), " + (over.isEmpty ? "every text in its slot" : "A TEXT OVER THE LINE AT \(over)"))
  if !over.isEmpty { left = true }
}
exit(left ? 1 : 0)
