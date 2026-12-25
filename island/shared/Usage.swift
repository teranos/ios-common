import Foundation

// "I should just be able to swipe on my iPhone to the area where the widget is, and then at a glance I can see"
//
/// 「[Opus 5.6] What the widget holds of Sentry's usage, as the node says it (QNTX server/phones_sentry_usage.go), key」
/// 「[Opus 5.6] for key: slot 1's two sides, a row a slot, how serious it is, and where in the app a tap opens.」
struct Usage: Codable, Hashable {
  /// 「[Opus 5.6] When the node read it, in seconds since 1970.」
  var at: Double
  /// 「[Opus 5.6] Empty where there is nothing to do; else warn, error or panic, as sacred-error names them.」
  var severity: String
  var head: [String]
  var side: [String]
  var rows: [String]
  var link: String
}

/// 「[Opus 5.6] What the widget has to draw: what was said last, if anything, and why nothing newer was read.」
struct UsageRead: Hashable {
  var said: Usage?
  /// 「[Opus 5.6] The title of the Error that kept it from being read now. Nil where it was read.」
  var notRead: String?

  /// 「[Opus 5.6] How long what was said stands before it is drawn as old.」
  static let old: TimeInterval = 2 * 3600

  func isOld(_ now: Date) -> Bool {
    guard notRead == nil, let said else { return true }
    return now.timeIntervalSince1970 - said.at >= UsageRead.old
  }
}

/// 「[Opus 5.6] The origin a session is kept under in the Keychain: scheme, host and port (island/app/WaitsNode.swift).」
func originOf(_ url: URL) -> String {
  var origin = (url.scheme ?? "") + "://" + (url.host ?? "")
  if let port = url.port { origin += ":" + String(port) }
  return origin
}
