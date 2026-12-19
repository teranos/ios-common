import Foundation
import SacredError

// 「[Opus 5.5] Sentry is not told of a drawing on a Mac: an Error the island makes is said here, whole.」
public enum Report {
  public static func start(node: String?, sender: String, dsn: String?, release: String, tags: [String: String]) {}
  public static func send(_ error: SacredError, _ begin: @escaping () -> Void) {
    FileHandle.standardError.write(Data("the island's Error: \(error)\n".utf8))
  }
  public static func step(_ what: String, category: String) {}
  public static func flush(timeout: TimeInterval) {}
}
