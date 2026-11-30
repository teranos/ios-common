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

@main
struct DrawApp: App {
  init() {
    Task { @MainActor in
      said.log("DRAW enabled=\(ActivityAuthorizationInfo().areActivitiesEnabled, privacy: .public)")
      let to = "did:key:z6MkBirchBirchBirchBirchBirchBirchBirchBirch"
      let pressing = CommandLine.arguments.contains("-press")
      do {
        let messages = try JSONDecoder().decode(
          [JSON].self, from: Data(waiting(due: Date().addingTimeInterval(6 * 3600).timeIntervalSince1970).utf8))
        // "the error has personality, the live activity changes, it needs to being me to the app wth the full callchain"
        // 「[Opus 5.5] Started holding a press not done, as laye answered it, so the island is drawn wearing it.」
        let kept = try JSONDecoder().decode(JSON.self, from: Data(failed.utf8))
        // 「[Opus 5.5] To be pressed, it starts as what waits; else wearing the press not done it keeps.」
        let state =
          pressing
          ? WaitsAttributes.ContentState(a2ui: messages)
          : WaitsAttributes.ContentState(a2ui: messages, told: "nothing waits for did:key:zA at this laye", failure: kept)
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
      // "immediate feedback on the activity itself on press"
      // 「[Opus 5.5] Pressed for real, when asked to (ci/island-draw/press.sh): the island's own press, cancel on」
      // 「[Opus 5.5] what goes out next, asked of the node on this Mac, which answers as it is told to.」
      if let at = CommandLine.arguments.firstIndex(of: "-press"), CommandLine.arguments.count > at + 1 {
        await pressCancel(on: CommandLine.arguments[at + 1])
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

// 「[Opus 5.5] Cancel pressed on what stands, as the lock screen's button presses it, once the app is in the」
// 「[Opus 5.5] background: kept running for it, and every step said to the log run.sh and press.sh read.」
@MainActor
private func pressCancel(on node: String) async {
  let held = UIApplication.shared.beginBackgroundTask(withName: "press")
  defer { UIApplication.shared.endBackgroundTask(held) }
  do {
    try await Task.sleep(nanoseconds: 8_000_000_000)
  } catch {
    said.log("DRAW press not waited: \(String(describing: error), privacy: .public)")
    return
  }
  guard let url = URL(string: node), let stands = Activity<WaitsAttributes>.activities.first,
    case .success(let surface) = stands.content.state.surface, let lead = surface.shown.lead,
    let cancel = lead.options.firstIndex(where: { $0.label == "cancel" })
  else {
    said.log("DRAW press found nothing to press on \(node, privacy: .public)")
    return
  }
  waitsTestedAgainst = WaitsTestedAgainst(node: url, session: "drawn")
  said.log("DRAW pressing cancel against \(node, privacy: .public)")
  do {
    _ = try await PressWaits(activity: stands.id, option: cancel, asks: asksOf(surface, lead, cancel)).perform()
  } catch {
    said.log("DRAW press threw: \(String(describing: error), privacy: .public)")
  }
  let after = stands.content.state
  said.log("DRAW pressed told=\(after.told ?? "", privacy: .public) kept=\(keptOf(after.failure)?.title ?? "none", privacy: .public) state=\(String(describing: stands.activityState), privacy: .public)")
}
