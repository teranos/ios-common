import Foundation
import SacredError
import Security
import WidgetKit

// 「[Opus 5.6] The widget's own asking of the node: GET, in the session the app keeps for it. The app shares that one」
// 「[Opus 5.6] Keychain item with the widget and nothing else (apple/ios-project.py, IslandKeychain), so the widget is」
// 「[Opus 5.6] read while the app is closed. No token is made for it, and it lets go of no session: that is the app's.」
// 「[Opus 5.6] A usage not read is a warning: it is sent, and takes nothing from the errors it is about.」

/// 「[Opus 5.6] One drawing of the widget: what was read, and whether it is old by then.」
struct UsageEntry: TimelineEntry {
  let date: Date
  let read: UsageRead
  var old: Bool { read.isOld(date) }
}

struct UsageProvider: TimelineProvider {
  /// 「[Opus 5.6] How soon the system is asked to read it again. It decides itself when it does.」
  private static let again: TimeInterval = 30 * 60

  // "I dont want to see fake data"
  // 「[Opus 5.6] Before anything was read the widget holds its name and no number.」
  func placeholder(in context: TimelineProviderContext) -> UsageEntry {
    UsageEntry(date: Date(), read: UsageRead(said: nil, notRead: nil))
  }

  func getSnapshot(in context: TimelineProviderContext, completion: @escaping (UsageEntry) -> Void) {
    Task { completion(UsageEntry(date: Date(), read: await usageNow())) }
  }

  func getTimeline(in context: TimelineProviderContext, completion: @escaping (Timeline<UsageEntry>) -> Void) {
    Task {
      let now = Date()
      let read = await usageNow()
      var entries = [UsageEntry(date: now, read: read)]
      // 「[Opus 5.6] Not read again by then, it turns old where it stands.」
      if let said = read.said, !read.isOld(now) {
        entries.append(UsageEntry(date: Date(timeIntervalSince1970: said.at + UsageRead.old), read: read))
      }
      completion(Timeline(entries: entries, policy: .after(now.addingTimeInterval(UsageProvider.again))))
    }
  }
}

private let keptAs = "island.usage"

private func usageNow() async -> UsageRead {
  do {
    let said = try await usageAsked()
    do {
      UserDefaults.standard.set(try JSONEncoder().encode(said), forKey: keptAs)
    } catch {
      Island.failed("the usage read was not kept", from: error, region: "usage", severity: .warn)
    }
    return UsageRead(said: said, notRead: nil)
  } catch {
    let failure = Island.failed("the usage was not read", from: error, region: "usage", severity: .warn)
    return UsageRead(said: usageKept(), notRead: failure.title)
  }
}

private func usageKept() -> Usage? {
  guard let raw = UserDefaults.standard.data(forKey: keptAs) else { return nil }
  do {
    return try JSONDecoder().decode(Usage.self, from: raw)
  } catch {
    Island.failed("the usage kept does not read", from: error, region: "usage", severity: .warn)
    return nil
  }
}

private func usageAsked() async throws -> Usage {
  let named = Island.said("IslandUsage")
  guard let named, let at = URL(string: named), at.scheme == "https", at.host != nil else {
    throw Island.failed(
      "this build names no usage", "Info.plist's IslandUsage is \(String(describing: named)), and an https URL is asked",
      region: "usage", severity: .warn)
  }
  var asks = URLRequest(url: at)
  asks.timeoutInterval = 15
  asks.httpShouldHandleCookies = false
  let session = try sessionShared(for: at)
  asks.setValue("Bearer \(session)", forHTTPHeaderField: "Authorization")
  asks.setValue("\(Island.said("IslandAgent") ?? "island")/\(Island.build) usage", forHTTPHeaderField: "User-Agent")
  let said: Data
  let answer: URLResponse
  do {
    (said, answer) = try await URLSession.shared.data(for: asks)
  } catch {
    throw Island.failed("the node was not reached", from: error, region: "usage", severity: .warn)
  }
  guard let status = (answer as? HTTPURLResponse)?.statusCode else {
    throw Island.failed(
      "the node's answer is no HTTP", String(describing: answer), region: "usage", severity: .warn)
  }
  if status == 401 {
    throw Island.failed("open the app to log in", "the node answered 401", region: "usage", severity: .warn)
  }
  guard (200..<300).contains(status) else {
    throw Island.received("the node \(at.path)", said, hop: "the widget asked \(at.path) and was answered \(status)")
  }
  do {
    return try JSONDecoder().decode(Usage.self, from: said)
  } catch {
    throw Island.failed("the usage said does not read", from: error, region: "usage", severity: .warn)
  }
}

private func sessionShared(for node: URL) throws -> String {
  guard let group = Island.said("IslandKeychain"), let service = Island.said("IslandSession") else {
    throw Island.failed(
      "this build shares no session", "Info.plist names no IslandKeychain or no IslandSession", region: "usage",
      severity: .warn)
  }
  let asks: [String: Any] = [
    kSecClass as String: kSecClassGenericPassword,
    kSecAttrAccessGroup as String: group,
    kSecAttrService as String: service,
    kSecAttrAccount as String: originOf(node),
    kSecReturnData as String: true,
    kSecMatchLimit as String: kSecMatchLimitOne,
  ]
  var found: CFTypeRef?
  let status = SecItemCopyMatching(asks as CFDictionary, &found)
  guard status == errSecSuccess, let raw = found as? Data, let session = String(data: raw, encoding: .utf8) else {
    throw Island.failed(
      "open the app to log in", "the Keychain answered \(status) for the session of \(originOf(node))",
      region: "usage", severity: .warn)
  }
  return session
}
