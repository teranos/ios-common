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

  private func pressed(_ button: String) {
    let stands = opens(button)
    see(button + "-1-open")
    print("FACE \(button) button stands: \(stands)")
    guard stands else { return print(springboard.debugDescription) }
    springboard.buttons[button].tap()
    sleep(1)
    print("FACE \(button) one second after the press the app is \(app.state.rawValue) (3 behind, 4 in front)")
    see(button + "-2-pressed")
    allow()
    sleep(2)
    see(button + "-3-asked")
    print("FACE \(button) before the face the app is \(app.state.rawValue)")
    notify_post("com.apple.BiometricKit_Sim.pearl.match")
    sleep(3)
    see(button + "-4-face")
    print("FACE \(button) after the face the app is \(app.state.rawValue)")
    home()
  }

  func testAll() {
    enroll()
    app.launch()
    sleep(5)
    home()
    for button in ["here", "signs", "front"] { pressed(button) }
  }

  func testTape() {
    app.launchArguments = ["tape"]
    app.launch()
    sleep(5)
    home()
    print("FACE tape stands: \(opens("here"))")
    sleep(2)
    see("tape")
  }
}
