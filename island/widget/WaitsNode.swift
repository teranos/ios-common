import Foundation
import SacredError

// A press is run by the system in the app's process, never in the widget's:
// the widget draws the press and names it. This stands where the app's own
// asking of the node stands (island/app/WaitsNode.swift), so that the press
// 「[Opus 5.5] compiles here too. A press that did run here is a failure, and is sent.」

func waitsNodeIsAsked(_ path: String, _ sent: Any) async throws {
  throw Island.failed(
    "a press ran in the widget", "\(path) is asked from the app's process, and this is the widget's", region: "press")
}

// 「[Opus 5.5] A press on what the service started is the app's too (island/app/ServiceTokens.swift).」
enum ServiceTokens {
  static func pressed(_ activity: String, _ action: Any) async throws {
    throw Island.failed(
      "a press ran in the widget", "\(activity) is pressed from the app's process, and this is the widget's",
      region: "press")
  }

  static func answers(_ start: String, approved: Bool, signature: Data?) async -> Heard {
    .silent(
      Island.failed(
        "a press ran in the widget", "\(start) is answered from the app's process, and this is the widget's", region: "press"))
  }

  static func hasTheFace(within seconds: Int) async {}
}

enum FaceKey {
  static func signs(_ words: String) async throws -> Data {
    throw Island.failed("a press ran in the widget", "the app asks for the face, and this is the widget", region: "press")
  }
}

// 「[Opus 5.6] Over the app is the app's to draw (island/app/InFront.swift).」
enum InFront {
  static func comes(_ approval: Approves, of activity: String) async {}
  static func shows(_ approval: Approves, _ says: String?, of activity: String) async {}
  static func leaves(of activity: String) async {}
}

// 「[Opus 5.5] The steps the app says to the node are the app's: the widget has none to say.」
func waitsIsSeen(_ what: String) {}

func waitsIsHeard(_ what: String) async {}
