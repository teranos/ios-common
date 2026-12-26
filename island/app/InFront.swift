import SwiftUI
import UIKit

// "wait until we like know the server received it"
/// 「[Opus 5.6] The approval over the app while the app is in front, where iOS shows none of it. One at a time, the one」
/// 「[Opus 5.6] whose face is asked: what becomes of another, still being answered, is not written over it.」
@available(iOS 17.2, *)
@MainActor
enum InFront {
  private final class Host: UIHostingController<ApprovalInFront> {
    override var prefersStatusBarHidden: Bool { true }
  }

  private static var window: UIWindow?
  private static var host: Host?
  private static var last: (of: String, approval: Approves, says: String?)?

  static func comes(_ approval: Approves, of activity: String) async {
    let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
    guard let scene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first else {
      Island.failed("the approval was not drawn over the app", "the app has no scene", region: "draw", severity: .warn)
      return
    }
    let over = UIWindow(windowScene: scene)
    let drawn = Host(rootView: view(approval, nil, open: false))
    drawn.view.backgroundColor = .clear
    over.rootViewController = drawn
    over.backgroundColor = .clear
    over.windowLevel = .alert + 1
    over.isUserInteractionEnabled = false
    over.isHidden = false
    window?.isHidden = true
    window = over
    host = drawn
    last = (activity, approval, nil)
    drawn.view.layoutIfNeeded()
    shows(approval, nil, of: activity)
  }

  static func shows(_ approval: Approves, _ says: String?, of activity: String) {
    guard let host, last?.of == activity else { return }
    last = (activity, approval, says)
    host.rootView = view(approval, says, open: true)
    if let says { UIAccessibility.post(notification: .announcement, argument: says) }
  }

  static func leaves(of activity: String) async {
    guard let host, let last, last.of == activity else { return }
    host.rootView = view(last.approval, last.says, open: false)
    await Pressing.reads(0.45)
    guard self.host === host else { return }
    window?.isHidden = true
    window = nil
    self.host = nil
    self.last = nil
  }

  private static func view(_ approval: Approves, _ says: String?, open: Bool) -> ApprovalInFront {
    ApprovalInFront(approval: approval, says: says, open: open, wide: UIScreen.main.bounds.width - 28)
  }
}
