import XCTest

// "And i do see small visual defects compared to wht i think i agreed to. do we know how many pixels we are off ?"
// 「[Opus 5.6] The open island as iOS draws it, whole, to be held against the picture that was agreed to.」
final class Drawn: XCTestCase {
  private let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")

  private func drawn(_ name: String, _ arguments: [String]) {
    let app = XCUIApplication()
    app.launchArguments = arguments
    app.launch()
    sleep(4)
    XCUIDevice.shared.press(.home)
    sleep(3)
    for _ in 0..<5 where !springboard.buttons["Approve"].exists {
      springboard.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.035)).press(forDuration: 1.2)
      sleep(2)
    }
    sleep(1)
    print("DRAWN \(name) is open: \(springboard.buttons["Approve"].exists)")
    let kept = URL(fileURLWithPath: "/tmp/face-seen")
    try? FileManager.default.createDirectory(at: kept, withIntermediateDirectories: true)
    do {
      try XCUIScreen.main.screenshot().pngRepresentation.write(to: kept.appendingPathComponent(name + ".png"))
    } catch { XCTFail("the picture was not kept: \(error)") }
  }

  func testPlain() { drawn("plain", []) }
  func testRim() { drawn("rim", ["rim"]) }
}
