import ActivityKit
import AppIntents
import SwiftUI
import WidgetKit

// "you know A would be better if the Tape went around it from the top as well, are you hearing me?"
// 「[Opus 5.6] A test, not for main. The tape is one, drawn over the whole island, and each of the three regions iOS」
// 「[Opus 5.6] gives shows its part of it.」

private let island = CGSize(width: 373, height: 160)
private let yellow = Color(red: 1, green: 0xc4 / 255, blue: 0)
private let green = Color(red: 0x1b / 255, green: 0x7f / 255, blue: 0x38 / 255)

private struct Stripes: Shape {
  func path(in r: CGRect) -> Path {
    var all = Path()
    var x = -r.height
    while x < r.width {
      all.move(to: CGPoint(x: x, y: r.height))
      all.addLine(to: CGPoint(x: x + r.height, y: 0))
      all.addLine(to: CGPoint(x: x + r.height + 9.9, y: 0))
      all.addLine(to: CGPoint(x: x + 9.9, y: r.height))
      all.closeSubpath()
      x += 19.8
    }
    return all
  }
}

private struct Round: Shape {
  func path(in r: CGRect) -> Path {
    var line = Path()
    let corners: [(CGFloat, CGFloat, CGFloat)] = [
      (117.5, 16, 7), (117.5, 42.5, 7), (254.5, 42.5, 7), (254.5, 16, 7),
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

private struct Tape: View {
  let x: CGFloat
  let y: CGFloat
  let width: CGFloat
  let height: CGFloat
  var body: some View {
    ZStack {
      Rectangle().fill(Color(white: 0.09))
      Stripes().fill(yellow)
    }
    .clipShape(Round())
    .frame(width: island.width, height: island.height)
    .offset(x: -x, y: -y)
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

@available(iOS 26.0, *)
private struct Presses: View {
  var body: some View {
    HStack(spacing: 1) {
      Button(intent: Here()) { Text("1").frame(maxWidth: .infinity, maxHeight: .infinity).background(green) }
      Button(intent: Signs()) { Text("2").frame(maxWidth: .infinity, maxHeight: .infinity).background(green) }
      Button(intent: Front()) { Text("3").frame(maxWidth: .infinity, maxHeight: .infinity).background(green) }
    }
    .buttonStyle(.plain).font(.system(size: 14, design: .monospaced)).foregroundColor(.white)
  }
}

@available(iOS 26.0, *)
private struct Says: View {
  let says: String
  var body: some View {
    Text(says).font(.system(size: says == faceAsks ? 14 : 11, design: .monospaced)).foregroundColor(.white)
      .lineLimit(4).minimumScaleFactor(0.6)
  }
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
          Color.clear.frame(maxWidth: .infinity).frame(height: 49)
            .overlay(alignment: .topLeading) {
              ZStack(alignment: .topLeading) {
                Tape(x: 0, y: 0, width: 186.5, height: 57)
                Check().stroke(yellow, style: StrokeStyle(lineWidth: 3.5, lineCap: .square)).frame(width: 13, height: 11)
                  .offset(x: 36, y: 29.5)
                Text("test").font(.system(size: 12, design: .monospaced)).foregroundColor(.white).offset(x: 57, y: 28)
              }.fixedSize()
            }
        }
        DynamicIslandExpandedRegion(.trailing) {
          Color.clear.frame(maxWidth: .infinity).frame(height: 49)
            .overlay(alignment: .topTrailing) { Tape(x: 186.5, y: 0, width: 186.5, height: 57).fixedSize() }
        }
        DynamicIslandExpandedRegion(.bottom) {
          VStack(spacing: 0) {
            Says(says: context.state.says)
              .padding(.horizontal, 34).frame(maxWidth: .infinity, alignment: .leading).frame(height: 60)
            Presses().frame(height: 24)
              .clipShape(UnevenRoundedRectangle(bottomLeadingRadius: 25, bottomTrailingRadius: 25, style: .circular))
              .padding(.horizontal, 19)
          }
          .frame(height: 103, alignment: .top)
          .background(alignment: .topLeading) { Tape(x: 0, y: 57, width: island.width, height: 103).fixedSize() }
        }
      } compactLeading: {
        Image(systemName: "checkmark").foregroundColor(yellow)
      } compactTrailing: {
        Text("test").font(.system(size: 9, design: .monospaced))
      } minimal: {
        Image(systemName: "checkmark").foregroundColor(yellow)
      }
      .contentMargins(.all, 0, for: .expanded)
      .keylineTint(yellow)
    }
  }
}
