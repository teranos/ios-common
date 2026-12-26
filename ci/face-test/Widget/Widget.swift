import ActivityKit
import AppIntents
import SwiftUI
import WidgetKit

// 「[Opus 5.6] The tape as locked in, cut in the three regions the system gives: does it come out closed.」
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

private struct Tape: View {
  var body: some View {
    ZStack {
      Rectangle().fill(Color(white: 0.09))
      Stripes().fill(Color(red: 1, green: 0.77, blue: 0))
    }
  }
}

// 「[Opus 5.6] Laid over the region, so it takes no room of its own: half the island wide, and through the 8 points under it.」
private struct Beside: View {
  let right: Bool
  var body: some View {
    Color.clear.frame(maxWidth: .infinity).frame(height: 49)
      .overlay(alignment: right ? .topTrailing : .topLeading) {
        Tape().frame(width: 187, height: 57).clipShape(Side(right: right)).fixedSize()
      }
  }
}

private struct Side: Shape {
  let right: Bool
  func path(in r: CGRect) -> Path {
    var p = Path()
    p.move(to: CGPoint(x: 13, y: 57))
    p.addLine(to: CGPoint(x: 13, y: 44))
    p.addArc(center: CGPoint(x: 44, y: 44), radius: 31, startAngle: .degrees(180), endAngle: .degrees(270), clockwise: false)
    p.addLine(to: CGPoint(x: 120.5, y: 13))
    p.addLine(to: CGPoint(x: 120.5, y: 39.5))
    p.addLine(to: CGPoint(x: 187, y: 39.5))
    p.addLine(to: CGPoint(x: 187, y: 45.5))
    p.addLine(to: CGPoint(x: 114.5, y: 45.5))
    p.addLine(to: CGPoint(x: 114.5, y: 19))
    p.addLine(to: CGPoint(x: 44, y: 19))
    p.addArc(center: CGPoint(x: 44, y: 44), radius: 25, startAngle: .degrees(270), endAngle: .degrees(180), clockwise: true)
    p.addLine(to: CGPoint(x: 19, y: 57))
    p.closeSubpath()
    return right ? p.applying(CGAffineTransform(scaleX: -1, y: 1).translatedBy(x: -r.width, y: 0)) : p
  }
}

private struct Low: Shape {
  func path(in r: CGRect) -> Path {
    func u(_ inset: CGFloat, _ radius: CGFloat) -> Path {
      Path(
        roundedRect: CGRect(x: inset, y: -60, width: r.width - 2 * inset, height: 60 + r.height - inset),
        cornerRadius: radius, style: .circular)
    }
    return u(13, 31).subtracting(u(19, 25)).intersection(Path(CGRect(x: 0, y: 0, width: r.width, height: r.height)))
  }
}

private struct Presses: View {
  var body: some View {
    HStack(spacing: 2) {
      Button(intent: Here()) { Text("here").frame(maxWidth: .infinity, maxHeight: .infinity) }
      Button(intent: Signs()) { Text("signs").frame(maxWidth: .infinity, maxHeight: .infinity) }
      Button(intent: Front()) { Text("front").frame(maxWidth: .infinity, maxHeight: .infinity) }
    }
    .buttonStyle(.plain).font(.system(size: 14, design: .monospaced)).foregroundColor(.white)
    .background(Color(red: 0.11, green: 0.5, blue: 0.22))
  }
}

@main
struct FaceWidget: Widget {
  var body: some WidgetConfiguration {
    ActivityConfiguration(for: FaceAttributes.self) { context in
      VStack(spacing: 8) {
        Text(context.state.says).font(.system(size: 12, design: .monospaced)).lineLimit(3)
        Presses().frame(height: 44)
      }.padding(14)
    } dynamicIsland: { context in
      DynamicIsland {
        DynamicIslandExpandedRegion(.leading) {
          if context.attributes.tape { Beside(right: false) } else { Text("face").padding(.leading, 35).padding(.top, 16) }
        }
        DynamicIslandExpandedRegion(.trailing) {
          if context.attributes.tape { Beside(right: true) }
        }
        DynamicIslandExpandedRegion(.bottom) {
          VStack(spacing: 0) {
            Text(context.state.says).font(.system(size: 12, design: .monospaced)).foregroundColor(.white)
              .minimumScaleFactor(0.5).padding(.horizontal, 21).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
            Presses().frame(height: 30).clipShape(UnevenRoundedRectangle(bottomLeadingRadius: 25, bottomTrailingRadius: 25))
              .padding(.horizontal, 19)
          }
          .padding(.bottom, 19).frame(height: 103)
          .background { if context.attributes.tape { Tape().clipShape(Low()) } }
        }
      } compactLeading: {
        Image(systemName: "checkmark").foregroundColor(.yellow)
      } compactTrailing: {
        Text("test").font(.system(size: 9, design: .monospaced))
      } minimal: {
        Image(systemName: "checkmark").foregroundColor(.yellow)
      }
      .contentMargins(.all, 0, for: .expanded)
      .keylineTint(Color(red: 1, green: 0.77, blue: 0))
    }
  }
}
