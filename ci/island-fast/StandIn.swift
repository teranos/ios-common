import Foundation

// 「[Opus 5.5] What the island names of ActivityKit, which no Mac has. Nothing stands here, so a press finds nothing.」
protocol ActivityAttributes: Codable {
  associatedtype ContentState: Codable & Hashable
}

struct ActivityContent<State> {
  let state: State
  let staleDate: Date?
}

enum Dismissal {
  case immediate
  case after(Date)
}

struct Activity<Attributes: ActivityAttributes> {
  static var activities: [Activity] { [] }
  let id: String
  let attributes: Attributes
  let content: ActivityContent<Attributes.ContentState>
  func update(_ content: ActivityContent<Attributes.ContentState>) async {}
  func end(_ content: ActivityContent<Attributes.ContentState>?, dismissalPolicy: Dismissal) async {}
}
