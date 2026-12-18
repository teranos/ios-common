import Foundation

// "slots 2+3 combined, icm the slot 4a slot 4d setup."
// "names 'Text' and 'Choice' locked in"
// "they are composite of the raw slot number specifications."
//
/// 「[Opus 5.5] What the node says the slots of a Choice hold, each under the slot's own number (AXIOMAS.md):」
/// 「[Opus 5.5] {"2": "Merge #33 into main?", "2+3": "…", "4b+4c": {"+": 175, "-": 5}}. 2 is the lock screen's,」
/// 「[Opus 5.5] 2+3 the expanded island's. 4a and 4d are the options of the Approval that leads.」
struct Choice: Hashable {
  var two: String
  var twoThree: String
  var plus: Int
  var minus: Int

  /// 「[Opus 5.5] The Choice the node says, or which of its slots is not said.」
  static func of(_ slots: JSON) -> Result<Choice, NoSurface> {
    guard let two = slots["2"]?.string, !two.isEmpty else {
      return .failure(NoSurface(why: "slots says no text in 2"))
    }
    guard let twoThree = slots["2+3"]?.string, !twoThree.isEmpty else {
      return .failure(NoSurface(why: "slots says no text in 2+3"))
    }
    guard let plus = lines(slots["4b+4c"]?["+"]), let minus = lines(slots["4b+4c"]?["-"]) else {
      return .failure(NoSurface(why: "slots says no + and - of a diff in 4b+4c"))
    }
    return .success(Choice(two: two, twoThree: twoThree, plus: plus, minus: minus))
  }

  // 「[Opus 5.5] How many lines: a whole number, none or more.」
  private static func lines(_ said: JSON?) -> Int? {
    guard let number = said?.number, let whole = Int(exactly: number), whole >= 0 else { return nil }
    return whole
  }
}
