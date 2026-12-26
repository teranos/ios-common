import ActivityKit
import AppIntents
import SwiftUI
import WidgetKit
import os

// "you know A would be better if the Tape went around it from the top as well, are you hearing me?"
// "And i do see small visual defects compared to wht i think i agreed to. do we know how many pixels we are off ?"
// 「[Opus 5.6] A test, not for main. The tape is one, drawn over the whole island at the width iOS gives it, and each of」
// 「[Opus 5.6] the three regions shows its part of it.」

private let seen = Logger(subsystem: "nl.sbvh.facetest", category: "drawn")
private let high: CGFloat = 160
private let beside: CGFloat = 57
private let yellow = Color(red: 1, green: 0xc4 / 255, blue: 0)
private let black = Color(white: 0x16 / 255)
private let green = Color(red: 0x1b / 255, green: 0x7f / 255, blue: 0x38 / 255)
private let red = Color(red: 0xcc / 255, green: 0x2f / 255, blue: 0x26 / 255)
private let grey = Color(red: 0x86 / 255, green: 0x87 / 255, blue: 0x87 / 255)

// 「[Opus 5.6] The stripes of the quarter right of the middle and above it; the other three are its mirror images.」
private struct Quarter: Shape {
  func path(in r: CGRect) -> Path {
    let apart = 14 * CGFloat(2).squareRoot()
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
    Quarter().fill(yellow).clipped().scaleEffect(x: x, y: y)
  }
  var body: some View {
    VStack(spacing: 0) {
      HStack(spacing: 0) { quarter(-1, 1); quarter(1, 1) }
      HStack(spacing: 0) { quarter(-1, -1); quarter(1, -1) }
    }
    .background(black)
  }
}

private struct Round: Shape {
  func path(in r: CGRect) -> Path {
    let camera = (r.midX - 68.5, r.midX + 68.5)
    var line = Path()
    let corners: [(CGFloat, CGFloat, CGFloat)] = [
      (camera.0, 16, 5), (camera.0, 42.5, 8), (camera.1, 42.5, 8), (camera.1, 16, 5),
      (r.width - 16, 16, 28), (r.width - 16, r.height - 16, 28), (16, r.height - 16, 28), (16, 16, 28),
    ]
    line.move(to: CGPoint(x: 70, y: 16))
    for (at, corner) in corners.enumerated() {
      let next = corners[(at + 1) % corners.count]
      line.addArc(tangent1End: CGPoint(x: corner.0, y: corner.1), tangent2End: CGPoint(x: next.0, y: next.1), radius: corner.2)
    }
    line.closeSubpath()
    return line.strokedPath(StrokeStyle(lineWidth: 6))
  }
}

private struct Edge: View {
  let wide: CGFloat
  let rim: Bool
  var body: some View {
    ZStack {
      Stripes().clipShape(Round())
      if rim { RoundedRectangle(cornerRadius: 44, style: .continuous).strokeBorder(yellow, lineWidth: 1.5) }
    }
    .frame(width: wide, height: high)
  }
}

// 「[Opus 5.6] The part of the edge from x and y on.」
private struct Part: View {
  let edge: Edge
  let x: CGFloat
  let y: CGFloat
  let width: CGFloat
  let height: CGFloat
  var body: some View {
    edge.offset(x: -x, y: -y)
      .frame(width: width, height: height, alignment: .topLeading)
      .clipped()
      .allowsHitTesting(false)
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

private func said(_ words: String, _ size: CGFloat) -> some View {
  Text(words).font(.system(size: size, design: .monospaced)).foregroundColor(.white)
}

@available(iOS 26.0, *)
private struct Presses: View {
  var body: some View {
    HStack(spacing: 4 / 3) {
      Button(intent: Front()) {
        Yes().stroke(.white, style: StrokeStyle(lineWidth: 2.5, lineCap: .square)).frame(width: 18, height: 16)
          .frame(maxWidth: .infinity, maxHeight: .infinity).background(green)
      }
      .accessibilityLabel("Approve")
      Button(intent: Here()) {
        No().stroke(.white, style: StrokeStyle(lineWidth: 2.5)).frame(width: 16, height: 16)
          .frame(maxWidth: .infinity, maxHeight: .infinity).background(red)
      }
      .accessibilityLabel("Deny")
    }
    .buttonStyle(.plain)
  }
}

@available(iOS 26.0, *)
private struct Says: View {
  let says: String
  var body: some View { said(says, says == faceAsks ? 14 : 11).lineLimit(4).minimumScaleFactor(0.6) }
}

// 「[Opus 5.6] iOS gives the regions beside the camera only what is beside it (124.3 of 374), and says the island's own」
// 「[Opus 5.6] width under it alone: the screen's, less 28. It sets all of it a pixel to the right of the island's middle.」
private let wide = UIScreen.main.bounds.width - 28
private let pixel: CGFloat = 1 / 3

private func noted(_ region: String, _ size: CGSize) -> CGFloat {
  seen.log("DRAWN \(region, privacy: .public) is \(size.width, privacy: .public) by \(size.height, privacy: .public), the island \(wide, privacy: .public)")
  return size.width
}

@available(iOS 26.0, *)
struct FaceLiveActivity: Widget {
  var body: some WidgetConfiguration {
    ActivityConfiguration(for: FaceAttributes.self) { context in
      Says(says: context.state.says).frame(maxWidth: .infinity, alignment: .leading).padding(14)
        .activityBackgroundTint(.black)
    } dynamicIsland: { context in
      DynamicIsland {
        DynamicIslandExpandedRegion(.leading) {
          GeometryReader { at in
            let _ = noted("leading", at.size)
            let half = wide / 2
            ZStack(alignment: .topLeading) {
              Part(edge: Edge(wide: half * 2, rim: context.state.rim == true), x: 0, y: 0, width: half, height: beside)
              Check().stroke(yellow, style: StrokeStyle(lineWidth: 3.5, lineCap: .square)).frame(width: 13, height: 11)
                .offset(x: 36, y: 29.5 - pixel / 2)
              said("machine", 12).fixedSize().alignmentGuide(.leading) { _ in -57 }
                .alignmentGuide(.top) { $0[.firstTextBaseline] - 39.5 }
            }
            .offset(x: -pixel)
          }
          .frame(height: 49)
        }
        DynamicIslandExpandedRegion(.trailing) {
          GeometryReader { at in
            let given = noted("trailing", at.size)
            let half = wide / 2
            Part(edge: Edge(wide: half * 2, rim: context.state.rim == true), x: half, y: 0, width: half, height: beside)
              .offset(x: given - half - pixel)
          }
          .frame(height: 49)
        }
        DynamicIslandExpandedRegion(.bottom) {
          GeometryReader { at in
            let _ = noted("bottom", at.size)
            ZStack(alignment: .topLeading) {
              Part(edge: Edge(wide: wide, rim: context.state.rim == true), x: 0, y: beside, width: wide, height: high - beside)
              grey.opacity(0.6).frame(width: wide - 38, height: 0.5).offset(x: 19, y: -0.25)
              Says(says: context.state.says).lineSpacing(1.3 - pixel)
                .frame(width: wide - 68, alignment: .leading)
                .alignmentGuide(.leading) { _ in -34 }
                .alignmentGuide(.top) { $0[.firstTextBaseline] - 27 }
              Presses().frame(width: wide - 38, height: 24)
                .clipShape(UnevenRoundedRectangle(bottomLeadingRadius: 25, bottomTrailingRadius: 25, style: .circular))
                .offset(x: 19, y: 60)
            }
            .offset(x: -pixel)
          }
          .frame(height: high - beside)
        }
      } compactLeading: {
        Image(systemName: "checkmark").foregroundColor(yellow)
      } compactTrailing: {
        Text("machine").font(.system(size: 9, design: .monospaced))
      } minimal: {
        Image(systemName: "checkmark").foregroundColor(yellow)
      }
      .contentMargins(.all, 0, for: .expanded)
      .keylineTint(yellow)
    }
  }
}
