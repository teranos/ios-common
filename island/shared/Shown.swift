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
  /// 「[Opus 5.6] What a press of it opens, in place of being sent.」
  var options: [Option] = []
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

// "a press should not take it off my phone"
/// 「[Opus 5.6] What remote-notification-service started, it ends (rns.proto).」
extension Option {
  func leaves(startedByService: Bool) -> Leaves {
    startedByService || settles == "stands" ? .stands : .atOnce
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
  /// 「[Opus 5.6] The options pressed to open the ones that stand now.」
  var under: [String] = []

  /// 「[Opus 5.6] What stands once the options at path were pressed, each opening its own.」
  func opened(_ path: [Int]) -> Waiting {
    var now = self
    for at in path {
      guard now.options.indices.contains(at), !now.options[at].options.isEmpty else { break }
      now.under.append(now.options[at].label)
      now.options = now.options[at].options
    }
    return now
  }
}

struct Shown: Hashable {
  var title: String
  var lead: Waiting?
  /// 「[Opus 5.5] The ones after the lead, a line each.」
  var after: [String]
  var due: Double
  var notDrawn: [String]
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
    let child = root["child"]?.string ?? ""
    switch components[child]?["component"]?.string {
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
      due: due, notDrawn: notDrawn)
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
    let checks: [WaitsSegment] = (held["checks"]?.array ?? []).compactMap { check in
      guard let name = check["name"]?.string else { return nil }
      return WaitsSegment(name: name, state: says(check["state"]))
    }
    if held["action"]?["functionCall"] != nil {
      notDrawn.append("\(id)'s action is a function call, which the island does not make")
    }
    let event = held["action"]?["event"]
    return Waiting(
      id: id, title: says(held["title"]), says: says(held["says"]), checks: checks, options: optionsOf(held["options"]),
      event: event?["name"]?.string, context: event?["context"]?.object ?? [:],
      value: held["value"]?["@path"]?.string)
  }

  private func optionsOf(_ said: JSON?) -> [Option] {
    (said?.array ?? []).compactMap { option in
      guard let label = option["label"]?.string else { return nil }
      let first = option["steps"]?.array?.first
      return Option(
        label: label, means: option["means"]?.string, mark: option["mark"]?.string,
        says: first?["says"]?.string ?? label, settles: first?["settles"]?.string,
        options: optionsOf(option["options"]))
    }
  }

  /// 「[Opus 5.5] A2UI's action for a press of `option` on `waiting`: what now stands is written at its」
  /// 「[Opus 5.5] value's path, as { option, says, settles }, and the context is read from the data as it is」
  /// 「[Opus 5.5] then. The message is renderer_to_agent's.」
  func action(_ waiting: Waiting, _ option: Option, at: Date) -> JSON? {
    guard let name = waiting.event else { return nil }
    var stands: [String: JSON] = ["option": .string(option.label), "says": .string(option.says)]
    if let settles = option.settles { stands["settles"] = .string(settles) }
    if !waiting.under.isEmpty { stands["under"] = .array(waiting.under.map(JSON.string)) }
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
// 「[Opus 5.5] is drawn as not known, and is seen to be.」 「[Opus 5.6] An option without a sign has none: nil.」
func markOf(_ option: Option) -> String? {
  switch option.mark ?? option.means {
  case nil: return nil
  case "yes": return "checkmark"
  case "no": return "nosign"
  case "merge": return "arrow.triangle.merge"
  case "later": return "clock.arrow.circlepath"
  // "4b is to edit, to change, to modify to encode up positively"
  case "edit": return "pencil"
  default: return "questionmark.square.dashed"
  }
}
