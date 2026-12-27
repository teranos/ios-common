import ActivityKit
import SwiftUI
import UIKit
import os

// What the island draws, started as the node starts it, in the Simulator:
// 「[Opus 5.5] what waits on a person, said as an A2UI surface of @teranos/elements' catalog, as laye's」
// 「[Opus 5.5] island.rs says it: a Pill holding a Roll, one Approval with three options waiting first and」
// 「[Opus 5.5] one after it.」
// Each step is said in the system log, where run.sh reads it.
private let said = Logger(subsystem: "nl.sbvh.islanddraw", category: "draw")

// 「[Opus 5.5] A press not done, whole, as laye answers one and the island passes it on.」
private let failed = """
  {"id": "laye-2026-11-29T00:00:00Z-1", "severity": "warn", "context": {"surface": "collected"},
   "title": "nothing waits for did:key:zA at this laye", "why": "it was canceled before this press",
   "location": "crates/laye-front/src/collected.rs:682",
   "trace": ["laye did what google:1 asked of what waits for did:key:zA",
             "laye took google:1's cancel on laye/waits from the island",
             "the app pressed /api/phones/action and was answered 409"],
   "at": "2026-11-29T00:00:00Z", "source": "laye", "code": {"domain": "a2ui.org", "reason": "EXECUTION_ERROR"}}
  """

// "Can't you just use ci for it."
// 「[Opus 5.5] alerting-move.json is a move as QNTX's node tells Apple it, alerting of a new error under」
// 「[Opus 5.5] Sentry's refusal: written by QNTX's own sentryShown, sentryMoves and apns body() at 434039535」
// 「[Opus 5.5] (teranos/QNTX#1974), byte for byte. Started as the node starts the island of Sentry, then moved」
// 「[Opus 5.5] with what it says, the alert as Apple would hand it to ActivityKit. A push does not reach a」
// 「[Opus 5.5] Live Activity in CI's Simulator (QNTX-App#31): everything after the push runs for real.」

// 「[Opus 5.5] How long after it is started the move alerts: run.sh and Lock.swift have it in the」
// 「[Opus 5.5] background, or locked, by then.」
private let alertsAfter: UInt64 = 25

@MainActor
private final class Awake {
  var id: UIBackgroundTaskIdentifier = .invalid
  var waiting: Task<Void, any Error>?
  func end() {
    guard id != .invalid else { return }
    UIApplication.shared.endBackgroundTask(id)
    id = .invalid
  }
}

// 「[Opus 5.5] run is which run says it (run.sh: open; Lock.swift: locked), in each line it logs, so the」
// 「[Opus 5.5] one run's lines never pass for the other's.」
@MainActor
private func alertAsTheNodeSaysIt(run: String) async {
  // 「[Opus 5.5] In the background the app is suspended, and its wait with it (Island drawn, run 48618052417:」
  // 「[Opus 5.5] 25 seconds took 54, and the move never came): it asks for the time to say it. On a phone」
  // 「[Opus 5.5] the node's push moves it, and the app is not asked.」
  // 「[Opus 5.5] UIKit ends an app whose background time ran out without ending it (CodeRabbit on #24): when」
  // 「[Opus 5.5] it runs out, the wait is cancelled and the time ended there, and ended once.」
  // 「[Opus 5.6] Asked for before anything else, while the app is in front: in run 51886753599 it was asked for two」
  // 「[Opus 5.6] seconds before the app was behind, and the app said nothing more. Not given, it says so.」
  let awake = Awake()
  awake.id = UIApplication.shared.beginBackgroundTask(withName: "the node's alerting move") {
    said.log("DRAW alert run=\(run, privacy: .public) not alerted: the background time ran out")
    awake.waiting?.cancel()
    awake.end()
  }
  defer { awake.end() }
  if awake.id == .invalid { said.log("DRAW alert run=\(run, privacy: .public) was given no background time") }
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  let told: Told
  do {
    guard let url = Bundle.main.url(forResource: "alerting-move", withExtension: "json") else {
      said.log("DRAW alert run=\(run, privacy: .public) not told: alerting-move.json is not in the app")
      return
    }
    told = try JSONDecoder().decode(Told.self, from: Data(contentsOf: url))
  } catch {
    said.log("DRAW alert run=\(run, privacy: .public) not told: \(String(describing: error), privacy: .public)")
    return
  }
  // 「[Opus 5.5] The move's stale-date is the hour it was written for, long past: an hour from now in its place.」
  let content = ActivityContent(state: told.aps.contentState, staleDate: Date().addingTimeInterval(3600))
  let started: Activity<WaitsAttributes>
  do {
    started = try Activity.request(attributes: WaitsAttributes(waits: "sentry/errors", kind: "sentry", title: ""), content: content)
  } catch {
    said.log("DRAW alert run=\(run, privacy: .public) not started: \(String(describing: error), privacy: .public)")
    return
  }
  said.log("DRAW alert run=\(run, privacy: .public) started id=\(started.id, privacy: .public) shows=\(told.aps.contentState.shows?.count ?? 0, privacy: .public)")
  let waiting = Task { try await Task.sleep(nanoseconds: alertsAfter * 1_000_000_000) }
  awake.waiting = waiting
  do {
    try await waiting.value
    // 「[Opus 5.6] Told only once the app is behind: in run 51993879163 the 25 seconds were over before Settings was in front.」
    while UIApplication.shared.applicationState != .background { try await Task.sleep(nanoseconds: 1_000_000_000) }
    guard awake.id != .invalid else {
      said.log("DRAW alert run=\(run, privacy: .public) not told: no background time is held")
      return
    }
  } catch {
    said.log("DRAW alert run=\(run, privacy: .public) not waited: \(String(describing: error), privacy: .public)")
    return
  }
  let alert = AlertConfiguration(
    title: LocalizedStringResource(String.LocalizationValue(told.aps.alert.title)),
    body: LocalizedStringResource(String.LocalizationValue(told.aps.alert.body)),
    sound: .default)
  said.log("DRAW alert run=\(run, privacy: .public) told event=\(told.aps.event, privacy: .public) title=\(told.aps.alert.title, privacy: .public) body=\(told.aps.alert.body, privacy: .public)")
  await started.update(content, alertConfiguration: alert)
  said.log("DRAW alerted run=\(run, privacy: .public) id=\(started.id, privacy: .public) state=\(String(describing: started.activityState), privacy: .public)")
}

// "How am I supposed to believe your proposal is what im getting?"
// 「[Fable 5.2] shade-start.json is the start of the island of Sentry's month as QNTX's node says it: its own」
// 「[Fable 5.2] shadeStanding, sentryShown and sentryStarts at 5a229477b, with what Sentry took by the hour on」
// 「[Fable 5.2] 13 December 2026 at 13:57 UTC and the node's latest errors of then. Started as the node starts」
// 「[Fable 5.2] it and left standing: run.sh keeps the lock screen drawing it in seen/shade.png, which is what」
// 「[Fable 5.2] is agreed to before the node's change is merged.」
@MainActor
private func shadeAsTheNodeSaysIt() async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    guard let url = Bundle.main.url(forResource: "shade-start", withExtension: "json") else {
      said.log("DRAW shade not told: shade-start.json is not in the app")
      return
    }
    let shade = try shadeDrawn(url)
    let content = ActivityContent(state: shade.state, staleDate: Date().addingTimeInterval(3600))
    let started = try Activity.request(attributes: shade.attributes, content: content)
    said.log("DRAW shade started id=\(started.id, privacy: .public) rows=\(shade.state.rows?.count ?? 0, privacy: .public) shows=\(shade.state.shows?.count ?? 0, privacy: .public)")
  } catch {
    said.log("DRAW shade not started: \(String(describing: error), privacy: .public)")
  }
}

@MainActor
private func askedAsLayeSaysIt() async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let text = try textDrawn()
    let started = try Activity.request(
      attributes: text.attributes, content: ActivityContent(state: text.state, staleDate: nil))
    said.log("DRAW text started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW text not started: \(String(describing: error), privacy: .public)")
  }
}

@MainActor
private func messageAsLayeSaysIt(whole: Bool) async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let message = try messageDrawn(whole: whole)
    let started = try Activity.request(
      attributes: message.attributes, content: ActivityContent(state: message.state, staleDate: nil))
    said.log("DRAW message whole=\(whole, privacy: .public) started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW message not started: \(String(describing: error), privacy: .public)")
  }
}

@MainActor
private func speaksAsTheServiceSaysIt(_ which: String) async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let speaks = try speaksDrawn(which)
    let started = try Activity.request(
      attributes: speaks.attributes, content: ActivityContent(state: speaks.state, staleDate: nil))
    said.log("DRAW speaks \(which, privacy: .public) started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW speaks not started: \(String(describing: error), privacy: .public)")
  }
}

@MainActor
private func choiceAsANodeSaysIt() async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let choice = try choiceDrawn()
    let started = try Activity.request(
      attributes: choice.attributes, content: ActivityContent(state: choice.state, staleDate: nil))
    said.log("DRAW choice started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW choice not started: \(String(describing: error), privacy: .public)")
  }
}

@MainActor
private func approvalAsTheServiceSaysIt(_ named: String, over: Bool) async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  guard let one = approvals.first(where: { $0.name == named }) else {
    said.log("DRAW approval not started: none is named \(named, privacy: .public)")
    return
  }
  let drawn = approvalDrawn(one.stands, says: one.says)
  do {
    let started = try Activity.request(
      attributes: drawn.attributes, content: ActivityContent(state: drawn.state, staleDate: nil))
    said.log("DRAW \(named, privacy: .public) started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW \(named, privacy: .public) not started: \(String(describing: error), privacy: .public)")
  }
  guard over, let asked = drawn.state.approval, let open = approvalDrawn(nil, says: nil).state.approval else { return }
  await Pressing.reads(1)
  await InFront.comes(open, of: named)
  await Pressing.reads(1)
  InFront.shows(asked, one.says, of: named)
  // 「[Opus 5.6] What becomes of another approval meanwhile is not drawn over this one, nor takes it off.」
  InFront.shows(open, "Of another approval.", of: "another")
  await InFront.leaves(of: "another")
  said.log("DRAW \(named, privacy: .public) is over the app")
}

@main
struct DrawApp: App {
  init() {
    let arguments = ProcessInfo.processInfo.arguments
    // 「[Opus 5.5] Every activity ended, so the next UI test installs over an app with none standing.」
    if arguments.contains("end") {
      Task { @MainActor in
        for standing in Activity<WaitsAttributes>.activities {
          await standing.end(nil, dismissalPolicy: .immediate)
        }
        said.log("DRAW ended \(Activity<WaitsAttributes>.activities.count, privacy: .public) standing")
      }
      return
    }
    if let at = arguments.firstIndex(of: "speaks") {
      let which = arguments.indices.contains(at + 1) ? arguments[at + 1] : "two"
      Task { @MainActor in await speaksAsTheServiceSaysIt(which) }
      return
    }
    if arguments.contains("choice") {
      Task { @MainActor in await choiceAsANodeSaysIt() }
      return
    }
    // 「[Opus 5.6] Started again as an app is that was ended while it answered a press.」
    if arguments.contains("cut-off") {
      Task { @MainActor in
        for standing in Activity<WaitsAttributes>.activities { await Pressing.cutOff(standing) }
        said.log("DRAW cut off \(Activity<WaitsAttributes>.activities.count, privacy: .public) standing")
      }
      return
    }
    // 「[Opus 5.6] An approval on the island, or over this app as it is while the app is in front (InFront).」
    if let at = arguments.firstIndex(of: "approval") {
      let named = arguments.indices.contains(at + 1) ? arguments[at + 1] : ""
      Task { @MainActor in await approvalAsTheServiceSaysIt(named, over: arguments.contains("over")) }
      return
    }
    if let at = arguments.firstIndex(of: "message") {
      let whole = !(arguments.indices.contains(at + 1) && arguments[at + 1] == "cut")
      Task { @MainActor in await messageAsLayeSaysIt(whole: whole) }
      return
    }
    if arguments.contains("text") {
      Task { @MainActor in await askedAsLayeSaysIt() }
      return
    }
    if arguments.contains("shade") {
      Task { @MainActor in await shadeAsTheNodeSaysIt() }
      return
    }
    // 「[Fable 5.2] One configuration of slot 4, standing with nothing kept, for the expanded island's picture.」
    if let at = arguments.firstIndex(of: "four") {
      let four = arguments.indices.contains(at + 1) ? Int(arguments[at + 1]) ?? 3 : 3
      Task { @MainActor in
        for standing in Activity<WaitsAttributes>.activities {
          await standing.end(nil, dismissalPolicy: .immediate)
        }
        do {
          let drawn = try fourDrawn(four)
          let started = try Activity.request(
            attributes: drawn.attributes, content: ActivityContent(state: drawn.state, staleDate: nil))
          said.log("DRAW four=\(four, privacy: .public) started id=\(started.id, privacy: .public)")
        } catch {
          said.log("DRAW four=\(four, privacy: .public) not started: \(String(describing: error), privacy: .public)")
        }
      }
      return
    }
    if let at = arguments.firstIndex(of: "alert") {
      let run = arguments.indices.contains(at + 1) ? arguments[at + 1] : "unnamed"
      Task { @MainActor in await alertAsTheNodeSaysIt(run: run) }
      return
    }
    Task { @MainActor in
      said.log("DRAW enabled=\(ActivityAuthorizationInfo().areActivitiesEnabled, privacy: .public)")
      let to = "did:key:z6MkBirchBirchBirchBirchBirchBirchBirchBirch"
      do {
        let messages = try JSONDecoder().decode(
          [JSON].self, from: Data(waiting(due: Date().addingTimeInterval(6 * 3600).timeIntervalSince1970).utf8))
        // "the error has personality, the live activity changes, it needs to being me to the app wth the full callchain"
        // 「[Opus 5.5] Started holding a press not done, as laye answered it, so the island is drawn wearing it.」
        let kept = try JSONDecoder().decode(JSON.self, from: Data(failed.utf8))
        let state = WaitsAttributes.ContentState(a2ui: messages, told: "nothing waits for did:key:zA at this laye", failure: kept)
        let size = try JSONEncoder().encode(state).count
        said.log("DRAW state=\(size, privacy: .public) bytes")
        let started = try Activity.request(
          attributes: WaitsAttributes(waits: "collected/" + to, kind: "collected", title: "for Birch"),
          content: ActivityContent(state: state, staleDate: nil))
        said.log("DRAW started id=\(started.id, privacy: .public) state=\(String(describing: started.activityState), privacy: .public)")
      } catch {
        said.log("DRAW not started: \(String(describing: error), privacy: .public)")
      }
      do {
        try await Task.sleep(nanoseconds: 3_000_000_000)
      } catch {
        said.log("DRAW not waited: \(String(describing: error), privacy: .public)")
      }
      let standing = Activity<WaitsAttributes>.activities
      var title = ""
      let kept = standing.first.flatMap { keptOf($0.content.state.failure) }
      said.log("DRAW kept=\(kept?.severity ?? "none", privacy: .public) hops=\(kept?.trace.count ?? 0, privacy: .public)")
      if let first = standing.first, case .success(let surface) = first.content.state.surface {
        title = surface.shown.title
      }
      said.log("DRAW standing=\(standing.count, privacy: .public) states=\(standing.map { String(describing: $0.activityState) }.joined(separator: ","), privacy: .public) says=\(title, privacy: .public)")
    }
  }

  var body: some Scene {
    // 「[Opus 5.6] What it was opened with, for the test that opened it (Lock/Approval.swift, launched).」
    WindowGroup {
      Text("the island is drawn")
        .accessibilityIdentifier(ProcessInfo.processInfo.arguments.dropFirst().joined(separator: " "))
    }
  }
}
