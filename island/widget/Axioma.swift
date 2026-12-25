import ActivityKit
import AppIntents
import SwiftUI
import UIKit
import WidgetKit

// AXIOMA
//
// "I want it to be forever this in terms of layout and spacing and slots and where to put ui"
// "It want it to not budge not change , it will be rhia shape forever"
// "This needs to true for any island"
// "They will all follow the axioma and cant do anything else and that is a feature"
//
// 「[Fable 5.2] The shape of every island is AXIOMAS.md, and this file is that document drawn. It is the one place」
// 「[Fable 5.2] in the island where anything is laid out: the wall (ci/island-wall) refuses a view, a frame, a」
// 「[Fable 5.2] padding or a font anywhere else, and the wall's workflow holds this file's SHA-256, so a change to」
// 「[Fable 5.2] one character of it fails. What an island draws is a Slots, made by slotsOf (IslandWidget.swift),」
// 「[Fable 5.2] and nothing but a Slots is drawn.」
//
// 「[Fable 5.2] Where AXIOMAS.md gives no number, the picture agreed to on 13 December 2026 gives it」
// 「[Fable 5.2] (https://claude.ai/artifact/TDS3arsjjtE3ZrF5Fq1Riy, version 16), fitted to what the iPhone」
// 「[Fable 5.2] Simulator measured (ios-common run 49134066636, 402 points wide): the expanded island is 373 wide」
// 「[Fable 5.2] and at most 160 high, the system cuts what is drawn within 13 points of its edge, the camera is」
// 「[Fable 5.2] its first 37 points from 123 to 249 across, and 8 points are kept between the regions beside the」
// 「[Fable 5.2] camera and the one under it. So slot 1 is 44 high and slots 2, 3 and 4 are 30 each: 13 + 44 + 90 + 13.」

// 「[Fable 5.2] Every length and every size the island is laid out with, in points.」
private enum Law {
  // The expanded island, as the system gives it.
  static let high: CGFloat = 160
  static let inset: CGFloat = 13
  static let kept: CGFloat = 8
  // Slots.
  static let slot: CGFloat = 30
  static let slotOne: CGFloat = 44
  static let lockHigh: CGFloat = 64
  static let under: CGFloat = slot * 3 + inset
  static let beside: CGFloat = high - kept - under
  static let rule: CGFloat = 0.5
  static let ruleInk: Double = 0.6
  // Slots 2, 3 and 4.
  static let symbolAt: CGFloat = 16
  static let textAt: CGFloat = 34
  static let trailing: CGFloat = 24
  static let lockAt: CGFloat = 18
  static let apart: CGFloat = 12
  static let symbol: CGFloat = 8
  static let corner: CGFloat = 2
  static let sparkGap: CGFloat = 8
  static let sparkHigh: CGFloat = 16
  static let sparkLine: CGFloat = 1
  static let hourLine: CGFloat = 0.5
  static let hourInk: Double = 0.45
  static let subslots: CGFloat = 4
  // Slot 1.
  static let markAt: CGFloat = 22
  static let markWide: CGFloat = 16
  static let afterMark: CGFloat = 6
  static let afterCamera: CGFloat = 4
  static let earEnd: CGFloat = 12
  static let between: CGFloat = 2
  static let least: CGFloat = 0.5
  // Text.
  static let textSize: CGFloat = 12
  static let smallSize: CGFloat = 9
  static let pressSize: CGFloat = 15
  static let markSize: CGFloat = 14
  static let minimalMark: CGFloat = 13
  // 「[Opus 5.5] The line under a diff's + and -.」
  static let diffGap: CGFloat = 3
  static let diffLine: CGFloat = 2
  // Slots 2+3+4 as one, and 2+3 as one.
  static let aloneSize: CGFloat = 14
  static let aloneLine: CGFloat = 18
  static let text = Font.system(size: textSize, design: .monospaced)
  static let small = Font.system(size: smallSize, design: .monospaced)
}

// 「[Fable 5.2] What one slot holds: a project's hours, an Error's title and why, or a line.」
enum Said {
  case spark(name: String, hours: [Int], rate: String)
  case error(title: String, why: String, color: Color)
  case line(String)
  case diff(plus: Int, minus: Int)
}

// 「[Fable 5.2] Which option is pressed in which subslot of slot 4: a is 4a, d is 4d, and between is 4b and 4c,」
// 「[Fable 5.2] or the one press across both.」
struct Four {
  var a: Int
  var between: [Int]
  var d: Int?
}

// 「[Fable 5.2] All an island draws. left is 1b and right is 1c. rows are slots 2, 3 and 4 of the expanded island;」
// 「[Opus 5.5] locked is the lock screen's top left: the agent's name, and the activity under it; text is next to」
// 「[Opus 5.5] them, and due is when its time is up.」 「[Fable 5.2] four is what is pressed in slot 4, of the lead.」
struct Slots {
  var markColour: Color
  var tint: Color
  var ground: Color
  var left: [String]
  var right: [String]
  var rows: [Said]
  var locked: [String]
  var text: String
  var due: Double
  var four: Four?
  var choice: Choice?
  var activity: String
  var surface: Surface?
  var lead: Waiting?
  var opens: URL?
}

// 「[Opus 5.5] IslandMark as it is drawn: the system's own symbol where it names one」
// 「[Opus 5.5] (circle.hexagongrid), and as text where it is a character (•). A symbol's」
// 「[Opus 5.5] name drawn as text is its name in letters, wrapped across the island.」
private let markDrawn: Text =
  UIImage(systemName: mark) != nil ? Text(Image(systemName: mark)) : Text(mark)

// "NOT ROWS OF BARS"
// 「[Fable 5.2] The hours as one line, as QNTX draws a sparkline (@teranos/elements, renderSparkline): a stroke a」
// 「[Fable 5.2] point wide through each hour, nothing filled.」
// "Line at zero value should not be rendered"
// 「[Fable 5.2] Between two hours of nothing, nothing is drawn.」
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

// "Never cut text."
// 「[Fable 5.2] A title and its why on one line, the why at the right; where both do not fit whole, the title」
// 「[Fable 5.2] alone; where it does not fit whole, the title smaller on as many lines as it takes.」
private struct TitleWhy: View {
  let title: String
  let why: String
  let color: Color

  var body: some View {
    ViewThatFits(in: .horizontal) {
      HStack(spacing: Law.apart) {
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

// "instead you could show +- diff, that tell's me more than how many checks passed."
// 「[Opus 5.5] A diff: its + at the left and its - at the right, over one line split as the two are.」
private struct DiffSplit: View {
  let plus: Int
  let minus: Int

  var body: some View {
    VStack(spacing: Law.diffGap) {
      HStack(spacing: 0) {
        Text(verbatim: "+\(plus)").foregroundColor(diffGreen).fixedSize()
        Spacer(minLength: 0)
        Text(verbatim: "\u{2212}\(minus)").foregroundColor(armedRed).fixedSize()
      }
      GeometryReader { room in
        // 「[Opus 5.5] Where one of the two is none, the line is the other's whole.」
        let gap = plus > 0 && minus > 0 ? Law.diffLine : 0
        let share = CGFloat(plus) / CGFloat(max(plus + minus, 1))
        HStack(spacing: gap) {
          if plus > 0 { Capsule().fill(diffGreen).frame(width: (room.size.width - gap) * share) }
          if minus > 0 { Capsule().fill(armedRed) }
        }
      }
      .frame(height: Law.diffLine)
    }
    .accessibilityElement(children: .ignore)
    .accessibilityLabel("\(plus) lines added, \(minus) removed")
  }
}

// 「[Fable 5.2] What a slot holds, drawn: nothing where it holds nothing.」
private struct SaidDrawn: View {
  let said: Said?
  let slots: Slots

  var body: some View {
    switch said {
    case .spark(let name, let hours, let rate)?:
      HStack(alignment: .center, spacing: Law.sparkGap) {
        Text(name).foregroundColor(.white).fixedSize()
        ZStack {
          HourLines(count: hours.count).stroke(onDarkTertiary.opacity(Law.hourInk), lineWidth: Law.hourLine)
          SparkLine(hours: hours).stroke(slots.tint, style: StrokeStyle(lineWidth: Law.sparkLine, lineJoin: .round))
        }
        .frame(maxWidth: .infinity).frame(height: Law.sparkHigh)
        Text(rate).foregroundColor(.white).fixedSize()
      }
      .accessibilityElement(children: .ignore)
      .accessibilityLabel("\(name) \(rate)")
    case .error(let title, let why, let color)?:
      TitleWhy(title: title, why: why, color: color)
    case .line(let line)?:
      TitleWhy(title: line, why: "", color: .white)
    case .diff(let plus, let minus)?:
      DiffSplit(plus: plus, minus: minus)
    case nil:
      Color.clear
    }
  }
}

// "i think ios-common island needs another configuration which is slots 2+3+4 combined, for display of just text"
// "too much space at the bottom, what if you made the text slightly larger so the top and bottom have the same size gap"
// "ok, this one is _locked in_ as another possible configuration of the island."
// 「[Opus 5.5] What stands, where it is just text: nothing pressed, and every slot a line. Nil where it is not.」
private func justText(_ said: [Said], four: Four?) -> String? {
  guard four == nil, !said.isEmpty else { return nil }
  var lines: [String] = []
  for one in said {
    guard case .line(let line) = one else { return nil }
    lines.append(line)
  }
  return lines.joined(separator: "\n")
}

// 「[Opus 5.5] Just text, as one block in the slots it takes as one, the same gap above it and under it.」
// 「[Opus 5.5] Lines are aloneLine apart; where the block does not fit whole, it is drawn smaller, never cut.」
private struct TextAlone: View {
  let text: String

  private func drawn(_ size: CGFloat) -> some View {
    let natural = UIFont.monospacedSystemFont(ofSize: size, weight: .regular).lineHeight
    return Text(text).font(.system(size: size, design: .monospaced)).foregroundColor(.white)
      .lineSpacing(Law.aloneLine * size / Law.aloneSize - natural)
      .fixedSize(horizontal: false, vertical: true)
      .frame(maxWidth: .infinity, alignment: .leading)
  }

  var body: some View {
    ViewThatFits(in: .vertical) {
      drawn(Law.aloneSize)
      drawn(Law.textSize)
      drawn(Law.smallSize)
    }
  }
}

// 「[Fable 5.2] The thin line over a slot, from edge to edge.」
private struct SlotRule: View {
  var body: some View { Rectangle().fill(onDarkTertiary.opacity(Law.ruleInk)).frame(height: Law.rule) }
}

// "Slot 2 and 3 each optionally have a symbol, left side, space between left edge and content right of symbol
// need to be equal."
// 「[Fable 5.2] Slot 2 or 3 of the expanded island: the row's symbol where it has one, and what it holds at the same」
// 「[Fable 5.2] place with or without one. A project's hours have a symbol.」
private struct SlotRow: View {
  let said: Said?
  let slots: Slots

  private var symbol: Bool { if case .spark? = said { return true } else { return false } }

  var body: some View {
    HStack(spacing: 0) {
      ZStack(alignment: .leading) {
        Color.clear
        if symbol {
          RoundedRectangle(cornerRadius: Law.corner).fill(slots.tint).frame(width: Law.symbol, height: Law.symbol)
        }
      }
      .frame(width: Law.textAt - Law.symbolAt)
      SaidDrawn(said: said, slots: slots)
    }
    .font(Law.text)
    .padding(.leading, Law.inset + Law.symbolAt).padding(.trailing, Law.inset + Law.trailing)
    .frame(maxWidth: .infinity).frame(height: Law.slot)
    .overlay(alignment: .top) { SlotRule() }
  }
}

// "If any piece of space taking UI goes in, it goes into predefined areas in slot 4, otherwise slot 4 behaves
// like slot 2 and 3 except for having a symbol."
// "4a - to approve, to acknowledge, to be positive"
// "4b - to edit, to change, to modify, to encode up positively"
// "4c - to delay, to stall, to get it out of the way, to encode down"
// "4d - to deny, reject, cancel, to be negative"
// "Configuration is always one of: / 4a, three unfilled / 4a, two unfilled, and 4d /"
// "4a, 4b+4c as one button, and then 4d / 4a, 4b, 4c, 4d"
// "Unfilled means not filled with UI; it could be text or other content."
// 「[Fable 5.2] Slot 4: four areas of one width. A press takes one, or 4b and 4c together; the areas not pressed」
// 「[Fable 5.2] hold what the slot says. What means no is drawn red.」
@available(iOS 17.2, *)
private struct SlotFour: View {
  let slots: Slots
  let said: Said?

  private func press(_ at: Int, wide: CGFloat) -> some View {
    Group {
      if let surface = slots.surface, let lead = slots.lead, lead.options.indices.contains(at) {
        let option = lead.options[at]
        Button(intent: PressWaits(activity: slots.activity, option: at, asks: asksOf(surface, lead, at))) {
          // A press is the system's own mark and no word: the word is what is read out for it.
          Image(systemName: markOf(option))
            .font(.system(size: Law.pressSize, weight: .semibold))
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
    SaidDrawn(said: said, slots: slots)
      .padding(.leading, leading).padding(.trailing, trailing)
      .frame(width: wide, height: Law.slot)
  }

  private var edge: some View {
    Rectangle().fill(onDarkTertiary.opacity(Law.ruleInk)).frame(width: Law.rule, height: Law.slot)
  }

  var body: some View {
    GeometryReader { room in
      let sub = room.size.width / Law.subslots
      HStack(spacing: 0) {
        if let four = slots.four {
          press(four.a, wide: sub).overlay(alignment: .trailing) { edge }
          if four.between.count > 1 {
            press(four.between[0], wide: sub).overlay(alignment: .trailing) { edge }
            press(four.between[1], wide: sub)
          } else if let both = four.between.first {
            press(both, wide: sub + sub)
          } else if four.d == nil {
            unfilled(wide: sub + sub + sub, leading: Law.apart, trailing: Law.trailing)
          } else {
            unfilled(wide: sub + sub, leading: Law.apart, trailing: Law.apart)
          }
          if let d = four.d { press(d, wide: sub).overlay(alignment: .leading) { edge } }
        } else {
          unfilled(wide: room.size.width, leading: Law.textAt, trailing: Law.trailing)
        }
      }
    }
    .font(Law.text)
    .padding(.horizontal, Law.inset)
    .frame(maxWidth: .infinity).frame(height: Law.slot)
    .overlay(alignment: .top) { SlotRule() }
  }
}

// "Up to four slots when expanded." / "Slots 2, 3, 4 have equal row height."
// 「[Fable 5.2] Slots 2, 3 and 4 of the expanded island, always the three, and under them the edge the system cuts.」
@available(iOS 17.2, *)
private struct ExpandedSlots: View {
  let slots: Slots

  var body: some View {
    if let text = justText(slots.rows, four: slots.four) {
      // 「[Opus 5.5] As the picture locked in draws it: from 34 to 11 short of the island's edge, the same gap from」
      // 「[Opus 5.5] the line over it to the text as from the text to the island's edge.」
      TextAlone(text: text)
        .padding(.leading, Law.textAt).padding(.trailing, Law.trailing - Law.inset)
        .frame(maxWidth: .infinity).frame(height: Law.under)
        .overlay(alignment: .top) { SlotRule() }
    } else if let choice = slots.choice {
      // "slots 2+3 combined, icm the slot 4a slot 4d setup."
      VStack(spacing: 0) {
        TextAlone(text: choice.twoThree)
          .padding(.leading, Law.textAt).padding(.trailing, Law.trailing - Law.inset)
          .frame(maxWidth: .infinity).frame(height: Law.slot * 2)
          .overlay(alignment: .top) { SlotRule() }
        SlotFour(slots: slots, said: .diff(plus: choice.plus, minus: choice.minus))
      }
      .frame(height: Law.under, alignment: .top)
    } else {
      slotted
    }
  }

  private var slotted: some View {
    VStack(spacing: 0) {
      SlotRow(said: slots.rows.first, slots: slots)
      SlotRow(said: slots.rows.dropFirst().first, slots: slots)
      SlotFour(slots: slots, said: slots.rows.dropFirst().dropFirst().first)
    }
    .frame(height: Law.under, alignment: .top)
  }
}

// "1b left ear - two short lines of text right from Symbol"
// "1c right ear - three short lines of text right aligned, same text size as 1b"
// 「[Fable 5.2] Short lines of slot 1, on one side of the camera, the first white. A line longer than its ear is」
// 「[Fable 5.2] drawn smaller, never cut; the node's test holds its lines to what fits (QNTX」
// 「[Fable 5.2] server/phones_sentry_test.go).」
private struct SlotOneLines: View {
  let lines: [String]

  var body: some View {
    ForEach(Array(lines.enumerated()), id: \.offset) { at, line in
      Text(line).foregroundColor(at == 0 ? .white : onDarkSecondary)
        .lineLimit(1).minimumScaleFactor(Law.least)
    }
  }
}

// 「[Fable 5.2] One side of slot 1: as high as slot 1, from the edge the system cuts down to the line over slot 2,」
// 「[Fable 5.2] through the points the system keeps under the camera.」
private struct SlotOneSide<Held: View>: View {
  let alignment: Alignment
  @ViewBuilder let held: Held

  var body: some View {
    held
      .font(Law.small)
      .frame(maxWidth: .infinity, alignment: alignment)
      .frame(height: Law.slotOne)
      .padding(.top, Law.inset)
      .frame(height: Law.beside, alignment: .top)
  }
}

// "1a Symbol - left corner"
// 「[Fable 5.2] Slot 1 left of the camera: 1a, the mark, then 1b, its two lines.」
private struct SlotOneLeft: View {
  let slots: Slots

  var body: some View {
    SlotOneSide(alignment: .leading) {
      HStack(alignment: .center, spacing: Law.afterMark) {
        markDrawn.font(.system(size: Law.markSize, design: .monospaced)).foregroundColor(slots.markColour)
          .lineLimit(1).minimumScaleFactor(Law.least).frame(width: Law.markWide)
        VStack(alignment: .leading, spacing: Law.between) {
          SlotOneLines(lines: Array(slots.left.prefix(2)))
        }
      }
      .padding(.leading, Law.inset + Law.markAt)
    }
  }
}

// 「[Fable 5.2] Slot 1 right of the camera: 1c, its three lines, right aligned.」
private struct SlotOneRight: View {
  let slots: Slots

  var body: some View {
    SlotOneSide(alignment: .trailing) {
      VStack(alignment: .trailing, spacing: Law.between) {
        SlotOneLines(lines: Array(slots.right.prefix(3)))
      }
      .padding(.leading, Law.afterCamera).padding(.trailing, Law.inset + Law.earEnd)
    }
  }
}

// "topleft agent name" "under it activity" "and next the text" "and time top right small"
// "it does and its fine"
// 「[Opus 5.5] The lock screen of every island, as soft-locked (Design canvas "Lock screen: agent name and question"):」
// 「[Opus 5.5] the question shows while locked. The system does not say whether the phone is locked.」
@available(iOS 17.2, *)
private struct LockSlots: View {
  let slots: Slots

  var body: some View {
    HStack(spacing: Law.apart) {
      VStack(alignment: .leading, spacing: Law.between) {
        if let name = slots.locked.first {
          Text(name).font(Law.text).foregroundColor(.white)
        }
        ForEach(Array(slots.locked.dropFirst().prefix(1)), id: \.self) { activity in
          Text(activity).font(Law.small).foregroundColor(onDarkSecondary)
        }
      }
      .lineLimit(1).minimumScaleFactor(Law.least)
      if !slots.text.isEmpty {
        Rectangle().fill(Color.white.opacity(Law.ruleInk)).frame(width: Law.rule).padding(.vertical, Law.apart)
        Text(slots.text).font(Law.text).foregroundColor(.white)
          .lineLimit(2).minimumScaleFactor(Law.least)
          .frame(maxWidth: .infinity, alignment: .leading)
      } else {
        Spacer(minLength: 0)
      }
    }
    .padding(.horizontal, Law.lockAt)
    .frame(maxWidth: .infinity).frame(height: Law.lockHigh)
    .overlay(alignment: .topTrailing) {
      if slots.due > 0 {
        LockTime(due: Date(timeIntervalSince1970: slots.due)).padding(.top, Law.kept).padding(.trailing, Law.lockAt)
      }
    }
  }
}

// 「[Opus 5.5] The time left, counted down by the system itself, as the island is not drawn again each second.」
private struct LockTime: View {
  let due: Date

  var body: some View {
    (Text(timerInterval: Date()...max(due, Date()), countsDown: true, showsHours: false) + Text(" left"))
      .font(Law.small).foregroundColor(onDarkSecondary).monospacedDigit().lineLimit(1)
      .multilineTextAlignment(.trailing).frame(maxWidth: .infinity, alignment: .trailing)
  }
}

// "its not like i dont want glass"
// 「[Opus 5.5] The glass is the system's, where the phone has it (iOS 26): the lock screen paints nothing behind slot 1,」
// 「[Opus 5.5] and the system's glass shows through. A glassEffect of our own over slot 1 drew it empty (Island drawn,」
// 「[Opus 5.5] lock-text and lock-choice, iOS 27.2). Its ground before iOS 26.」
func lockGround(_ slots: Slots) -> Color {
  if #available(iOS 26.0, *) { return .clear }
  return slots.ground
}

// "It can just be a widget of the same like shape, form, structure."
// "the one row doesn't need to be that big" / "It could all be one row."
// 「[Opus 5.6] The four slots on the Home Screen, as big as the widget is: slot 1 is one row, and slots 2, 3 and 4」
// 「[Opus 5.6] have equal row height in what is left. Nothing of it is the island's: that is drawn as it was.」
private enum Home {
  static let one: CGFloat = 32
  static let side: CGFloat = 16
  static let mark: CGFloat = 12
  static let text: CGFloat = 18
}

private struct HomeOne: View {
  let slots: Slots
  let narrow: Bool

  var body: some View {
    HStack(spacing: 0) {
      markDrawn.font(.system(size: Home.mark, design: .monospaced)).foregroundColor(slots.markColour)
        .frame(width: Home.text, alignment: .leading)
      HStack(spacing: Law.symbol) {
        ForEach(Array(slots.left.prefix(narrow ? 1 : 2).enumerated()), id: \.offset) { at, said in
          Text(said).foregroundColor(at == 0 ? .white : onDarkSecondary)
        }
        Spacer(minLength: 0)
        ForEach(Array(slots.right.prefix(narrow ? 0 : 1).enumerated()), id: \.offset) { _, said in
          Text(said).foregroundColor(onDarkSecondary)
        }
      }
      .lineLimit(1).minimumScaleFactor(Law.least)
    }
    .font(Law.text).padding(.horizontal, Home.side).frame(height: Home.one)
  }
}

// "one, two, three, four. And then we get four more for the large one. And however many more for the other one."
// 「[Opus 5.6] How many slots a size has under slot 1, and in how many columns. Small is narrow: a row there is a」
// 「[Opus 5.6] name and a number.」
struct HomeSize {
  var rows: Int
  var columns = 1
  var narrow = false
  var slots: Int { rows * columns }

  static let small = HomeSize(rows: 3, narrow: true)
  static let medium = HomeSize(rows: 3)
  static let large = HomeSize(rows: 7)
  static let extraLarge = HomeSize(rows: 7, columns: 2)
}

private struct HomeRow: View {
  let said: Said?
  let slots: Slots
  let narrow: Bool

  var body: some View {
    HStack(spacing: 0) {
      if narrow, case .spark(let name, _, let rate)? = said {
        Text(name).foregroundColor(.white)
        Spacer(minLength: Law.symbol)
        Text(rate).foregroundColor(.white)
      } else {
        if !narrow {
          ZStack(alignment: .leading) {
            Color.clear
            if case .spark? = said {
              RoundedRectangle(cornerRadius: Law.corner).fill(slots.tint).frame(width: Law.symbol, height: Law.symbol)
            }
          }
          .frame(width: Home.text)
        }
        SaidDrawn(said: said, slots: slots)
      }
    }
    .font(Law.text).lineLimit(1).padding(.horizontal, Home.side)
    .frame(maxWidth: .infinity, maxHeight: .infinity)
    .overlay(alignment: .top) { SlotRule() }
  }
}

@available(iOS 17.2, *)
struct HomeSlots: View {
  let slots: Slots
  let size: HomeSize

  var body: some View {
    VStack(spacing: 0) {
      HomeOne(slots: slots, narrow: size.narrow)
      HStack(spacing: 0) {
        ForEach(0..<size.columns, id: \.self) { column in
          VStack(spacing: 0) {
            ForEach(0..<size.rows, id: \.self) { row in
              let at = column * size.rows + row
              HomeRow(said: slots.rows.indices.contains(at) ? slots.rows[at] : nil, slots: slots, narrow: size.narrow)
            }
          }
        }
      }
    }
  }
}

// "I think we should just put like one little piece of information in there, no logo."
// 「[Opus 5.6] The lock screen's sizes: circular holds the count alone, inline how long it lasts, and rectangular」
// 「[Opus 5.6] slot 1 and nothing else.」
@available(iOS 17.2, *)
struct LockOne: View {
  let slots: Slots
  let family: WidgetFamily

  private var count: String { slots.left.dropFirst().first?.split(separator: "/").first.map(String.init) ?? "" }

  var body: some View {
    switch family {
    case .accessoryCircular:
      ZStack {
        AccessoryWidgetBackground()
        Text(count).font(.system(.title3, design: .monospaced)).lineLimit(1).minimumScaleFactor(Law.least)
      }
    case .accessoryInline:
      Text((slots.left.prefix(1) + slots.right).joined(separator: " "))
    default:
      VStack(alignment: .leading, spacing: Law.between) {
        ForEach(Array((slots.left + slots.right).enumerated()), id: \.offset) { _, said in Text(said) }
      }
      .font(Law.text).lineLimit(1).minimumScaleFactor(Law.least)
      .frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

// 「[Fable 5.2] Every island: the lock screen, the expanded island, the compact island and the smallest, each」
// 「[Fable 5.2] of one Slots.」 「[Opus 5.5] The compact island is 1a, the mark, and the start's word; the smallest is 1a.」
@available(iOS 17.2, *)
struct WaitsLiveActivity: Widget {
  var body: some WidgetConfiguration {
    ActivityConfiguration(for: WaitsAttributes.self) { context in
      let slots = slotsOf(context.state, context.attributes, activity: context.activityID, stale: context.isStale)
      LockSlots(slots: slots)
        .activityBackgroundTint(lockGround(slots))
        .activitySystemActionForegroundColor(onDark)
        .widgetURL(slots.opens)
    } dynamicIsland: { context in
      let slots = slotsOf(context.state, context.attributes, activity: context.activityID, stale: context.isStale)
      return DynamicIsland {
        DynamicIslandExpandedRegion(.leading) {
          SlotOneLeft(slots: slots)
        }
        DynamicIslandExpandedRegion(.trailing) {
          SlotOneRight(slots: slots)
        }
        DynamicIslandExpandedRegion(.bottom) {
          ExpandedSlots(slots: slots)
        }
      } compactLeading: {
        markDrawn.font(.system(size: Law.markSize, design: .monospaced)).foregroundColor(slots.markColour)
      } compactTrailing: {
        // 「[Opus 5.5] The start's word, where the start gave one.」
        TheWord(word: context.attributes.word)
      } minimal: {
        markDrawn.font(.system(size: Law.minimalMark, design: .monospaced)).foregroundColor(slots.markColour)
      }
      .contentMargins(.all, 0, for: .expanded)
      .widgetURL(slots.opens)
    }
  }
}

// "no text in it"
// 「[Opus 5.5] Where the Dynamic Island is limited in width, the trailing side is left empty and the system hides it;」
// 「[Opus 5.5] that is known from iOS 27. Below the island's Widget, so the Mac drawing (ci/island-fast) does not take it.」
private struct TheWord: View {
  let word: String?
  var body: some View {
    if #available(iOS 27.0, *) {
      TheWordUnlessLimited(word: word)
    } else {
      Text(word ?? "").font(Law.small).foregroundColor(.white).lineLimit(1).minimumScaleFactor(Law.least)
    }
  }
}

@available(iOS 27.0, *)
private struct TheWordUnlessLimited: View {
  @Environment(\.isDynamicIslandLimitedInWidth) private var limited
  let word: String?
  var body: some View {
    if !limited {
      Text(word ?? "").font(Law.small).foregroundColor(.white).lineLimit(1).minimumScaleFactor(Law.least)
    }
  }
}

// 「[Opus 5.6] Sentry's usage on the Home Screen, for a glance: always there, and it alerts of nothing.」
@available(iOS 17.2, *)
struct UsageWidget: Widget {
  var body: some WidgetConfiguration {
    StaticConfiguration(kind: "usage", provider: UsageProvider()) { entry in
      UsageDrawn(entry: entry)
    }
    .configurationDisplayName("Sentry Usage")
    .description("What Sentry took, and whether it lasts")
    .supportedFamilies([
      .systemSmall, .systemMedium, .systemLarge, .systemExtraLarge,
      .accessoryCircular, .accessoryRectangular, .accessoryInline,
    ])
    .contentMarginsDisabled()
  }
}

// "Every single one of them"
// 「[Opus 5.6] Every size an iPhone and an iPad have, each at whatever height and width the device gives it.」
@available(iOS 17.2, *)
private struct UsageDrawn: View {
  @Environment(\.widgetFamily) private var family
  let entry: UsageEntry

  private var size: HomeSize? {
    switch family {
    case .systemSmall: return .small
    case .systemMedium: return .medium
    case .systemLarge: return .large
    case .systemExtraLarge: return .extraLarge
    default: return nil
    }
  }

  var body: some View {
    let slots = slotsOf(entry.read, old: entry.old, room: size?.slots ?? 0)
    Group {
      if let size { HomeSlots(slots: slots, size: size) } else { LockOne(slots: slots, family: family) }
    }
    .widgetURL(slots.opens)
    .containerBackground(size == nil ? Color.clear : slots.ground, for: .widget)
  }
}
