import Foundation

// "and it should be A2UI native as well"
// "its more important to me that laye actually gets it"
//
// 「[Opus 5.5] What stands on the island is an A2UI v1.0 surface (https://a2ui.org/specification/v1.0-a2ui/),」
// 「[Opus 5.5] said in the components of @teranos/elements' catalog: the same surface the web draws as a pill」
// 「[Opus 5.5] (teranos/elements catalog/v1/catalog.json). The island is one renderer of it: what it draws is」
// 「[Opus 5.5] the Pill's title, the Approval that waits first, the ones after it a line each, and that」
// 「[Opus 5.5] Approval's checks and options. A press is A2UI's action, sent to the node. Nothing here is」
// 「[Opus 5.5] shaped by hand for one node: laye and QNTX say the same surface.」

/// 「[Fable 5.2, Opus 5.5] A JSON value, as A2UI's messages and data model are.」
enum JSON: Codable, Hashable {
  case null
  case bool(Bool)
  case number(Double)
  case string(String)
  case array([JSON])
  case object([String: JSON])

  init(from decoder: Decoder) throws {
    let one = try decoder.singleValueContainer()
    if one.decodeNil() {
      self = .null
    } else if let said = try JSON.either(one, Bool.self) {
      self = .bool(said)
    } else if let said = try JSON.either(one, Double.self) {
      self = .number(said)
    } else if let said = try JSON.either(one, String.self) {
      self = .string(said)
    } else if let said = try JSON.either(one, [JSON].self) {
      self = .array(said)
    } else {
      self = .object(try one.decode([String: JSON].self))
    }
  }

  // 「[Opus 5.5] The value as `type`, or nil where it is another type: that and only that is let」
  // 「[Opus 5.5] through, to be tried as the next. Any other failure is thrown.」
  private static func either<T: Decodable>(_ one: SingleValueDecodingContainer, _ type: T.Type) throws -> T? {
    do {
      return try one.decode(type)
    } catch DecodingError.typeMismatch {
      return nil
    }
  }

  func encode(to encoder: Encoder) throws {
    var one = encoder.singleValueContainer()
    switch self {
    case .null: try one.encodeNil()
    case .bool(let said): try one.encode(said)
    case .number(let said): try one.encode(said)
    case .string(let said): try one.encode(said)
    case .array(let said): try one.encode(said)
    case .object(let said): try one.encode(said)
    }
  }

  subscript(_ key: String) -> JSON? {
    if case .object(let held) = self { return held[key] }
    return nil
  }

  var string: String? {
    if case .string(let said) = self { return said }
    return nil
  }

  var number: Double? {
    if case .number(let said) = self { return said }
    return nil
  }

  var array: [JSON]? {
    if case .array(let said) = self { return said }
    return nil
  }

  var object: [String: JSON]? {
    if case .object(let said) = self { return said }
    return nil
  }

  /// 「[Fable 5.2, Opus 5.5] As Foundation's JSON, for what is sent.」
  var foundation: Any {
    switch self {
    case .null: return NSNull()
    case .bool(let said): return said
    case .number(let said): return said
    case .string(let said): return said
    case .array(let said): return said.map(\.foundation)
    case .object(let said): return said.mapValues(\.foundation)
    }
  }
}

/// 「[Fable 5.2, Opus 5.5] The catalog the island draws: @teranos/elements' own.」
let elementsCatalog = "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json"

/// 「[Opus 5.5] One A2UI surface, as its messages left it: its components by id and its data model.」
struct Surface: Hashable {
  var id: String
  var catalog: String
  var components: [String: [String: JSON]]
  var data: JSON
  /// 「[Opus 5.5] When it runs out, in seconds since 1970, from createSurface's `metadata.due`: A2UI」
  /// 「[Opus 5.5] says no time of its own, and a Live Activity counts down to one. Zero is no time.」
  var due: Double
  var deleted = false
}

/// 「[Opus 5.5] Why messages are no surface: the island's own finding, made where it is drawn.」
struct NoSurface: Error, Equatable {
  let why: String
}

extension Surface {
  /// 「[Opus 5.5] The surface `messages` say, in order: a createSurface first, then what updates it.」
  /// 「[Opus 5.5] A message that is no A2UI v1.0 message for this surface is refused whole.」
  static func of(_ messages: [JSON]) -> Result<Surface, NoSurface> {
    var surface: Surface?
    for (at, message) in messages.enumerated() {
      guard message["version"]?.string == "1.0" else {
        return .failure(NoSurface(why: "message \(at) is no A2UI 1.0 message"))
      }
      if let create = message["createSurface"] {
        guard surface == nil else { return .failure(NoSurface(why: "message \(at) creates a second surface")) }
        guard let id = create["surfaceId"]?.string, !id.isEmpty else {
          return .failure(NoSurface(why: "message \(at) creates a surface with no surfaceId"))
        }
        var made = Surface(
          id: id, catalog: create["catalogId"]?.string ?? "", components: [:], data: create["dataModel"] ?? .object([:]),
          due: create["metadata"]?["due"]?.number ?? 0)
        if let components = create["components"] {
          if let refused = made.take(components, at: at) { return .failure(refused) }
        }
        surface = made
        continue
      }
      guard var standing = surface else {
        return .failure(NoSurface(why: "message \(at) comes before the surface is created"))
      }
      if let update = message["updateComponents"] {
        guard update["surfaceId"]?.string == standing.id else {
          return .failure(NoSurface(why: "message \(at) updates another surface"))
        }
        if let refused = standing.take(update["components"] ?? .null, at: at) { return .failure(refused) }
      } else if let update = message["updateDataModel"] {
        guard update["surfaceId"]?.string == standing.id else {
          return .failure(NoSurface(why: "message \(at) updates another surface's data"))
        }
        guard let value = update["value"] else { return .failure(NoSurface(why: "message \(at) sets no value")) }
        standing.data = standing.data.setting(update["path"]?.string ?? "/", to: value)
      } else if let gone = message["deleteSurface"] {
        guard gone["surfaceId"]?.string == standing.id else {
          return .failure(NoSurface(why: "message \(at) deletes another surface"))
        }
        standing.deleted = true
      } else {
        return .failure(NoSurface(why: "message \(at) says nothing the island draws"))
      }
      surface = standing
    }
    guard let made = surface else { return .failure(NoSurface(why: "no message creates a surface")) }
    return .success(made)
  }

  private mutating func take(_ said: JSON, at: Int) -> NoSurface? {
    guard let each = said.array else { return NoSurface(why: "message \(at)'s components are no list") }
    for one in each {
      guard let held = one.object, let id = held["id"]?.string, held["component"]?.string != nil else {
        return NoSurface(why: "message \(at): each component has an id and says which component it is")
      }
      components[id] = held
    }
    return nil
  }

  /// 「[Opus 5.5] What a DynamicString says: itself, or what its `@path` holds in the data model.」
  func says(_ dynamic: JSON?) -> String {
    guard let dynamic else { return "" }
    if let said = dynamic.string { return said }
    if let path = dynamic["@path"]?.string, let held = data.at(path) {
      if let said = held.string { return said }
      if let said = held.number { return said.rounded() == said ? String(Int(said)) : String(said) }
    }
    return ""
  }
}

extension JSON {
  /// 「[Opus 5.5] What a JSON pointer (RFC 6901) points at.」
  func at(_ pointer: String) -> JSON? {
    var here: JSON? = self
    for token in tokens(pointer) {
      switch here {
      case .object(let held)?: here = held[token]
      case .array(let held)?:
        guard let i = Int(token), held.indices.contains(i) else { return nil }
        here = held[i]
      default: return nil
      }
    }
    return here
  }

  /// 「[Opus 5.5] This with `value` at `pointer`, as A2UI's updateDataModel upserts: null takes the key out,」
  /// 「[Opus 5.5] and the root is replaced whole.」
  func setting(_ pointer: String, to value: JSON) -> JSON {
    setting(tokens(pointer)[...], to: value)
  }

  private func setting(_ path: ArraySlice<String>, to value: JSON) -> JSON {
    guard let key = path.first else { return value }
    var held = object ?? [:]
    let rest = path.dropFirst()
    if rest.isEmpty && value == .null {
      held[key] = nil
    } else {
      held[key] = (held[key] ?? .object([:])).setting(rest, to: value)
    }
    return .object(held)
  }

  private func tokens(_ pointer: String) -> [String] {
    pointer.split(separator: "/", omittingEmptySubsequences: true).map {
      $0.replacingOccurrences(of: "~1", with: "/").replacingOccurrences(of: "~0", with: "~")
    }
  }
}
