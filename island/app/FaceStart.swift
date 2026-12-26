import ActivityKit
import UIKit

// 「[Opus 5.6] A test, not for main: the island of FaceTest.swift stands once the app has been in front.」
@available(iOS 26.0, *)
enum FaceStart {
  private static var key = false

  @MainActor
  static func begin() {
    NotificationCenter.default.addObserver(
      forName: UIApplication.didBecomeActiveNotification, object: nil, queue: .main
    ) { _ in
      faceSaid("app is in front")
      stands()
    }
    NotificationCenter.default.addObserver(
      forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main
    ) { _ in faceSaid("app is behind") }
  }

  private static func stands() {
    if !key {
      key = true
      faceSaid(makeKey())
    }
    guard Activity<FaceAttributes>.activities.filter({ $0.activityState == .active }).isEmpty else { return }
    let rim = ProcessInfo.processInfo.arguments.contains("rim")
    do {
      let one = try Activity.request(
        attributes: FaceAttributes(), content: ActivityContent(state: .init(says: faceAsks, rim: rim), staleDate: nil))
      faceSaid("started \(one.id)")
    } catch { faceSaid("not started: \(String(describing: error))") }
  }
}
