import CoreGraphics
import Foundation
import ImageIO

// 「[Opus 5.5] compare <agreed/> <main's> <seen/>: how much of each picture is the one agreed to, and how many of」
// 「[Opus 5.5] its pixels are not main's. A Mac draws the same twice to the byte, so any pixel moved is a change.」
// "im saying 96+ percent is good enough"
// 「[Opus 5.5] A Mac draws letters heavier than an iPhone, so a pixel is the agreed one's within 40 of 255.」
struct Picture {
  let wide: Int
  let high: Int
  let bytes: [UInt8]

  init?(_ path: String) {
    guard let source = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
      let image = CGImageSourceCreateImageAtIndex(source, 0, nil), let space = CGColorSpace(name: CGColorSpace.sRGB)
    else { return nil }
    var held = [UInt8](repeating: 0, count: image.width * image.height * 4)
    guard
      let context = CGContext(
        data: &held, width: image.width, height: image.height, bitsPerComponent: 8, bytesPerRow: image.width * 4,
        space: space, bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
    else { return nil }
    context.draw(image, in: CGRect(x: 0, y: 0, width: image.width, height: image.height))
    (wide, high, bytes) = (image.width, image.height, held)
  }

  // 「[Opus 5.5] How many of this picture's pixels are other's, its corner at x, y of other.」
  func same(as other: Picture, x: Int, y: Int, within: Int) -> Int {
    var same = 0
    for row in 0..<high {
      for column in 0..<wide {
        let (there, down) = (column + x, row + y)
        guard there >= 0, down >= 0, there < other.wide, down < other.high else { continue }
        let (a, b) = ((row * wide + column) * 4, (down * other.wide + there) * 4)
        if (0..<3).allSatisfy({ abs(Int(bytes[a + $0]) - Int(other.bytes[b + $0])) <= within }) { same += 1 }
      }
    }
    return same
  }
}

// 「[Opus 5.5] Where the agreed picture's corner is in the one drawn here, in pixels: run.sh's cut of the screen, less」
// 「[Opus 5.5] where the system put the island. None for Sentry's lock screen: its agreed picture is of a screen」
// 「[Opus 5.5] asleep, where the system draws the card 3% smaller.」
func corner(_ name: String) -> (Int, Int)? {
  switch name {
  case "lock-choice": return (48, 7)
  case "lock-text": return (48, 8)
  case "lock-sentry": return nil
  default: return (54, 52)
  }
}

let said = CommandLine.arguments
guard said.count == 4 else {
  print("compare <agreed/> <main's> <seen/>")
  exit(2)
}
let names = try FileManager.default.contentsOfDirectory(atPath: said[3]).filter { $0.hasSuffix(".png") }.sorted()
for file in names {
  let name = String(file.dropLast(4))
  guard let drawn = Picture(said[3] + "/" + file) else {
    print("\(file) could not be read")
    exit(2)
  }
  var line = name.padding(toLength: 17, withPad: " ", startingAt: 0)
  if let agreed = Picture(said[1] + "/" + file) {
    if let (x, y) = corner(name) {
      let share = 100 * Double(agreed.same(as: drawn, x: x, y: y, within: 40)) / Double(agreed.wide * agreed.high)
      line += String(format: "%5.1f%% the agreed one", share)
    } else {
      line += "   agreed one asleep "
    }
  } else {
    line += "       no agreed one  "
  }
  if let was = Picture(said[2] + "/" + file) {
    let moved =
      was.wide == drawn.wide && was.high == drawn.high
      ? "\(drawn.wide * drawn.high - drawn.same(as: was, x: 0, y: 0, within: 0)) pixels moved since main"
      : "\(was.wide)x\(was.high) on main, \(drawn.wide)x\(drawn.high) here"
    line += "   " + moved
  } else {
    line += "   not drawn on main"
  }
  print(line)
}
