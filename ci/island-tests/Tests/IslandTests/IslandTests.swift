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
