import Foundation
import SacredError
import Security

// 「[Opus 5.6] The app's session as it lies in the Keychain: the app writes it (island/app/WaitsNode.swift), and widgets of」
// 「[Opus 5.6] the app's own read it while the app is closed (island/widget/WidgetAsks.swift).」
enum KeptSession {
  /// The key the app's page keeps its session under: Info.plist's IslandSession.
  static let heldAs = Island.said("IslandSession") ?? "session"

  /// Where the node is: Info.plist's IslandNode, written when the app is built
  /// (apple/ios-project.py), as the page's own API origin is.
  static func node() throws -> URL {
    let said = Island.said("IslandNode")
    guard let said = said, let node = URL(string: said), node.scheme == "https", node.host != nil else {
      throw Island.failed(
        "this build names no node", "Info.plist's IslandNode is \(String(describing: said)), and an https URL is asked",
        region: "node")
    }
    return node
  }

  /// A session is kept for the node it is of, by its origin: scheme, host and
  /// port.
  /// 「[Opus 5.6] group is the Keychain group it is looked for in; nil is every one this process may read.」
  static func item(_ node: URL, in group: String? = nil) -> [String: Any] {
    var origin = (node.scheme ?? "") + "://" + (node.host ?? "")
    if let port = node.port { origin += ":" + String(port) }
    var item: [String: Any] = [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: heldAs,
      kSecAttrAccount as String: origin,
    ]
    if let group = group { item[kSecAttrAccessGroup as String] = group }
    return item
  }

  /// 「[Opus 5.6] The one kept for node, and nil where none is.」
  static func of(_ node: URL, in group: String? = nil) throws -> String? {
    var asks = item(node, in: group)
    asks[kSecReturnData as String] = true
    asks[kSecMatchLimit as String] = kSecMatchLimitOne
    var found: CFTypeRef?
    let status = SecItemCopyMatching(asks as CFDictionary, &found)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let raw = found as? Data else {
      throw Island.failed("the kept session was not read", "the Keychain answered \(status)", region: "session")
    }
    guard let session = String(data: raw, encoding: .utf8) else {
      throw Island.failed(
        "the kept session is not text", "\(raw.count) bytes the Keychain held are not UTF-8", region: "session")
    }
    return session
  }
}
