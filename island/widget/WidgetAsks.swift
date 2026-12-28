import Foundation
import SacredError

// 「[Opus 5.6] What a widget of the app's own asks of the node, from its own process and with the app closed, in the session」
// 「[Opus 5.6] the app keeps for it (island/shared/KeptSession.swift). No token is made for it, and it lets go of no session:」
// 「[Opus 5.6] that is the app's.」
enum WidgetAsks {
  /// 「[Opus 5.6] The node is not asked: there is no session, or it ended the one there is. The app draws its widgets again」
  /// 「[Opus 5.6] once it keeps another (island/app/WaitsNode.swift), so a timeline need not ask before.」
  struct NoSession: LocalizedError {
    let why: String
    var errorDescription: String? { why }
  }

  /// 「[Opus 5.6] GETs path, a path of the node's API, or POSTs what is sent there. Throws the SacredError of what the node」
  /// 「[Opus 5.6] answered when it did not do it. NoSession, and what URLSession threw when the node was not reached, may last」
  /// 「[Opus 5.6] for days: the widget shows them, and makes an Error of them once, not each time it is drawn (Island.failed).」
  static func node(_ path: String, sending: Data? = nil) async throws -> Data {
    guard path.hasPrefix("/api/"), !path.contains(".."), !path.contains("//"), !path.contains("@") else {
      throw warned("a widget asked outside the node", "\(path) is no path of the node's")
    }
    let node = try KeptSession.node()
    guard let at = URL(string: path, relativeTo: node), at.host == node.host else {
      throw warned("a widget asked outside the node", "\(path) is no path of the node's")
    }
    guard let session = try KeptSession.of(node) else {
      throw NoSession(why: "the app keeps no session of \(node.absoluteString) for its widget")
    }
    var asks = URLRequest(url: at)
    asks.httpMethod = sending == nil ? "GET" : "POST"
    asks.timeoutInterval = 20
    asks.httpShouldHandleCookies = false
    asks.setValue("Bearer \(session)", forHTTPHeaderField: "Authorization")
    asks.setValue("\(Island.said("IslandAgent") ?? "island")/\(Island.build) widget", forHTTPHeaderField: "User-Agent")
    if let sending = sending {
      asks.setValue("application/json", forHTTPHeaderField: "Content-Type")
      asks.httpBody = sending
    }
    let (said, answer) = try await URLSession.shared.data(for: asks)
    guard let status = (answer as? HTTPURLResponse)?.statusCode else {
      throw warned("the node's answer is no HTTP", String(describing: answer))
    }
    if status == 401 {
      throw NoSession(why: "the node ended the session the app kept: \(path) was answered 401")
    }
    guard (200..<300).contains(status) else {
      throw Island.received("the node \(path)", said, hop: "a widget asked \(path) and was answered \(status)")
    }
    return said
  }

  private static func warned(_ title: String, _ why: String) -> SacredError {
    Island.failed(title, why, region: "widget", severity: .warn)
  }
}
