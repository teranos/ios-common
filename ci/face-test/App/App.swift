import ActivityKit
import SwiftUI
import os

private let said = Logger(subsystem: "nl.sbvh.facetest", category: "face")

@main
struct FaceTest: App {
  @Environment(\.scenePhase) private var phase
  var body: some Scene {
    WindowGroup {
      Text("The app").font(.largeTitle).task { await start() }
    }
    .onChange(of: phase) { _, now in said.log("FACE app is \(String(describing: now), privacy: .public)") }
  }

  private func start() async {
    for one in Activity<FaceAttributes>.activities { await one.end(nil, dismissalPolicy: .immediate) }
    said.log("FACE \(makeKey(), privacy: .public)")
    do {
      let one = try Activity.request(
        attributes: FaceAttributes(tape: CommandLine.arguments.contains("tape")), content: ActivityContent(state: .init(says: "waits"), staleDate: nil))
      said.log("FACE started \(one.id, privacy: .public)")
    } catch { said.log("FACE not started: \(String(describing: error), privacy: .public)") }
  }
}
