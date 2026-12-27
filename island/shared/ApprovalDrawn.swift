import AppIntents
import SwiftUI

// "this is a new island configuration, so it belongs there"
// "like at least 97%"
// 「[Opus 5.6] An approval, as AXIOMAS.md has it and as the picture agreed to draws it (ci/island-draw/agreed/approval.png):」
// 「[Opus 5.6] the widget draws it on the island, and the app over itself while it is in front. Held to the character, as」
// 「[Opus 5.6] Axioma.swift is (ci/island-wall.nix).」

private enum Law {
  static let high: CGFloat = 160
  static let camera: CGFloat = 137
  static let period: CGFloat = 14
  static let ink = Color(red: 1, green: 0xc4 / 255, blue: 0)
  static let ground = Color(white: 0x16 / 255)
  static let green = Color(red: 0x1b / 255, green: 0x7f / 255, blue: 0x38 / 255)
  static let red = Color(red: 0xcc / 255, green: 0x2f / 255, blue: 0x26 / 255)
  static let rule = Color(red: 0x86 / 255, green: 0x87 / 255, blue: 0x87 / 255).opacity(0.6)
  static let slide = Animation.timingCurve(0.3, 0, 0.1, 1, duration: 0.35)
  static let fade = Animation.timingCurve(0.25, 0.1, 0.25, 1, duration: 0.35)
  static let shrink = Animation.timingCurve(0.3, 0, 0.1, 1, duration: 0.45)
}

let approvalInk = Law.ink
/// 「[Opus 5.6] How high the island is beside the camera, and under it.」
let approvalBeside: CGFloat = 57
let approvalUnder: CGFloat = Law.high - approvalBeside

private func mono(_ words: String, _ size: CGFloat) -> Text {
  Text(words).font(.system(size: size, design: .monospaced)).foregroundColor(.white)
}

// "i was feeling more like construction vibes"
// 「[Opus 5.6] The stripes right of the middle and above it; the other three quarters are its mirror images.」
private struct Quarter: Shape {
  func path(in r: CGRect) -> Path {
    let apart = Law.period * CGFloat(2).squareRoot()
    var all = Path()
    var x: CGFloat = 0
    while x < r.width + r.height {
      all.move(to: CGPoint(x: x, y: 0))
      all.addLine(to: CGPoint(x: x + apart / 2, y: 0))
      all.addLine(to: CGPoint(x: x + apart / 2 - r.height, y: r.height))
      all.addLine(to: CGPoint(x: x - r.height, y: r.height))
      all.closeSubpath()
      x += apart
    }
    return all
  }
}

private struct Stripes: View {
  private func quarter(_ x: CGFloat, _ y: CGFloat) -> some View {
    Quarter().fill(Law.ink).clipped().scaleEffect(x: x, y: y)
  }

  var body: some View {
    VStack(spacing: 0) {
      HStack(spacing: 0) { quarter(-1, 1); quarter(1, 1) }
      HStack(spacing: 0) { quarter(-1, -1); quarter(1, -1) }
    }
    .background(Law.ground)
  }
}

// "you know A would be better if the Tape went around it from the top as well, are you hearing me?"
// 「[Opus 5.6] One line round the whole island, closed, dipping under the camera.」
private struct Round: Shape {
  func path(in r: CGRect) -> Path {
    let from = r.midX - Law.camera / 2, to = r.midX + Law.camera / 2
    let corners: [(x: CGFloat, y: CGFloat, radius: CGFloat)] = [
      (from, 16, 5), (from, 42.5, 8), (to, 42.5, 8), (to, 16, 5),
      (r.width - 16, 16, 28), (r.width - 16, r.height - 16, 28), (16, r.height - 16, 28), (16, 16, 28),
    ]
    var line = Path()
    line.move(to: CGPoint(x: 70, y: 16))
    for (at, corner) in corners.enumerated() {
      let next = corners[(at + 1) % corners.count]
      line.addArc(
        tangent1End: CGPoint(x: corner.x, y: corner.y), tangent2End: CGPoint(x: next.x, y: next.y), radius: corner.radius)
    }
    line.closeSubpath()
    return line.strokedPath(StrokeStyle(lineWidth: 6))
  }
}

// "No, hate the purple and gaps"
// 「[Opus 5.6] The part of the whole tape from x and y on: each part of the island draws its own, so they meet.」
private struct Tape: View {
  let stands: Approves.Stands?
  let wide: CGFloat
  let x: CGFloat
  let y: CGFloat
  let width: CGFloat
  let height: CGFloat

  private var gone: Bool { stands == .sending || stands == .received }

  var body: some View {
    Stripes().clipShape(Round()).frame(width: wide, height: Law.high)
      .offset(x: -x, y: -y)
      .frame(width: width, height: height, alignment: .topLeading)
      .clipped()
      .opacity(gone ? 0 : 1)
      .animation(Law.fade, value: gone)
      .allowsHitTesting(false)
      .accessibilityHidden(true)
  }
}

private struct Check: Shape {
  func path(in r: CGRect) -> Path {
    var line = Path()
    line.move(to: CGPoint(x: 0, y: 6))
    line.addLine(to: CGPoint(x: 4.5, y: 11))
    line.addLine(to: CGPoint(x: 13, y: 0))
    return line
  }
}

private struct Yes: Shape {
  func path(in r: CGRect) -> Path {
    var line = Path()
    line.move(to: CGPoint(x: 2.5, y: 8.5))
    line.addLine(to: CGPoint(x: 7, y: 13.5))
    line.addLine(to: CGPoint(x: 16, y: 2.5))
    return line
  }
}

private struct No: Shape {
  func path(in r: CGRect) -> Path {
    var line = Path(ellipseIn: CGRect(x: 1.5, y: 1.5, width: 13, height: 13))
    line.move(to: CGPoint(x: 3.5, y: 3.5))
    line.addLine(to: CGPoint(x: 12.5, y: 12.5))
    return line
  }
}

// "and the checkmark should not be hidden in another piece of ui if you get me"
/// 「[Opus 5.6] Left of the camera: 1a, the check, and 1b, the caller's word.」
struct ApprovalLeft: View {
  let approval: Approves
  let wide: CGFloat

  var body: some View {
    ZStack(alignment: .topLeading) {
      Tape(stands: approval.stands, wide: wide, x: 0, y: 0, width: wide / 2, height: approvalBeside)
      Check().stroke(Law.ink, style: StrokeStyle(lineWidth: 3.5, lineCap: .square)).frame(width: 13, height: 11)
        .offset(x: 36, y: 29.5 - 1 / 6).accessibilityHidden(true)
      mono(approval.word, 12).lineLimit(1).minimumScaleFactor(0.5).frame(width: 62, alignment: .leading)
        .alignmentGuide(.leading) { _ in -57 }
        .alignmentGuide(.top) { $0[.firstTextBaseline] - 39.5 }
    }
  }
}

/// 「[Opus 5.6] Right of it: the tape alone.」
struct ApprovalRight: View {
  let approval: Approves
  let wide: CGFloat

  var body: some View {
    Tape(stands: approval.stands, wide: wide, x: wide / 2, y: 0, width: wide / 2, height: approvalBeside)
  }
}

/// 「[Opus 5.6] Under it: slots 2 and 3, the question or what the island says in its place, and slot 4.」
@available(iOS 17.2, *)
struct ApprovalBelow: View {
  let approval: Approves
  let says: String?
  let activity: String
  let wide: CGFloat

  private var green: Bool { approval.stands == .sending || approval.stands == .received }

  var body: some View {
    ZStack(alignment: .topLeading) {
      Rectangle().fill(Law.rule).frame(width: wide - 38, height: 0.5).offset(x: 19, y: -0.25)
      Question(words: says ?? approval.question).frame(width: wide - 68, height: 60, alignment: .leading)
        .offset(x: 34, y: 1)
      ApprovalPresses(stands: approval.stands, activity: activity)
        .frame(width: green ? wide - 26 : wide - 38, height: green ? 30 : 24)
        .clipShape(
          UnevenRoundedRectangle(
            bottomLeadingRadius: green ? 31 : 25, bottomTrailingRadius: green ? 31 : 25, style: .circular))
        .offset(x: green ? 13 : 19, y: 60)
        .animation(Law.slide, value: approval.stands)
      // 「[Opus 5.6] Over the presses: iOS does not clip the one that slides away.」
      Tape(stands: approval.stands, wide: wide, x: 0, y: approvalBeside, width: wide, height: approvalUnder)
        .allowsHitTesting(false)
    }
  }
}

// "Never cut text."
@available(iOS 17.2, *)
private struct Question: View {
  let words: String

  private func at(_ size: CGFloat) -> some View {
    mono(words, size).lineSpacing(1.3 - 1 / 3).fixedSize(horizontal: false, vertical: true)
  }

  var body: some View {
    ViewThatFits(in: .vertical) {
      at(14)
      at(12)
      at(9)
      mono(words, 9).minimumScaleFactor(0.5)
    }
  }
}

// "and left button green right button red makes sense"
// "also, i wish to see what happens when you either tap approve or deny, the warning tape should go away on approve and the green part should just dislace the red deny and wait until we like know the server received it"
@available(iOS 17.2, *)
private struct ApprovalPresses: View {
  let stands: Approves.Stands?
  let activity: String

  private func part(_ says: String?, _ colour: Color, _ mark: some View) -> some View {
    HStack(spacing: 8) {
      mark
      if let says { mono(says, 12) }
    }
    .frame(maxWidth: .infinity, maxHeight: .infinity).background(colour)
  }

  var body: some View {
    HStack(spacing: stands == nil ? 4 / 3 : 0) {
      if stands != .denied {
        Button(intent: PressApprove(activity: activity)) {
          part(
            stands?.rawValue, Law.green,
            Yes().stroke(.white, style: StrokeStyle(lineWidth: 2.5, lineCap: .square)).frame(width: 18, height: 16)
              .opacity(stands == .sending ? 0.45 : 1))
        }
        .accessibilityLabel(stands?.rawValue ?? "Approve")
        .transition(.move(edge: .leading))
      }
      if stands == nil || stands == .denied {
        Button(intent: PressDeny(activity: activity)) {
          part(stands?.rawValue, Law.red, No().stroke(.white, lineWidth: 2.5).frame(width: 16, height: 16))
        }
        .accessibilityLabel(stands?.rawValue ?? "Deny")
        .transition(.move(edge: .trailing))
      }
    }
    .buttonStyle(.plain)
    .allowsHitTesting(stands == nil)
  }
}

/// 「[Opus 5.6] The three as one.」
@available(iOS 17.2, *)
struct ApprovalWhole: View {
  let approval: Approves
  let says: String?
  let wide: CGFloat

  var body: some View {
    ZStack(alignment: .topLeading) {
      ApprovalLeft(approval: approval, wide: wide)
      ApprovalRight(approval: approval, wide: wide).offset(x: wide / 2)
      ApprovalBelow(approval: approval, says: says, activity: "", wide: wide).offset(y: approvalBeside)
    }
    .frame(width: wide, height: Law.high, alignment: .topLeading)
  }
}

/// 「[Opus 5.6] The whole of it over the app, where iOS has the island: iOS shows none of an app's own while that app is」
/// 「[Opus 5.6] in front, and the face is asked in front. Closed, it is as large as the camera.」
@available(iOS 17.2, *)
struct ApprovalInFront: View {
  let approval: Approves
  let says: String?
  let open: Bool
  let wide: CGFloat

  var body: some View {
    ApprovalWhole(approval: approval, says: says, wide: wide).opacity(open ? 1 : 0)
      .frame(width: open ? wide : 126, height: open ? Law.high : 37, alignment: .top)
      .background(.black)
      .clipShape(RoundedRectangle(cornerRadius: open ? 44 : 18.5, style: .continuous))
      .animation(Law.shrink, value: open)
      .padding(.top, 14)
      .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
      .ignoresSafeArea()
  }
}

/// 「[Opus 5.6] On the lock screen: the word and the question, and nothing to press.」
struct ApprovalLocked: View {
  let approval: Approves
  let says: String?

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      HStack(spacing: 8) {
        Check().stroke(Law.ink, style: StrokeStyle(lineWidth: 3.5, lineCap: .square)).frame(width: 13, height: 11)
        mono(approval.word, 12).lineLimit(1)
      }
      mono(says ?? approval.question, 14).fixedSize(horizontal: false, vertical: true)
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    .padding(.horizontal, 18).padding(.vertical, 14)
  }
}
