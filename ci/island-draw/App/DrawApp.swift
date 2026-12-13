import ActivityKit
import SwiftUI
import UIKit
import os

// What the island draws, started as the node starts it, in the Simulator.
// Each step is said in the system log, where run.sh reads it.
private let said = Logger(subsystem: "nl.sbvh.islanddraw", category: "draw")

// 「[Fable 5.2] island-cases.json is what laye's own code says to the island in each case a person meets:」
// 「[Fable 5.2] Ground-Institute/laye crates/laye-front/island-cases.json, written by island.rs and held to it」
// 「[Fable 5.2] by a test there. run.sh fetches it at the commit it names. Nothing drawn of laye is typed here.」
private struct Case: Decodable {
  struct State: Decodable {
    let a2ui: [JSON]
  }
  let name: String
  let event: String
  let state: State
  enum CodingKeys: String, CodingKey {
    case name = "case"
    case event, state
  }
}

private struct NoCases: Error, CustomStringConvertible {
  let description: String
}

// 「[Fable 5.2] One thing is moved: when it runs out. laye wrote each case with the moment it is seen at,」
// 「[Fable 5.2] long past, and the island draws no time left for a time that has passed. The time left is」
// 「[Fable 5.2] kept as laye wrote it, counted from now: 25 minutes on an answer are 25 minutes here.」
private func cases() throws -> [Case] {
  guard let url = Bundle.main.url(forResource: "island-cases", withExtension: "json") else {
    throw NoCases(description: "island-cases.json is not in the app")
  }
  guard var all = try JSONSerialization.jsonObject(with: Data(contentsOf: url)) as? [[String: Any]] else {
    throw NoCases(description: "island-cases.json is no list of cases")
  }
  let now = Int(Date().timeIntervalSince1970)
  for at in all.indices {
    guard var state = all[at]["state"] as? [String: Any], var messages = state["a2ui"] as? [[String: Any]],
      var first = messages.first, var created = first["createSurface"] as? [String: Any],
      var metadata = created["metadata"] as? [String: Any], let named = metadata["due"] as? Int, named > 0,
      let seen = all[at]["at"] as? Int
    else { continue }
    metadata["due"] = now + (named - seen)
    created["metadata"] = metadata
    first["createSurface"] = created
    messages[0] = first
    state["a2ui"] = messages
    all[at]["state"] = state
  }
  return try JSONDecoder().decode([Case].self, from: JSONSerialization.data(withJSONObject: all))
}

// 「[Fable 5.2] A case, as laye sends it. A start or an update is started here with what it says: a push」
// 「[Fable 5.2] does not reach a Live Activity in CI's Simulator. The end is an end: the case before it stands,」
// 「[Fable 5.2] and is ended with what the end says, leaving a minute later as laye asks (island.rs, now + 60).」
@MainActor
private func draw(_ at: Int) async {
  for standing in Activity<WaitsAttributes>.activities {
    await standing.end(nil, dismissalPolicy: .immediate)
  }
  do {
    let all = try cases()
    guard all.indices.contains(at) else {
      said.log("DRAW case=\(at, privacy: .public) not drawn: laye wrote \(all.count, privacy: .public) cases")
      return
    }
    let one = all[at]
    let attributes = WaitsAttributes(waits: "laye/waits-on/a-person", kind: "collected", title: "")
    let says = ActivityContent(state: WaitsAttributes.ContentState(a2ui: one.state.a2ui), staleDate: nil)
    if one.event == "end" {
      guard at > 0 else {
        said.log("DRAW case=\(at, privacy: .public) not drawn: an end with no case before it to stand")
        return
      }
      let stood = ActivityContent(state: WaitsAttributes.ContentState(a2ui: all[at - 1].state.a2ui), staleDate: nil)
      let started = try Activity.request(attributes: attributes, content: stood)
      try await Task.sleep(nanoseconds: 2_000_000_000)
      await started.end(says, dismissalPolicy: .after(Date().addingTimeInterval(60)))
      said.log("DRAW case=\(at, privacy: .public) event=end name=\(one.name, privacy: .public) ended")
    } else {
      let started = try Activity.request(attributes: attributes, content: says)
      said.log("DRAW case=\(at, privacy: .public) event=\(one.event, privacy: .public) name=\(one.name, privacy: .public) started state=\(String(describing: started.activityState), privacy: .public)")
    }
  } catch {
    said.log("DRAW case=\(at, privacy: .public) not drawn: \(String(describing: error), privacy: .public)")
  }
}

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

@main
struct DrawApp: App {
  init() {
    let arguments = ProcessInfo.processInfo.arguments
    if let at = arguments.firstIndex(of: "alert") {
      let run = arguments.indices.contains(at + 1) ? arguments[at + 1] : "unnamed"
      Task { @MainActor in await alertAsTheNodeSaysIt(run: run) }
      return
    }
    // 「[Fable 5.2] Which case: the one named after "case", else the first, where a message waits.」
    let named = arguments.firstIndex(of: "case").flatMap { arguments.indices.contains($0 + 1) ? Int(arguments[$0 + 1]) : nil }
    Task { @MainActor in
      said.log("DRAW enabled=\(ActivityAuthorizationInfo().areActivitiesEnabled, privacy: .public)")
      await draw(named ?? 0)
      do {
        try await Task.sleep(nanoseconds: 3_000_000_000)
      } catch {
        said.log("DRAW not waited: \(String(describing: error), privacy: .public)")
      }
      let standing = Activity<WaitsAttributes>.activities
      var title = ""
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
