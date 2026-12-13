// "we can also keep it at full compliance for this critical piece of infrastructure"
//
// The island's wall: every way of letting a failure go that its Swift could
// be written with, refused, read from each file's syntax. The Rust shell has
// its wall in Cargo.toml's lints; this is the island's. A failure of the
// island is a SacredError, made and sent by Island (island/shared/Island.swift),
// and nothing else.

import Foundation
import SwiftParser
import SwiftSyntax

struct Found {
    let file: String
    let line: Int
    let what: String
}

final class Wall: SyntaxVisitor {
    let file: String
    let converter: SourceLocationConverter
    var found: [Found] = []

    init(file: String, tree: SourceFileSyntax) {
        self.file = file
        converter = SourceLocationConverter(fileName: file, tree: tree)
        super.init(viewMode: .sourceAccurate)
    }

    /// 「[Fable 5.2] The one view each region of the expanded island holds.」
    static let slots = ["leading": "SlotOneLeft", "trailing": "SlotOneRight", "bottom": "ExpandedSlots"]

    /// 「[Fable 5.2] Whether a node is written inside the struct of this name.」
    private func within(_ node: some SyntaxProtocol, _ name: String) -> Bool {
        var at = node.parent
        while let up = at {
            if up.as(StructDeclSyntax.self)?.name.text == name { return true }
            at = up.parent
        }
        return false
    }

    private func refuse(_ node: some SyntaxProtocol, _ what: String) {
        found.append(Found(file: file, line: node.startLocation(converter: converter).line, what: what))
    }

    // try? lets the failure go; try! ends the process on it.
    override func visit(_ node: TryExprSyntax) -> SyntaxVisitorContinueKind {
        if let mark = node.questionOrExclamationMark {
            refuse(node, mark.tokenKind == .postfixQuestionMark
                ? "try? lets the failure go: catch it and make it Island's"
                : "try! ends the process on the failure: catch it and make it Island's")
        }
        return .visitChildren
    }

    // A catch that does nothing lets what it caught go.
    override func visit(_ node: CatchClauseSyntax) -> SyntaxVisitorContinueKind {
        if node.body.statements.isEmpty {
            refuse(node, "an empty catch lets what it caught go")
        }
        return .visitChildren
    }

    // A force unwrap and a forced cast end the process where they do not hold.
    override func visit(_ node: ForceUnwrapExprSyntax) -> SyntaxVisitorContinueKind {
        refuse(node, "a force unwrap ends the process where it does not hold")
        return .visitChildren
    }

    override func visit(_ node: AsExprSyntax) -> SyntaxVisitorContinueKind {
        if node.questionOrExclamationMark?.tokenKind == .exclamationMark {
            refuse(node, "as! ends the process where the cast does not hold")
        }
        return .visitChildren
    }

    // Parsed and not folded, a cast in an expression is this: as! is refused here too.
    override func visit(_ node: UnresolvedAsExprSyntax) -> SyntaxVisitorContinueKind {
        if node.questionOrExclamationMark?.tokenKind == .exclamationMark {
            refuse(node, "as! ends the process where the cast does not hold")
        }
        return .visitChildren
    }

    // "and dropping the error, you need to make it forbidden in this interpretation of what a live activity is"
    // "observability doesnt start at sentry, or OTEL, it starts at the user experience"
    //
    // 「[Opus 5.5] A press is a person's thumb on the Live Activity, and what it did not do is shown there.」
    // 「[Opus 5.5] In a press (a func perform), every Error the island makes or receives (Island.failed,」
    // 「[Opus 5.5] Island.received, Island.receivedA2UI) is handed to shows(...), which draws it over what」
    // 「[Opus 5.5] stands and keeps it whole for the app, or to nowhereToShow(...), which says why nothing」
    // 「[Opus 5.5] stands to draw it on. Made and only sent, it is refused: Sentry is not where a person looks.」
    override func visit(_ node: FunctionDeclSyntax) -> SyntaxVisitorContinueKind {
        guard node.name.text == "perform", let body = node.body else { return .visitChildren }
        let press = Press(viewMode: .sourceAccurate)
        press.walk(body)
        for made in press.made where !press.reaches(made) {
            refuse(made, "an Error a press made or received is not shown: hand it to shows(...), or to nowhereToShow(...) with why")
        }
        return .visitChildren
    }

    // What is printed reaches no one: a phone has no console.
    override func visit(_ node: FunctionCallExprSyntax) -> SyntaxVisitorContinueKind {
        if let called = node.calledExpression.as(DeclReferenceExprSyntax.self) {
            switch called.baseName.text {
            case "NSLog", "print", "debugPrint", "dump":
                refuse(node, "\(called.baseName.text) says the failure to no one: make it Island's")
            case "fatalError", "preconditionFailure":
                refuse(node, "\(called.baseName.text) ends the process: make it Island's")
            // "Cant we protect it from evwr being displaced by a full width button that was never asked for and serves no purpose?"
            // "I want axiomatically enforced / The concept of those row slots"
            // "If any piece of UI goes into the island / It belongs in slot 4"
            // 「[Fable 5.2] A Button is written in SlotFour and nowhere else. A Link is written nowhere: a tap」
            // 「[Fable 5.2] on the island already opens what the node names.」
            case "Button":
                if !within(node, "SlotFour") {
                    refuse(node, "a Button outside SlotFour: what is pressed on the island is in slot 4, in its subslots")
                }
            case "Link":
                refuse(node, "a Link takes room no slot gives it: a tap on the island already opens what the node names")
            // "The layout / i want to lock in and never ever have change"
            // "Why isn't every pixel at least member of one of the slots?"
            // 「[Fable 5.2] The expanded island is its slots and nothing else: each region holds the one slot view」
            // 「[Fable 5.2] that is its own, and there is no region between them.」
            case "DynamicIslandExpandedRegion":
                let region = node.arguments.first?.expression.as(MemberAccessExprSyntax.self)?.declName.baseName.text ?? ""
                guard let slot = Wall.slots[region] else {
                    refuse(node, "the expanded island's region \(region) is no slot: slot 1 is leading and trailing, slots 2, 3 and 4 are bottom")
                    break
                }
                let held = node.trailingClosure?.statements.map { item -> String in
                    Syntax(item.item).as(FunctionCallExprSyntax.self)?.calledExpression.as(DeclReferenceExprSyntax.self)?.baseName.text ?? "something else"
                } ?? []
                if held != [slot] {
                    refuse(node, "the expanded island's region \(region) holds \(held.joined(separator: ", ")): it holds \(slot) and nothing else")
                }
            default:
                break
            }
        }
        return .visitChildren
    }
}

/// 「[Opus 5.5] One press's body, read: each Error it makes or receives, and the names handed on to be shown.」
final class Press: SyntaxVisitor {
    static let makers: Set<String> = ["failed", "received", "receivedA2UI"]
    static let showers: Set<String> = ["shows", "nowhereToShow"]
    var made: [FunctionCallExprSyntax] = []
    var shown: Set<String> = []

    override func visit(_ node: FunctionCallExprSyntax) -> SyntaxVisitorContinueKind {
        if let member = node.calledExpression.as(MemberAccessExprSyntax.self),
            member.base?.as(DeclReferenceExprSyntax.self)?.baseName.text == "Island",
            Press.makers.contains(member.declName.baseName.text)
        {
            made.append(node)
        }
        if Press.showers.contains(Press.name(of: node) ?? ""),
            let first = node.arguments.first?.expression.as(DeclReferenceExprSyntax.self)
        {
            shown.insert(first.baseName.text)
        }
        return .visitChildren
    }

    static func name(of call: FunctionCallExprSyntax) -> String? {
        call.calledExpression.as(DeclReferenceExprSyntax.self)?.baseName.text
    }

    /// 「[Opus 5.5] Whether an Error reaches the person: an argument of shows or nowhereToShow, maybe」
    /// 「[Opus 5.5] under await, or the value of a let whose name is handed to one.」
    func reaches(_ made: FunctionCallExprSyntax) -> Bool {
        var at: Syntax = Syntax(made)
        while let up = at.parent {
            if let call = up.as(FunctionCallExprSyntax.self) {
                return Press.showers.contains(Press.name(of: call) ?? "")
            }
            if let binding = up.as(PatternBindingSyntax.self) {
                guard let name = binding.pattern.as(IdentifierPatternSyntax.self)?.identifier.text else { return false }
                return shown.contains(name)
            }
            if up.is(CodeBlockItemSyntax.self) || up.is(ReturnStmtSyntax.self) || up.is(ThrowStmtSyntax.self) {
                return false
            }
            at = up
        }
        return false
    }
}

let root = CommandLine.arguments.dropFirst().first ?? "island"
guard let walker = FileManager.default.enumerator(atPath: root) else {
    FileHandle.standardError.write(Data("island-wall: \(root) was not read\n".utf8))
    exit(2)
}
var found: [Found] = []
var read = 0
for case let path as String in walker where path.hasSuffix(".swift") {
    let file = (root as NSString).appendingPathComponent(path)
    guard let text = FileManager.default.contents(atPath: file).flatMap({ String(data: $0, encoding: .utf8) }) else {
        FileHandle.standardError.write(Data("island-wall: \(file) was not read\n".utf8))
        exit(2)
    }
    let tree = Parser.parse(source: text)
    let wall = Wall(file: file, tree: tree)
    wall.walk(tree)
    found += wall.found
    read += 1
}
if read == 0 {
    FileHandle.standardError.write(Data("island-wall: no Swift was found under \(root)\n".utf8))
    exit(2)
}
for one in found.sorted(by: { ($0.file, $0.line) < ($1.file, $1.line) }) {
    print("\(one.file):\(one.line): \(one.what)")
}
print("island-wall: \(read) files read, \(found.count) refused")
exit(found.isEmpty ? 0 : 1)
