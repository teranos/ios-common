import Foundation
import SacredError
import Sentry

// "the island is too critical. we need observability into the thing"
//
// 「[Opus 5.5] Every failure of the island is one SacredError (teranos/sacred-error), and」
// 「[Opus 5.5] each is made here, which is the one place it is sent from: to the app's」
// 「[Opus 5.5] Sentry project, where it is kept and raised. The caller holds the same」
// 「[Opus 5.5] value and shows it where it happened. Nothing of the island prints a failure」
// 「[Opus 5.5] and carries on, and nothing turns one into words on its way across.」
enum Island {
  // 「[Opus 5.5] Where failures are sent: Info.plist's IslandSentry, the DSN of the app's」
  // 「[Opus 5.5] Sentry project, written when the app is built (apple/ios-project.py)」
  // 「[Opus 5.5] from the app's ISLAND_SENTRY_DSN.」
  private static var dsn: String? {
    said("IslandSentry")
  }

  /// What the app says of itself in its Info.plist, written when it is built
  /// (apple/ios-project.py, from the app's apple.json): the one place the
  /// island learns whose it is.
  static func said(_ key: String) -> String? {
    Bundle.main.object(forInfoDictionaryKey: key) as? String
  }

  // "each adding things only they can now"
  // 「[Fable 5.2] The island, as the layer that makes and receives Errors. The id, the」
  // 「[Fable 5.2] time, the source and the calling line are sacred-error's to say.」
  private static let here = Origin("island")
  // Touched on the main thread only.
  private static var started = false

  // Sentry is begun on the main thread as each process starts, before anything
  // can fail there: the app's at launch (WaitsTokens.begin), the widget's when
  // its bundle is made (IslandWidgets). Sentry begun on another thread starts
  // later, on the main thread, and what is sent before then is lost.
  static func start() {
    guard Thread.isMainThread else {
      DispatchQueue.main.async { start() }
      return
    }
    if started { return }
    started = true
    // A build that names no DSN is refused when it is made (ios-project.py),
    // so one that runs names one.
    SentrySDK.start { options in
      options.dsn = dsn
      options.releaseName = (said("IslandRelease") ?? "island") + "@" + build
    }
  }

  /// 「[Opus 5.5] The build this is, as the bundle names it.」
  static var build: String {
    Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "a build that names no version"
  }

  /// 「[Opus 5.5] A failure of the island, made and sent: what is returned is what was」
  /// 「[Opus 5.5] sent, and is what the caller throws or shows. Where the caller has」
  /// 「[Opus 5.5] nowhere to show it, it was sent all the same, so it may be let go of.」
  @discardableResult
  static func failed(
    _ title: String, _ why: String, region: String, severity: Severity = .error, raw: String? = nil,
    file: String = #fileID, line: Int = #line
  ) -> SacredError {
    let error = here.make(
      What(severity: severity, context: Context(surface: "island", region: region), title: title, why: why, raw: raw),
      file: file, line: line)
    send(error)
    return error
  }

  // "it means threaded through"
  // "each step in the thread should only say their thing, nothing more"
  /// 「[Fable 5.2] What another layer answered when it did not do what was asked: its Error」
  /// 「[Fable 5.2] as it made it, passed on with the island's one line, and sent. An answer」
  /// 「[Fable 5.2] that is no Error is the island's finding, with the answer whole as its raw.」
  /// 「[Fable 5.2] This is every hop: receive, pass, show.」
  @discardableResult
  static func received(
    _ asked: String, _ answered: Data, hop: String, file: String = #fileID, line: Int = #line
  ) -> SacredError {
    let error = here.receive(asked, answered, file: file, line: line).pass(hop)
    send(error)
    return error
  }

  // "and it should be A2UI native as well"
  /// 「[Opus 5.5] The same, where the other layer answers as A2UI v1.0's error message: received as」
  /// 「[Opus 5.5] one (sacred-error's receiveA2UI), passed on with the island's one line, and sent.」
  @discardableResult
  static func receivedA2UI(
    _ asked: String, _ answered: Data, hop: String, file: String = #fileID, line: Int = #line
  ) -> SacredError {
    let error = here.receiveA2UI(asked, answered, file: file, line: line).pass(hop)
    send(error)
    return error
  }

  /// 「[Opus 5.5] What another layer threw, as the island's: a SacredError stays the one」
  /// 「[Opus 5.5] it is, and was sent when it was made; anything else is made one here,」
  /// 「[Opus 5.5] with what it said and what it is.」
  @discardableResult
  static func failed(
    _ title: String, from error: Error, region: String, severity: Severity = .error,
    file: String = #fileID, line: Int = #line
  ) -> SacredError {
    if let sacred = error as? SacredError { return sacred }
    return failed(
      title, error.localizedDescription, region: region, severity: severity, raw: String(reflecting: error),
      file: file, line: line)
  }

  private static func send(_ error: SacredError) {
    let event = Event(level: level(error.severity))
    event.message = SentryMessage(formatted: error.title)
    event.tags = ["surface": error.context.surface, "region": error.context.region ?? "", "build": build]
    // 「[Opus 5.5] One issue for one failure, whatever its words said this time.」
    event.fingerprint = [error.context.region ?? "", error.title]
    var whole: [String: Any] = [
      "id": error.id, "why": error.why, "at": error.at, "location": error.location ?? "", "raw": error.raw ?? "",
    ]
    whole["trace"] = error.trace
    event.context = ["sacred_error": whole]
    // Sent once Sentry is begun: where it is not yet, on the main thread,
    // after it is.
    if SentrySDK.isEnabled {
      SentrySDK.capture(event: event)
    } else {
      DispatchQueue.main.async {
        start()
        SentrySDK.capture(event: event)
      }
    }
  }

  /// 「[Opus 5.5] Sends what is waiting before the process is let go of: a press runs in a」
  /// 「[Opus 5.5] process the system suspends as soon as the press returns.」
  // "deal with the silence overpowering the loud"
  //
  // A step the island takes, kept with Sentry as a breadcrumb: a failure sent
  // after it carries the steps that led to it, and a step that never ended is
  // the last one named.
  static func step(_ what: String, region: String) {
    let crumb = Breadcrumb(level: .info, category: "island." + region)
    crumb.message = what
    SentrySDK.addBreadcrumb(crumb)
  }

  static func flush() {
    SentrySDK.flush(timeout: 2)
  }

  private static func level(_ severity: Severity) -> SentryLevel {
    switch severity {
    case .info: return .info
    case .warn: return .warning
    case .error: return .error
    case .panic: return .fatal
    }
  }
}
