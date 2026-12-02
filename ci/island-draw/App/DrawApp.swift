import ActivityKit
import SwiftUI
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

// "immediate feedback on the activity itself on press"
// 「[Opus 5.5] Where a press is asked when the island is pressed (ci/island-draw/press.sh, -node <url>): kept,」
// 「[Opus 5.5] so the process the system runs a press in asks it too, however it was started.」
private let nodeKey = "draw.node"

@main
struct DrawApp: App {
  @State private var opened: Kept?

  init() {
    let args = CommandLine.arguments
    if let at = args.firstIndex(of: "-node"), args.count > at + 1 {
      UserDefaults.standard.set(args[at + 1], forKey: nodeKey)
    }
    if let node = UserDefaults.standard.string(forKey: nodeKey).flatMap(URL.init(string:)) {
      waitsTestedAgainst = WaitsTestedAgainst(node: node, session: "drawn")
      said.log("DRAW presses ask \(node.absoluteString, privacy: .public)")
    }
    // 「[Opus 5.5] Only the process the app was launched as starts what stands; one the system starts for a press」
    // 「[Opus 5.5] does not.」
    guard args.contains("-node") || args.contains("-draw") else { return }
    let pressing = args.contains("-node")
    Task { @MainActor in
      said.log("DRAW enabled=\(ActivityAuthorizationInfo().areActivitiesEnabled, privacy: .public)")
      // 「[Opus 5.5] What an earlier run left standing ends, so what is photographed is this run's.」
      for old in Activity<WaitsAttributes>.activities {
        await old.end(nil, dismissalPolicy: .immediate)
      }
      let to = "did:key:z6MkBirchBirchBirchBirchBirchBirchBirchBirch"
      do {
        let messages = try JSONDecoder().decode(
          [JSON].self, from: Data(waiting(due: Date().addingTimeInterval(6 * 3600).timeIntervalSince1970).utf8))
        // "the error has personality, the live activity changes, it needs to being me to the app wth the full callchain"
        // 「[Opus 5.5] Started holding a press not done, as laye answered it, so the island is drawn wearing it; to be」
        // 「[Opus 5.5] pressed, it starts as what waits.」
        let kept = try JSONDecoder().decode(JSON.self, from: Data(failed.utf8))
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
    WindowGroup {
      // "if failure, i get to be able to press on it, it opens the app"
      // 「[Opus 5.5] What a tap on a press not done opens: the whole Error, as the island kept it.」
      VStack(alignment: .leading, spacing: 4) {
        if let kept = opened {
          Text("opened: " + kept.title).accessibilityIdentifier("opened")
          Text("why: " + kept.why)
          ForEach(Array(kept.trace.enumerated()), id: \.offset) { _, hop in Text("  " + hop) }
        } else {
          Text("the island is drawn")
        }
      }
      .font(.system(size: 12, design: .monospaced))
      .padding()
      .onOpenURL { url in
        let e = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == "e" }?.value ?? ""
        var b64 = e.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        b64 += String(repeating: "=", count: (4 - b64.count % 4) % 4)
        let json = Data(base64Encoded: b64).flatMap { try? JSONDecoder().decode(JSON.self, from: $0) }
        opened = keptOf(json)
        said.log("DRAW opened \(url.host ?? "", privacy: .public) title=\(opened?.title ?? "none", privacy: .public) hops=\(opened?.trace.count ?? 0, privacy: .public)")
      }
    }
  }
}
