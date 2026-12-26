import XCTest
import notify

// 「[Opus 5.6] The Simulator's Face ID is enrolled, and shown a matching face, by the notifications its own menu posts.」
final class Press: XCTestCase {
  private let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
  private let app = XCUIApplication()

  private func enroll() {
    var token: Int32 = 0
    notify_register_check("com.apple.BiometricKit.enrollmentChanged", &token)
    notify_set_state(token, 1)
    notify_post("com.apple.BiometricKit.enrollmentChanged")
  }

  private func see(_ name: String) {
    let kept = URL(fileURLWithPath: "/tmp/face-seen")
    try? FileManager.default.createDirectory(at: kept, withIntermediateDirectories: true)
    try? XCUIScreen.main.screenshot().pngRepresentation.write(to: kept.appendingPathComponent(name + ".png"))
  }

  private func allow() {
    for label in ["Always Allow", "Allow", "OK"] where springboard.buttons[label].waitForExistence(timeout: 2) {
      springboard.buttons[label].tap()
      return
    }
  }

  // 「[Opus 5.6] Held open until a button of it stands: a press before the island stood opens nothing.」
  private func opens(_ button: String) -> Bool {
    for _ in 0..<5 {
      if springboard.buttons[button].exists { return true }
      springboard.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.035)).press(forDuration: 1.2)
      if springboard.buttons[button].waitForExistence(timeout: 4) { return true }
    }
    return false
  }

  private func home() {
    XCUIDevice.shared.press(.home)
    sleep(3)
  }

  private func says(_ start: String, within: TimeInterval) -> Bool {
    springboard.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", start)).firstMatch.waitForExistence(timeout: within)
  }

  private func pressed(_ button: String) {
    let stands = opens(button)
    see(button + "-1-open")
    print("FACE \(button) button stands: \(stands)")
    guard stands else { return print(springboard.debugDescription) }
    springboard.buttons[button].tap()
    // 「[Opus 5.6] The Simulator ran a press up to 46 seconds after it: what comes of it is waited for.」
    if button == "3" {
      print("FACE 3 the app came to the front: \(app.wait(for: .runningForeground, timeout: 90))")
      see("3-2-in-front")
      allow()
      for at in 0..<6 {
        sleep(2)
        see("3-3-asked-\(at)")
        notify_post("com.apple.BiometricKit_Sim.pearl.match")
      }
      home()
      print("FACE 3 the island opens again: \(opens("3"))")
    } else {
      print("FACE \(button) answered: \(says(button + " ", within: 60))")
    }
    sleep(2)
    see(button + "-4-answered")
    home()
  }

  func testAll() {
    enroll()
    app.launch()
    sleep(5)
    allow()
    home()
    for button in ["1", "2", "3"] { pressed(button) }
  }
}
