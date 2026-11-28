import ActivityKit
import SwiftUI
import os

// What the island draws, started as the node starts it, in the Simulator:
// 「[Opus 5.5] what waits on a person, said as an A2UI surface of @teranos/elements' catalog, as laye's」
// 「[Opus 5.5] island.rs says it: a Pill holding a Roll, one Approval with three options waiting first and」
// 「[Opus 5.5] one after it.」
// Each step is said in the system log, where run.sh reads it.
private let said = Logger(subsystem: "nl.abcd.islanddraw", category: "draw")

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

@main
struct DrawApp: App {
  init() {
    Task { @MainActor in
      said.log("DRAW enabled=\(ActivityAuthorizationInfo().areActivitiesEnabled, privacy: .public)")
      let to = "did:key:z6MkBirchBirchBirchBirchBirchBirchBirchBirch"
      do {
        let messages = try JSONDecoder().decode(
          [JSON].self, from: Data(waiting(due: Date().addingTimeInterval(6 * 3600).timeIntervalSince1970).utf8))
        let state = WaitsAttributes.ContentState(a2ui: messages)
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
