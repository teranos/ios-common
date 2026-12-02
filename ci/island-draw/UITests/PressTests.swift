import XCTest

// "immediate feedback on the activity itself on press"
// "and outcome communicated directly"
// "if failure, i get to be able to press on it, it opens the laye app"
// "and i dont need to do anything else but take a screenshot, and that screenshot should be all the proof i need in order to continue"
// 「[Opus 5.5] The island pressed as a finger presses it: on the lock screen, cancel on what goes out next. The」
// 「[Opus 5.5] node (node.py) holds the press six seconds and answers as DRAW_OUTCOME says. Photographed as it」
// 「[Opus 5.5] stands, right after the press, and once answered; refused, the Error is tapped and the app is」
// 「[Opus 5.5] photographed opened on it. Every photograph is kept in the result (press.sh exports them).」
final class PressTests: XCTestCase {
  private let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")

  private func photograph(_ name: String) {
    let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
    shot.name = name
    shot.lifetime = .keepAlways
    add(shot)
  }

  func testPressOnTheLockScreen() throws {
    let env = ProcessInfo.processInfo.environment
    let node = try XCTUnwrap(env["DRAW_NODE"], "press.sh names the node")
    let outcome = try XCTUnwrap(env["DRAW_OUTCOME"], "press.sh names the outcome")

    let app = XCUIApplication()
    app.launchArguments = ["-node", node]
    app.launch()
    sleep(5)

    XCUIDevice.shared.perform(NSSelectorFromString("pressLockButton"))
    sleep(2)
    XCUIDevice.shared.press(.home)
    sleep(2)

    // 「[Opus 5.5] iOS asks once whether an app's Live Activities may be pressed on the lock screen; until it」
    // 「[Opus 5.5] is answered, a press runs nothing. A person has answered it for the app they use: so is it here.」
    // 「[Opus 5.5] It asks it twice: "Allow", and later "Always Allow".」
    for answer in ["Allow", "Always Allow"] {
      let button = springboard.buttons[answer]
      if button.waitForExistence(timeout: 5) {
        button.tap()
        sleep(2)
      }
    }
    XCTAssertFalse(springboard.buttons["Allow"].exists, "iOS's question about Live Activities is answered")
    XCTAssertFalse(springboard.buttons["Always Allow"].exists, "iOS's second question is answered")

    let cancel = springboard.buttons["cancel"]
    XCTAssertTrue(cancel.waitForExistence(timeout: 15), "the Live Activity's cancel is on the lock screen")
    photograph("\(outcome)-1-stands")

    cancel.tap()
    let tapped = Date()
    // 「[Opus 5.5] Photographed until the outcome stands and five seconds more, each named by the seconds since」
    // 「[Opus 5.5] the press as the clock says them: how soon it answers on itself is measured, not guessed.」
    let became = springboard.descendants(matching: .any)
      .matching(NSPredicate(format: "label CONTAINS %@", outcome == "ok" ? "done:" : "nothing waits for did:key:zA")).firstMatch
    var stood: Date?
    while Date().timeIntervalSince(tapped) < 60 {
      photograph("\(outcome)-2-at-\(String(format: "%04.1f", Date().timeIntervalSince(tapped)))s")
      if stood == nil, became.exists { stood = Date() }
      if let stood, Date().timeIntervalSince(stood) > 5 { break }
    }
    let took = stood.map { String(format: "%.1f", $0.timeIntervalSince(tapped)) } ?? "never"
    print("PRESS \(outcome) outcome stood after \(took)s")
    XCTAssertNotNil(stood, "the \(outcome) outcome stands on the Live Activity within a minute")

    guard outcome == "fail" else { return }
    // 「[Opus 5.5] The red Error tapped where its title is drawn: the app opens on it.」
    // 「[Opus 5.5] Its rows are read out as one: found by what it says.」
    let error = springboard.descendants(matching: .any)
      .matching(NSPredicate(format: "label CONTAINS %@", "nothing waits for did:key:zA")).firstMatch
    XCTAssertTrue(error.waitForExistence(timeout: 5), "the refused press's Error stands on the lock screen")
    photograph("fail-3-red")
    error.tap()
    sleep(3)
    if app.state != .runningForeground {
      // 「[Opus 5.5] A lock screen asks to be opened first: swiped up, as a person does.」
      springboard.swipeUp()
      sleep(3)
    }
    XCTAssertTrue(app.staticTexts["opened"].waitForExistence(timeout: 10), "the app opened on the Error")
    photograph("fail-4-opened")
  }
}
