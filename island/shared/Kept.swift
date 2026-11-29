import Foundation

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

/// 「[Opus 5.5] What was kept, read, or nil when nothing was. A kept Error with no title still stands as one:」
/// 「[Opus 5.5] an Error is never drawn as nothing.」
func keptOf(_ failure: JSON?) -> Kept? {
  guard let failure else { return nil }
  let context = failure["context"]
  let place = [context?["surface"]?.string, context?["region"]?.string]
    .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
  let title = failure["title"]?.string ?? ""
  return Kept(
    severity: failure["severity"]?.string ?? "error",
    title: title.isEmpty ? "a press was not done, and what it kept says no title" : title,
    why: failure["why"]?.string ?? "",
    place: place,
    location: failure["location"]?.string ?? "",
    trace: failure["trace"]?.array?.compactMap(\.string) ?? [])
}

/// 「[Opus 5.5] The trace a Live Activity has room for: its last `room` hops, and how many above them are」
/// 「[Opus 5.5] not drawn here. All of them open in the app.」
func traceIn(_ kept: Kept, room: Int) -> (above: Int, shown: [String]) {
  let shown = Array(kept.trace.suffix(max(0, room)))
  return (kept.trace.count - shown.count, shown)
}
