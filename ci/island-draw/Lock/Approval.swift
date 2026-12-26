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

  // 「[Opus 5.6] The app says what it was opened with: opened by iOS, it is without, and is opened again.」
  private func launched(_ arguments: [String]) -> XCUIApplication {
    let app = XCUIApplication()
    app.launchArguments = arguments
    let opened = app.staticTexts[arguments.joined(separator: " ")]
    for time in 1...3 {
      app.launch()
      if opened.waitForExistence(timeout: 5) { break }
      print("OPENED \(time) time without \(arguments): \(app.staticTexts.allElementsBoundByIndex.map { $0.identifier })")
    }
    XCTAssertTrue(opened.exists, "the app was opened without \(arguments)")
    sleep(4)
    return app
  }

  // 「[Opus 5.6] Held down only once it stands: in run 51985146585, the first test after the boot, five presses found」
  // 「[Opus 5.6] none to open. One that does not open is kept as a picture.」
  private func opened(_ word: String) -> Bool {
    let asked = Date()
    let stood = stands("machine", within: 60)
    print("SMALL stood: \(stood), after \(Int(Date().timeIntervalSince(asked))) seconds")
    let mark = springboard.buttons[word]
    for _ in 0..<5 where !mark.exists {
      springboard.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.035)).press(forDuration: 1.2)
      sleep(2)
    }
    sleep(1)
    if !mark.exists { try? keep("not-open-" + word) }
    return mark.exists
  }

  // 「[Opus 5.6] The island comes up later than the app says it started it, 10 seconds in run 51972326206.」
  private func stands(_ words: String, within seconds: TimeInterval) -> Bool {
    springboard.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", words)).firstMatch
      .waitForExistence(timeout: seconds)
  }

  func testOnTheIsland() throws {
    for (name, word) in [
      ("approval", "Approve"), ("approval-sending", "sending"), ("approval-received", "received"),
      ("approval-denied", "denied"), ("approval-silent", "Approve"),
    ] {
      _ = launched(["approval", name])
      XCUIDevice.shared.press(.home)
      sleep(3)
      if name == "approval" {
        print("SMALL says its word: \(stands("machine", within: 20))")
        sleep(2)
        try keep("small")
      }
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
    let tapped = Date()
    XCTAssertTrue(springboard.buttons["denied"].waitForExistence(timeout: 20), "red did not take the green")
    print("PRESSED denied stood after \(Date().timeIntervalSince(tapped)) seconds")
    for time in 1...3 { try keep("pressed-denied-\(time)") }
    let says = springboard.staticTexts["This app does not know RNS."]
    XCTAssertTrue(says.waitForExistence(timeout: 20), "the island did not say why")
    sleep(2)
    try keep("pressed-refused")
    XCTAssertTrue(springboard.buttons["Approve"].exists, "it cannot be pressed again")
  }

  // 「[Opus 5.6] The app was ended while the yes was on its way: started again, it says so, and it can be pressed again.」
  func testAPressCutOffCanBePressedAgain() throws {
    let app = launched(["approval", "approval-sending"])
    app.terminate()
    _ = launched(["cut-off"])
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCTAssertTrue(opened("Approve"), "what was cut off cannot be pressed again")
    try keep("cut-off")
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
    let asked = stands("Is T yours?", within: 20)
    sleep(2)
    try keep("locked")
    XCTAssertTrue(asked, "the lock screen does not say the question: \(springboard.debugDescription)")
  }
}
