import SwiftUI
import UIKit

// "wait until we like know the server received it"
/// 「[Opus 5.6] The approval over the app while the app is in front, where iOS shows none of it.」
@available(iOS 17.2, *)
@MainActor
enum InFront {
  private final class Host: UIHostingController<ApprovalInFront> {
    override var prefersStatusBarHidden: Bool { true }
  }

  private static var window: UIWindow?
  private static var host: Host?
  private static var last: (approval: Approves, says: String?)?

  static func comes(_ approval: Approves) async {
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
    window = over
    host = drawn
    drawn.view.layoutIfNeeded()
    shows(approval, nil)
  }

  static func shows(_ approval: Approves, _ says: String?) {
    guard let host else { return }
    last = (approval, says)
    host.rootView = view(approval, says, open: true)
    if let says { UIAccessibility.post(notification: .announcement, argument: says) }
  }

  static func leaves() async {
    guard let host, let last else { return }
    host.rootView = view(last.approval, last.says, open: false)
    await Pressing.reads(0.45)
    window?.isHidden = true
    window = nil
    self.host = nil
    self.last = nil
  }

  private static func view(_ approval: Approves, _ says: String?, open: Bool) -> ApprovalInFront {
    ApprovalInFront(approval: approval, says: says, open: open, wide: UIScreen.main.bounds.width - 28)
  }
}
