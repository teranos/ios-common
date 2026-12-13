import XCTest

// "i get to see a live simulated pic of it sent via mail"
// 「[Opus 5.5] The island as the lock screen draws it: the app started, so its Live Activity stands, sent」
// 「[Opus 5.5] home, and the iPhone locked. It is held locked while run.sh keeps a screenshot of it.」
final class Lock: XCTestCase {
  // 「[Fable 5.2] Which case of laye's (DrawApp.swift) run.sh says, as CASE: xcodebuild hands a test what it」
  // 「[Fable 5.2] is given as TEST_RUNNER_CASE.」
  func testACaseIsDrawnLocked() throws {
    let app = XCUIApplication()
    app.launchArguments = ["case", ProcessInfo.processInfo.environment["CASE"] ?? "1"]
    app.launch()
    sleep(8)
    XCUIDevice.shared.press(.home)
    sleep(3)
    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    // 「[Opus 5.5] The first lock screen asks whether the app may show Live Activities, under the island.」
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    // 「[Fable 5.2] Run 49104524091 kept the first case with that question still over it: three seconds」
    // 「[Fable 5.2] for each label were not enough there. Asked for up to twelve, a second at a time.」
    asked: for _ in 0..<12 {
      for label in ["Always Allow", "Allow"] where springboard.buttons[label].exists {
        springboard.buttons[label].tap()
        break asked
      }
      sleep(1)
    }
    print("LOCKED")
    sleep(45)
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
}
