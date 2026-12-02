import ActivityKit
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
@available(iOS 17.2, *)
private func errorURL(_ state: WaitsAttributes.ContentState) -> URL? {
  guard let failure = state.failure else { return nil }
  let app = Bundle(url: Bundle.main.bundleURL.deletingLastPathComponent().deletingLastPathComponent())
  let types = app?.object(forInfoDictionaryKey: "CFBundleURLTypes") as? [[String: Any]]
  guard let scheme = types?.first.flatMap({ ($0["CFBundleURLSchemes"] as? [String])?.first }) else {
    Island.failed(
      "a press's Error cannot be opened in the app", "the app's Info.plist names no URL scheme", region: "draw")
    return nil
  }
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
// 「[Opus 5.5] The colours QNTX-Web draws an Error in (css/tokens.css --sacred-*), which are sacred-error's render's」
// 「[Opus 5.5] (src/element.ts SHEET, RIBBON): ground, border, the label, the why and the trace, and a ribbon each severity.」
private let sacredGround = Color(red: 0x2a / 255, green: 0x0c / 255, blue: 0x0c / 255)
private let sacredBorder = Color(red: 0x4a / 255, green: 0x14 / 255, blue: 0x14 / 255)
private let sacredLabel = Color(red: 0x88 / 255, green: 0x88 / 255, blue: 0x88 / 255)
private let sacredWhy = Color(red: 0xdd / 255, green: 0xdd / 255, blue: 0xdd / 255)
private let sacredTrace = Color(red: 0xaa / 255, green: 0xaa / 255, blue: 0xaa / 255)

private func ribbonOf(_ severity: String) -> Color {
  switch severity {
  case "info": return Color(red: 0x88 / 255, green: 0x88 / 255, blue: 0xff / 255)
  case "warn": return Color(red: 0xff / 255, green: 0xcc / 255, blue: 0x66 / 255)
  case "panic": return Color(red: 0xff / 255, green: 0x00 / 255, blue: 0xff / 255)
  default: return Color(red: 0xff / 255, green: 0x66 / 255, blue: 0x66 / 255)
  }
}

// 「[Opus 5.5] The block the render draws: monospace 12, a line and a half, 8 by 10 inside, a 3-wide ribbon on」
// 「[Opus 5.5] the left in the severity's colour. Its rows, as it lays them, each to the line a Live Activity has.」
private struct SacredBlock: View {
  let kept: Kept
  let room: Int

  private func row(_ label: String, _ text: String, _ color: Color) -> some View {
    (Text(label).foregroundColor(sacredLabel) + Text(text).foregroundColor(color)).lineLimit(1)
  }

  var body: some View {
    let ribbon = ribbonOf(kept.severity)
    let trace = traceIn(kept, room: room)
    VStack(alignment: .leading, spacing: 0) {
      row("error: ", kept.title, ribbon)
      row("why:   ", kept.why, sacredWhy)
      if !kept.place.isEmpty { row("where: ", kept.place, sacredWhy) }
      if !kept.location.isEmpty { row("at:    ", kept.location, sacredWhy) }
      if !kept.trace.isEmpty {
        Text("trace:").foregroundColor(sacredLabel)
        if trace.above > 0 { Text("…").foregroundColor(sacredTrace).padding(.leading, 18) }
        ForEach(Array(trace.shown.enumerated()), id: \.offset) { _, step in
          Text(step).foregroundColor(sacredTrace).lineLimit(1).padding(.leading, 18)
        }
      }
    }
    .font(.system(size: 12, design: .monospaced))
    .lineSpacing(6)
    .padding(.vertical, 8)
    .padding(.horizontal, 10)
    .frame(maxWidth: .infinity, alignment: .leading)
    .background(sacredGround)
    .overlay(Rectangle().stroke(sacredBorder, lineWidth: 1))
    .overlay(alignment: .leading) { Rectangle().fill(ribbon).frame(width: 3) }
    .accessibilityElement(children: .combine)
  }
}

// "immediate feedback on the activity itself on press"
// "and outcome communicated directly"
// 「[Opus 5.5] A press asked and a press done, drawn as the Error is drawn: the same block, its own ribbon,」
// 「[Opus 5.5] so the three ways a press goes read as one family: pending, done, not done.」
private let pendingRibbon = Color(red: 0xff / 255, green: 0xcc / 255, blue: 0x66 / 255)
private let doneRibbon = Color(red: 0x66 / 255, green: 0xcc / 255, blue: 0x66 / 255)

private struct OutcomeBlock: View {
  let label: String
  let text: String
  let ribbon: Color

  var body: some View {
    (Text(label).foregroundColor(sacredLabel) + Text(text).foregroundColor(ribbon))
      .lineLimit(2)
      .font(.system(size: 13, design: .monospaced))
      .padding(.vertical, 8)
      .padding(.horizontal, 10)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(Color.white.opacity(0.06))
      .overlay(alignment: .leading) { Rectangle().fill(ribbon).frame(width: 3) }
      .accessibilityElement(children: .combine)
  }
}

/// 「[Opus 5.5] What a press has become, if anything: not done, asked, or done.」
@available(iOS 17.2, *)
@ViewBuilder
private func outcome(_ state: WaitsAttributes.ContentState, room: Int) -> some View {
  if let kept = keptOf(state.failure) {
    SacredBlock(kept: kept, room: room)
  } else if state.asking == true {
    OutcomeBlock(label: "pending: ", text: state.told ?? "asked", ribbon: pendingRibbon)
  } else if state.done == true {
    OutcomeBlock(label: "done:    ", text: state.told ?? "done", ribbon: doneRibbon)
  }
}

@available(iOS 17.2, *)
private func pressed(_ state: WaitsAttributes.ContentState) -> Bool {
  state.failure != nil || state.asking == true || state.done == true
}

// 「[Opus 5.5] The mark in the kept Error's colour, so even the smallest island says it.」
@available(iOS 17.2, *)
private func markColor(_ state: WaitsAttributes.ContentState) -> Color {
  keptOf(state.failure).map { ribbonOf($0.severity) } ?? accent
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
        HStack {
          (markDrawn + Text(" \(name) · \(context.attributes.kind)")).font(mono).foregroundColor(onDarkTertiary)
          Spacer()
          TimeLeft(due: read.shown.due, size: 13)
        }
        if pressed(context.state) {
          outcome(context.state, room: 2)
        } else {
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
        // 「[Opus 5.5] Asked, or not done: no presses. Not done, the Error is the press: a tap opens it in the app.」
        if read.presses, !pressed(context.state) || context.state.done == true, let surface = read.surface,
          let lead = read.shown.lead
        {
          Presses(activity: context.activityID, surface: surface, lead: lead)
        }
      }
      .padding(16)
      // 「[Opus 5.5] Dimmed by the system the moment a press is tapped, before the app is even asked.」
      .invalidatableContent()
      .activityBackgroundTint(keptOf(context.state.failure) == nil ? surface : sacredGround)
      .activitySystemActionForegroundColor(onDark)
      .widgetURL(errorURL(context.state))
    } dynamicIsland: { context in
      let read = Read(context.state, title: context.attributes.title)
      return DynamicIsland {
        DynamicIslandExpandedRegion(.leading) {
          markDrawn.font(.system(size: 16, design: .monospaced)).foregroundColor(markColor(context.state))
        }
        DynamicIslandExpandedRegion(.trailing) {
          TimeLeft(due: read.shown.due, size: 15)
        }
        DynamicIslandExpandedRegion(.center) {
          Text(read.headline)
            .font(.system(size: 15, weight: .semibold)).foregroundColor(.white).lineLimit(1)
        }
        DynamicIslandExpandedRegion(.bottom) {
          VStack(alignment: .leading, spacing: 8) {
            if pressed(context.state) {
              outcome(context.state, room: 1)
            } else if !read.preview.isEmpty {
              Text(read.preview).font(.system(size: 13)).foregroundColor(onDarkSecondary).lineLimit(3)
            }
            if let checks = read.shown.lead?.checks, !checks.isEmpty {
              Segments(segments: checks, height: 4)
            }
            if read.presses, !pressed(context.state) || context.state.done == true, let surface = read.surface,
              let lead = read.shown.lead
            {
              Presses(activity: context.activityID, surface: surface, lead: lead)
            }
          }
          .invalidatableContent()
        }
      } compactLeading: {
        markDrawn.font(.system(size: 14, design: .monospaced)).foregroundColor(markColor(context.state))
      } compactTrailing: {
        // Hours, minutes and seconds in the compact island: drawn whole, and smaller where it would be cut.
        TimeLeft(due: dueOf(context.state), size: 13)
          .lineLimit(1)
          .minimumScaleFactor(0.75)
          .frame(maxWidth: 64)
      } minimal: {
        markDrawn.font(.system(size: 13, design: .monospaced)).foregroundColor(markColor(context.state))
      }
      .widgetURL(errorURL(context.state))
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
