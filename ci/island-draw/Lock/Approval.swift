import UIKit
import XCTest

// "why not agree to a number"
// "like at least 97%"
// 「[Opus 5.6] An approval in each way it stands: the open island, over the app, and locked. Kept in」
// 「[Opus 5.6] /tmp/island-approval for approval.sh, which holds them to the pictures agreed to.」
final class Approval: XCTestCase {
  private let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
  private let kept = URL(fileURLWithPath: "/tmp/island-approval")

  private func keep(_ name: String) throws {
    try FileManager.default.createDirectory(at: kept, withIntermediateDirectories: true)
    try XCUIScreen.main.screenshot().pngRepresentation.write(to: kept.appendingPathComponent(name + ".png"))
    print("KEPT \(name)")
  }

  private func launched(_ arguments: [String]) -> XCUIApplication {
    let app = XCUIApplication()
    app.launchArguments = arguments
    app.launch()
    sleep(4)
    return app
  }

  private func opened(_ word: String) -> Bool {
    let mark = springboard.buttons[word]
    for _ in 0..<5 where !mark.exists {
      springboard.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.035)).press(forDuration: 1.2)
      sleep(2)
    }
    sleep(1)
    return mark.exists
  }

  func testOnTheIsland() throws {
    for (name, word) in [
      ("approval", "Approve"), ("approval-sending", "sending"), ("approval-received", "received"),
      ("approval-denied", "denied"), ("approval-silent", "Approve"),
    ] {
      _ = launched(["approval", name])
      XCUIDevice.shared.press(.home)
      sleep(3)
      if name == "approval" { try keep("small") }
      XCTAssertTrue(opened(word), "\(name) did not open")
      try keep(name)
    }
  }

  func testOverTheApp() throws {
    for name in ["approval", "approval-sending", "approval-received"] {
      _ = launched(["approval", name, "over"])
      sleep(1)
      try keep("over-" + name)
    }
  }

  // 「[Opus 5.6] Denied by a press. This app knows no service, which the island says, and it can be pressed again.」
  func testAPressIsAnswered() throws {
    _ = launched(["approval", "approval"])
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCTAssertTrue(opened("Approve"), "the approval did not open")
    springboard.buttons["Deny"].tap()
    XCTAssertTrue(springboard.buttons["denied"].waitForExistence(timeout: 2), "red did not take the green")
    try keep("pressed-denied")
    let says = springboard.staticTexts["This app does not know RNS."]
    XCTAssertTrue(says.waitForExistence(timeout: 5), "the island did not say why")
    try keep("pressed-refused")
    XCTAssertTrue(springboard.buttons["Approve"].exists, "it cannot be pressed again")
  }

  func testLocked() throws {
    _ = launched(["approval", "approval"])
    XCUIDevice.shared.press(.home)
    sleep(2)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    for label in ["Always Allow", "Allow"] where springboard.buttons[label].waitForExistence(timeout: 3) {
      springboard.buttons[label].tap()
      break
    }
    sleep(6)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    sleep(4)
    try keep("locked")
  }
}
