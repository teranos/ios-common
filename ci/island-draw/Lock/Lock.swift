import XCTest

// "i get to see a live simulated pic of it sent via mail"
// 「[Opus 5.5] The island as the lock screen draws it: the app started, so its Live Activity stands, sent」
// 「[Opus 5.5] home, and the iPhone locked. It is held locked while run.sh keeps a screenshot of it.」
final class Lock: XCTestCase {
  func testTheIslandIsDrawnLocked() throws {
    XCUIApplication().launch()
    sleep(10)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    sleep(5)
    // 「[Opus 5.5] The first lock screen asks whether the app may show Live Activities, under the island.」
    let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
    if allow.waitForExistence(timeout: 10) { allow.tap() }
    print("LOCKED")
    sleep(60)
  }

  // "Can't you just use ci for it."
  // 「[Opus 5.5] Locked when the node's alerting move comes (DrawApp.swift, alertsAfter): run.sh records」
  // 「[Opus 5.5] the screen while it is held locked.」
  func testTheAlertLightsTheLockedIsland() throws {
    let app = XCUIApplication()
    app.launchArguments = ["alert", "locked"]
    app.launch()
    sleep(3)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    // 「[Opus 5.5] Asked again, it is "Always Allow" (Island drawn, run 48618052417, seen/alert-locked).」
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    for label in ["Always Allow", "Allow"] where springboard.buttons[label].waitForExistence(timeout: 3) {
      springboard.buttons[label].tap()
      break
    }
    print("LOCKED FOR THE ALERT")
    sleep(60)
  }

  // "How am I supposed to believe your proposal is what im getting?"
  // 「[Fable 5.2] Locked while the island of Sentry's month stands as the node starts it (DrawApp.swift,」
  // 「[Fable 5.2, Opus 5.5] shade-start.json), kept lit.」
  func testTheShadeIsDrawnLocked() throws {
    let app = XCUIApplication()
    app.launchArguments = ["shade"]
    app.launch()
    sleep(8)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    for label in ["Always Allow", "Allow"] where springboard.buttons[label].waitForExistence(timeout: 3) {
      springboard.buttons[label].tap()
      break
    }
    print("LOCKED FOR THE SHADE")
    try keepLit("shade")
  }

  // "ok, this one is _locked in_ as another possible configuration of the island."
  // 「[Opus 5.5] Locked while just text stands, as laye says a session's question (DrawApp.swift, asked).」
  func testTheTextIsDrawnLocked() throws {
    let app = XCUIApplication()
    app.launchArguments = ["text"]
    app.launch()
    sleep(8)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    for label in ["Always Allow", "Allow"] where springboard.buttons[label].waitForExistence(timeout: 3) {
      springboard.buttons[label].tap()
      break
    }
    print("LOCKED FOR THE TEXT")
    try keepLit("lock-text")
  }

  // 「[Opus 5.5] Locked while usage stands as the Design canvas locks it in: teranos/elements catalog/v1/examples/usage.json (run.sh).」
  func testTheUsageIsDrawnLocked() throws {
    let app = XCUIApplication()
    app.launchArguments = ["usage"]
    app.launch()
    sleep(8)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    for label in ["Always Allow", "Allow"] where springboard.buttons[label].waitForExistence(timeout: 3) {
      springboard.buttons[label].tap()
      break
    }
    print("LOCKED FOR USAGE")
    try keepLit("lock-usage")
  }

  // 「[Opus 5.5] Locked while a Choice stands (DrawApp.swift, choosing).」
  func testTheChoiceIsDrawnLocked() throws {
    let app = XCUIApplication()
    app.launchArguments = ["choice"]
    app.launch()
    sleep(8)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    for label in ["Always Allow", "Allow"] where springboard.buttons[label].waitForExistence(timeout: 3) {
      springboard.buttons[label].tap()
      break
    }
    print("LOCKED FOR THE CHOICE")
    try keepLit("lock-choice")
  }

  // "get lock screen to 95 percent or more"
  // 「[Opus 5.5] The lock screen as a person sees it on picking the iPhone up. Locked, the Simulator sleeps as」
  // 「[Opus 5.5] Always On does, dimmed and the card 3% smaller (ios-common run 50323646760); the lock button」
  // 「[Opus 5.5] lights it, the card its whole size (run 50335053278). Kept in /tmp/island-locked for run.sh.」
  private func keepLit(_ name: String) throws {
    let kept = URL(fileURLWithPath: "/tmp/island-locked")
    try FileManager.default.createDirectory(at: kept, withIntermediateDirectories: true)
    sleep(10)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    sleep(4)
    try XCUIScreen.main.screenshot().pngRepresentation.write(to: kept.appendingPathComponent("\(name).png"))
  }

  // "This version I accept."
  // 「[Fable 5.2] The expanded island, held open by a long press on it, for the island of Sentry's month and」
  // 「[Fable 5.2] for each configuration of slot 4: each kept as a picture in /tmp/island-expanded, which run.sh」
  // 「[Fable 5.2] keeps in seen/, and in the test's own attachments.」
  func testTheIslandIsDrawnExpanded() throws {
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    let kept = URL(fileURLWithPath: "/tmp/island-expanded")
    try FileManager.default.createDirectory(at: kept, withIntermediateDirectories: true)
    for (name, arguments) in [
      ("sentry", ["shade"]), ("four-1", ["four", "1"]), ("four-2", ["four", "2"]), ("four-3", ["four", "3"]),
      ("four-4", ["four", "4"]), ("text", ["text"]), ("choice", ["choice"]), ("usage", ["usage"]),
    ] {
      let app = XCUIApplication()
      app.launchArguments = arguments
      app.launch()
      sleep(8)
      XCUIDevice.shared.press(.home)
      sleep(4)
      springboard.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.035)).press(forDuration: 1.2)
      sleep(2)
      let picture = XCUIScreen.main.screenshot()
      let attached = XCTAttachment(screenshot: picture)
      attached.name = "expanded-\(name)"
      attached.lifetime = .keepAlways
      add(attached)
      try picture.pngRepresentation.write(to: kept.appendingPathComponent("expanded-\(name).png"))
      print("EXPANDED \(name)")
      sleep(4)
    }
  }
}
