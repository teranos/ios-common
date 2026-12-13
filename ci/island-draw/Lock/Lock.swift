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
  // 「[Fable 5.2] shade-start.json): run.sh keeps a screenshot of it while it is held locked.」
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
    sleep(60)
  }
}
