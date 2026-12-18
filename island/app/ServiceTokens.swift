import Foundation

// "why cant the service, the lambda own this"
// "why cant i have something that is absolutely dependable and reliable, even when QNTX is down"
//
// 「[Opus 5.5] The tokens Apple gives this phone, handed to remote-notification-service as they are handed to the node,」
// 「[Opus 5.5] so the service reaches the phone without the node. The app names the service's phone door, its secret and」
// 「[Opus 5.5] the phone's name under RemoteNotificationService in its Info.plist; an app that names none hands nothing.」
enum ServiceTokens {
  private struct Door {
    let url: URL
    let secret: String
    let phone: String
  }

  private static let door: Door? = {
    guard let held = Bundle.main.object(forInfoDictionaryKey: "RemoteNotificationService") as? [String: String],
      let url = held["url"].flatMap(URL.init(string:)), let secret = held["secret"], let phone = held["phone"],
      !secret.isEmpty, !phone.isEmpty
    else { return nil }
    return Door(url: url, secret: secret, phone: phone)
  }()

  private static let turn = DispatchQueue(label: "service.tokens")
  // 「[Opus 5.5] What the service took, by what it is of: the phone's own under the empty name, an activity's under its own.」
  private static var taken: [String: String] = [:]

  /// 「[Opus 5.5] Hands token to the service: the phone's own where activity is nil, else the token of that activity, by」
  /// 「[Opus 5.5] the name the service gave it. One the service took already is not handed again.」
  static func hand(token: String, activity: String?) {
    guard let door else { return }
    let key = activity ?? ""
    guard turn.sync(execute: { taken[key] != token }) else { return }
    var body: [String: String] = ["phone": door.phone, "token": token]
    if let activity { body["activity"] = activity }
    Task {
      for wait in [0, 5, 30, 120] as [UInt64] {
        if wait > 0 {
          do {
            try await Task.sleep(nanoseconds: wait * 1_000_000_000)
          } catch {
            Island.failed("handing the service a token was called off", from: error, region: "tokens")
            return
          }
        }
        if await said(body, to: door) {
          turn.sync { taken[key] = token }
          return
        }
      }
    }
  }

  private static func said(_ body: [String: String], to door: Door) async -> Bool {
    var request = URLRequest(url: door.url)
    request.httpMethod = "POST"
    request.setValue("Bearer \(door.secret)", forHTTPHeaderField: "authorization")
    request.setValue("application/json", forHTTPHeaderField: "content-type")
    do {
      request.httpBody = try JSONSerialization.data(withJSONObject: body)
      let (answered, response) = try await URLSession.shared.data(for: request)
      let status = (response as? HTTPURLResponse)?.statusCode ?? 0
      if status == 200 { return true }
      Island.failed(
        "the service was not handed a token", "it answered \(status): \(String(decoding: answered, as: UTF8.self))",
        region: "tokens")
    } catch {
      Island.failed("the service was not handed a token", from: error, region: "tokens")
    }
    return false
  }
}
