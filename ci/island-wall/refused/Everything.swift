// Every way the wall refuses, once each: the wall is run here first, and must
// refuse exactly these. Never compiled into anything.
import Foundation

func everything(_ maybe: Int?, _ some: Any) throws {
  let a = try? Data(contentsOf: URL(fileURLWithPath: "/"))
  let b = try! Data(contentsOf: URL(fileURLWithPath: "/"))
  do {
    _ = try Data(contentsOf: URL(fileURLWithPath: "/"))
  } catch {}
  let c = maybe!
  let d = some as! Int
  NSLog("x")
  print("x")
  debugPrint("x")
  dump("x")
  fatalError("x")
  preconditionFailure("x")
  _ = (a, b, c, d)
}

// 「[Opus 5.5] A press that makes an Error and only sends it, and one that keeps it and shows it nowhere.」
struct APress {
  func perform() {
    Island.failed("a press was not done", "it was only sent", region: "press")
    let kept = Island.received("the node", Data(), hop: "the app pressed")
    _ = kept
  }
}

// "Cant we protect it from evwr being displaced by a full width button that was never asked for and serves no purpose?"
// 「[Fable 5.2] A link across the island, the one that was drawn on 13 December 2026, and a button outside slot 4.」
struct AButtonNeverAskedFor: View {
  var body: some View {
    Link(destination: URL(fileURLWithPath: "/")) {
      Text("Open in QNTX \u{203A}")
    }
    Button("x") {}
  }
}

// "The layout / i want to lock in and never ever have change"
// 「[Fable 5.2] A region that is no slot, and a slot's region holding something beside its slot.」
struct ALayoutNeverAgreedTo {
  var body: some Any {
    DynamicIsland {
      DynamicIslandExpandedRegion(.center) {
        Text("a title")
      }
      DynamicIslandExpandedRegion(.bottom) {
        ExpandedSlots()
        Text("one more row")
      }
    } compactLeading: {
    } compactTrailing: {
    } minimal: {
    }
  }
}
