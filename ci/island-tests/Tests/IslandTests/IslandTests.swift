// "cant we make it easier on me, in terms of being able to test most testable mechanical things, before its like, live on my phone ??"
//
// What the island decides, tested in the iPhone Simulator before any build
// reaches a phone: the failures it makes, what a press may ask, and how a
// press is drawn and held.

import SacredError
import XCTest

@testable import Island

final class EveryFailureIsASacredError: XCTestCase {
    func testAFailureSaysWhatWhyWhereAndAt() {
        let error = Island.failed("the node was not reached", "the network is down", region: "node", severity: .warn)
        XCTAssertEqual(error.title, "the node was not reached")
        XCTAssertEqual(error.why, "the network is down")
        XCTAssertEqual(error.severity, .warn)
        XCTAssertEqual(error.context, Context(surface: "island", region: "node"))
        // 「[Opus 5.5] The island's origin (sacred-error's Origin("island")) names its source and its ids.」
        XCTAssertEqual(error.source, "island")
        XCTAssertTrue(error.id.hasPrefix("island-"))
        XCTAssertTrue(error.location?.contains("IslandTests.swift") == true, "it does not say where it was made: \(String(describing: error.location))")
        XCTAssertFalse(error.at.isEmpty)
    }

    func testEachFailureIsItsOwn() {
        let one = Island.failed("t", "w", region: "node")
        let two = Island.failed("t", "w", region: "node")
        XCTAssertNotEqual(one.id, two.id)
    }

    // What another layer threw keeps what it said and what it is.
    func testWhatAnotherLayerThrewIsMadeTheIslands() {
        let thrown = URLError(.notConnectedToInternet)
        let error = Island.failed("the node was not reached", from: thrown, region: "node")
        XCTAssertEqual(error.why, thrown.localizedDescription)
        XCTAssertTrue(error.raw?.contains("URLError") == true)
    }

    // One that is already the island's stays the one it is, and is not made twice.
    func testASacredErrorStaysTheOneItIs() {
        let made = Island.failed("t", "w", region: "node")
        XCTAssertEqual(Island.failed("another", from: made, region: "press"), made)
    }
}

// "i want A2UI typed sacred error throught the call chain from where it starts to whre it ends"
// 「[Opus 5.5] What the node answers a press it did not do with leaves the island as it came, A2UI's code」
// 「[Opus 5.5] and every hop's line in it, with the island's one line after them.」
final class ANodesErrorCrossesTheIslandWhole: XCTestCase {
    func testWhatTheNodeAnsweredIsReceivedWholeAndPassedWithTheIslandsLine() throws {
        let made = Origin("laye").make(
            What(
                severity: .warn, context: Context(surface: "collected"), title: "nothing waits for did:key:zA at this laye",
                why: "", code: Code(domain: "a2ui.org", reason: "EXECUTION_ERROR")))
            .pass("laye did what google:1 asked of what waits for did:key:zA")
            .pass("laye took google:1's cancel on laye/waits from the island")
        let answered = try JSONEncoder().encode(made)
        let out = Island.received(
            "the node /api/phones/action", answered, hop: "the app pressed /api/phones/action and was answered 409")
        XCTAssertEqual(out.title, "nothing waits for did:key:zA at this laye")
        XCTAssertEqual(out.source, "laye")
        XCTAssertEqual(out.code, Code(domain: "a2ui.org", reason: "EXECUTION_ERROR"))
        XCTAssertEqual(
            out.trace,
            [
                "laye did what google:1 asked of what waits for did:key:zA",
                "laye took google:1's cancel on laye/waits from the island",
                "the app pressed /api/phones/action and was answered 409",
            ])
        // 「[Opus 5.5] Kept on the activity as JSON and read back, it is the same Error.」
        let kept = try JSONDecoder().decode(JSON.self, from: JSONEncoder().encode(out))
        XCTAssertEqual(try JSONDecoder().decode(SacredError.self, from: JSONEncoder().encode(kept)), out)
    }
}

final class TheServicesErrorIsTheOneItMade: XCTestCase {
    // "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
    func testWhatTheServiceRefusedIsReceivedAsItMadeIt() throws {
        let made = Origin("remote-notification-service").make(
            What(
                severity: .warn, context: Context(surface: "phones press"), title: "the phone's press for a was not taken",
                why: "a phone is known by the secret it was given, and this has none or another",
                code: Code(domain: "remote-notification-service", reason: "403")))
        let answered = try JSONSerialization.data(
            withJSONObject: ["error": JSONSerialization.jsonObject(with: JSONEncoder().encode(made))])
        let out = Island.received("remote-notification-service", ServiceTokens.errorOf(answered), hop: "island press")
        XCTAssertEqual(out.source, "remote-notification-service")
        XCTAssertEqual(out.id, made.id)
        XCTAssertEqual(out.why, made.why)
        XCTAssertEqual(out.trace, ["island press"])
    }

    func testAnAnswerWithNoErrorIsTheIslandsFindingWithTheAnswerWhole() {
        let out = Island.received(
            "remote-notification-service", ServiceTokens.errorOf(Data("Internal Server Error".utf8)), hop: "island press")
        XCTAssertEqual(out.source, "island")
        XCTAssertEqual(out.raw, "Internal Server Error")
    }
}

final class APressAsksTheNodeAndNothingElse: XCTestCase {
    func testAPathOutsideTheNodesAPIIsRefused() async {
        for path in ["/auth/logout", "/api/../auth/logout", "/api//evil", "https://evil.example/api/x", "/api/x@evil"] {
            do {
                try await waitsNodeIsAsked(path, [:])
                XCTFail("\(path) was asked")
            } catch let error as SacredError {
                XCTAssertEqual(error.title, "a press asked outside the node", path)
            } catch {
                XCTFail("\(path) failed with what is no SacredError: \(error)")
            }
        }
    }

    // The test bundle names no node, as a build that names none: it says so, as the island's.
    func testABuildThatNamesNoNodeSaysSo() async {
        do {
            try await waitsNodeIsAsked("/api/phones", [:])
            XCTFail("a build that names no node asked one")
        } catch let error as SacredError {
            XCTAssertEqual(error.title, "this build names no node")
            XCTAssertEqual(error.context.region, "node")
        } catch {
            XCTFail("it failed with what is no SacredError: \(error)")
        }
    }
}

final class APressIsDrawnAndHeld: XCTestCase {
    // 「[Opus 5.5] What an option asks is drawn with the surface, the Approval, its title and the option:」
    // 「[Opus 5.5] drawn with anything else, it asks something else.」
    func testWhatAnOptionAsksChangesWithWhatWasDrawn() throws {
        let said = try JSONDecoder().decode([JSON].self, from: Data("""
            [{"version": "1.0", "createSurface": {"surfaceId": "s", "components": [
              {"id": "root", "component": "Pill", "title": "t", "child": "a"},
              {"id": "a", "component": "Approval", "title": "merge PR #27", "options": [{"label": "y"}, {"label": "n"}]}]}}]
            """.utf8))
        let surface = try Surface.of(said).get()
        let lead = try XCTUnwrap(surface.shown.lead)
        XCTAssertEqual(asksOf(surface, lead, 0), asksOf(surface, lead, 0))
        XCTAssertNotEqual(asksOf(surface, lead, 0), asksOf(surface, lead, 1))
        var retitled = lead
        retitled.title = "merge PR #28"
        XCTAssertNotEqual(asksOf(surface, lead, 0), asksOf(surface, retitled, 0), "an option drawn with another title asks the same")
    }

    // A second tap while the first is asked asks nothing: one press of one thing at a time.
    func testASecondTapIsHeldWhileTheFirstIsAsked() {
        XCTAssertTrue(PressesInHand.take("activity-1"))
        XCTAssertFalse(PressesInHand.take("activity-1"), "a second tap was let through")
        XCTAssertTrue(PressesInHand.take("activity-2"), "a press of another thing was held")
        PressesInHand.give("activity-1")
        PressesInHand.give("activity-2")
        XCTAssertTrue(PressesInHand.take("activity-1"), "a press given back was not let go")
        PressesInHand.give("activity-1")
    }
}

// "Don't we have room for a third one if you used space more efficiently? Thin line between each item."
final class TheIslandShowsTheNodesErrorsUnderTheOneWorn: XCTestCase {
    // 「[Opus 5.5] As QNTX sends it under Sentry's refusal (server/phones_island.go): the refusal worn, and the」
    // 「[Opus 5.5] two errors whose turn it is, each whole, each read as the expanded island draws it.」
    func testEachErrorTheNodeShowsIsReadWithItsOwnSeverity() throws {
        let said = """
            {"a2ui": [],
             "failure": {"severity": "panic", "title": "Sentry refuses this node's errors", "why": "error_usage_exceeded for the organization"},
             "opens": {"severity": "warn", "title": "the Node Agent is not in a turn in Claude Code, so there is no stream to tail", "why": ""},
             "shows": [
               {"severity": "warn", "title": "the Node Agent is not in a turn in Claude Code, so there is no stream to tail", "why": ""},
               {"severity": "error", "title": "laye answered 503 Service Unavailable", "why": "GET /am/statusline"}]}
            """
        let state = try JSONDecoder().decode(WaitsAttributes.ContentState.self, from: Data(said.utf8))
        XCTAssertEqual(keptOf(state.failure)?.severity, "panic")
        let shown = (state.shows ?? []).compactMap(keptOf)
        XCTAssertEqual(shown.map(\.severity), ["warn", "error"])
        XCTAssertEqual(shown.map(\.why), ["", "GET /am/statusline"])
        XCTAssertEqual(shown.first?.title, keptOf(state.opens)?.title, "the first is the one a tap on the lock screen opens")

        // 「[Opus 5.5] A node that says none: the island draws what stands, as before.」
        let none = try JSONDecoder().decode(WaitsAttributes.ContentState.self, from: Data(#"{"a2ui": []}"#.utf8))
        XCTAssertNil(none.shows)
    }
}

// "One row per violating project and a link to the App and an element for it in Web"
final class TheIslandDrawsAFullDayAsRowsAndALink: XCTestCase {
    // 「[Opus 5.5] As QNTX sends a full Sentry day (server/phones_sentry.go): the Error worn, a row per project,」
    // 「[Opus 5.5] and the element a tap opens, under the app's scheme.」
    func testEachFullProjectIsARowAndATapOpensTheElement() throws {
        let said = """
            {"a2ui": [],
             "failure": {"severity": "panic", "title": "Sentry's day is full for qntx-app, qntx-go", "why": ""},
             "rows": ["qntx-app took 173 of 100 (counted by sentry)", "qntx-go took 140 of 110 (counted by node)"],
             "link": "sentry-day"}
            """
        let state = try JSONDecoder().decode(WaitsAttributes.ContentState.self, from: Data(said.utf8))
        XCTAssertEqual(state.rows, ["qntx-app took 173 of 100 (counted by sentry)", "qntx-go took 140 of 110 (counted by node)"])
        XCTAssertEqual(state.linked("qntx")?.absoluteString, "qntx://sentry-day")

        // 「[Opus 5.5] A node that names no place: a tap opens the Error, as before.」
        let none = try JSONDecoder().decode(WaitsAttributes.ContentState.self, from: Data(#"{"a2ui": []}"#.utf8))
        XCTAssertNil(none.rows)
        XCTAssertNil(none.linked("qntx"))
    }
    // "But why am I not being shown which project went over budget?"
    // "And are those errors on the rows errors that belong to the quota breaking project?"
    // 「[Opus 5.5] As QNTX sends the month's shade (server/phones_sentry.go): a row per source it holds back, the」
    // 「[Opus 5.5] errors it holds back under them, each read as drawn, and the element a tap opens.」
    func testTheShadeIsARowPerSourceItHoldsBackAndItsErrors() throws {
        let said = """
            {"a2ui": [],
             "failure": {"severity": "error", "title": "Sentry is sent only this node's own errors", "why": "253 of 2000 errors sent to Sentry this month"},
             "rows": ["qntx-web: 63 different errors held back today", "laye: 2 different errors held back today"],
             "shows": [{"severity": "error", "title": "[Canvas] Result element missing content", "why": "", "source": "qntx-web"}],
             "link": "sentry-day"}
            """
        let state = try JSONDecoder().decode(WaitsAttributes.ContentState.self, from: Data(said.utf8))
        XCTAssertEqual(state.rows, ["qntx-web: 63 different errors held back today", "laye: 2 different errors held back today"])
        XCTAssertEqual((state.shows ?? []).compactMap(keptOf).map(\.title), ["[Canvas] Result element missing content"])
        XCTAssertEqual(state.linked("qntx")?.absoluteString, "qntx://sentry-day")
    }
}
