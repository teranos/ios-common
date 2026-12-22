import Foundation

// 「[Opus 5.5] What the island draws of a surface: the Pill's title, the Approval that waits first with its」
// 「[Opus 5.5] checks and options, and the ones after it a line each. It draws what the catalog's」
// 「[Opus 5.5] instructions say waits on a person, a Pill holding a Roll of Approvals, and a Pill holding one」
// 「[Opus 5.5] Approval. What it does not draw is said in place, in `notDrawn`, for the widget to make an」
// 「[Opus 5.5] Error of.」

/// 「[Fable 5.2, Opus 5.5] One part of what waits, and the state it is drawn in: waiting, running, done or failed.」
struct WaitsSegment: Codable, Hashable {
  var name: String
  var state: String
}

/// 「[Opus 5.5] One option of an Approval, as it is drawn and what a press of it writes.」
struct Option: Hashable {
  var label: String
  /// 「[Fable 5.2, Opus 5.5] yes, no, or neither.」
  var means: String?
  /// 「[Fable 5.2, Opus 5.5] yes, no, merge or later: drawn in place of the label.」
  var mark: String?
  /// 「[Fable 5.2, Opus 5.5] What its first press says it does, and how that settles.」
  var says: String
  var settles: String?
}

// "the turn that follows from releasing, the live activity needs to remain on screen until that turn has actually ended, that is the true end, not me releasing but the full end of it"
// "WHEN DELAY CANT WE MAKE IT BE DISMISSED UNTIL ITS TIME TO SHOW AGAIN /"
//
/// 「[Fable 5.2] How an activity is left once a press of an option is done. The node says a press settles as」
/// 「[Fable 5.2] "stands" where what it began is not over: the activity is left standing, and the node says what」
/// 「[Fable 5.2] stands next.」
// "no ghost, i dont want lignering ghost after an activity ends, and the user should not be expected to deal with it"
/// 「[Opus 5.5] Anything else leaves at once.」
enum Leaves: Equatable {
  case stands
  case atOnce
}

extension Option {
  var leaves: Leaves {
    settles == "stands" ? .stands : .atOnce
  }
}

/// 「[Opus 5.5] The Approval drawn: what is decided, what to look at, its checks and its options.」
struct Waiting: Hashable {
  var id: String
  var title: String
  var says: String
  var checks: [WaitsSegment]
  var options: [Option]
  /// 「[Opus 5.5] The A2UI action a press sends: its event's name and context, unresolved.」
  var event: String?
  var context: [String: JSON]
  /// 「[Fable 5.2, Opus 5.5] Where what now stands is written at a press.」
  var value: String?
}

// "The line is the period's 2000. Red is what Sentry took. Orange is what it will take before 11 Jan at the rate
// of the last day. Green is what is left over at the end."
// "Okay, I think this this version is actually good."
/// 「[Opus 5.5] A service's usage, as the Pill holds it in a Usage component: its name, what it took of what it」
/// 「[Opus 5.5] may in its period, at what rate a day, until when (seconds since 1970), and a row a project. Drawn」
/// 「[Opus 5.5] as the Design canvas "Lock screen: agent name and question" locks it in, its boards "Locked: usage,」
/// 「[Opus 5.5] the line" and "The Sentry alert, with the line".」
struct Spark: Hashable {
  var name: String
  var values: [Double?]
  var rate: String
}

struct Usage: Hashable {
  var name: String
  var took: Double
  var of: Double
  var perDay: Double
  var until: Double
  // "the sparkline should also be in the catalog"
  // 「[Opus 5.5] Each thing that took it, a Sparkline of the catalog: its name, its numbers (nil a gap) and its rate.」
  var sparks: [Spark]
  // "tapping on it opens the usage element in QNTX app"
  /// 「[Opus 5.5] Where in the app a tap opens, as ContentState's link names it.」
  var link: String

  /// 「[Opus 5.5] What will be taken before `until` at this rate, at most what is left.」
  func willTake(at now: Double) -> Double {
    let days = max(0, until - now) / 86400
    return min(perDay * days, max(0, of - took))
  }

  /// 「[Opus 5.5] The days left until what is left is taken, where that is before `until`; nil where it is not.」
  // "So when quota isn't gonna be hit, why say it?"
  func daysTillQuota(at now: Double) -> Int? {
    guard perDay > 0 else { return nil }
    let days = max(0, of - took) / perDay
    return now + days * 86400 < until ? Int(days) : nil
  }
}

struct Shown: Hashable {
  var title: String
  var lead: Waiting?
  /// 「[Opus 5.5] The ones after the lead, a line each.」
  var after: [String]
  var due: Double
  var notDrawn: [String]
  var usage: Usage? = nil
}

extension Surface {
  var shown: Shown {
    var notDrawn: [String] = []
    guard let root = components["root"] else {
      return Shown(title: "", lead: nil, after: [], due: due, notDrawn: ["the surface has no root"])
    }
    guard root["component"]?.string == "Pill" else {
      return Shown(
        title: "", lead: nil, after: [], due: due,
        notDrawn: ["the root is \(root["component"]?.string ?? "nothing"), not a Pill"])
    }
    var waiting: [Waiting] = []
    var usage: Usage?
    let child = root["child"]?.string ?? ""
    switch components[child]?["component"]?.string {
    case "Usage"?:
      usage = usageOf(child, notDrawn: &notDrawn)
    case "Roll"?:
      for id in components[child]?["children"]?.array?.compactMap(\.string) ?? [] {
        if let one = approval(id, notDrawn: &notDrawn) { waiting.append(one) }
      }
    case "Approval"?:
      if let one = approval(child, notDrawn: &notDrawn) { waiting.append(one) }
    case let other:
      notDrawn.append("the Pill holds \(other ?? "nothing"), which the island does not draw")
    }
    // 「[Opus 5.5] The roll's own order: the first not settled leads.」
    let lead = waiting.firstIndex { !settled($0.id) }
    return Shown(
      title: says(root["title"]),
      lead: lead.map { waiting[$0] },
      after: waiting.enumerated().filter { $0.offset != lead }.map(\.element.title),
      due: due, notDrawn: notDrawn, usage: usage)
  }

  private func usageOf(_ id: String, notDrawn: inout [String]) -> Usage? {
    let held = components[id] ?? [:]
    guard let took = held["took"]?.number, let of = held["of"]?.number, of > 0,
      let perDay = held["perDay"]?.number, let until = held["until"]?.number
    else {
      notDrawn.append("\(id) is a Usage without took, of, perDay or until")
      return nil
    }
    return Usage(
      name: says(held["name"]), took: took, of: of, perDay: perDay, until: until,
      sparks: (held["children"]?.array?.compactMap(\.string) ?? []).compactMap { spark($0, notDrawn: &notDrawn) },
      link: says(held["link"]))
  }

  // 「[Opus 5.5] A Usage's child as the catalog says a Sparkline; anything else is said not drawn.」
  private func spark(_ id: String, notDrawn: inout [String]) -> Spark? {
    guard let held = components[id], held["component"]?.string == "Sparkline", let values = held["values"]?.array else {
      notDrawn.append("\(id) is not a Sparkline with values: a Usage holds Sparklines")
      return nil
    }
    return Spark(name: says(held["name"]), values: values.map(\.number), rate: says(held["rate"]))
  }

  private func settled(_ id: String) -> Bool {
    let said = components[id]?["settled"]
    if case .bool(let held)? = said { return held }
    if let path = said?["@path"]?.string, case .bool(let held)? = data.at(path) { return held }
    return false
  }

  private func approval(_ id: String, notDrawn: inout [String]) -> Waiting? {
    guard let held = components[id], held["component"]?.string == "Approval" else {
      notDrawn.append("\(id) is \(components[id]?["component"]?.string ?? "no component"), not an Approval")
      return nil
    }
    let options: [Option] = (held["options"]?.array ?? []).compactMap { option in
      guard let label = option["label"]?.string else { return nil }
      let first = option["steps"]?.array?.first
      return Option(
        label: label, means: option["means"]?.string, mark: option["mark"]?.string,
        says: first?["says"]?.string ?? label, settles: first?["settles"]?.string)
    }
    let checks: [WaitsSegment] = (held["checks"]?.array ?? []).compactMap { check in
      guard let name = check["name"]?.string else { return nil }
      return WaitsSegment(name: name, state: says(check["state"]))
    }
    if held["action"]?["functionCall"] != nil {
      notDrawn.append("\(id)'s action is a function call, which the island does not make")
    }
    let event = held["action"]?["event"]
    return Waiting(
      id: id, title: says(held["title"]), says: says(held["says"]), checks: checks, options: options,
      event: event?["name"]?.string, context: event?["context"]?.object ?? [:],
      value: held["value"]?["@path"]?.string)
  }

  /// 「[Opus 5.5] A2UI's action for a press of `option` on `waiting`: what now stands is written at its」
  /// 「[Opus 5.5] value's path, as { option, says, settles }, and the context is read from the data as it is」
  /// 「[Opus 5.5] then. The message is renderer_to_agent's.」
  func action(_ waiting: Waiting, _ option: Option, at: Date) -> JSON? {
    guard let name = waiting.event else { return nil }
    var stands: [String: JSON] = ["option": .string(option.label), "says": .string(option.says)]
    if let settles = option.settles { stands["settles"] = .string(settles) }
    let now = waiting.value.map { data.setting($0, to: .object(stands)) } ?? data
    let context = waiting.context.mapValues { said -> JSON in
      if let path = said["@path"]?.string { return now.at(path) ?? .null }
      return said
    }
    let timestamp = ISO8601DateFormatter().string(from: at)
    return .object([
      "version": .string("1.0"),
      "action": .object([
        "name": .string(name), "surfaceId": .string(id), "sourceComponentId": .string(waiting.id),
        "timestamp": .string(timestamp), "context": .object(context),
      ]),
    ])
  }
}

// "CANCEL SHOULD BE ONE THING"
// "APPROVE SHOULD BE ONE THING"
//
// 「[Opus 5.5] The mark an option is drawn as, among the system's own (SF Symbols): the one place an option is」
// 「[Opus 5.5] given its mark. Its `mark` says it, else what it `means`. An option the island has no mark for」
// 「[Opus 5.5] is drawn as not known, and is seen to be.」
func markOf(_ option: Option) -> String {
  switch option.mark ?? option.means {
  case "yes": return "checkmark"
  case "no": return "nosign"
  case "merge": return "arrow.triangle.merge"
  case "later": return "clock.arrow.circlepath"
  // "4b is to edit, to change, to modify to encode up positively"
  case "edit": return "pencil"
  default: return "questionmark.square.dashed"
  }
}
