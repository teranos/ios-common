import CryptoKit
import DeviceCheck
import Foundation

// "make it so the system cannot lie"
//
// 「[Opus 5.5] The phone's key at the service's door: made by App Attest in the Secure Enclave, never leaving it, attested」
// 「[Opus 5.5] by Apple once over a challenge the door gave, and from then on signing exactly what the phone says there.」
// 「[Opus 5.5] The door takes from this phone only what this key signed, at a count above the last, once a caller vouched」
// 「[Opus 5.5] for the key (activity trust).」
actor PhoneKey {
  static let shared = PhoneKey()

  // 「[Opus 5.5] Where the key's id is kept: it names the key and opens nothing, as the key never leaves the Secure Enclave.」
  private static let keptAs = "RemoteNotificationService.key"
  // 「[Opus 5.5] One request at a time: each is signed at the next count, and sent before the next is signed.」
  private var tail: Task<Void, Never>?

  /// 「[Opus 5.5] Says body at the door, signed by the phone's key, and answers what the door answered.」
  func say(_ body: Data, at door: URL, as phone: String, timeout: TimeInterval) async throws -> (Data, Int) {
    let before = tail
    let mine = Task { () async throws -> (Data, Int) in
      _ = await before?.result
      return try await self.signedAndSent(body, door, phone, timeout)
    }
    tail = Task { _ = await mine.result }
    return try await mine.value
  }

  private func signedAndSent(_ body: Data, _ door: URL, _ phone: String, _ timeout: TimeInterval) async throws -> (Data, Int) {
    let attest = DCAppAttestService.shared
    guard attest.isSupported else {
      throw Island.failed(
        "this phone cannot sign what it says", "App Attest is not supported here: a simulator, or no Secure Enclave",
        region: "key")
    }
    let key = try await self.key(attest, door, phone, timeout)
    let assertion: Data
    do {
      assertion = try await attest.generateAssertion(key, clientDataHash: Data(SHA256.hash(data: body)))
    } catch {
      // 「[Opus 5.5] A key the system no longer holds is made anew and attested on the next request.」
      if (error as? DCError)?.code == .invalidKey { UserDefaults.standard.removeObject(forKey: Self.keptAs) }
      throw Island.failed("the phone's key did not sign what it says", from: error, region: "key")
    }
    return try await Self.post(body, door, timeout, signature: assertion.base64EncodedString())
  }

  /// 「[Opus 5.5] The key's id, made and attested where there is none: the door keeps it until a caller vouches for it.」
  private func key(_ attest: DCAppAttestService, _ door: URL, _ phone: String, _ timeout: TimeInterval) async throws -> String {
    if let kept = UserDefaults.standard.string(forKey: Self.keptAs) { return kept }
    let made: String
    do {
      made = try await attest.generateKey()
    } catch {
      throw Island.failed("the phone made no key", from: error, region: "key")
    }
    let (asked, askedStatus) = try await Self.post(
      try JSONSerialization.data(withJSONObject: ["phone": phone, "challenge": true]), door, timeout, signature: nil)
    guard askedStatus == 200 else {
      throw Island.received("remote-notification-service", ServiceTokens.errorOf(asked), hop: "island key challenge")
    }
    guard let said = try JSONSerialization.jsonObject(with: asked) as? [String: Any],
      let challenge = said["challenge"] as? String, let given = Data(base64Encoded: challenge)
    else {
      throw Island.failed(
        "the door gave no challenge", "it answered 200 with no challenge in base64", region: "key",
        raw: String(decoding: asked, as: UTF8.self))
    }
    let attestation: Data
    do {
      attestation = try await attest.attestKey(made, clientDataHash: Data(SHA256.hash(data: given)))
    } catch {
      throw Island.failed("Apple did not attest the phone's key", from: error, region: "key")
    }
    let (answered, status) = try await Self.post(
      try JSONSerialization.data(withJSONObject: [
        "phone": phone,
        "attest": ["key": made, "attestation": attestation.base64EncodedString(), "challenge": challenge],
      ]), door, timeout, signature: nil)
    guard status == 202 else {
      throw Island.received("remote-notification-service", ServiceTokens.errorOf(answered), hop: "island key attested")
    }
    UserDefaults.standard.set(made, forKey: Self.keptAs)
    return made
  }

  private static func post(_ body: Data, _ door: URL, _ timeout: TimeInterval, signature: String?) async throws -> (Data, Int) {
    var request = URLRequest(url: door)
    request.httpMethod = "POST"
    request.timeoutInterval = timeout
    request.setValue("application/json", forHTTPHeaderField: "content-type")
    if let signature { request.setValue(signature, forHTTPHeaderField: "x-app-attest") }
    request.httpBody = body
    do {
      let (answered, response) = try await URLSession.shared.data(for: request)
      return (answered, (response as? HTTPURLResponse)?.statusCode ?? 0)
    } catch {
      throw Island.failed("the service's door was not reached", from: error, region: "key")
    }
  }
}
