import ActivityKit
import AppIntents
import Foundation
import SacredError

// "so an approval is its own thing, and should be an rns thing, and should require face id"
// "no, i also dont see simple questions bypassing face id"

/// 「[Opus 5.6] An approval as it stands on the phone: what the service said of it, and where its press is.」
struct Approves: Codable, Hashable {
  var word: String
  var question: String
  /// 「[Opus 5.6] None while it waits for a press.」
  var stands: Stands?

  enum Stands: String, Codable, Hashable {
    case sending, received, denied
  }
}

/// 「[Opus 5.6] How the service answered a press on an approval.」
enum Heard {
  case taken
  /// 「[Opus 5.6] It said no, and nothing more is to be pressed: its time is over, it was ended, or it has an answer.」
  case over(SacredError, says: String)
  /// 「[Opus 5.6] It said no, and it can be pressed again.」
  case no(SacredError, says: String)
  /// 「[Opus 5.6] It said nothing, or broke: whether it has the press is not known.」
  case silent(SacredError)
}

/// 「[Opus 5.6] The press and what is on the island as it goes, the same for a yes and a no.」
@available(iOS 17.2, *)
struct Pressing {
  let activity: Activity<WaitsAttributes>
  let approval: Approves
  /// 「[Opus 5.6] The service's name of it, which the face signs.」
  let start: String

  /// 「[Opus 5.6] says is what stands in the question's place, none where the question does.」
  func stands(_ at: Approves.Stands?, says: String? = nil, failure: SacredError? = nil) async {
    var state = activity.content.state
    var now = approval
    now.stands = at
    state.approval = now
    state.told = says
    state.failure = nil
    if let failure {
      do {
        state.failure = try JSONDecoder().decode(JSON.self, from: JSONEncoder().encode(failure))
      } catch {
        Island.failed("a press's Error was not kept on the island", from: error, region: "press")
      }
    }
    await activity.update(ActivityContent(state: state, staleDate: activity.content.staleDate))
    await InFront.shows(now, says, of: activity.id)
  }

  func leaves() async {
    await activity.end(activity.content, dismissalPolicy: .immediate)
    await InFront.leaves(of: activity.id)
  }

  /// 「[Opus 5.6] As the app starts: a press it was answering as it was last ended. Whether the service has it is not known,」
  /// 「[Opus 5.6] and it can be pressed again: the service takes the same answer twice.」
  static func cutOff(_ activity: Activity<WaitsAttributes>) async {
    guard let approval = activity.content.state.approval, let at = approval.stands,
      let start = activity.attributes.activity, PressesInHand.take(activity.id)
    else { return }
    defer { PressesInHand.give(activity.id) }
    let pressing = Pressing(activity: activity, approval: approval, start: start)
    if at == .received { return await pressing.leaves() }
    let failure = Island.failed(
      "a press was cut off", "the app was ended before the service answered \(activity.attributes.waits)", region: "press",
      severity: .warn)
    await pressing.stands(
      nil, says: "RNS did not answer.\nNot known if it has your \(at == .denied ? "no" : "yes").", failure: failure)
  }

  /// 「[Opus 5.6] For as long as it is read.」
  static func reads(_ seconds: Double) async {
    do {
      try await Task.sleep(nanoseconds: UInt64(seconds * 1_000_000_000))
    } catch {
      Island.failed("what stood on the island was not left there to read", from: error, region: "press", severity: .info)
    }
  }
}

/// 「[Opus 5.6] The approval standing as activity, taken in hand: none, with why, where it cannot be pressed.」
@available(iOS 17.2, *)
func approvalInHand(_ activity: String) -> Result<Pressing, SacredError> {
  func not(_ why: String) -> Result<Pressing, SacredError> {
    .failure(Island.failed("an approval was not pressed", why, region: "press", severity: .warn))
  }
  guard let stands = Activity<WaitsAttributes>.activities.first(where: { $0.id == activity }) else {
    return not("\(activity) no longer stands here")
  }
  guard let approval = stands.content.state.approval, let start = stands.attributes.activity else {
    return not("\(stands.attributes.waits) is no approval the service started")
  }
  guard approval.stands == nil, PressesInHand.take(activity) else {
    return not("\(stands.attributes.waits) is being answered already")
  }
  return .success(Pressing(activity: stands, approval: approval, start: start))
}

// "also, i wish to see what happens when you either tap approve or deny, the warning tape should go away on approve and the green part should just dislace the red deny and wait until we like know the server received it"
@available(iOS 17.2, *)
struct PressApprove: LiveActivityIntent {
  static var title: LocalizedStringResource = "Approve"
  static var isDiscoverable: Bool = false
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication
  // 「[Opus 5.6] iOS asks for no face over a closed island: the app comes to the front for it.」
  @available(iOS 26.0, *)
  static var supportedModes: IntentModes { [.background, .foreground(.dynamic)] }

  @Parameter(title: "The approval")
  var activity: String

  init() {}
  init(activity: String) { self.activity = activity }

  func perform() async throws -> some IntentResult {
    defer { Island.flush() }
    let pressing: Pressing
    switch approvalInHand(activity) {
    case .success(let taken): pressing = taken
    case .failure(let refused):
      await nowhereToShow(refused, because: "what stands on the island says it already")
      return .result()
    }
    // 「[Opus 5.6] Said while the press is answered: awaited first, it held the colours and the face for as long as the」
    // 「[Opus 5.6] node took to answer, 10 seconds at most.」
    let told = Task { await waitsIsHeard("pressed approve of=\(pressing.activity.attributes.waits)") }
    let signature: Data
    do {
      if #available(iOS 26.0, *) { try await continueInForeground(alwaysConfirm: false) }
      await InFront.comes(pressing.approval, of: activity)
      await ServiceTokens.hasTheFace(within: 5)
      signature = try await FaceKey.signs(pressing.start)
    } catch {
      let failure = Island.failed("there was no face, so no yes", from: error, region: "face", severity: .warn)
      await shows(failure, on: pressing, as: nil, says: "No face, so no yes.")
      await Pressing.reads(2)
      await pressing.stands(nil)
      await InFront.leaves(of: activity)
      PressesInHand.give(activity)
      await told.value
      return .result()
    }
    await pressing.stands(.sending)
    switch await ServiceTokens.answers(pressing.start, approved: true, signature: signature) {
    case .taken:
      await pressing.stands(.received)
      await Pressing.reads(1.8)
      await pressing.leaves()
      await waitsIsHeard("press-done approve of=\(pressing.activity.attributes.waits)")
    case .over(let failure, let says):
      await shows(failure, on: pressing, as: nil, says: says)
      await Pressing.reads(4)
      await pressing.leaves()
    case .no(let failure, let says):
      await shows(failure, on: pressing, as: nil, says: says)
      await Pressing.reads(4)
      await InFront.leaves(of: activity)
    case .silent(let failure):
      await shows(failure, on: pressing, as: nil, says: "RNS did not answer.\nNot known if it has your yes.")
      await Pressing.reads(4)
      await InFront.leaves(of: activity)
    }
    PressesInHand.give(activity)
    await told.value
    return .result()
  }
}

// 「[Opus 5.6] Before iOS 26 there is one way to bring the app to the front: as the press runs.」
@available(iOS, deprecated: 26.0)
@available(iOS 17.2, *)
extension PressApprove {
  static var openAppWhenRun: Bool { true }
}

// "and the reverse for red, on red, we keep the tap, and the green becomes red, and a deny should leave faster than an approve."
@available(iOS 17.2, *)
struct PressDeny: LiveActivityIntent {
  static var title: LocalizedStringResource = "Deny"
  static var isDiscoverable: Bool = false
  static var authenticationPolicy: IntentAuthenticationPolicy = .requiresLocalDeviceAuthentication

  @Parameter(title: "The approval")
  var activity: String

  init() {}
  init(activity: String) { self.activity = activity }

  func perform() async throws -> some IntentResult {
    defer { Island.flush() }
    let pressing: Pressing
    switch approvalInHand(activity) {
    case .success(let taken): pressing = taken
    case .failure(let refused):
      await nowhereToShow(refused, because: "what stands on the island says it already")
      return .result()
    }
    let told = Task { await waitsIsHeard("pressed deny of=\(pressing.activity.attributes.waits)") }
    await pressing.stands(.denied)
    async let read: Void = Pressing.reads(0.9)
    let heard = await ServiceTokens.answers(pressing.start, approved: false, signature: nil)
    await read
    switch heard {
    case .taken:
      await pressing.leaves()
      await waitsIsHeard("press-done deny of=\(pressing.activity.attributes.waits)")
    case .over(let failure, let says):
      await shows(failure, on: pressing, as: nil, says: says)
      await Pressing.reads(4)
      await pressing.leaves()
    case .no(let failure, let says):
      await shows(failure, on: pressing, as: nil, says: says)
    case .silent(let failure):
      await shows(failure, on: pressing, as: nil, says: "RNS did not answer.\nNot known if it has your no.")
    }
    PressesInHand.give(activity)
    await told.value
    return .result()
  }
}

/// 「[Opus 5.6] A press on an approval that was not done, in the question's place. A tap opens the whole Error.」
@available(iOS 17.2, *)
func shows(_ failure: SacredError, on pressing: Pressing, as stands: Approves.Stands?, says: String) async {
  await pressing.stands(stands, says: says, failure: failure)
  await waitsIsHeard("press-not-done of=\(pressing.activity.attributes.waits): \(failure.title)")
}
