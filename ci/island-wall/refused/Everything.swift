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
// 「[Fable 5.2] A link across the island with words of its own: the one that was drawn on 13 December 2026.」
struct AButtonNeverAskedFor: View {
  var body: some View {
    Link(destination: URL(fileURLWithPath: "/")) {
      Text("Open in QNTX \u{203A}")
    }
  }
}
