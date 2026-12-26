import ActivityKit
import AppIntents
import Foundation
import LocalAuthentication
import Security
import os

// "so an approval is its own thing, and should be an rns thing, and should require face id"
// 「[Opus 5.6] A test, not for main: which of three presses asks for the face on an unlocked phone, and does the app」
// 「[Opus 5.6] open for it. What iOS answers stands on the island, in iOS's own words.」

private let said = Logger(subsystem: "nl.sbvh.facetest", category: "face")

@available(iOS 26.0, *)
struct FaceAttributes: ActivityAttributes {
  struct ContentState: Codable, Hashable {
    var says: String
    var rim: Bool? = nil
  }
}

let faceAsks = "Is T yours? Claude sessions on T then speak as you on Q."

@available(iOS 26.0, *)
func say(_ words: String) async {
  said.log("FACE \(words, privacy: .public)")
  for one in Activity<FaceAttributes>.activities {
    await one.update(ActivityContent(state: .init(says: words), staleDate: nil))
  }
}

func faceSaid(_ words: String) { said.log("FACE \(words, privacy: .public)") }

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
    return yes ? "asked your face, and had it" : "asked, and it was not your face"
  } catch { return "refused: \(told(error))" }
}

// 「[Opus 5.6] The app stays behind, and LAContext is asked from there.」
@available(iOS 26.0, *)
struct Here: LiveActivityIntent {
  static var title: LocalizedStringResource = "Here"
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  func perform() async throws -> some IntentResult {
    await say("1 pressed")
    await say("1 " + asksForTheFace())
    return .result()
  }
}

// 「[Opus 5.6] The app stays behind, and signs with a key the phone gives only to the face.」
@available(iOS 26.0, *)
struct Signs: LiveActivityIntent {
  static var title: LocalizedStringResource = "Signs"
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  func perform() async throws -> some IntentResult {
    await say("2 pressed")
    await say("2 " + signed())
    return .result()
  }
}

// 「[Opus 5.6] The app may come to the front, and does so for the face.」
@available(iOS 26.0, *)
struct Front: LiveActivityIntent {
  static var title: LocalizedStringResource = "Front"
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  static var supportedModes: IntentModes { [.background, .foreground(.dynamic)] }
  func perform() async throws -> some IntentResult {
    await say("3 pressed")
    do {
      try await continueInForeground(alwaysConfirm: false)
      await say("3 opened the app")
    } catch {
      await say("3 did not open the app: \(told(error))")
      return .result()
    }
    await say("3 " + asksForTheFace())
    return .result()
  }
}

private let keyName = Data("face-test.key".utf8)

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
    return "signed with your face's key, \(CFDataGetLength(signature)) bytes"
  }.value
}
