import Foundation
import SacredError

// "the error has personality, the live activity changes, it needs to being me to the app wth the full callchain"
// "and the personality o the error already exists"
// "inide of Web"
//
// 「[Opus 5.5] What the Live Activity draws of the Error a press kept (ContentState.failure), read as」
// 「[Opus 5.5] sacred-error's own render reads one (teranos/sacred-error src/element.ts), the render QNTX-Web」
// 「[Opus 5.5] draws every Error with: its rows in that order, error, why, where, at, trace. The widget draws」
// 「[Opus 5.5] them as that render does, and a tap opens the whole of it in the app.」

/// 「[Opus 5.5] A kept Error, as the render reads it.」
struct Kept: Hashable {
  var severity: String
  var title: String
  var why: String
  /// 「[Opus 5.5] The context's surface and region, as the render joins them.」
  var place: String
  var location: String
  var trace: [String]
}

// "sacred-error should be the main owner of what we see as an error, the way an end user would experience it."
/// 「[Opus 5.5] What was kept, read, or nil when nothing was. A kept Error with no title still stands as one:」
/// 「[Opus 5.5] an Error is never drawn as nothing.」
/// 「[Claude] An Error whole is read by sacred-error, in either shape it is said in. What is kept and is」
/// 「[Claude] no Error whole is read for what it says, in either shape too.」
func keptOf(_ failure: JSON?) -> Kept? {
  guard let failure else { return nil }
  do {
    let whole = try JSONDecoder().decode(SacredError.self, from: JSONEncoder().encode(failure))
    return kept(
      severity: whole.severity.rawValue, title: whole.title, why: whole.why,
      surface: whole.context.surface, region: whole.context.region,
      location: whole.location, trace: whole.trace)
  } catch {
    // 「[Claude] It is no Error whole, and what it says is drawn: never nothing.」
    return keptAsSaid(failure)
  }
}

// 「[Claude] In the shape of error.proto the surface and region stand beside the title, the why is its chain's」
// 「[Claude] words and the location its first link's, the trace is what came before and what it passed, and」
// 「[Claude] the severity is SEVERITY_ and its name. In the shape before it, each is its own member.」
private func keptAsSaid(_ failure: JSON) -> Kept {
  func said(_ member: String) -> String? { failure[member]?.string }
  func links(_ member: String) -> [JSON] { failure[member]?.array ?? [] }
  let chain = links("chain")
  let context = failure["context"]
  let severity = said("severity").map { $0.lowercased().replacingOccurrences(of: "severity_", with: "") }
  return kept(
    severity: severity ?? "error",
    title: said("title") ?? "",
    why: said("why") ?? chain.compactMap { $0["message"]?.string }.joined(separator: ": "),
    surface: context?["surface"]?.string ?? said("surface"),
    region: context?["region"]?.string ?? said("region"),
    location: said("location") ?? chain.first?["location"]?.string,
    trace: failure["trace"]?.array?.compactMap(\.string)
      ?? (links("before") + links("passed")).compactMap { $0["message"]?.string })
}

private func kept(
  severity: String, title: String, why: String, surface: String?, region: String?, location: String?, trace: [String]
) -> Kept {
  Kept(
    severity: severity,
    title: title.isEmpty ? "a press was not done, and what it kept says no title" : title,
    why: why,
    place: [surface, region].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · "),
    location: location ?? "",
    trace: trace)
}

/// 「[Opus 5.5] The trace a Live Activity has room for: its last `room` hops, and how many above them are」
/// 「[Opus 5.5] not drawn here. All of them open in the app.」
func traceIn(_ kept: Kept, room: Int) -> (above: Int, shown: [String]) {
  let shown = Array(kept.trace.suffix(max(0, room)))
  return (kept.trace.count - shown.count, shown)
}
