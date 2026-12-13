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

// 「[Opus 5.5] The person's answers, an option each of the Approval that leads, each a press that asks the」
// 「[Opus 5.5] node without the app being opened. What means no is drawn red: it is the one that cannot be undone.」
@available(iOS 17.2, *)
private struct Presses: View {
  let activity: String
  let surface: Surface
  let lead: Waiting

  var body: some View {
    HStack(spacing: 8) {
      ForEach(Array(lead.options.enumerated()), id: \.offset) { at, option in
        Button(intent: PressWaits(activity: activity, option: at, asks: asksOf(surface, lead, at))) {
          // A press is the system's own mark and no word: the word is what is read out for it.
          Image(systemName: markOf(option))
            .font(.system(size: 18, weight: .semibold))
            .foregroundColor(option.means == "no" ? armedRed : .white)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 9)
            .background(raised)
            .clipShape(RoundedRectangle(cornerRadius: 9))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(option.label)
      }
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

// "Don't we have room for a third one if you used space more efficiently? Thin line between each item. And slightly smaller font size"
// 「[Opus 5.5] The expanded island under a kept Error: its why on one line, then each Error the node shows」
// 「[Opus 5.5] under it, its title in its own severity's colour over two lines and its why where it has one,」
// 「[Opus 5.5] a thin line between each. A tap on one opens that one in the app.」
@available(iOS 17.2, *)
private struct ShowsLines: View {
  let kept: Kept
  let shows: [JSON]

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      if !kept.why.isEmpty { Text(kept.why).foregroundColor(sacredWhy).lineLimit(1) }
      ForEach(Array(shows.enumerated()), id: \.offset) { _, whole in ShownLine(whole: whole) }
    }
    .font(.system(size: 12, design: .monospaced))
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}

// 「[Opus 5.5] One Error the node shows, after a thin line: its title in its own severity's colour over two」
// 「[Opus 5.5] lines and its why where it has one. A tap on it opens that one in the app.」
@available(iOS 17.2, *)
private struct ShownLine: View {
  let whole: JSON

  var body: some View {
    if let one = keptOf(whole) {
      Rectangle().fill(raised).frame(height: 0.5)
      let lines = VStack(alignment: .leading, spacing: 1) {
        // "NEVER CUT TEXT"
        // 「[Fable 5.2] The title and the why are drawn whole, on as many lines as they take.」
        Text(one.title).foregroundColor(ribbonOf(one.severity)).fixedSize(horizontal: false, vertical: true)
        if !one.why.isEmpty { Text(one.why).foregroundColor(sacredTrace).fixedSize(horizontal: false, vertical: true) }
      }
      .frame(maxWidth: .infinity, alignment: .leading)
      if let url = errorURL(whole) { Link(destination: url) { lines } } else { lines }
    }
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
@available(iOS 17.2, *)
private struct SparkLine: Shape {
  let hours: [Int]

  func path(in rect: CGRect) -> Path {
    var path = Path()
    guard hours.count > 1 else { return path }
    for (at, step) in hours.enumerated() {
      let x = rect.minX + rect.width * CGFloat(at) / CGFloat(hours.count - 1)
      let y = rect.maxY - 1 - (rect.height - 2) * CGFloat(step) / CGFloat(sparkSteps.count - 1)
      if at == 0 { path.move(to: CGPoint(x: x, y: y)) } else { path.addLine(to: CGPoint(x: x, y: y)) }
    }
    return path
  }
}

@available(iOS 17.2, *)
private struct SparkRow: View {
  let name: String
  let hours: [Int]
  let rate: String
  let tint: Color

  var body: some View {
    HStack(alignment: .center, spacing: 8) {
      Text(name).foregroundColor(.white).fixedSize()
      SparkLine(hours: hours).stroke(tint, lineWidth: 1).frame(maxWidth: .infinity).frame(height: 16)
      Text(rate).foregroundColor(.white).fixedSize()
    }
    .accessibilityElement(children: .ignore)
    .accessibilityLabel("\(name) \(rate)")
  }
}

// "THREE AT MOST" "FOUR EXPANDED" "NEVER CUT TEXT" "ITS CUT ON MY PHONE / THAT IS PREVENTABLE"
// 「[Fable 5.2] The first so many of the rows and then the errors, each drawn whole.」
@available(iOS 17.2, *)
private struct RowsDrawn: View {
  let rows: [String]
  let shows: [JSON]
  let tint: Color
  let count: Int

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      ForEach(Array(rows.prefix(count).enumerated()), id: \.offset) { at, row in
        if let spark = sparkOf(row) {
          SparkRow(name: spark.name, hours: spark.hours, rate: spark.rate, tint: tint)
        } else {
          if at > 0 { Rectangle().fill(raised).frame(height: 0.5) }
          Text(row).foregroundColor(.white).fixedSize(horizontal: false, vertical: true)
        }
      }
      ForEach(Array(shows.prefix(max(0, count - rows.count)).enumerated()), id: \.offset) { _, whole in ShownLine(whole: whole) }
    }
    .font(.system(size: 12, design: .monospaced))
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}

// 「[Fable 5.2] As many of the rows and errors as are drawn whole in the room there is, and most at most: where」
// 「[Fable 5.2] three do not fit whole, two are drawn, then one. Nothing is cut to make room for another.」
@available(iOS 17.2, *)
private struct RowsLines: View {
  let rows: [String]
  let shows: [JSON]
  let tint: Color
  let most: Int

  var body: some View {
    let all = min(most, rows.count + shows.count)
    ViewThatFits(in: .vertical) {
      if all >= 4 { RowsDrawn(rows: rows, shows: shows, tint: tint, count: 4) }
      if all >= 3 { RowsDrawn(rows: rows, shows: shows, tint: tint, count: 3) }
      if all >= 2 { RowsDrawn(rows: rows, shows: shows, tint: tint, count: 2) }
      RowsDrawn(rows: rows, shows: shows, tint: tint, count: 1)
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

@available(iOS 17.2, *)
struct WaitsLiveActivity: Widget {
  var body: some WidgetConfiguration {
    ActivityConfiguration(for: WaitsAttributes.self) { context in
      let read = Read(context.state, title: context.attributes.title)
      // The lock screen.
      VStack(alignment: .leading, spacing: 10) {
        if context.isStale { StaleLine() }
        if let kept = keptOf(context.state.failure) {
          // "Why even show the title ?"
          // 「[Fable 5.2] Where the node says rows, the lock screen draws the rows and no title over them.」
          if let rows = context.state.rows, !rows.isEmpty {
            RowsLines(rows: rows, shows: context.state.shows ?? [], tint: ribbonOf(kept.severity), most: 3)
              .frame(maxHeight: 128, alignment: .top)
          } else {
            SacredLines(kept: kept, due: read.shown.due)
            if !read.stands.isEmpty || !read.preview.isEmpty { StandsLines(read: read) }
          }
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
        if read.presses, context.state.asking != true, let surface = read.surface, let lead = read.shown.lead {
          Presses(activity: context.activityID, surface: surface, lead: lead)
        }
      }
      .padding(16)
      .activityBackgroundTint(keptOf(context.state.failure) == nil ? surface : sacredGround)
      .activitySystemActionForegroundColor(onDark)
      .widgetURL(tapURL(context.state))
    } dynamicIsland: { context in
      let read = Read(context.state, title: context.attributes.title)
      return DynamicIsland {
        DynamicIslandExpandedRegion(.leading) {
          markDrawn.font(.system(size: 16, design: .monospaced)).foregroundColor(markColor(context.state, stale: context.isStale))
        }
        DynamicIslandExpandedRegion(.trailing) {
          // 「[Opus 5.5] One line, its own width: offered none, the system drew it a glyph a line.」
          TimeLeft(due: read.shown.due, size: 13).lineLimit(1).frame(width: 64, alignment: .trailing)
        }
        DynamicIslandExpandedRegion(.center) {
          // 「[Opus 5.5] Under a kept Error the line is its title, in its colour: what is shown under it is its own.」
          // 「[Opus 5.5] While a press is asked, the line is what was pressed: the Error kept is the last one's.」
          if context.state.asking != true, let kept = keptOf(context.state.failure) {
            // 「[Opus 5.5] And whose it is, as read.headline said it: "for <called>" stays on the line.」
            let whose = context.attributes.title.isEmpty ? "" : " \(context.attributes.title)"
            (Text(kept.title).foregroundColor(ribbonOf(kept.severity)) + Text(whose).foregroundColor(.white))
              .font(.system(size: 12, design: .monospaced)).lineLimit(1)
          } else {
            Text(read.headline)
              .font(.system(size: 15, weight: .semibold)).foregroundColor(.white).lineLimit(1)
          }
        }
        DynamicIslandExpandedRegion(.bottom) {
          VStack(alignment: .leading, spacing: 8) {
            if context.isStale { StaleLine() }
            if let kept = keptOf(context.state.failure) {
              if let rows = context.state.rows, !rows.isEmpty {
                RowsLines(rows: rows, shows: context.state.shows ?? [], tint: ribbonOf(kept.severity), most: 4)
              } else if let shows = context.state.shows, !shows.isEmpty {
                ShowsLines(kept: kept, shows: shows)
              } else if !kept.why.isEmpty {
                Text(kept.why).font(.system(size: 12, design: .monospaced)).foregroundColor(sacredWhy).lineLimit(2)
              }
            } else if !read.preview.isEmpty {
              Text(read.preview).font(.system(size: 13)).foregroundColor(onDarkSecondary).lineLimit(3)
            }
            if let checks = read.shown.lead?.checks, !checks.isEmpty {
              Segments(segments: checks, height: 4)
            }
            if read.presses, context.state.asking != true, let surface = read.surface, let lead = read.shown.lead {
              Presses(activity: context.activityID, surface: surface, lead: lead)
            }
          }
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
