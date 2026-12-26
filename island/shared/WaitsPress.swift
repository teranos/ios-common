import ActivityKit
import AppIntents
import Foundation
import SacredError

// A press on what waits, answered where it stands: on the island, the lock
// screen, or the Mac's menu bar, without the app being opened. The system
// runs it in the app's process, and it asks the node what the press says to
// ask, in the session the app is in: no token is made for it.
//
// 「[Opus 5.5] It is named by the activity it was pressed on, the Approval and the option pressed, and」
// 「[Opus 5.5] what that option asked when it was drawn. What it sends is A2UI's action, made from what the」
// 「[Opus 5.5] activity shows now, and only when that is still what was drawn: the node may have moved what」
// 「[Opus 5.5] stands between the drawing and the press, and a press never asks what the person did not see.」
@available(iOS 17.2, *)
struct PressWaits: LiveActivityIntent {
  static var title: LocalizedStringResource = "Answer what waits"
  static var isDiscoverable: Bool = false
  // "make face required"
  // 「[Opus 5.5] On a locked phone the system asks for Face ID or the passcode before a press runs. Unsaid, it is」
  // 「[Opus 5.5] alwaysAllowed: "including when the device is locked" (Apple, AppIntent.authenticationPolicy).」
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication

  @Parameter(title: "What waits")
  var activity: String

  @Parameter(title: "The option")
  var option: Int

  @Parameter(title: "What it asks")
  var asks: String

  init() {}

  init(activity: String, option: Int, asks: String) {
    self.activity = activity
    self.option = option
    self.asks = asks
  }

  func perform() async throws -> some IntentResult {
    // A press does what a person decided: every way it ends is said, where
    // 「[Opus 5.5] the person sees it, and as a SacredError where it failed. Before it」
    // 「[Opus 5.5] returns, what is waiting to be sent is sent: the system suspends the」
    // 「[Opus 5.5] process as soon as a press returns.」
    defer { Island.flush() }
    guard let stands = Activity<WaitsAttributes>.activities.first(where: { $0.id == activity }) else {
      await waitsIsHeard("press-not-done nothing-stands-as \(activity) asked=\(asks)")
      // 「[Opus 5.5] Nothing stands to show it on, and a press that throws is let go of by」
      // 「[Opus 5.5] the system: it is sent, and the press ends.」
      await nowhereToShow(
        Island.failed(
          "a press found nothing standing", "pressed \(asks) on \(activity), which no longer stands here",
          region: "press"),
        because: "the activity it was pressed on no longer stands")
      return .result()
    }
    let shown = stands.content.state
    let surface: Surface
    switch shown.surface {
    case .success(let said): surface = said
    case .failure(let refused):
      await shows(Island.failed("a press found no surface", refused.why, region: "press"), on: stands, over: shown)
      return .result()
    }
    guard let lead = surface.shown.lead?.opened(shown.opened ?? []), lead.options.indices.contains(option),
      asksOf(surface, lead, option) == asks
    else {
      // What stands changed under the finger: nothing is asked, and it says so.
      let changed = Island.failed(
        "it changed under your finger: press again",
        "pressed \(asks) on \(stands.attributes.waits), and what stands now asks something else",
        region: "press", severity: .warn)
      await shows(changed, on: stands, over: shown)
      await waitsIsHeard("press-not-done it-changed of=\(stands.attributes.waits) asked=\(asks)")
      return .result()
    }
    let pressed = lead.options[option]
    if !pressed.options.isEmpty {
      var open = shown
      open.opened = (shown.opened ?? []) + [option]
      open.failure = nil
      open.told = nil
      // "but when i pressed once on delay, the thing went smaller, so i had to bring the island back in order to also press 2h"
      // 「[Opus 5.6] Another alert starts those seconds again. It would close an island the person opened, so that one gets none.」
      let now = Date()
      if shown.openByAlert(at: now) {
        open.alerted = now.timeIntervalSince1970
        await stands.update(
          ActivityContent(state: open, staleDate: stands.content.staleDate),
          alertConfiguration: AlertConfiguration(title: "\(pressed.label)", body: "\(lead.title)", sound: .default))
      } else {
        await stands.update(ActivityContent(state: open, staleDate: stands.content.staleDate))
      }
      await waitsIsHeard("opened \(pressed.label) of=\(stands.attributes.waits)")
      return .result()
    }
    guard let action = surface.action(lead, pressed, at: Date()) else {
      let nothing = Island.failed(
        "a press has nothing to send", "\(lead.id) of \(surface.id) names no action event", region: "press")
      await shows(nothing, on: stands, over: shown)
      return .result()
    }
    // One press of one thing at a time: a second tap before the first is
    // answered asks the node nothing.
    guard PressesInHand.take(activity) else {
      await waitsIsHeard("press-not-done already-asking of=\(stands.attributes.waits)")
      await nowhereToShow(
        Island.failed(
          "a second press was not asked", "\(stands.attributes.waits) is being asked already", region: "press",
          severity: .info),
        because: "the press being asked is what stands drawn")
      return .result()
    }

    // Pressed: nothing more is pressed while the node is asked.
    var asking = shown
    asking.asking = true
    asking.told = pressed.label + "…"
    // 「[Opus 5.5] What the island says over the node keeps the node's stale-date: nil here erased it.」
    await stands.update(ActivityContent(state: asking, staleDate: stands.content.staleDate))
    // 「[Opus 5.6] Said while the press is answered: awaited first, the island shows nothing until the node answers, 10 seconds at most.」
    let told = Task { await waitsIsHeard("pressed \(pressed.label) of=\(stands.attributes.waits)") }
    // 「[Opus 5.6] What stands is known to be this press's: anything else that stands later was said meanwhile.」
    let isThisPress = stands.content.state == asking

    var ended: String
    do {
      // "WY CANT THE SERVICE, THE LAMBDA OWN THIS"
      // 「[Opus 5.5] What the service started is answered to the service, by the name it gave it; the rest to the node.」
      if let named = stands.attributes.activity {
        try await ServiceTokens.pressed(named, action.foundation)
      } else {
        try await waitsNodeIsAsked(actionPath, action.foundation)
      }
      // 「[Opus 5.5] Done: it leaves at once, or stands as the node says next.」
      // "no ghost, i dont want lignering ghost after an activity ends, and the user should not be expected to deal with it"
      // "WHEN DELAY CANT WE MAKE IT BE DISMISSED UNTIL ITS TIME TO SHOW AGAIN /"
      // "the turn that follows from releasing, the live activity needs to remain on screen until that turn has actually ended, that is the true end, not me releasing but the full end of it"
      var done = asking
      done.told = pressed.says
      let says = ActivityContent(state: done, staleDate: stands.content.staleDate)
      ended = "press-done \(pressed.label) of=\(stands.attributes.waits)"
      switch pressed.leaves(startedByService: stands.attributes.activity != nil) {
      case .stands where isThisPress && stands.content.state != asking: ended += " under what was said meanwhile"
      case .stands: await stands.update(says)
      case .atOnce: await stands.end(says, dismissalPolicy: .immediate)
      }
    } catch {
      // Not done: it says so. What the node said meanwhile stands; where it
      // 「[Fable 5.2, Opus 5.5] said nothing, the options are there to press again.」
      let failure = Island.failed("a press was not done", from: error, region: "press")
      await shows(failure, on: stands, over: stands.content.state == asking ? shown : stands.content.state)
      ended = "press-not-done \(pressed.label) of=\(stands.attributes.waits): \(failure.title)"
    }
    PressesInHand.give(activity)
    await told.value
    await waitsIsHeard(ended)
    return .result()
  }
}

// "observability doesnt start at sentry, or OTEL, it starts at the user experience"
// "and pressing it sould open up the bigger one on the laye app. the bigger expanded full callchain error"
/// 「[Opus 5.5] A press not done, shown where it was pressed: its title over what stands, and the」
/// 「[Opus 5.5] whole Error kept on the activity, which a tap opens in the app (IslandWidget, errorURL).」
@available(iOS 17.2, *)
func shows(_ failure: SacredError, on stands: Activity<WaitsAttributes>, over state: WaitsAttributes.ContentState)
  async
{
  var failed = state
  failed.asking = nil
  // 「[Opus 5.5] A tap opens this press's Error, not the one the node showed before it (errorURL prefers opens).」
  failed.opens = nil
  failed.shows = nil
  // 「[Opus 5.5] Nor where the node's day opened, and not its rows: this Error is what stands now.」
  failed.link = nil
  failed.rows = nil
  failed.told = failure.title
  do {
    failed.failure = try JSONDecoder().decode(JSON.self, from: JSONEncoder().encode(failure))
  } catch {
    // 「[Opus 5.5] Its title still stands; that it could not be kept whole is sent too.」
    Island.failed("a press's Error was not kept on the island", from: error, region: "press")
  }
  await stands.update(ActivityContent(state: failed, staleDate: stands.content.staleDate))
}

/// 「[Opus 5.5] A press's Error with nowhere to be drawn: sent when it was made, and why it is not drawn」
/// 「[Opus 5.5] said to the node as a step, by its id. The island's wall lets an Error a press makes reach」
/// 「[Opus 5.5] only this or shows.」
func nowhereToShow(_ failure: SacredError, because why: String) async {
  await waitsIsHeard("not-drawn \(failure.id) \(failure.title): \(why)")
}

/// 「[Opus 5.5] Where every island's press is sent: A2UI's action, to the node that said the surface.」
let actionPath = "/api/phones/action"

/// 「[Opus 5.5] What a press of `option` on `lead` asks, as one thing to compare: the surface, the Approval,」
/// 「[Opus 5.5] what it is titled and the option. Drawn with anything else, it asks something else.」
func asksOf(_ surface: Surface, _ lead: Waiting, _ option: Int) -> String {
  let label = lead.options.indices.contains(option) ? lead.options[option].label : ""
  return ([surface.id, lead.id, lead.title] + lead.under + [label]).joined(separator: "\u{1f}")
}

// What is being asked of the node now, by the activity it was pressed on.
enum PressesInHand {
  private static var asking: Set<String> = []
  private static let turn = NSLock()

  static func take(_ activity: String) -> Bool {
    turn.lock()
    defer { turn.unlock() }
    return asking.insert(activity).inserted
  }

  static func give(_ activity: String) {
    turn.lock()
    asking.remove(activity)
    turn.unlock()
  }
}
