import ActivityKit
import Foundation

// "THE BATCH IS A LIVE ACTIVITY"
// "and it should be A2UI native as well"
//
// What waits on a person, as a Live Activity: one shape for a batch of what
// agents said to an agent, an approval, and whatever waits on a person next.
// 「[Opus 5.5] What it shows is an A2UI v1.0 surface the node says (A2UI.swift, Shown.swift): laye's」
// 「[Opus 5.5] island.rs, and QNTX's server/phones.go. The system decodes what the node sends into this」
// 「[Opus 5.5] type, key for key. This file is compiled into the app and into the island widget both.」
@available(iOS 17.2, *)
struct WaitsAttributes: ActivityAttributes {
  struct ContentState: Codable, Hashable {
    // 「[Opus 5.5] The A2UI messages that say what stands, in order: a createSurface, and what updates it.」
    var a2ui: [JSON]
    // 「[Opus 5.5] What the island says itself over the Pill's title while a press is asked and after it:」
    // 「[Opus 5.5] the node never says it, and it is gone with the next thing the node says.」
    var told: String?
    // 「[Opus 5.5] While a press is asked nothing more is pressed.」
    var asking: Bool?
    // "and pressing it sould open up the bigger one on the laye app. the bigger expanded full callchain error"
    // 「[Opus 5.5] The whole Error of the press that was not done, as sacred-error writes it: a tap opens it in」
    // 「[Opus 5.5] the app. The node never says it, and it is gone with the next thing the node says.」
    var failure: JSON?
    // "AND PRESSING IT BRINGS ME TO THE ACTUAL ERROR EXPANDED IN APP ?"
    // 「[Opus 5.5] The whole Error a tap opens where it is not the one worn: the error shown under it, as」
    // 「[Opus 5.5] QNTX shows its latest errors under Sentry's refusal. None, and a tap opens the one worn.」
    var opens: JSON?
    // "Don't we have room for a third one if you used space more efficiently? Thin line between each item."
    // 「[Opus 5.5] Each whole Error the expanded island draws under the one worn, each a tap opens: QNTX's」
    // 「[Opus 5.5] latest errors whose turn it is under Sentry's refusal. None, and it draws what stands.」
    var shows: [JSON]?
    // "One row per violating project and a link to the App and an element for it in Web"
    // 「[Opus 5.5] Each line the island draws under the one worn in place of shows: QNTX's projects whose Sentry」
    // 「[Opus 5.5] day is full, one row each. None, and it draws shows or what stands.」
    var rows: [String]?
    // 「[Opus 5.5] Where in the app a tap opens, in place of the Error: the element QNTX names, as」
    // 「[Opus 5.5] <scheme>://<link>. None, and a tap opens the Error.」
    var link: String?
    // "Slot 1 right side of symbol, leftside of camera inset. / Here is space for two rows of short text"
    // 「[Fable 5.2] The two short lines of slot 1 left of the camera, as QNTX says Sentry's usage. None, and it」
    // 「[Fable 5.2] draws what sort of thing waits and what stands.」
    var head: [String]?
    // "And on the right side also designated two rows, but slightly more horizontal space"
    // 「[Fable 5.2] The two lines of slot 1 right of the camera. None, and it draws the time left and whose it is.」
    var side: [String]?
    // "Amsterdam time yes, where the phone is"
    // 「[Opus 5.5] A moment the node names, in seconds since 1970: {at} in a line of slot 1 is drawn as its hour」
    // 「[Opus 5.5] and minute where the phone is. None, and {at} is drawn as it is said.」
    var at: Double?
    // "slots 2+3 combined, icm the slot 4a slot 4d setup."
    // 「[Opus 5.5] What the slots of a Choice hold, by slot number (Choice.swift). None, and the island is no Choice.」
    var slots: JSON?
    // "so an approval is its own thing, and should be an rns thing, and should require face id"
    // 「[Opus 5.6] The approval asked, as remote-notification-service starts one. None, and it is no approval.」
    var approval: Approves?
    // 「[Opus 5.6] Which options were pressed to open the ones that stand, the island's own and never the node's: it is」
    // 「[Opus 5.6] gone with the next thing the node says.」
    var opened: [Int]?
    // 「[Opus 5.6] When this was sent as an alert, in seconds since 1970. None, and it did not alert.」
    var alerted: Double?
  }

  // What it is on the node: collected/ and an agent's DID after it.
  var waits: String
  // 「[Opus 5.5] The name remote-notification-service gave it, where the service started it: the phone hands the」
  // 「[Opus 5.5] service this activity's own token under it. None where the node started it.」
  var activity: String?
  // What sort of thing waits, which its mark is drawn by.
  var kind: String
  var title: String
  // "when a start happens, perhaps you can give it one single word, less than 8 characters,"
  // "and the island shows it when its in the smallest state."
  // 「[Opus 5.5] The start's word, as remote-notification-service starts it: the right side of the smallest island.」
  // 「[Opus 5.5] None where the node started it.」
  var word: String?
}

@available(iOS 17.2, *)
extension WaitsAttributes.ContentState {
  /// 「[Opus 5.5] The surface it says, or why it is none.」
  var surface: Result<Surface, NoSurface> { Surface.of(a2ui) }

  /// 「[Opus 5.6] Whether the alert it came with still holds the island open. iOS closes it about 7 seconds after the alert,」
  /// 「[Opus 5.6] measured in the Simulator (26 December 2026); the rest is the way to the phone.」
  func openByAlert(at now: Date) -> Bool {
    guard let alerted else { return false }
    return abs(now.timeIntervalSince1970 - alerted) < 9
  }

  /// 「[Opus 5.5] Where a tap opens in the app the node names, under the app's scheme: nil where it names none.」
  func linked(_ scheme: String) -> URL? {
    guard let link, !link.isEmpty else { return nil }
    return URL(string: "\(scheme)://\(link)")
  }
}
