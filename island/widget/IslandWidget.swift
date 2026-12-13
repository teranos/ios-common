import ActivityKit
import SacredError
import AppIntents
import SwiftUI
import UIKit
import WidgetKit

// "the magic island"
//
// What waits on a person, drawn: the compact pill with the time left, the
// view held open with what it is and its presses, and the lock screen. The
// Mac's menu bar shows the same. Everything drawn is what the node said
// 「[Opus 5.5] (island/shared/WaitsAttributes.swift), an A2UI surface read by island/shared/Shown.swift;」
// 「[Fable 5.2, Opus 5.5] a press is PressWaits (island/shared/WaitsPress.swift).」
//
// Near-black surfaces, the app's own accent, the system monospace, the app's
// mark and no emoji. Whose it is the widget's Info.plist says, written when
// the app is built (apple/ios-project.py, from the app's apple.json):
// IslandMark, IslandName and IslandAccent, a colour in hex.

private let mark = Island.said("IslandMark") ?? "•"
private let name = Island.said("IslandName") ?? ""

// 「[Opus 5.5] IslandMark as it is drawn: the system's own symbol where it names one」
// 「[Opus 5.5] (circle.hexagongrid), and as text where it is a character (•). A symbol's」
// 「[Opus 5.5] name drawn as text is its name in letters, wrapped across the island.」
private let markDrawn: Text =
  UIImage(systemName: mark) != nil ? Text(Image(systemName: mark)) : Text(mark)
private let accent = hex(Island.said("IslandAccent"))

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
private let onDark = Color(red: 0xdf / 255, green: 0xe1 / 255, blue: 0xe0 / 255)
private let onDarkSecondary = Color(red: 0xa9 / 255, green: 0xab / 255, blue: 0xaa / 255)
private let onDarkTertiary = Color(red: 0x86 / 255, green: 0x87 / 255, blue: 0x87 / 255)
private let surface = Color(red: 0x1a / 255, green: 0x1b / 255, blue: 0x1a / 255)
private let raised = Color(red: 0x2a / 255, green: 0x2c / 255, blue: 0x2b / 255)
private let armedRed = Color(red: 0xe4 / 255, green: 0x47 / 255, blue: 0x47 / 255)

private let mono = Font.system(size: 11, design: .monospaced)

// The segment a part is drawn as.
private func colorOf(_ state: String) -> Color {
  switch state {
  case "done": return Color(red: 0x22 / 255, green: 0xc6 / 255, blue: 0x5e / 255)
  case "failed": return armedRed
  case "running": return Color(red: 0x63 / 255, green: 0x94 / 255, blue: 0xd5 / 255)
  default: return Color(red: 0x3f / 255, green: 0x41 / 255, blue: 0x40 / 255)
  }
}

private struct Segments: View {
  let segments: [WaitsSegment]
  let height: CGFloat

  var body: some View {
    HStack(spacing: 3) {
      ForEach(Array(segments.enumerated()), id: \.offset) { _, segment in
        RoundedRectangle(cornerRadius: 1)
          .fill(colorOf(segment.state))
          .frame(height: height)
      }
    }
    .accessibilityElement()
    .accessibilityLabel(segments.map { "\($0.name) \($0.state)" }.joined(separator: ", "))
  }
}

// The time left until it runs out, counting down by itself: the system draws
// it, and nothing has to say each second to it.
@available(iOS 17.2, *)
private struct TimeLeft: View {
  let due: Double
  let size: CGFloat

  var body: some View {
    let until = Date(timeIntervalSince1970: due)
    if due > 0, until > Date() {
      // In hours, minutes and seconds: a wait is hours long, and 359:34 is no time anyone reads.
      Text(timerInterval: Date()...until, countsDown: true, showsHours: true)
        .font(.system(size: size, weight: .semibold, design: .monospaced))
        .monospacedDigit()
        .foregroundColor(accent)
        .multilineTextAlignment(.trailing)
    }
  }
}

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
private func tapURL(_ state: WaitsAttributes.ContentState) -> URL? {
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
private let sacredGround = drawn(Colours.ground)
private let sacredWhy = drawn(Colours.why)
private let sacredTrace = drawn(Colours.trace)

// 「[Opus 5.5] The severity as either shape says it, warn or SEVERITY_WARN; one it does not name is an error.」
private func ribbonOf(_ severity: String) -> Color {
  let plain = severity.lowercased().replacingOccurrences(of: "severity_", with: "")
  return drawn(Colours.of(Severity(rawValue: plain) ?? .error))
}

// "The entire title area is simply useless"
// "The error itself is already giving us what it is"
// 「[Opus 5.5] The kept Error as lines and nothing around them: its title in the severity's colour with the」
// 「[Opus 5.5] time left at the end of its line, then why. No labels, no box, no ribbon: the colour says it is」
// 「[Opus 5.5] an Error, and where it was made, the trace and the rest open in the app.」
//
// "why not just show it and use the space like you promised me in the artifact?"
// 「[Opus 5.5] The title takes the line and the time left only its own width: a timer the system draws takes」
// 「[Opus 5.5] all the width it is offered, and cut the title at half the line.」
// "but its just a red block"
// 「[Opus 5.5] Its own width is the width hours, minutes and seconds take, as the compact island gives it: a」
// 「[Opus 5.5] timer asked its own width with fixedSize is laid out at NaN, and the lock screen drew nothing.」
// 「[Opus 5.5] That width is given first and whole, and the title wraps in what is left: given at most 64,」
// 「[Opus 5.5] the countdown ran past the card's edge beside a title cut at one line.」
@available(iOS 17.2, *)
private struct SacredLines: View {
  let kept: Kept
  let due: Double

  var body: some View {
    VStack(alignment: .leading, spacing: 2) {
      HStack(alignment: .firstTextBaseline, spacing: 8) {
        Text(kept.title).foregroundColor(ribbonOf(kept.severity)).lineLimit(2)
        Spacer(minLength: 0)
        TimeLeft(due: due, size: 13).lineLimit(1).frame(width: 64, alignment: .trailing).layoutPriority(1)
      }
      if !kept.why.isEmpty {
        Text(kept.why).foregroundColor(sacredWhy).lineLimit(2)
      }
    }
    .font(.system(size: 13, design: .monospaced))
    .frame(maxWidth: .infinity, alignment: .leading)
    .accessibilityElement(children: .combine)
  }
}

// 「[Opus 5.5] What stands under a kept Error, drawn as the Error is: its line, then the first thing it says.」
@available(iOS 17.2, *)
private struct StandsLines: View {
  let read: Read

  var body: some View {
    let first = read.preview.split(separator: "\n").first.map(String.init) ?? ""
    VStack(alignment: .leading, spacing: 2) {
      if !read.stands.isEmpty { Text(read.stands).foregroundColor(.white).lineLimit(1) }
      if !first.isEmpty { Text(first).foregroundColor(sacredTrace).lineLimit(1) }
    }
    .font(.system(size: 13, design: .monospaced))
    .frame(maxWidth: .infinity, alignment: .leading)
    .accessibilityElement(children: .combine)
  }
}

// "One row per violating project and a link to the App and an element for it in Web"
// "And are those errors on the rows errors that belong to the quota breaking project?"
// 「[Opus 5.5] Under the Error worn, each row the node says, then the Errors the node shows of them, a thin line」
// 「[Opus 5.5] between each. A row is drawn whole, smaller where it would be cut.」
// "I DONT WANT THE OPEN IN QNTX BUTTON TAPPING ON IT ALREADY DOES THAT"
// 「[Fable 5.2] No link is drawn: a tap anywhere on the island opens where the node names (tapURL, widgetURL).」
// "What happened to measuring by the hour and sparkline?"
// 「[Fable 5.2] A row the node says as a name, a sparkline of ·▁▂▃▄▅▆▇█ and a rate (QNTX」
// 「[Fable 5.2] server/phones_sentry_hours.go, sendingRows) is drawn as the agreed picture has it: the name, a bar」
// 「[Fable 5.2] an hour on one scale across the rows, the rate at the right. nil for any other row.」
private let sparkSteps: [Character] = ["·", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"]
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

// "NOT ROWS OF BARS"
// 「[Fable 5.2] The hours as one line, as QNTX draws a sparkline (@teranos/elements, renderSparkline): a stroke a」
// 「[Fable 5.2] point wide through each hour, nothing filled.」
// "Line at zero value should not be rendered"
// 「[Fable 5.2] Between two hours of nothing, nothing is drawn.」
@available(iOS 17.2, *)
private struct SparkLine: Shape {
  let hours: [Int]

  func path(in rect: CGRect) -> Path {
    var path = Path()
    guard hours.count > 1 else { return path }
    func point(_ at: Int) -> CGPoint {
      CGPoint(
        x: rect.minX + rect.width * CGFloat(at) / CGFloat(hours.count - 1),
        y: rect.maxY - 1 - (rect.height - 2) * CGFloat(hours[at]) / CGFloat(sparkSteps.count - 1))
    }
    for at in 1..<hours.count where hours[at - 1] > 0 || hours[at] > 0 {
      path.move(to: point(at - 1))
      path.addLine(to: point(at))
    }
    return path
  }
}

// "I want to see a faint vertical line on each hour"
@available(iOS 17.2, *)
private struct HourLines: Shape {
  let count: Int

  func path(in rect: CGRect) -> Path {
    var path = Path()
    guard count > 1 else { return path }
    for at in 0..<count {
      let x = rect.minX + rect.width * CGFloat(at) / CGFloat(count - 1)
      path.move(to: CGPoint(x: x, y: rect.minY))
      path.addLine(to: CGPoint(x: x, y: rect.maxY))
    }
    return path
  }
}

// "I want it to be forever this in terms of layout and spacing and slots and where to put ui"
// 「[Fable 5.2] The layout agreed to on 13 December 2026 (https://claude.ai/artifact/TDS3arsjjtE3ZrF5Fq1Riy, version 16),」
// 「[Fable 5.2] in points. The expanded island is four slots: slot 1 beside the camera, with the mark and two」
// 「[Fable 5.2] short lines left of it and two right of it; slots 2 and 3, a row each, with room for the row's own」
// 「[Fable 5.2] symbol before its text; slot 4, of four subslots, the one place anything is pressed. The lock」
// 「[Fable 5.2] screen is three slots at most. A thin line stands between slots, edge to edge. These numbers are」
// 「[Fable 5.2] the only ones the slots are laid out with.」
private enum Law {
  static let slot: CGFloat = 30
  static let lockSlot: CGFloat = 32
  static let rule: CGFloat = 0.5
  static let symbolAt: CGFloat = 16
  static let textAt: CGFloat = 34
  static let trailing: CGFloat = 24
  static let lockAt: CGFloat = 18
  static let beside: CGFloat = 12
  static let band: CGFloat = 37
  static let over: CGFloat = 11
  static let text = Font.system(size: 12, design: .monospaced)
  static let small = Font.system(size: 9.5, design: .monospaced)
}

// 「[Fable 5.2] What one slot holds: a project's hours, an Error's title and why, or a line.」
private enum Said {
  case spark(name: String, hours: [Int], rate: String)
  case error(title: String, why: String, color: Color)
  case line(String)
}

@available(iOS 17.2, *)
private func saidOf(_ whole: JSON) -> Said? {
  keptOf(whole).map { .error(title: $0.title, why: $0.why, color: ribbonOf($0.severity)) }
}

private func saidOf(_ row: String) -> Said {
  sparkOf(row).map { .spark(name: $0.name, hours: $0.hours, rate: $0.rate) } ?? .line(row)
}

// "NEVER CUT TEXT"
// 「[Fable 5.2] A title and its why on one line, the why at the right; where both do not fit whole, the title」
// 「[Fable 5.2] alone; where it does not fit whole, the title smaller on as many lines as it takes.」
@available(iOS 17.2, *)
private struct TitleWhy: View {
  let title: String
  let why: String
  let color: Color

  var body: some View {
    ViewThatFits(in: .horizontal) {
      HStack(spacing: Law.beside) {
        Text(title).foregroundColor(color).fixedSize()
        Spacer(minLength: 0)
        if !why.isEmpty { Text(why).foregroundColor(sacredTrace).fixedSize() }
      }
      Text(title).foregroundColor(color).fixedSize().frame(maxWidth: .infinity, alignment: .leading)
      Text(title).foregroundColor(color).font(Law.small).fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
    .accessibilityElement(children: .ignore)
    .accessibilityLabel(why.isEmpty ? title : "\(title), \(why)")
  }
}

// 「[Fable 5.2] What a slot holds, drawn: nothing where it holds nothing.」
@available(iOS 17.2, *)
private struct SaidDrawn: View {
  let said: Said?
  let tint: Color

  var body: some View {
    switch said {
    case .spark(let name, let hours, let rate)?:
      HStack(alignment: .center, spacing: 8) {
        Text(name).foregroundColor(.white).fixedSize()
        ZStack {
          HourLines(count: hours.count).stroke(onDarkTertiary.opacity(0.45), lineWidth: 0.5)
          SparkLine(hours: hours).stroke(tint, style: StrokeStyle(lineWidth: 1, lineJoin: .round))
        }
        .frame(maxWidth: .infinity).frame(height: 16)
        Text(rate).foregroundColor(.white).fixedSize()
      }
      .accessibilityElement(children: .ignore)
      .accessibilityLabel("\(name) \(rate)")
    case .error(let title, let why, let color)?:
      TitleWhy(title: title, why: why, color: color)
    case .line(let line)?:
      TitleWhy(title: line, why: "", color: .white)
    case nil:
      Color.clear
    }
  }
}

// 「[Fable 5.2] The thin line over a slot, from edge to edge.」
private struct SlotRule: View {
  var body: some View { Rectangle().fill(onDarkTertiary.opacity(0.6)).frame(height: Law.rule) }
}

// "Slot 2 and 3 content can move slightly to the left, it is where the row could draw its own symbol"
// 「[Fable 5.2] Slot 2 or 3 of the expanded island: the row's symbol where it has one, then what it holds.」
@available(iOS 17.2, *)
private struct SlotRow: View {
  let said: Said?
  let tint: Color

  var body: some View {
    HStack(spacing: 0) {
      ZStack(alignment: .leading) {
        Color.clear
        if case .spark? = said { RoundedRectangle(cornerRadius: 2).fill(tint).frame(width: 8, height: 8) }
        if case .error(_, _, let color)? = said { RoundedRectangle(cornerRadius: 2).fill(color).frame(width: 8, height: 8) }
      }
      .frame(width: Law.textAt - Law.symbolAt)
      SaidDrawn(said: said, tint: tint)
    }
    .font(Law.text)
    .padding(.leading, Law.symbolAt).padding(.trailing, Law.trailing)
    .frame(maxWidth: .infinity).frame(height: Law.slot)
    .overlay(alignment: .top) { SlotRule() }
  }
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
private struct Four {
  var a: Int
  var between: [Int]
  var d: Int?
}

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

// "If any piece of UI goes into the island / It belongs in slot 4"
// 「[Fable 5.2] Slot 4 of the expanded island: four subslots of one width. A press takes one, or 4b and 4c」
// 「[Fable 5.2] together; the subslots not pressed hold what the slot says, as text.」
@available(iOS 17.2, *)
private struct SlotFour: View {
  let activity: String
  let surface: Surface?
  let lead: Waiting?
  let four: Four?
  let said: Said?
  let tint: Color

  private func press(_ at: Int, wide: CGFloat) -> some View {
    Group {
      if let surface, let lead, lead.options.indices.contains(at) {
        let option = lead.options[at]
        Button(intent: PressWaits(activity: activity, option: at, asks: asksOf(surface, lead, at))) {
          // A press is the system's own mark and no word: the word is what is read out for it.
          Image(systemName: markOf(option))
            .font(.system(size: 15, weight: .semibold))
            .foregroundColor(option.means == "no" ? armedRed : .white)
            .frame(width: wide, height: Law.slot)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(option.label)
      } else {
        Color.clear.frame(width: wide, height: Law.slot)
      }
    }
  }

  private func unfilled(wide: CGFloat, leading: CGFloat, trailing: CGFloat) -> some View {
    SaidDrawn(said: said, tint: tint)
      .padding(.leading, leading).padding(.trailing, trailing)
      .frame(width: wide, height: Law.slot)
  }

  private var edge: some View { Rectangle().fill(onDarkTertiary.opacity(0.6)).frame(width: Law.rule, height: Law.slot) }

  var body: some View {
    GeometryReader { room in
      let sub = room.size.width / 4
      HStack(spacing: 0) {
        if let four {
          press(four.a, wide: sub).overlay(alignment: .trailing) { edge }
          if four.between.count == 2 {
            press(four.between[0], wide: sub).overlay(alignment: .trailing) { edge }
            press(four.between[1], wide: sub)
          } else if four.between.count == 1 {
            press(four.between[0], wide: sub * 2)
          } else {
            unfilled(wide: four.d == nil ? sub * 3 : sub * 2, leading: Law.beside, trailing: four.d == nil ? Law.trailing : Law.beside)
          }
          if let d = four.d { press(d, wide: sub).overlay(alignment: .leading) { edge } }
        } else {
          unfilled(wide: sub * 4, leading: Law.textAt, trailing: Law.trailing)
        }
      }
    }
    .font(Law.text)
    .frame(maxWidth: .infinity).frame(height: Law.slot)
    .overlay(alignment: .top) { SlotRule() }
  }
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

// 「[Fable 5.2] Slots 2, 3 and 4 of the expanded island, always the three, each its own height.」
@available(iOS 17.2, *)
private struct ExpandedSlots: View {
  let activity: String
  let state: WaitsAttributes.ContentState
  let read: Read

  var body: some View {
    let tint = keptOf(state.failure).map { ribbonOf($0.severity) } ?? accent
    let things = thingsOf(state, read, slotOneSaid: !(state.head ?? []).isEmpty)
    VStack(spacing: 0) {
      SlotRow(said: things.first, tint: tint)
      SlotRow(said: things.count > 1 ? things[1] : nil, tint: tint)
      SlotFour(
        activity: activity, surface: read.surface, lead: read.shown.lead, four: pressedOf(state, read),
        said: things.count > 2 ? things[2] : nil, tint: tint)
    }
    // 「[Fable 5.2] Slot 1 ends as far under the camera as it began over it.」
    .padding(.top, Law.over)
  }
}

// "Slot 1 right side of symbol, leftside of camera inset. / Here is space for two rows of short text"
// 「[Fable 5.2] Two short lines of slot 1, on one side of the camera: drawn smaller where one would be cut.」
private struct SlotOneLines: View {
  let lines: [String]
  let stale: Bool

  var body: some View {
    VStack(alignment: .leading, spacing: 3) {
      ForEach(Array(lines.prefix(2).enumerated()), id: \.offset) { at, line in
        Text(line).foregroundColor(stale ? onDarkTertiary : at == 0 ? .white : onDarkSecondary)
          .lineLimit(1).minimumScaleFactor(0.5)
      }
    }
    .font(Law.small)
  }
}

// 「[Fable 5.2] Slot 1 left of the camera: the mark, then what the node says of it (head), else what sort of」
// 「[Fable 5.2] thing waits and what stands.」
@available(iOS 17.2, *)
private struct SlotOneLeft: View {
  let state: WaitsAttributes.ContentState
  let read: Read
  let kind: String
  let stale: Bool

  var body: some View {
    HStack(alignment: .center, spacing: 6) {
      markDrawn.font(.system(size: 16, design: .monospaced)).foregroundColor(markColor(state, stale: stale))
      SlotOneLines(lines: state.head ?? [kind, read.shown.title].filter { !$0.isEmpty }, stale: stale)
      Spacer(minLength: 0)
    }
    .padding(.leading, Law.symbolAt + 8)
    .frame(height: Law.band)
  }
}

// "And on the right side also designated two rows, but slightly more horizontal space"
// 「[Fable 5.2] Slot 1 right of the camera: what the node says of it (side), else the time left and whose it is.」
@available(iOS 17.2, *)
private struct SlotOneRight: View {
  let state: WaitsAttributes.ContentState
  let read: Read
  let title: String
  let stale: Bool

  var body: some View {
    HStack(spacing: 0) {
      if let side = state.side, !side.isEmpty {
        SlotOneLines(lines: side, stale: stale)
      } else {
        VStack(alignment: .leading, spacing: 3) {
          TimeLeft(due: read.shown.due, size: 9.5).lineLimit(1).frame(width: 64, alignment: .leading)
          if !title.isEmpty { SlotOneLines(lines: [title], stale: stale) }
        }
      }
      Spacer(minLength: 0)
    }
    .padding(.leading, 6).padding(.trailing, Law.beside)
    .frame(height: Law.band)
  }
}

// "THREE AT MOST"
// 「[Fable 5.2] The lock screen where the node says rows: three slots at most, one for each of the first three」
// 「[Fable 5.2] of its rows and the Errors it shows, a thin line between them from edge to edge.」
@available(iOS 17.2, *)
private struct LockSlots: View {
  let state: WaitsAttributes.ContentState
  let read: Read
  let stale: Bool

  var body: some View {
    let tint = stale ? onDarkTertiary : keptOf(state.failure).map { ribbonOf($0.severity) } ?? accent
    let things = Array(thingsOf(state, read, slotOneSaid: false).prefix(3))
    VStack(spacing: 0) {
      ForEach(Array(things.enumerated()), id: \.offset) { at, said in
        SaidDrawn(said: said, tint: tint)
          .font(Law.text)
          .padding(.horizontal, Law.lockAt)
          .frame(maxWidth: .infinity).frame(height: Law.lockSlot)
          .overlay(alignment: .top) { if at > 0 { SlotRule() } }
      }
    }
  }
}

// 「[Opus 5.5] The mark in the kept Error's colour, so even the smallest island says it. Stale, it is grey:」
// 「[Opus 5.5] what it stands for is past the time the node said it stands until.」
@available(iOS 17.2, *)
private func markColor(_ state: WaitsAttributes.ContentState, stale: Bool) -> Color {
  stale ? onDarkTertiary : keptOf(state.failure).map { ribbonOf($0.severity) } ?? accent
}

// 「[Opus 5.5] Past the stale-date the node sent with it, and nothing newer came: what is drawn is the last」
// 「[Opus 5.5] the node said, not what stands now.」
private struct StaleLine: View {
  var body: some View {
    Text("stale · the node has said nothing newer")
      .font(.system(size: 11, design: .monospaced)).foregroundColor(onDarkTertiary).lineLimit(1)
  }
}

// 「[Opus 5.5] When what stands runs out, for the compact island, which draws nothing else of it: where」
// 「[Opus 5.5] it is no surface, the lock screen and the expanded island already said so.」
@available(iOS 17.2, *)
private func dueOf(_ state: WaitsAttributes.ContentState) -> Double {
  if case .success(let said) = state.surface { return said.due }
  return 0
}

// A measure of where the system puts a region of the expanded island, for the draw job. Not kept.
private struct Cal: View {
  let name: String
  let high: CGFloat

  var body: some View {
    GeometryReader { room in
      let at = room.frame(in: .global)
      Text("\(name) \(Int(at.minX)),\(Int(at.minY)) \(Int(at.width))x\(Int(at.height))")
        .font(.system(size: 8, design: .monospaced)).foregroundColor(.white)
    }
    .frame(height: high)
    .background(Color.red.opacity(0.45))
    .border(Color.yellow, width: 0.5)
  }
}

@available(iOS 17.2, *)
struct WaitsLiveActivity: Widget {
  var body: some WidgetConfiguration {
    ActivityConfiguration(for: WaitsAttributes.self) { context in
      let read = Read(context.state, title: context.attributes.title)
      // The lock screen.
      VStack(spacing: 0) {
        if keptOf(context.state.failure) != nil, let rows = context.state.rows, !rows.isEmpty {
          // "Why even show the title ?"
          // 「[Fable 5.2] Where the node says rows, the lock screen is the slots and nothing around them.」
          LockSlots(state: context.state, read: read, stale: context.isStale)
        } else {
          VStack(alignment: .leading, spacing: 10) {
            if context.isStale { StaleLine() }
            if let kept = keptOf(context.state.failure) {
              SacredLines(kept: kept, due: read.shown.due)
              if !read.stands.isEmpty || !read.preview.isEmpty { StandsLines(read: read) }
            } else {
              HStack {
                (markDrawn + Text(" \(name) · \(context.attributes.kind)")).font(mono).foregroundColor(onDarkTertiary)
                Spacer()
                TimeLeft(due: read.shown.due, size: 13)
              }
              VStack(alignment: .leading, spacing: 3) {
                Text(read.headline)
                  .font(.system(size: 16, weight: .semibold)).foregroundColor(.white)
                if !read.preview.isEmpty {
                  Text(read.preview).font(.system(size: 13)).foregroundColor(onDarkSecondary).lineLimit(4)
                }
              }
            }
            if let checks = read.shown.lead?.checks, !checks.isEmpty {
              Segments(segments: checks, height: 5)
            }
          }
          .padding(16)
          // 「[Fable 5.2] What is pressed is slot 4 here too, under what stands, from edge to edge.」
          if let four = pressedOf(context.state, read) {
            SlotFour(
              activity: context.activityID, surface: read.surface, lead: read.shown.lead, four: four, said: nil,
              tint: accent)
          }
        }
      }
      .activityBackgroundTint(keptOf(context.state.failure) == nil ? surface : sacredGround)
      .activitySystemActionForegroundColor(onDark)
      .widgetURL(tapURL(context.state))
    } dynamicIsland: { context in
      let read = Read(context.state, title: context.attributes.title)
      if context.attributes.kind.hasPrefix("cal") {
        let kind = context.attributes.kind
        let tall: CGFloat = kind == "cal3" || kind == "cal4" ? 123 : 90
        let measured = DynamicIsland {
          DynamicIslandExpandedRegion(.leading) { Cal(name: "L", high: 37) }
          DynamicIslandExpandedRegion(.trailing) { Cal(name: "T", high: 37) }
          DynamicIslandExpandedRegion(.bottom) { Cal(name: "B", high: tall) }
        } compactLeading: {
          markDrawn
        } compactTrailing: {
          markDrawn
        } minimal: {
          markDrawn
        }
        switch kind {
        case "cal1", "cal4": return measured
        case "cal5": return measured.contentMargins(.all, 0, for: .expanded).contentMargins(.top, 11, for: .expanded)
        default: return measured.contentMargins(.all, 0, for: .expanded)
        }
      }
      return DynamicIsland {
        DynamicIslandExpandedRegion(.leading) {
          SlotOneLeft(state: context.state, read: read, kind: context.attributes.kind, stale: context.isStale)
        }
        DynamicIslandExpandedRegion(.trailing) {
          SlotOneRight(state: context.state, read: read, title: context.attributes.title, stale: context.isStale)
        }
        DynamicIslandExpandedRegion(.bottom) {
          ExpandedSlots(activity: context.activityID, state: context.state, read: read)
        }
      } compactLeading: {
        markDrawn.font(.system(size: 14, design: .monospaced)).foregroundColor(markColor(context.state, stale: context.isStale))
      } compactTrailing: {
        // Hours, minutes and seconds in the compact island: drawn whole, and smaller where it would be cut.
        TimeLeft(due: dueOf(context.state), size: 13)
          .lineLimit(1)
          .minimumScaleFactor(0.75)
          .frame(maxWidth: 64)
      } minimal: {
        markDrawn.font(.system(size: 13, design: .monospaced)).foregroundColor(markColor(context.state, stale: context.isStale))
      }
      .contentMargins(.all, 0, for: .expanded)
      .contentMargins(.top, Law.over, for: .expanded)
      .widgetURL(tapURL(context.state))
    }
  }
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
