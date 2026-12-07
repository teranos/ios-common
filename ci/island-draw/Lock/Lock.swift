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
}
