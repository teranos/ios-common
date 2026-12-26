import Foundation
import LocalAuthentication
import Security

// "so an approval is its own thing, and should be an rns thing, and should require face id"
// "no, i also dont see simple questions bypassing face id"
/// 「[Opus 5.6] The key an approve is signed with. The Secure Enclave made it, holds it, and uses it only after the」
/// 「[Opus 5.6] person's face. It ends when the face on the phone is set anew, and another is made then.」
enum FaceKey {
  private static let name = Data("nl.sbvh.approval.face".utf8)
  private static let of = "nl.sbvh.approval.face.of"
  private static let turn = NSLock()
  private static var told = false

  /// 「[Opus 5.6] The key's public half, as RegisterPhoneRequest.face says it. nil where the phone has no face to ask:」
  /// 「[Opus 5.6] that was sent, and the service then takes no approve from it (REASON_NO_FACE).」
  static func point() -> Data? {
    turn.lock()
    defer { turn.unlock() }
    do {
      let key = try current()
      var why: Unmanaged<CFError>?
      guard let half = SecKeyCopyPublicKey(key), let point = SecKeyCopyExternalRepresentation(half, &why) else {
        throw refused(why, or: "it has no public half")
      }
      return point as Data
    } catch {
      // 「[Opus 5.6] Asked at every front of the app, sent once a start of it.」
      if !told { Island.failed("this phone cannot approve with a face", from: error, region: "face", severity: .warn) }
      told = true
      return nil
    }
  }

  /// 「[Opus 5.6] words signed after the person's face, which iOS asks for here: the app is in front, for iOS asks for no」
  /// 「[Opus 5.6] face over a closed island.」
  static func signs(_ words: String) async throws -> Data {
    try await Task.detached {
      guard let key = try kept() else { throw NoFace(why: "the phone holds no key of a face") }
      var why: Unmanaged<CFError>?
      guard
        let signature = SecKeyCreateSignature(key, .ecdsaSignatureMessageX962SHA256, Data(words.utf8) as CFData, &why)
      else { throw refused(why, or: "it signed nothing") }
      return signature as Data
    }.value
  }

  struct NoFace: Error, CustomStringConvertible {
    let why: String
    var description: String { why }
  }

  /// 「[Opus 5.6] The key of the face the phone knows now. Of another face, or of none, a new one is made.」
  private static func current() throws -> SecKey {
    let context = LAContext()
    var why: NSError?
    guard context.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: &why),
      let face = context.evaluatedPolicyDomainState
    else { throw why ?? NoFace(why: "the phone says no face") }
    if UserDefaults.standard.data(forKey: of) == face, let key = try kept() { return key }
    let gone = SecItemDelete([kSecClass: kSecClassKey, kSecAttrApplicationTag: name] as CFDictionary)
    guard gone == errSecSuccess || gone == errSecItemNotFound else {
      throw NSError(domain: NSOSStatusErrorDomain, code: Int(gone))
    }
    let key = try made()
    UserDefaults.standard.set(face, forKey: of)
    return key
  }

  private static func kept() throws -> SecKey? {
    let context = LAContext()
    context.localizedReason = "Approve"
    var found: CFTypeRef?
    let status = SecItemCopyMatching(
      [
        kSecClass: kSecClassKey, kSecAttrApplicationTag: name, kSecReturnRef: true, kSecUseAuthenticationContext: context,
      ] as CFDictionary, &found)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let found else {
      throw NSError(domain: NSOSStatusErrorDomain, code: Int(status))
    }
    guard CFGetTypeID(found) == SecKeyGetTypeID() else { throw NoFace(why: "what is kept under its name is no key") }
    return unsafeDowncast(found, to: SecKey.self)
  }

  private static func made() throws -> SecKey {
    var why: Unmanaged<CFError>?
    guard
      let only = SecAccessControlCreateWithFlags(
        nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .biometryCurrentSet], &why)
    else { throw refused(why, or: "no lock was made for it") }
    let asked: [CFString: Any] = [
      kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom, kSecAttrKeySizeInBits: 256,
      kSecAttrTokenID: kSecAttrTokenIDSecureEnclave,
      kSecPrivateKeyAttrs: [kSecAttrIsPermanent: true, kSecAttrApplicationTag: name, kSecAttrAccessControl: only],
    ]
    guard let key = SecKeyCreateRandomKey(asked as CFDictionary, &why) else { throw refused(why, or: "no key was made") }
    return key
  }

  private static func refused(_ why: Unmanaged<CFError>?, or nothing: String) -> any Error {
    why.map { $0.takeRetainedValue() as any Error } ?? NoFace(why: nothing)
  }
}
