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
  ImageRenderer(content: view).render(rasterizationScale: 3) { size, draw in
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
    ("sentry", try shadeDrawn(URL(fileURLWithPath: CommandLine.arguments[2]))),
  ]
  for four in 1...4 { cases.append(("four-\(four)", try fourDrawn(four))) }
  for (name, drawn) in cases {
    let slots = slotsOf(drawn.state, drawn.attributes, activity: name, stale: false)
    try keep(ExpandedOnAMac(slots: slots), "expanded-" + name, in: folder)
    try keep(LockOnAMac(slots: slots), "lock-" + name, in: folder)
  }
}

#if ISLAND_USAGE
  // "or I need to like actually do something now"
  // 「[Opus 5.6] The Home Screen widget: Sentry lasting, running out, and not read, at an iPhone's medium size and at」
  // 「[Opus 5.6] the lowest there is.」
  @available(iOS 17.2, *)
  @MainActor
  private func drawUsage(in folder: URL) throws {
    let at = Calendar.current.startOfDay(for: Date()).timeIntervalSince1970 + 16 * 3600 + 20 * 60
    let lasts = Usage(
      at: at, severity: "", head: ["Sentry Usage", "1211/5000"], side: ["96 per day", "lasts to 11 Jan"],
      rows: ["qntx-go ··▁▂··▁·▃▂·▁··▂▁·▁··▂▁·▁ 2.1/h", "page ····▁···▂··▁·····▁··▁·· 0.8/h", "island ·········▁·······▁······ 0.2/h"],
      link: "sentry-day")
    var runsOut = lasts
    runsOut.severity = "warn"
    runsOut.head[1] = "4311/5000"
    runsOut.side = ["212 per day", "3 days till quota"]
    runsOut.rows[0] = "qntx-go ▁▁▂▂▃▃▂▄▅▄▅▆▅▆▇▆▇██▇▆▇█▇ 41/h"
    let reads: [(String, UsageRead, Bool)] = [
      ("lasts", UsageRead(said: lasts, notRead: nil), false),
      ("runs-out", UsageRead(said: runsOut, notRead: nil), false),
      ("not-read", UsageRead(said: lasts, notRead: "the node was not reached"), true),
      ("logged-out", UsageRead(said: nil, notRead: "open the app to log in"), true),
    ]
    for (name, read, old) in reads {
      // 「[Opus 5.6] Each size at the smallest and the largest a device gives it.」
      for (called, size, sides) in [
        ("small", HomeSize.small, [(148.0, 148.0), (170.0, 170.0)]),
        ("medium", HomeSize.medium, [(321.0, 148.0), (364.0, 170.0)]),
        ("large", HomeSize.large, [(321.0, 324.0), (364.0, 382.0)]),
        ("extra-large", HomeSize.extraLarge, [(634.0, 305.0), (860.0, 412.0)]),
      ] {
        for (at, side) in sides.enumerated() {
          let slots = slotsOf(read, old: old, room: size.slots)
          try keep(
            HomeSlots(slots: slots, size: size).frame(width: side.0, height: side.1).background(slots.ground)
              .environment(\.colorScheme, .dark), "home-\(name)-\(called)-\(at == 0 ? "smallest" : "largest")", in: folder)
        }
      }
    }
  }
#endif

// 「[Opus 5.6] Built with the iOS 27 SDK, UIKit asks an app for scenes. This one shows nothing in its own.」
private final class Shown: NSObject, UIWindowSceneDelegate {
  var window: UIWindow?
}

private final class Drawing: NSObject, UIApplicationDelegate {
  func application(
    _ application: UIApplication, configurationForConnecting session: UISceneSession,
    options: UIScene.ConnectionOptions
  ) -> UISceneConfiguration {
    let shown = UISceneConfiguration(name: nil, sessionRole: session.role)
    shown.delegateClass = Shown.self
    return shown
  }

  func application(
    _ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    DispatchQueue.main.async {
      do {
        if #available(iOS 17.2, *) {
          try drawAll()
          #if ISLAND_USAGE
            try drawUsage(in: URL(fileURLWithPath: CommandLine.arguments[1]))
          #endif
        }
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
