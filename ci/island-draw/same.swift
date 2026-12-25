import CoreGraphics
import Foundation
import ImageIO

// "This version I accept." / "Yes"
// 「[Fable 5.2] Whether a picture the Simulator drew is the one agreed to (ci/island-draw/agreed), pixel for pixel:」
// 「[Fable 5.2] same.swift <agreed.png> <drawn.png> <x> <y> [within]. The agreed picture is the part of the screen inside the」
// 「[Fable 5.2] island, cut from the screenshot at x, y in pixels; the same part of the drawn one is compared with it.」
// 「[Fable 5.2] within is how far a pixel's red, green or blue may be from the agreed one, of 255: none, unless said.」
// 「[Fable 5.2] Exit 0 where every pixel is the same, 1 where one differs, 2 where a picture could not be read.」
func pixels(_ path: String, at: CGPoint?, size: CGSize?) -> (wide: Int, high: Int, bytes: [UInt8])? {
  guard let source = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
    var image = CGImageSourceCreateImageAtIndex(source, 0, nil)
  else { return nil }
  if let at, let size {
    guard let cut = image.cropping(to: CGRect(origin: at, size: size)) else { return nil }
    image = cut
  }
  let wide = image.width, high = image.height
  var bytes = [UInt8](repeating: 0, count: wide * high * 4)
  guard let space = CGColorSpace(name: CGColorSpace.sRGB),
    let context = CGContext(
      data: &bytes, width: wide, height: high, bitsPerComponent: 8, bytesPerRow: wide * 4, space: space,
      bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
  else { return nil }
  context.draw(image, in: CGRect(x: 0, y: 0, width: wide, height: high))
  return (wide, high, bytes)
}

let said = CommandLine.arguments
guard said.count == 5 || said.count == 6, let x = Int(said[3]), let y = Int(said[4]),
  let within = said.count == 6 ? Int(said[5]) : 0
else {
  print("same.swift <agreed.png> <drawn.png> <x> <y> [within]")
  exit(2)
}
guard let agreed = pixels(said[1], at: nil, size: nil) else {
  print("\(said[1]) could not be read")
  exit(2)
}
guard
  let drawn = pixels(
    said[2], at: CGPoint(x: x, y: y), size: CGSize(width: agreed.wide, height: agreed.high)),
  drawn.wide == agreed.wide, drawn.high == agreed.high
else {
  print("\(said[2]) could not be read at \(x),\(y) \(agreed.wide)x\(agreed.high)")
  exit(2)
}
var differ = 0
var most = 0
var first: (Int, Int)?
for at in 0..<(agreed.wide * agreed.high) {
  var far = 0
  for channel in 0..<3 { far = max(far, abs(Int(agreed.bytes[at * 4 + channel]) - Int(drawn.bytes[at * 4 + channel]))) }
  if far > within {
    differ += 1
    most = max(most, far)
    if first == nil { first = (at % agreed.wide, at / agreed.wide) }
  }
}
print("\(said[2]) against \(said[1]): \(differ) of \(agreed.wide * agreed.high) pixels differ by more than \(within), by \(most) at most, first at \(String(describing: first))")
exit(differ == 0 ? 0 : 1)
