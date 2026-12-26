import ActivityKit
import AppIntents
import Foundation
import LocalAuthentication
import Security
import os

private let said = Logger(subsystem: "nl.sbvh.facetest", category: "face")

struct FaceAttributes: ActivityAttributes {
  struct ContentState: Codable, Hashable { var says: String }
  var tape = false
}

func say(_ words: String) async {
  said.log("FACE \(words, privacy: .public)")
  for one in Activity<FaceAttributes>.activities {
    await one.update(ActivityContent(state: .init(says: words), staleDate: nil))
  }
}

private func told(_ error: any Error) -> String {
  let e = error as NSError
  return "\(e.domain) \(e.code) \(e.localizedDescription)"
}

private func asksForTheFace() async -> String {
  let context = LAContext()
  var cannot: NSError?
  guard context.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: &cannot) else {
    return "cannot: \(cannot.map { told($0) } ?? "no reason given")"
  }
  do {
    let yes = try await context.evaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, localizedReason: "Approve")
    return yes ? "FACE-YES" : "face-no"
  } catch { return "refused: \(told(error))" }
}

// 「[Opus 5.6] The app stays behind, and LAContext is asked from there.」
struct Here: LiveActivityIntent {
  static var title: LocalizedStringResource = "Here"
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  func perform() async throws -> some IntentResult {
    await say("here pressed")
    await say("here " + asksForTheFace())
    return .result()
  }
}

// 「[Opus 5.6] The app stays behind, and signs with a key the phone gives only to the face.」
struct Signs: LiveActivityIntent {
  static var title: LocalizedStringResource = "Signs"
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  func perform() async throws -> some IntentResult {
    await say("signs pressed")
    await say("signs " + signed())
    return .result()
  }
}

// 「[Opus 5.6] The app may come to the front, and does so for the face.」
struct Front: LiveActivityIntent {
  static var title: LocalizedStringResource = "Front"
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  static var supportedModes: IntentModes { [.background, .foreground(.dynamic)] }
  func perform() async throws -> some IntentResult {
    await say("front pressed")
    do {
      try await continueInForeground(alwaysConfirm: false)
      await say("front is in front")
    } catch {
      await say("front not in front: \(told(error))")
      return .result()
    }
    await say("front " + asksForTheFace())
    return .result()
  }
}

private let keyName = Data("nl.sbvh.facetest.key".utf8)

func makeKey() -> String {
  SecItemDelete([kSecClass: kSecClassKey, kSecAttrApplicationTag: keyName] as CFDictionary)
  var why: Unmanaged<CFError>?
  guard
    let only = SecAccessControlCreateWithFlags(
      nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .biometryCurrentSet], &why)
  else { return "no access control: \(String(describing: why?.takeRetainedValue()))" }
  let asks: [CFString: Any] = [
    kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom, kSecAttrKeySizeInBits: 256,
    kSecAttrTokenID: kSecAttrTokenIDSecureEnclave,
    kSecPrivateKeyAttrs: [kSecAttrIsPermanent: true, kSecAttrApplicationTag: keyName, kSecAttrAccessControl: only],
  ]
  guard SecKeyCreateRandomKey(asks as CFDictionary, &why) != nil else {
    // 「[Opus 5.6] The Simulator has no such key: a secret under the same lock stands in for it.」
    SecItemDelete([kSecClass: kSecClassGenericPassword, kSecAttrService: "facetest"] as CFDictionary)
    let kept = SecItemAdd(
      [kSecClass: kSecClassGenericPassword, kSecAttrService: "facetest", kSecAttrAccessControl: only, kSecValueData: Data("secret".utf8)]
        as CFDictionary, nil)
    return "no key: \(String(describing: why?.takeRetainedValue())); a secret in its place: \(kept)"
  }
  return "key made"
}

private func signed() async -> String {
  await Task.detached {
    var found: CFTypeRef?
    let status = SecItemCopyMatching(
      [kSecClass: kSecClassKey, kSecAttrApplicationTag: keyName, kSecReturnRef: true] as CFDictionary, &found)
    if status == errSecItemNotFound {
      var secret: CFTypeRef?
      let read = SecItemCopyMatching([kSecClass: kSecClassGenericPassword, kSecAttrService: "facetest", kSecReturnData: true] as CFDictionary, &secret)
      return read == errSecSuccess ? "secret was read" : "secret refused: \(read) \(SecCopyErrorMessageString(read, nil) as String? ?? "")"
    }
    guard status == errSecSuccess, let found else { return "no key found: \(status)" }
    var why: Unmanaged<CFError>?
    guard
      let signature = SecKeyCreateSignature(
        found as! SecKey, .ecdsaSignatureMessageX962SHA256, Data("approve".utf8) as CFData, &why)
    else { return "refused: \(String(describing: why?.takeRetainedValue()))" }
    return "SIGNED \(CFDataGetLength(signature)) bytes"
  }.value
}
