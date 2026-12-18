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

// "4a three unfilled / 4a two unfilled and 4d / 4a 4b+4c as one button and then 4d / 4a, 4b, 4c, 4d"
// 「[Fable 5.2] The first Approval's options for each configuration of slot 4, by how many it has.」
private func options(_ four: Int) -> String {
  let yes = #"{"label": "send now", "means": "yes"}"#
  let edit = #"{"label": "edit", "mark": "edit"}"#
  let later = #"{"label": "delay", "mark": "later"}"#
  let no = #"{"label": "cancel", "means": "no"}"#
  switch four {
  case 1: return "[\(yes)]"
  case 2: return "[\(yes), \(no)]"
  case 4: return "[\(yes), \(edit), \(later), \(no)]"
  default: return "[\(yes), \(later), \(no)]"
  }
}

private func waiting(due: Double, four: Int = 3) -> String {
  """
  [{"version": "1.0", "createSurface": {
    "surfaceId": "laye/waits-on/birch",
    "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
    "metadata": {"due": \(Int(due))},
    "dataModel": {"title": "2 wait"},
    "components": [
      {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "roll"},
      {"id": "roll", "component": "Roll", "children": ["a", "b"]},
      {"id": "a", "component": "Approval", "title": "Alder: pull request one is open", "says": "goes out next",
       "options": \(options(four)),
       "value": {"@path": "/a"},
       "action": {"event": {"name": "decided", "context": {"collection": "a", "stands": {"@path": "/a"}}}}},
      {"id": "b", "component": "Approval", "title": "Hazel: the pond is drained",
       "options": [{"label": "send now", "means": "yes"}, {"label": "cancel", "means": "no"}],
       "action": {"event": {"name": "decided", "context": {"collection": "b"}}}}
    ]}}]
  """
}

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
private struct Told: Decodable {
  struct Alert: Decodable {
    let title: String
    let body: String
  }
  struct APS: Decodable {
    let event: String
    let contentState: WaitsAttributes.ContentState
    let alert: Alert
    enum CodingKeys: String, CodingKey {
      case event, alert
      case contentState = "content-state"
    }
  }
  let aps: APS
}

// 「[Opus 5.5] How long after it is started the move alerts: run.sh and Lock.swift have it in the」
// 「[Opus 5.5] background, or locked, by then.」
private let alertsAfter: UInt64 = 25

@MainActor
private final class Awake {
  var id: UIBackgroundTaskIdentifier = .invalid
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
  // 「[Opus 5.5] In the background the app is suspended, and its wait with it (Island drawn, run 48618052417:」
  // 「[Opus 5.5] 25 seconds took 54, and the move never came): it asks for the time to say it. On a phone」
  // 「[Opus 5.5] the node's push moves it, and the app is not asked.」
  // 「[Opus 5.5] UIKit ends an app whose background time ran out without ending it (CodeRabbit on #24): when」
  // 「[Opus 5.5] it runs out, the wait is cancelled and the time ended there, and ended once.」
  let awake = Awake()
  let waiting = Task { try await Task.sleep(nanoseconds: alertsAfter * 1_000_000_000) }
  awake.id = UIApplication.shared.beginBackgroundTask(withName: "the node's alerting move") {
    said.log("DRAW alert run=\(run, privacy: .public) not alerted: the background time ran out")
    waiting.cancel()
    awake.end()
  }
  defer { awake.end() }
  do {
    try await waiting.value
    guard awake.id != .invalid else { return }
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
    let told = try JSONDecoder().decode(Told.self, from: Data(contentsOf: url))
    let content = ActivityContent(state: told.aps.contentState, staleDate: Date().addingTimeInterval(3600))
    let started = try Activity.request(attributes: WaitsAttributes(waits: "sentry/errors", kind: "sentry", title: ""), content: content)
    said.log("DRAW shade started id=\(started.id, privacy: .public) rows=\(told.aps.contentState.rows?.count ?? 0, privacy: .public) shows=\(told.aps.contentState.shows?.count ?? 0, privacy: .public)")
  } catch {
    said.log("DRAW shade not started: \(String(describing: error), privacy: .public)")
  }
}

// "ok, this one is _locked in_ as another possible configuration of the island."
// 「[Opus 5.5] Just text, as laye says a session's question (https://claude.ai/artifact/99JgqcjhWHfVd7CfVnH8t2):」
// 「[Opus 5.5] the question alone, laye in 1b, when it was asked and how many more wait in 1c, nothing to press.」
private let question = "K's QNTX exited on its store watchdog twice today. Restart it now, or wait for the 18:00 k-stack deploy?"

private let asked = """
  [{"version": "1.0", "createSurface": {
    "surfaceId": "laye/waits",
    "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
    "metadata": {"due": 0},
    "dataModel": {"title": "\(question)"},
    "components": [
      {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "roll"},
      {"id": "roll", "component": "Roll", "children": ["c0"]},
      {"id": "c0", "component": "Approval", "title": "\(question)", "options": []}
    ]}}]
  """

@MainActor
private func askedAsLayeSaysIt() async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let messages = try JSONDecoder().decode([JSON].self, from: Data(asked.utf8))
    // 「[Opus 5.5] Asked at 16:02 where the Simulator is.」
    var asked = Calendar.current.dateComponents([.year, .month, .day], from: Date())
    asked.hour = 16
    asked.minute = 2
    let at = Calendar.current.date(from: asked)?.timeIntervalSince1970
    let state = WaitsAttributes.ContentState(
      a2ui: messages, head: ["laye"], side: ["asked {at}", "1 more waiting"], at: at)
    let started = try Activity.request(
      attributes: WaitsAttributes(waits: "collected/asked", kind: "collected", title: ""),
      content: ActivityContent(state: state, staleDate: nil))
    said.log("DRAW text started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW text not started: \(String(describing: error), privacy: .public)")
  }
}

// "slots 2+3 combined, icm the slot 4a slot 4d setup."
// 「[Opus 5.5] A Choice as the picture locked in has it (https://claude.ai/artifact/5V9f8XzgxuMQdnzMuSEzzm):」
// 「[Opus 5.5] ios-common #33 and its diff, yes in 4a and no in 4d.」
private let choosing = """
  [{"version": "1.0", "createSurface": {
    "surfaceId": "draw/choice",
    "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
    "metadata": {"due": 0},
    "dataModel": {"title": "Merge #33 into main?"},
    "components": [
      {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "c0"},
      {"id": "c0", "component": "Approval", "title": "Merge #33 into main?",
       "options": [{"label": "merge", "means": "yes"}, {"label": "wait", "means": "no"}],
       "value": {"@path": "/c0"},
       "action": {"event": {"name": "decided", "context": {"stands": {"@path": "/c0"}}}}}
    ]}}]
  """

private let chosen = """
  {"2": "Merge #33 into main?",
   "2+3": "Slots 2+3+4 combined, for just text. Merge #33 into main?",
   "4b+4c": {"+": 175, "-": 5}}
  """

@MainActor
private func choiceAsANodeSaysIt() async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let messages = try JSONDecoder().decode([JSON].self, from: Data(choosing.utf8))
    let slots = try JSONDecoder().decode(JSON.self, from: Data(chosen.utf8))
    let state = WaitsAttributes.ContentState(a2ui: messages, head: ["Fia"], side: ["12 min left"], slots: slots)
    let started = try Activity.request(
      attributes: WaitsAttributes(waits: "draw/choice", kind: "choice", title: ""),
      content: ActivityContent(state: state, staleDate: nil))
    said.log("DRAW choice started id=\(started.id, privacy: .public)")
  } catch {
    said.log("DRAW choice not started: \(String(describing: error), privacy: .public)")
  }
}

@main
struct DrawApp: App {
  init() {
    let arguments = ProcessInfo.processInfo.arguments
    if arguments.contains("choice") {
      Task { @MainActor in await choiceAsANodeSaysIt() }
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
          let messages = try JSONDecoder().decode(
            [JSON].self, from: Data(waiting(due: Date().addingTimeInterval(6 * 3600).timeIntervalSince1970, four: four).utf8))
          let started = try Activity.request(
            attributes: WaitsAttributes(waits: "collected/four", kind: "collected", title: "for Birch"),
            content: ActivityContent(state: WaitsAttributes.ContentState(a2ui: messages), staleDate: nil))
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
    WindowGroup { Text("the island is drawn") }
  }
}
