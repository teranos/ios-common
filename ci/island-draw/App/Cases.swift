import Foundation

// 「[Opus 5.5] What is drawn of the island, as the node says it: started by DrawApp.swift in the Simulator, and」
// 「[Opus 5.5] drawn on a Mac by ci/island-fast, so both draw the same.」
struct Drawn {
  let state: WaitsAttributes.ContentState
  let attributes: WaitsAttributes
}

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

func waiting(due: Double, four: Int = 3) -> String {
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

func fourDrawn(_ four: Int) throws -> Drawn {
  let messages = try JSONDecoder().decode(
    [JSON].self, from: Data(waiting(due: Date().addingTimeInterval(6 * 3600).timeIntervalSince1970, four: four).utf8))
  return Drawn(
    state: WaitsAttributes.ContentState(a2ui: messages),
    attributes: WaitsAttributes(waits: "collected/four", kind: "collected", title: "for Birch"))
}

// 「[Opus 5.5] A start or a move as the node tells Apple it.」
struct Told: Decodable {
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

func shadeDrawn(_ url: URL) throws -> Drawn {
  let told = try JSONDecoder().decode(Told.self, from: Data(contentsOf: url))
  return Drawn(
    state: told.aps.contentState, attributes: WaitsAttributes(waits: "sentry/errors", kind: "sentry", title: ""))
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

func textDrawn() throws -> Drawn {
  let messages = try JSONDecoder().decode([JSON].self, from: Data(asked.utf8))
  // 「[Opus 5.5] Asked at 16:02 where the Simulator is.」
  var asked = Calendar.current.dateComponents([.year, .month, .day], from: Date())
  asked.hour = 16
  asked.minute = 2
  let at = Calendar.current.date(from: asked)?.timeIntervalSince1970
  return Drawn(
    state: WaitsAttributes.ContentState(
      a2ui: messages, head: ["laye"], side: ["asked {at}", "1 more waiting"], at: at),
    attributes: WaitsAttributes(waits: "collected/asked", kind: "collected", title: ""))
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
  {"2+3": "Slots 2+3+4 combined, for just text. Merge #33 into main?",
   "4b+4c": {"+": 175, "-": 5}}
  """

func choiceDrawn() throws -> Drawn {
  let messages = try JSONDecoder().decode([JSON].self, from: Data(choosing.utf8))
  let slots = try JSONDecoder().decode(JSON.self, from: Data(chosen.utf8))
  return Drawn(
    state: WaitsAttributes.ContentState(a2ui: messages, head: ["Fia"], side: ["12 min left"], slots: slots),
    attributes: WaitsAttributes(waits: "draw/choice", kind: "choice", title: ""))
}

// "i soft-lock this one"
// 「[Opus 5.6] One agent that wants to speak to another, as remote-notification-service starts it: what the caller gave to」
// 「[Opus 5.6] press, and, opened, what one of them holds.」
private func speaking(_ options: String, opened: [Int]? = nil) throws -> Drawn {
  let writes = """
    [{"version": "1.0", "createSurface": {
      "surfaceId": "a2a2h/Opportunist",
      "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
      "metadata": {"due": 0},
      "dataModel": {"title": "The build is green, merge? Tests on main pass too."},
      "components": [
        {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "waits"},
        {"id": "waits", "component": "Approval", "title": {"@path": "/title"}, "says": "", "options": [\(options)],
         "value": {"@path": "/stands"},
         "action": {"event": {"name": "decided", "context": {"stands": {"@path": "/stands"}}}}}
      ]}}]
    """
  return Drawn(
    state: WaitsAttributes.ContentState(
      a2ui: try JSONDecoder().decode([JSON].self, from: Data(writes.utf8)),
      head: ["Opportunist", "to Korzarkia"], opened: opened),
    attributes: WaitsAttributes(waits: "a2a2h/Opportunist", activity: "a2a2h:c/Opportunist#1", kind: "activity", title: ""))
}

func speaksDrawn(_ which: String) throws -> Drawn {
  let send = #"{"label": "send now", "means": "yes"}"#
  let held = #"{"label": "delay", "mark": "later", "options": [{"label": "30m"}, {"label": "2h"}, {"label": "8h"}, {"label": "1d"}]}"#
  let cancel = #"{"label": "cancel", "means": "no"}"#
  switch which {
  case "holds": return try speaking("\(send), \(held), \(cancel)")
  case "opened": return try speaking("\(send), \(held), \(cancel)", opened: [1])
  default: return try speaking("\(send), \(cancel)")
  }
}

// "For example, this breaks axiom"
// 「[Opus 5.6] A message of one agent to another that is longer than its slots, over three presses: the one that stood on」
// 「[Opus 5.6] the phone on 25 December 2026, 613 characters in three paragraphs. whole is it as one text; else its title and」
// 「[Opus 5.6] what it says are the two lines laye said of it that day, cut by laye, not here.」
private let wrote = """
  Message from SBVH, relayed by Claude in his claude.ai chat, 2026-12-24 17:09 Amsterdam:

  Land teranos/QNTX #2190, "A person's activity is asked as themselves" (branch a-connectors-activity-is-its-persons, head dd239bd): https://github.com/teranos/QNTX/pull/2190

  State when this was sent: Go Build passes; Go Tests and Go Integration Tests were still running. CodeRabbit left two minor findings, both answered in a comment, neither changes the pull request. After it runs on Q, a person's first rns Start is refused by the service until their derived key is in the callers of q.sbvh.nl; the refusal names the key.
  """

private let cut = """
  Message from SBVH, relayed by Claude in his claude.ai chat, 2026-12-24 17:09 Amsterdam: Land teranos/QNTX #2190, "A person's activity is asked as themselves" (b…
  """

func messageDrawn(whole: Bool) throws -> Drawn {
  func said(_ text: String) throws -> String { String(decoding: try JSONEncoder().encode(text), as: UTF8.self) }
  let title = try said(whole ? wrote : cut)
  let says = try said(whole ? "" : "to Laye · from a sender with no name · overdue since 12-24 16:15 UTC")
  let writes = """
    [{"version": "1.0", "createSurface": {
      "surfaceId": "draw/message",
      "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
      "metadata": {"due": 0},
      "dataModel": {"title": \(title)},
      "components": [
        {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "c0"},
        {"id": "c0", "component": "Approval", "title": \(title), "says": \(says), "options": \(options(3)),
         "value": {"@path": "/c0"},
         "action": {"event": {"name": "decided", "context": {"stands": {"@path": "/c0"}}}}}
      ]}}]
    """
  return Drawn(
    state: WaitsAttributes.ContentState(
      a2ui: try JSONDecoder().decode([JSON].self, from: Data(writes.utf8)),
      head: ["no name wants", "to speak to Laye"], side: ["overdue since", "24 Dec 17:15"]),
    attributes: WaitsAttributes(waits: "draw/message", kind: "collected", title: ""))
}

// "this is a new island configuration, so it belongs there"
// 「[Opus 5.6] An approval as remote-notification-service starts it, and as it stands after a press: the words of the」
// 「[Opus 5.6] picture locked in (https://claude.ai/artifact/DVdERSj6rb7PVy7p4V53Wk).」
let approvals: [(name: String, stands: Approves.Stands?, says: String?)] = [
  ("approval", nil, nil), ("approval-sending", .sending, nil), ("approval-received", .received, nil),
  ("approval-denied", .denied, nil), ("approval-silent", nil, "RNS did not answer.\nNot known if it has your yes."),
]

func approvalDrawn(_ stands: Approves.Stands?, says: String?) -> Drawn {
  let asked = Approves(
    word: "machine", question: "Is T yours? Claude sessions on T then speak as you on Q.", stands: stands)
  return Drawn(
    state: WaitsAttributes.ContentState(a2ui: [], told: says, approval: asked),
    attributes: WaitsAttributes(waits: "approval/draw", activity: "draw#1", kind: "approval", title: ""))
}
