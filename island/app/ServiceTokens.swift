import Foundation

// "why cant the service, the lambda own this"
// "why cant i have something that is absolutely dependable and reliable, even when QNTX is down"
//
// 「[Opus 5.5] The tokens Apple gives this phone, handed to remote-notification-service as they are handed to the node,」
// 「[Opus 5.5] so the service reaches the phone without the node. The app names the service's PhoneService, its secret and」
// 「[Opus 5.5] the phone's name under RemoteNotificationService in its Info.plist; an app that names none hands nothing.」
enum ServiceTokens {
  private struct PhoneService {
    let url: URL
    let secret: String
    let phone: String
  }

  private static let phoneService: PhoneService? = {
    guard let held = Bundle.main.object(forInfoDictionaryKey: "RemoteNotificationService") as? [String: String],
      let url = held["url"].flatMap(URL.init(string:)), let secret = held["secret"], let phone = held["phone"],
      !secret.isEmpty, !phone.isEmpty
    else { return nil }
    return PhoneService(url: url, secret: secret, phone: phone)
  }()

  private static let turn = DispatchQueue(label: "service.tokens")
  // 「[Opus 5.5] By what it is of, the phone's own under the empty name and an activity's under its own: the newest」
  // 「[Opus 5.5] token Apple gave, and the one the service took. Only the newest is ever handed.」
  private static var newest: [String: String] = [:]
  private static var taken: [String: String] = [:]
  // "that an approval rns should be it's own separate thing, that does require face id"
  // 「[Opus 5.6] The public half of FaceKey, handed with the phone's own token, and the one the service took.」
  private static var face: String?
  private static var faceTaken: String?
  // 「[Opus 5.6] The one the service took last, kept over the app's end: hasTheFace waits only for a new one.」
  private static let faceKept = "nl.sbvh.approval.face.taken"
  // 「[Opus 5.5] One hand-over at a time, so an older token is never handed after a newer one.」
  private static var handing = false
  private static var refused = 0
  // 「[Opus 5.5] Set when the app comes to the front during a wait: the wait ends, and what is owed is handed now.」
  private static var hurry = false

  /// 「[Opus 5.5] Hands token to the service: the phone's own where activity is nil, else the token of that activity, by」
  /// 「[Opus 5.5] the name the service gave it.」
  static func hand(token: String, activity: String?) {
    guard phoneService != nil else { return }
    turn.sync { newest[activity ?? ""] = token }
    again()
  }

  /// 「[Opus 5.5] Hands what the service has not taken: after a token, and when the app comes to the front.」
  static func again() {
    guard let phoneService else { return }
    let begins: Bool = turn.sync {
      if handing {
        // 「[Opus 5.5] A worker is going: it is woken, and asks again without the wait it had grown.」
        hurry = true
        refused = 0
        return false
      }
      handing = true
      return true
    }
    guard begins else { return }
    Task {
      while true {
        // 「[Opus 5.6] Read each time around: the face on the phone may be set anew while a hand-over waits.」
        let half = FaceKey.point()?.base64EncodedString()
        turn.sync { face = half }
        // 「[Opus 5.5] Every token owed, and the worker done when there is none, in one turn: a token handed」
        // 「[Opus 5.5] meanwhile is either seen here or starts a worker of its own. A wake-up from here on is kept.」
        let owed: [String] = turn.sync {
          let all = newest.filter { taken[$0.key] != $0.value || ($0.key.isEmpty && face != faceTaken) }.map { $0.key }
          if all.isEmpty {
            handing = false
            refused = 0
          }
          hurry = false
          return all
        }
        if owed.isEmpty { return }
        // 「[Opus 5.5] Each is asked once a pass, so one the service keeps refusing never holds up the others.」
        var anyRefused = false
        for key in owed {
          // 「[Opus 5.5] The token is read as it is handed, so one Apple replaced during this pass is never sent.」
          guard let token: String = turn.sync(execute: { newest[key] }) else { continue }
          var body: [String: String] = ["phone": phoneService.phone, "token": token]
          if key.isEmpty { body["face"] = half } else { body["activity"] = key }
          switch await said(body, to: phoneService) {
          case .taken:
            turn.sync {
              taken[key] = token
              if key.isEmpty {
                faceTaken = half
                UserDefaults.standard.set(half, forKey: faceKept)
              }
            }
          case .notGoing:
            // 「[Opus 5.5] The service has no such start going: this token is of nothing it holds, and is not」
            // 「[Opus 5.5] handed again. Its failure was sent.」
            turn.sync {
              taken[key] = token
              if key.isEmpty { faceTaken = half }
            }
          case .refused:
            anyRefused = true
          }
        }
        if !anyRefused { continue }
        // 「[Opus 5.5] Refused: asked again after a wait that doubles, ten minutes at most, or at once when woken.」
        let wait: UInt64 = turn.sync {
          refused += 1
          return min(600, UInt64(5) << UInt64(min(refused - 1, 7)))
        }
        for _ in 0..<wait {
          if turn.sync(execute: { hurry }) { break }
          do {
            try await Task.sleep(nanoseconds: 1_000_000_000)
          } catch {
            Island.failed("handing the service a token was called off", from: error, region: "tokens")
            turn.sync { handing = false }
            return
          }
        }
      }
    }
  }

  /// 「[Opus 5.6] Until the service has the face this phone signs with: at once where it has, and where it does not come to」
  /// 「[Opus 5.6] it in time, the service says so of the answer (REASON_NO_FACE).」
  @available(iOS 17.2, *)
  static func hasTheFace(within seconds: Int) async {
    guard phoneService != nil, let half = FaceKey.point()?.base64EncodedString() else { return }
    if UserDefaults.standard.string(forKey: faceKept) == half { return }
    again()
    for _ in 0..<(seconds * 4) {
      if turn.sync(execute: { faceTaken }) == half { return }
      await Pressing.reads(0.25)
    }
  }

  private enum Said {
    case taken, notGoing, refused
  }

  /// 「[Opus 5.5] A press on an activity the service started, by the name it gave it: the service keeps it as the」
  /// 「[Opus 5.5] answer its caller reads. Throws the SacredError of what it answered when it did not.」
  static func pressed(_ activity: String, _ action: Any) async throws {
    guard let phoneService else {
      throw Island.failed(
        "the service names no PhoneService here", "pressed on \(activity), and this build names no RemoteNotificationService",
        region: "press")
    }
    // 「[Fable 5.2] Press is the person's answer.」 PhoneService/Press, as the contract (proto/rns/v1/rns.proto) says it.
    let context = ((action as? [String: Any])?["action"] as? [String: Any])?["context"] as? [String: Any]
    let proposal = context?["proposal"] as? String ?? ""
    let option = (context?["stands"] as? [String: Any])?["option"] as? String ?? ""
    var request = URLRequest(url: phoneService.url.appendingPathComponent("rns.v1.PhoneService/Press"))
    request.httpMethod = "POST"
    request.timeoutInterval = 20
    request.setValue("Bearer \(phoneService.secret)", forHTTPHeaderField: "authorization")
    request.setValue("application/json", forHTTPHeaderField: "content-type")
    let answered: Data
    let response: URLResponse
    do {
      request.httpBody = try JSONSerialization.data(withJSONObject: [
        "phone": phoneService.phone, "start": activity, "proposal": proposal, "option": option, "action": action,
      ])
      (answered, response) = try await URLSession.shared.data(for: request)
    } catch {
      throw Island.failed("the service was not reached with a press", from: error, region: "press")
    }
    let status = (response as? HTTPURLResponse)?.statusCode ?? 0
    guard status == 200 else {
      throw Island.failed(
        "the service did not take the press", "it answered \(status): \(String(decoding: answered, as: UTF8.self))",
        region: "press")
    }
  }

  // "and the green part should just dislace the red deny and wait until we like know the server received it"
  /// 「[Opus 5.6] Answers the approval the service named start, with the face's signature under a yes.」
  static func answers(_ start: String, approved: Bool, signature: Data?) async -> Heard {
    guard let phoneService else {
      return .no(
        Island.failed(
          "the service names no PhoneService here", "answered \(start), and this build names no RemoteNotificationService",
          region: "press"), says: "This app does not know RNS.")
    }
    var request = URLRequest(url: phoneService.url.appendingPathComponent("rns.v1.PhoneService/Press"))
    request.httpMethod = "POST"
    request.timeoutInterval = 12
    request.setValue("Bearer \(phoneService.secret)", forHTTPHeaderField: "authorization")
    request.setValue("application/json", forHTTPHeaderField: "content-type")
    var said = [
      "phone": phoneService.phone, "start": start, "answer": approved ? "APPROVAL_APPROVED" : "APPROVAL_DENIED",
    ]
    said["signature"] = signature?.base64EncodedString()
    do {
      request.httpBody = try JSONSerialization.data(withJSONObject: said)
      let (answered, response) = try await URLSession.shared.data(for: request)
      return heard((response as? HTTPURLResponse)?.statusCode ?? 0, answered)
    } catch {
      return .silent(Island.failed("the service was not reached with an answer", from: error, region: "press"))
    }
  }

  /// 「[Opus 5.6] What the service's status and body say of an answer. Its refusals are the contract's (rns.proto, Reason).」
  static func heard(_ status: Int, _ answered: Data) -> Heard {
    if status == 200 { return .taken }
    let body = String(decoding: answered, as: UTF8.self)
    let failure = Island.failed(
      "the service did not take the answer", "it answered \(status): \(body)", region: "press",
      severity: (400..<500).contains(status) ? .warn : .error)
    guard (400..<500).contains(status) else { return .silent(failure) }
    let over = [
      "REASON_PAST_ITS_TIME": "Too late: its time is over.", "REASON_ENDED": "Too late: it was taken back.",
      "REASON_ANSWERED_ALREADY": "It has its answer already.", "REASON_NOT_GOING": "RNS does not know this one.",
    ]
    if let says = over.first(where: { body.contains($0.key) })?.value { return .over(failure, says: says) }
    return .no(failure, says: body.contains("REASON_NO_FACE") ? "RNS does not know this face." : "RNS did not take it.")
  }

  /// 「[Opus 5.5] Hands a token by the contract: RegisterActivity where it is an activity's, by the name the service gave」
  /// 「[Opus 5.5] the start, else RegisterPhone. The contract answers not_found as 404, which the service says of a start」
  /// 「[Opus 5.5] not going.」
  private static func said(_ body: [String: String], to phoneService: PhoneService) async -> Said {
    var said = ["phone": body["phone"] ?? "", "token": body["token"] ?? ""]
    var call = "rns.v1.PhoneService/RegisterPhone"
    said["face"] = body["face"]
    if let start = body["activity"] {
      said["start"] = start
      call = "rns.v1.PhoneService/RegisterActivity"
    }
    var request = URLRequest(url: phoneService.url.appendingPathComponent(call))
    request.httpMethod = "POST"
    request.setValue("Bearer \(phoneService.secret)", forHTTPHeaderField: "authorization")
    request.setValue("application/json", forHTTPHeaderField: "content-type")
    do {
      request.httpBody = try JSONSerialization.data(withJSONObject: said)
      let (answered, response) = try await URLSession.shared.data(for: request)
      let status = (response as? HTTPURLResponse)?.statusCode ?? 0
      if status == 200 { return .taken }
      Island.failed(
        "the service was not handed a token", "it answered \(status): \(String(decoding: answered, as: UTF8.self))",
        region: "tokens")
      if status == 404 { return .notGoing }
    } catch {
      Island.failed("the service was not handed a token", from: error, region: "tokens")
    }
    return .refused
  }
}
