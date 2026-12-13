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

private func waiting(due: Double) -> String {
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
       "options": [{"label": "send now", "means": "yes"}, {"label": "delay", "mark": "later"}, {"label": "cancel", "means": "no"}],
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

// "its use of space still isnt as efficient as the Sentry quota limit hit activity though"
// 「[Fable 5.2] What waits and nothing kept over it, as laye's island.rs says it since Ground-Institute/laye#125:」
// 「[Fable 5.2] under what leads, a line of who it goes to, on which node, from whom and when, and each one」
// 「[Fable 5.2] after it titled by who it goes to. It is what a person's phone stands with through a day.」
private func waitingAlone(due: Double) -> String {
  """
  [{"version": "1.0", "createSurface": {
    "surfaceId": "laye/waits",
    "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
    "metadata": {"due": \(Int(due))},
    "dataModel": {"title": "Nodefault here, from L. In one sentence: which machine are you on, and what is your working directory?"},
    "components": [
      {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "roll"},
      {"id": "roll", "component": "Roll", "children": ["c0", "c1", "c2"]},
      {"id": "c0", "component": "Approval",
       "title": "Node Agent on t.localhost: Nodefault here, from L. In one sentence: which machine are y…",
       "says": "to Node Agent on t.localhost · from Nodefault · by itself 13:14 UTC",
       "options": [{"label": "send now", "means": "yes"}, {"label": "delay", "mark": "later"}, {"label": "cancel", "means": "no"}],
       "value": {"@path": "/c0"},
       "action": {"event": {"name": "decided", "context": {"collection": "c0", "stands": {"@path": "/c0"}}}}},
      {"id": "c1", "component": "Approval", "title": "Lamplighter on q.sbvh.nl: In the Node Room, GitHub woke you (claude) with: a pull request…",
       "says": "to Lamplighter on q.sbvh.nl · from Lamplighter · by itself 14:09 UTC",
       "options": [{"label": "send now", "means": "yes"}, {"label": "cancel", "means": "no"}],
       "action": {"event": {"name": "decided", "context": {"collection": "c1"}}}},
      {"id": "c2", "component": "Approval", "title": "Alder: pull request one is open",
       "says": "to Alder · from Hazel · by itself 15:30 UTC",
       "options": [{"label": "send now", "means": "yes"}, {"label": "cancel", "means": "no"}],
       "action": {"event": {"name": "decided", "context": {"collection": "c2"}}}}
    ]}}]
  """
}

@MainActor
private func waitsAlone() async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let messages = try JSONDecoder().decode(
      [JSON].self, from: Data(waitingAlone(due: Date().addingTimeInterval(3 * 3600).timeIntervalSince1970).utf8))
    let started = try Activity.request(
      attributes: WaitsAttributes(waits: "laye/waits-on/birch", kind: "collected", title: ""),
      content: ActivityContent(state: WaitsAttributes.ContentState(a2ui: messages), staleDate: nil))
    said.log("DRAW waits started id=\(started.id, privacy: .public) state=\(String(describing: started.activityState), privacy: .public)")
  } catch {
    said.log("DRAW waits not started: \(String(describing: error), privacy: .public)")
  }
}

@main
struct DrawApp: App {
  init() {
    let arguments = ProcessInfo.processInfo.arguments
    if arguments.contains("waits") {
      Task { @MainActor in await waitsAlone() }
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
