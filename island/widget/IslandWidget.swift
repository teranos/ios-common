import ActivityKit
import SacredError
import AppIntents
import SwiftUI
import UIKit
import WidgetKit

// "the magic island"
//
// What waits on a person, as the island's slots hold it. Everything is what the
// 「[Opus 5.5] node said (island/shared/WaitsAttributes.swift), an A2UI surface read by island/shared/Shown.swift;」
// 「[Fable 5.2, Opus 5.5] a press is PressWaits (island/shared/WaitsPress.swift).」
// 「[Fable 5.2] Nothing here lays anything out: every island is drawn by Axioma.swift, of the Slots that slotsOf」
// 「[Fable 5.2] makes here (AXIOMAS.md).」
//
// Whose it is the widget's Info.plist says, written when the app is built
// (apple/ios-project.py, from the app's apple.json): IslandMark, IslandName
// and IslandAccent, a colour in hex.

let mark = Island.said("IslandMark") ?? "•"

let accent = hex(Island.said("IslandAccent"))

// IslandAccent as a colour. One that is no colour is the island's failure,
// and the island is drawn in the system's own accent.
private func hex(_ said: String?) -> Color {
  guard let said = said, said.count == 6, let rgb = UInt32(said, radix: 16) else {
    Island.failed("the app names no accent", "IslandAccent is \(String(describing: said)), and six hex digits are asked", region: "draw")
    return Color.accentColor
  }
  return Color(
    red: Double((rgb >> 16) & 0xff) / 255, green: Double((rgb >> 8) & 0xff) / 255, blue: Double(rgb & 0xff) / 255)
}
let onDark = Color(red: 0xdf / 255, green: 0xe1 / 255, blue: 0xe0 / 255)
let onDarkSecondary = Color(red: 0xa9 / 255, green: 0xab / 255, blue: 0xaa / 255)
let onDarkTertiary = Color(red: 0x86 / 255, green: 0x87 / 255, blue: 0x87 / 255)
let surface = Color(red: 0x1a / 255, green: 0x1b / 255, blue: 0x1a / 255)
// 「[Opus 5.5] The + of a diff, as the picture locked in draws it (https://claude.ai/artifact/5V9f8XzgxuMQdnzMuSEzzm).」
let diffGreen = Color(red: 0x7d / 255, green: 0xbb / 255, blue: 0x87 / 255)
let armedRed = Color(red: 0xe4 / 255, green: 0x47 / 255, blue: 0x47 / 255)

// 「[Opus 5.5] What the island draws, read once from what the node said: the surface and what is shown of」
// 「[Opus 5.5] it, or why it is none. What is no surface, and what of one is not drawn, is the island's Error,」
// 「[Opus 5.5] made and sent here, and said where the title would stand.」
@available(iOS 17.2, *)
private struct Read {
  let surface: Surface?
  let shown: Shown
  let headline: String
  let preview: String
  // 「[Opus 5.5] What stands, as the node says it, never what the island said over it: under a kept Error,」
  // 「[Opus 5.5] the island's own words are that Error's title already.」
  let stands: String

  init(_ state: WaitsAttributes.ContentState, title: String) {
    switch state.surface {
    case .success(let said):
      surface = said
      shown = said.shown
      for what in shown.notDrawn {
        Island.failed("the island does not draw all of what was said", what, region: "draw")
      }
    case .failure(let refused):
      Island.failed("what the node said is no surface", refused.why, region: "draw")
      surface = nil
      shown = Shown(title: "", lead: nil, after: [], due: 0, notDrawn: [refused.why])
    }
    let said = state.told ?? (shown.title.isEmpty ? shown.notDrawn.first ?? "" : shown.title)
    headline = title.isEmpty ? said : "\(said) \(title)"
    stands = [shown.title, title].filter { !$0.isEmpty }.joined(separator: " ")
    // 「[Opus 5.5] The Pill's title says what leads; under it what the lead says, and a line for each after it.」
    let lines = [shown.lead?.says ?? ""].filter { !$0.isEmpty } + shown.after
    preview = lines.joined(separator: "\n")
  }

  var presses: Bool { surface != nil && shown.lead.map { !$0.options.isEmpty } == true }
}

// "and pressing it sould open up the bigger one on the laye app. the bigger expanded full callchain error"
// 「[Opus 5.5] Where a tap on a press not done opens the app: <scheme>://error?e=<the Error, base64url>, the」
// 「[Opus 5.5] scheme the app names first in its Info.plist. The widget is in the app's PlugIns, so the app's」
// 「[Opus 5.5] bundle is two up from its own. No Error, no link; an app that names no scheme is the island's Error.」
// "AND PRESSING IT BRINGS ME TO THE ACTUAL ERROR EXPANDED IN APP ?"
// 「[Opus 5.5] The Error opened is the one shown under the one worn, where the node says one (opens).」
@available(iOS 17.2, *)
private func errorURL(_ state: WaitsAttributes.ContentState) -> URL? {
  guard let failure = state.opens ?? state.failure else { return nil }
  return errorURL(failure)
}

// "One row per violating project and a link to the App and an element for it in Web"
// 「[Opus 5.5] Where a tap opens the app: where the node names a place in it (link), there, else the Error.」
@available(iOS 17.2, *)
private func tapURL(_ state: WaitsAttributes.ContentState, _ usage: Usage?) -> URL? {
  if let link = usage?.link, !link.isEmpty {
    guard let scheme = appScheme("a place the node names cannot be opened in the app") else { return nil }
    return URL(string: "\(scheme)://\(link)")
  }
  // 「[Opus 5.5] An empty link names no place: the tap opens the Error, as with none.」
  if let link = state.link, !link.isEmpty {
    guard let scheme = appScheme("a place the node names cannot be opened in the app") else { return nil }
    return state.linked(scheme)
  }
  return errorURL(state)
}

// 「[Opus 5.5] The scheme the app names first in its Info.plist: the widget is in the app's PlugIns, so the」
// 「[Opus 5.5] app's bundle is two up from its own. None is the island's Error, titled what could not be done.」
@available(iOS 17.2, *)
private func appScheme(_ undone: String) -> String? {
  let app = Bundle(url: Bundle.main.bundleURL.deletingLastPathComponent().deletingLastPathComponent())
  let types = app?.object(forInfoDictionaryKey: "CFBundleURLTypes") as? [[String: Any]]
  guard let scheme = types?.first.flatMap({ ($0["CFBundleURLSchemes"] as? [String])?.first }) else {
    Island.failed(undone, "the app's Info.plist names no URL scheme", region: "draw")
    return nil
  }
  return scheme
}

// 「[Opus 5.5] Where a tap on this one Error opens it in the app.」
@available(iOS 17.2, *)
private func errorURL(_ failure: JSON) -> URL? {
  guard let scheme = appScheme("a press's Error cannot be opened in the app") else { return nil }
  let whole: Data
  do {
    whole = try JSONEncoder().encode(failure)
  } catch {
    Island.failed("a press's Error cannot be opened in the app", from: error, region: "draw")
    return nil
  }
  let said = whole.base64EncodedString().replacingOccurrences(of: "+", with: "-")
    .replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")
  return URL(string: "\(scheme)://error?e=\(said)")
}

// "and the personality o the error already exists"
// "inide of Web"
// "yes, that i what i am saying why cant they be goverened by the same css essentially?"
// 「[Opus 5.5] An Error's colours are sacred-error's (its colours.json), the ones QNTX-Web draws with too.」
private func drawn(_ rgb: RGB) -> Color { Color(red: rgb.red, green: rgb.green, blue: rgb.blue) }
let sacredGround = drawn(Colours.ground)
let sacredTrace = drawn(Colours.trace)

// 「[Opus 5.5] The severity as either shape says it, warn or SEVERITY_WARN; one it does not name is an error.」
private func ribbonOf(_ severity: String) -> Color {
  let plain = severity.lowercased().replacingOccurrences(of: "severity_", with: "")
  return drawn(Colours.of(Severity(rawValue: plain) ?? .error))
}

// "What happened to measuring by the hour and sparkline?"
// 「[Fable 5.2] A row the node says as a name, a sparkline of ·▁▂▃▄▅▆▇█ and a rate (QNTX」
// 「[Fable 5.2] server/phones_sentry_hours.go, sendingRows), read as its name, its hours and its rate. nil for any」
// 「[Fable 5.2] other row.」
let sparkSteps: [Character] = ["·", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"]
private func sparkOf(_ row: String) -> (name: String, hours: [Int], rate: String)? {
  let parts = row.split(separator: " ")
  guard parts.count == 3 else { return nil }
  var hours: [Int] = []
  for step in parts[1] {
    guard let at = sparkSteps.firstIndex(of: step) else { return nil }
    hours.append(at)
  }
  return hours.isEmpty ? nil : (String(parts[0]), hours, String(parts[2]))
}

// 「[Opus 5.5] A Sparkline's numbers as the island's steps: scaled to their own most, as elements scales its line;」
// 「[Opus 5.5] a gap is the lowest step.」
// "The Chronograph would be like for performance optimization"
// 「[Opus 5.5] As teranos/chronograph draws its panels: every row of one Usage on one scale, its most the most of」
// 「[Opus 5.5] them all, so a 2 in one row stands as high as a 2 in the next.」
func stepsOf(_ values: [Double?], most: Double) -> [Int] {
  guard most > 0 else { return values.map { _ in 0 } }
  let top = Double(sparkSteps.count - 1)
  return values.map { $0.map { Int(($0 / most * top).rounded()) } ?? 0 }
}

@available(iOS 17.2, *)
private func saidOf(_ whole: JSON) -> Said? {
  keptOf(whole).map { .error(title: $0.title, why: $0.why, color: ribbonOf($0.severity)) }
}

private func saidOf(_ row: String) -> Said {
  sparkOf(row).map { .spark(name: $0.name, hours: $0.hours, rate: $0.rate) } ?? .line(row)
}

// "Slot 4 is always 4 subslots / Called 4a, 4b, 4c, 4d"
// "4a is to approve, to acknowledge, to be positive"
// "4b is to edit, to change, to modify to encode up positively"
// "4c is to delay, to stall, to get it out of the way, to encode down"
// "4d is to deny, reject, cancel, to be negative"
// "To draw a piece of ui is optional, configuration is always / 4a three unfilled / 4a two unfilled and 4d /"
// "4a 4b+4c as one button and then 4d / 4a, 4b, 4c, 4d / Unfilled means not filled with ui, it could be text"
// 「[Fable 5.2] Which option of the lead is pressed in which subslot: the one that means yes in 4a, the one that」
// 「[Fable 5.2] means no in 4d, and what is between them in 4b and 4c, the one marked later in 4c. nil where」
// 「[Fable 5.2] there is nothing to press. Options that are none of the four configurations are said in refused.」
private func fourOf(_ options: [Option]) -> Result<Four?, NoSurface> {
  if options.isEmpty { return .success(nil) }
  let yes = options.indices.filter { options[$0].means == "yes" }
  let no = options.indices.filter { options[$0].means == "no" }
  var between = options.indices.filter { options[$0].means != "yes" && options[$0].means != "no" }
  let said = options.map { $0.mark ?? $0.means ?? $0.label }.joined(separator: ", ")
  guard yes.count == 1, no.count <= 1, between.count <= 2, between.isEmpty || no.count == 1, let a = yes.first else {
    return .failure(NoSurface(why: "the options \(said) are none of slot 4's four configurations"))
  }
  if between.count == 2, options[between[0]].mark == "later" { between.reverse() }
  return .success(Four(a: a, between: between, d: no.first))
}

// 「[Fable 5.2] What the slots under slot 1 hold, in order: the node's rows and the Errors it shows; else the」
// 「[Fable 5.2] Error worn and the Errors under it; else what leads, what it says and what is after it.」
// 「[Fable 5.2] Where the node says slot 1 (head), a row that is no project's hours is slot 1's and not drawn again.」
@available(iOS 17.2, *)
private func thingsOf(_ state: WaitsAttributes.ContentState, _ read: Read, slotOneSaid: Bool) -> [Said] {
  let shows = (state.shows ?? []).compactMap { saidOf($0) }
  if let rows = state.rows, !rows.isEmpty, keptOf(state.failure) != nil {
    let said = rows.map { saidOf($0) }
    let kept = slotOneSaid ? said.filter { if case .spark = $0 { return true } else { return false } } : said
    return kept + shows
  }
  if state.asking != true, let kept = keptOf(state.failure) {
    let colour = ribbonOf(kept.severity)
    if shows.isEmpty {
      return [.error(title: kept.title, why: "", color: colour)] + (kept.why.isEmpty ? [] : [.line(kept.why)])
    }
    return [.error(title: kept.title, why: kept.why, color: colour)] + shows
  }
  return ([read.headline] + read.preview.split(separator: "\n").map(String.init)).filter { !$0.isEmpty }.map { .line($0) }
}

// 「[Fable 5.2] What is pressed in slot 4 now: nothing while a press is asked, and nothing where the options are」
// 「[Fable 5.2] none of its configurations, which is the island's Error.」
@available(iOS 17.2, *)
private func pressedOf(_ state: WaitsAttributes.ContentState, _ read: Read) -> Four? {
  guard read.presses, state.asking != true, let lead = read.shown.lead else { return nil }
  switch fourOf(lead.options) {
  case .success(let four): return four
  case .failure(let refused):
    Island.failed("the island does not draw the answers", refused.why, region: "draw")
    return nil
  }
}

// "slots 2+3 combined, icm the slot 4a slot 4d setup."
// 「[Opus 5.5] The Choice that stands: nil where the node says none, while a press is asked, and where an Error is」
// 「[Opus 5.5] worn, which is drawn in its place. One whose slots are not all said, or that is not answered in 4a and」
// 「[Opus 5.5] 4d alone, is the island's Error.」
@available(iOS 17.2, *)
private func choiceOf(_ state: WaitsAttributes.ContentState, _ four: Four?) -> Choice? {
  guard let slots = state.slots, state.asking != true, keptOf(state.failure) == nil else { return nil }
  guard let four, four.between.isEmpty, four.d != nil else {
    Island.failed("the island does not draw the choice", "a Choice is answered in 4a and 4d alone", region: "draw")
    return nil
  }
  switch Choice.of(slots) {
  case .success(let choice): return choice
  case .failure(let refused):
    Island.failed("the island does not draw the choice", refused.why, region: "draw")
    return nil
  }
}

// 「[Opus 5.5] The mark in the kept Error's colour, so even the smallest island says it. Stale, it is grey:」
// 「[Opus 5.5] what it stands for is past the time the node said it stands until.」
@available(iOS 17.2, *)
private func markColor(_ state: WaitsAttributes.ContentState, stale: Bool) -> Color {
  stale ? onDarkTertiary : keptOf(state.failure).map { ribbonOf($0.severity) } ?? accent
}

// "Amsterdam time yes, where the phone is"
// 「[Opus 5.5] Slot 1's lines with {at} as the hour and minute where the phone is, of the moment the node names.」
@available(iOS 17.2, *)
private func timed(_ lines: [String], _ state: WaitsAttributes.ContentState) -> [String] {
  guard let at = state.at else { return lines }
  let format = DateFormatter()
  format.timeZone = .current
  format.dateFormat = "HH:mm"
  let time = format.string(from: Date(timeIntervalSince1970: at))
  return lines.map { $0.replacingOccurrences(of: "{at}", with: time) }
}

// 「[Opus 5.5] The lock screen's top left: the name, and the activity under it where the start gave a word.」
private func lockedOf(_ name: [String], word: String?) -> [String] {
  guard let word, !word.isEmpty else { return name.filter { !$0.isEmpty } }
  return (name.prefix(1) + [word]).filter { !$0.isEmpty }
}

// "This needs to true for any island / They will all follow the axioma and cant do anything else"
// 「[Fable 5.2] What any island draws, as the axioma's slots hold it (Axioma.swift, Slots): this is the one way」
// 「[Fable 5.2] anything the node says reaches the screen. Nothing here lays anything out.」
@available(iOS 17.2, *)
func slotsOf(_ state: WaitsAttributes.ContentState, _ attributes: WaitsAttributes, activity: String, stale: Bool) -> Slots {
  let read = Read(state, title: attributes.title)
  let kept = keptOf(state.failure)
  let head = state.head ?? []
  let side = state.side ?? []
  let four = pressedOf(state, read)
  let named = head.isEmpty ? [attributes.kind] : timed(head, state)
  if let usage = read.shown.usage {
    return usageSlots(usage, stale: stale, activity: activity, read: read, opens: tapURL(state, usage))
  }
  return Slots(
    markColour: markColor(state, stale: stale),
    tint: stale ? onDarkTertiary : kept.map { ribbonOf($0.severity) } ?? accent,
    ground: kept == nil ? surface : sacredGround,
    left: head.isEmpty ? [attributes.kind, read.shown.title].filter { !$0.isEmpty } : timed(head, state),
    right: side.isEmpty ? [attributes.title].filter { !$0.isEmpty } : timed(side, state),
    rows: thingsOf(state, read, slotOneSaid: !head.isEmpty),
    // "topleft agent name" "under it activity" "and next the text"
    // 「[Opus 5.5] The head's first line is the agent's name, the start's word the activity; the text is what the Pill」
    // 「[Opus 5.5] says, the question while one is asked, where it is more than the agent's name.」
    locked: lockedOf(named, word: attributes.word),
    text: read.shown.title == named.first ? "" : read.shown.title,
    due: read.shown.due,
    four: four, choice: choiceOf(state, four),
    activity: activity, surface: read.surface, lead: read.shown.lead,
    opens: tapURL(state, nil))
}

// "No glass. The lock screen wears the Sacred Error: its ground, its red border, its title colour."
// 「[Opus 5.5] A service's usage, as "The Sentry alert, with the line" locks it in: 1b its name and what it took of」
// 「[Opus 5.5] what it may, 1c its rate and the days till quota where it is hit before the period is whole again,」
// 「[Opus 5.5] the line under slot 1, a row a project, and no Error drawn: that is read in the app, after a tap.」
// "So I don't want to see the actual text anymore. I want to see the actual error text when I open it"
@available(iOS 17.2, *)
private func usageSlots(_ usage: Usage, stale: Bool, activity: String, read: Read, opens: URL?) -> Slots {
  let now = Date().timeIntervalSince1970
  let red = ribbonOf("error")
  let till = usage.daysTillQuota(at: now).map { ["\($0) days till quota"] } ?? []
  let used = "\(Int(usage.took.rounded()))/\(Int(usage.of.rounded()))"
  let most = usage.sparks.flatMap { $0.values.compactMap { $0 } }.max() ?? 0
  return Slots(
    markColour: stale ? onDarkTertiary : red,
    tint: stale ? onDarkTertiary : red,
    ground: sacredGround,
    left: [usage.name, used].filter { !$0.isEmpty },
    right: ["\(Int(usage.perDay.rounded())) per day"] + till,
    rows: usage.sparks.map { .spark(name: $0.name, hours: stepsOf($0.values, most: most), rate: $0.rate) },
    locked: [], text: "", due: 0, four: nil, choice: nil,
    activity: activity, surface: read.surface, lead: nil,
    opens: opens,
    line: UsageLine(took: usage.took / usage.of, will: usage.willTake(at: now) / usage.of))
}

@main
struct IslandWidgets: WidgetBundle {
  // Sentry begun as the widget's process makes its bundle, before anything there can fail.
  init() {
    Island.start()
  }

  var body: some Widget {
    if #available(iOS 17.2, *) {
      WaitsLiveActivity()
    }
  }
}
