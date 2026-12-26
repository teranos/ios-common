import CoreGraphics
import Foundation
import ImageIO

// "why not agree to a number"
// "like at least 97%"
// 「[Opus 5.6] How much of the open island is the picture that was agreed to, pixel by pixel, at 3 pixels a point. The」
// 「[Opus 5.6] picture is 373 points wide: its left half is held against the island's left, its right half against its right.」
// 「[Opus 5.6] A pixel is off when red, green or blue is more than 48 of 255 away.」

struct Picture {
  let wide: Int, high: Int
  let bytes: [UInt8]
  init(_ path: String) {
    guard let from = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
      let image = CGImageSourceCreateImageAtIndex(from, 0, nil)
    else { fatalError("no picture at \(path)") }
    wide = image.width
    high = image.height
    var into = [UInt8](repeating: 0, count: wide * high * 4)
    let drawn = into.withUnsafeMutableBytes { all in
      CGContext(
        data: all.baseAddress, width: image.width, height: image.height, bitsPerComponent: 8, bytesPerRow: image.width * 4,
        space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
    }
    guard let drawn else { fatalError("no room for \(path)") }
    drawn.draw(image, in: CGRect(x: 0, y: 0, width: wide, height: high))
    bytes = into
  }
  func off(_ x: Int, _ y: Int, _ other: Picture, _ ox: Int, _ oy: Int) -> Bool {
    let a = (y * wide + x) * 4, b = (oy * other.wide + ox) * 4
    return (0..<3).contains { abs(Int(bytes[a + $0]) - Int(other.bytes[b + $0])) > 48 }
  }
}

let given = CommandLine.arguments
guard given.count == 5, let island = Int(given[3]), let least = Double(given[4]) else {
  fatalError("measure <agreed> <screenshot> <the island's width in pixels> <least percent>")
}
let agreed = Picture(given[1]), screen = Picture(given[2])
let left = (screen.wide - island) / 2, top = 42, corner = 132
let parts: [(String, ClosedRange<Int>)] = [("top row", 0...168), ("grey line", 169...172), ("question", 173...350), ("buttons and below", 351...479)]
var all = 0, off = 0
var of = [Int](repeating: 0, count: parts.count), wrong = of
for y in 0..<agreed.high {
  for x in 0..<agreed.wide {
    let cx = min(max(x, corner), agreed.wide - 1 - corner), cy = min(max(y, corner), agreed.high - 1 - corner)
    guard (x - cx) * (x - cx) + (y - cy) * (y - cy) <= corner * corner else { continue }
    let there = x < agreed.wide / 2 ? left + x : left + island - agreed.wide + x
    let at = parts.firstIndex { $0.1.contains(y) }!
    let differs = agreed.off(x, y, screen, there, top + y)
    all += 1
    of[at] += 1
    if differs { off += 1; wrong[at] += 1 }
  }
}
let same = 100 * Double(all - off) / Double(all)
print("SAME \(String(format: "%.1f", same))% of \(given[2])")
for (at, part) in parts.enumerated() { print("SAME   \(part.0): \(String(format: "%.1f", 100 * Double(of[at] - wrong[at]) / Double(of[at])))%") }
exit(same >= least ? 0 : 1)
