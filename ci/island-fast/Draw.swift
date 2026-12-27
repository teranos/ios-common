import SwiftUI
import UIKit

// 「[Opus 5.5] fast <where> <shade-start.json>: each case drawn as the expanded island and as the lock screen's card,」
// 「[Opus 5.5] three pixels to a point.」
struct NoPicture: Error { let of: String }

@available(iOS 17.2, *)
@MainActor
private func keep(_ view: some View, _ name: String, in folder: URL) throws {
  var made: CGImage?
  // 「[Opus 5.5] Into a bitmap of its own: ImageRenderer's own image moved up to 294 pixels between two runs of」
  // 「[Opus 5.5] the same code.」
  // 「[Opus 5.6] Laid out to a third of a point, as on the iPhone: to a whole one, a line half a point high is none.」
  ImageRenderer(content: view.environment(\.displayScale, 3)).render(rasterizationScale: 3) { size, draw in
    guard let space = CGColorSpace(name: CGColorSpace.sRGB),
      let bitmap = CGContext(
        data: nil, width: Int((size.width * 3).rounded()), height: Int((size.height * 3).rounded()),
        bitsPerComponent: 8, bytesPerRow: 0, space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
    else { return }
    bitmap.scaleBy(x: 3, y: 3)
    draw(bitmap)
    made = bitmap.makeImage()
  }
  guard let made, let png = UIImage(cgImage: made).pngData() else { throw NoPicture(of: name) }
  try png.write(to: folder.appendingPathComponent(name + ".png"))
}

@available(iOS 17.2, *)
@MainActor
private func drawAll() throws {
  let folder = URL(fileURLWithPath: CommandLine.arguments[1])
  var cases = [
    ("choice", try choiceDrawn()), ("text", try textDrawn()),
    ("message", try messageDrawn(whole: true)), ("message-cut", try messageDrawn(whole: false)),
    ("sentry", try shadeDrawn(URL(fileURLWithPath: CommandLine.arguments[2]))),
  ]
  for which in ["two", "holds", "opened"] { cases.append(("speaks-" + which, try speaksDrawn(which))) }
  for four in 1...4 { cases.append(("four-\(four)", try fourDrawn(four))) }
  for (name, drawn) in cases {
    let slots = slotsOf(drawn.state, drawn.attributes, activity: name, stale: false)
    try keep(ExpandedOnAMac(slots: slots), "expanded-" + name, in: folder)
    try keep(LockOnAMac(slots: slots), "lock-" + name, in: folder)
  }
  for one in approvals {
    guard let asked = approvalDrawn(one.stands, says: one.says).state.approval else { throw NoPicture(of: one.name) }
    try keep(ApprovalWhole(approval: asked, says: one.says, wide: 373).background(.black), one.name, in: folder)
    try keep(ApprovalLocked(approval: asked, says: one.says).frame(width: 374).background(.black), "lock-" + one.name, in: folder)
  }
}

private final class Drawing: NSObject, UIApplicationDelegate {
  func application(
    _ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    DispatchQueue.main.async {
      do {
        if #available(iOS 17.2, *) { try drawAll() }
        exit(0)
      } catch {
        FileHandle.standardError.write(Data("not drawn: \(error)\n".utf8))
        exit(1)
      }
    }
    return true
  }
}

@main
struct Fast {
  static func main() {
    UIApplicationMain(CommandLine.argc, CommandLine.unsafeArgv, nil, NSStringFromClass(Drawing.self))
  }
}
