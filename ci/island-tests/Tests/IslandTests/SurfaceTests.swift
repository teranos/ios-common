// "and it should be A2UI native as well"
//
// 「[Opus 5.5] What the island reads of an A2UI surface, and the action a press of it sends: the surface is」
// 「[Opus 5.5] said as laye and the web say it, in @teranos/elements' catalog (a Pill holding a Roll of」
// 「[Opus 5.5] Approvals), and nothing of it needs a phone to be proven.」

import Foundation
import XCTest

@testable import Island

private func messages(_ text: String) throws -> [JSON] {
  try JSONDecoder().decode([JSON].self, from: Data(text.utf8))
}

// 「[Opus 5.5] What waits on a person, as the catalog's instructions say it: one Pill, a Roll, an Approval each.」
private let waits = """
  [{"version": "1.0", "createSurface": {
    "surfaceId": "laye/waits-on/birch",
    "catalogId": "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json",
    "metadata": {"due": 1795000000},
    "dataModel": {"title": "2 wait", "first": {}},
    "components": [
      {"id": "root", "component": "Pill", "title": {"@path": "/title"}, "child": "roll"},
      {"id": "roll", "component": "Roll", "children": ["first", "second"]},
      {"id": "first", "component": "Approval", "title": "Alder: merge PR #27", "says": "the pond is drained",
       "checks": [{"name": "build", "state": "done"}, {"name": "tests", "state": "running"}],
       "options": [
         {"label": "send now", "means": "yes"},
         {"label": "delay", "mark": "later"},
         {"label": "cancel", "means": "no", "steps": [{"says": "canceled", "settles": "now"}]}],
       "value": {"@path": "/first"},
       "action": {"event": {"name": "decided", "context": {"collection": "a", "stands": {"@path": "/first"}}}}},
      {"id": "second", "component": "Approval", "title": "Hazel: deploy k",
       "options": [{"label": "approve", "means": "yes"}, {"label": "deny", "means": "no"}],
       "action": {"event": {"name": "decided"}}}
    ]}}]
  """

// "they are composite of the raw slot number specifications."
final class AChoiceIsItsSlotsByNumber: XCTestCase {
  private func choice(_ text: String) throws -> Result<Choice, NoSurface> {
    Choice.of(try JSONDecoder().decode(JSON.self, from: Data(text.utf8)))
  }

  func testEachSlotIsReadUnderItsNumber() throws {
    let said = try choice(#"{"2+3": "It is whole. Merge?", "4b+4c": {"+": 175, "-": 0}}"#).get()
    XCTAssertEqual(said, Choice(twoThree: "It is whole. Merge?", plus: 175, minus: 0))
  }

  func testASlotNotSaidIsNamed() throws {
    for (text, why) in [
      (#"{"4b+4c": {"+": 1, "-": 1}}"#, "slots says no text in 2+3"),
      (#"{"2+3": "", "4b+4c": {"+": 1, "-": 1}}"#, "slots says no text in 2+3"),
      (#"{"2+3": "b"}"#, "slots says no + and - of a diff in 4b+4c"),
      (#"{"2+3": "b", "4b+4c": {"+": 1.5, "-": 1}}"#, "slots says no + and - of a diff in 4b+4c"),
      (#"{"2+3": "b", "4b+4c": {"+": 1, "-": -1}}"#, "slots says no + and - of a diff in 4b+4c"),
    ] {
      guard case .failure(let refused) = try choice(text) else { return XCTFail("\(text) was read as a Choice") }
      XCTAssertEqual(refused.why, why)
    }
  }
}

final class ASurfaceIsReadAsItsMessagesSay: XCTestCase {
  func testWhatWaitsIsTheTitleTheLeadAndALineForEachAfter() throws {
    let surface = try Surface.of(messages(waits)).get()
    let shown = surface.shown
    XCTAssertEqual(shown.title, "2 wait")
    XCTAssertEqual(shown.lead?.title, "Alder: merge PR #27")
    XCTAssertEqual(shown.lead?.says, "the pond is drained")
    XCTAssertEqual(shown.lead?.checks, [WaitsSegment(name: "build", state: "done"), WaitsSegment(name: "tests", state: "running")])
    XCTAssertEqual(shown.lead?.options.map(\.label), ["send now", "delay", "cancel"])
    XCTAssertEqual(shown.after, ["Hazel: deploy k"])
    XCTAssertEqual(shown.due, 1_795_000_000)
    XCTAssertEqual(shown.notDrawn, [])
  }

  // "the turn that follows from releasing, the live activity needs to remain on screen until that turn has actually ended, that is the true end, not me releasing but the full end of it"
  func testAPressTheNodeSaysStandsLeavesTheActivityStanding() throws {
    let released = try messages(
      waits.replacingOccurrences(
        of: #"{"label": "send now", "means": "yes"}"#,
        with: #"{"label": "send now", "means": "yes", "steps": [{"says": "released to Alder", "settles": "stands"}]}"#))
    let options = try XCTUnwrap(try Surface.of(released).get().shown.lead?.options)
    XCTAssertEqual(options.map(\.label), ["send now", "delay", "cancel"])
    XCTAssertEqual(options.map { $0.leaves(startedByService: false) }, [.stands, .atOnce, .atOnce])
    // "a press should not take it off my phone"
    XCTAssertEqual(options.map { $0.leaves(startedByService: true) }, [.stands, .stands, .stands])
    XCTAssertEqual(options.first?.says, "released to Alder")
    // "no ghost, i dont want lignering ghost after an activity ends, and the user should not be expected to deal with it"
    XCTAssertEqual(try Surface.of(messages(waits)).get().shown.lead?.options.first?.leaves(startedByService: false), .atOnce)
  }

  func testWhatTheDataModelIsToldAfterIsWhatIsDrawn() throws {
    var said = try messages(waits)
    said.append(contentsOf: try messages("""
      [{"version": "1.0", "updateDataModel": {"surfaceId": "laye/waits-on/birch", "path": "/title", "value": "1 waits"}}]
      """))
    XCTAssertEqual(try Surface.of(said).get().shown.title, "1 waits")
  }

  func testASettledApprovalNoLongerLeads() throws {
    var said = try messages(waits)
    said.append(contentsOf: try messages("""
      [{"version": "1.0", "updateComponents": {"surfaceId": "laye/waits-on/birch", "components": [
        {"id": "first", "component": "Approval", "title": "Alder: merge PR #27", "settled": true,
         "options": [{"label": "a"}, {"label": "b"}]}]}}]
      """))
    let shown = try Surface.of(said).get().shown
    XCTAssertEqual(shown.lead?.title, "Hazel: deploy k")
    XCTAssertEqual(shown.after, ["Alder: merge PR #27"])
  }

  func testWhatIsNoSurfaceSaysWhy() throws {
    let refused: [(String, String)] = [
      ("[]", "no message creates a surface"),
      (#"[{"version": "0.9", "createSurface": {"surfaceId": "s"}}]"#, "message 0 is no A2UI 1.0 message"),
      (#"[{"version": "1.0", "updateDataModel": {"surfaceId": "s", "value": 1}}]"#, "message 0 comes before the surface is created"),
      (#"[{"version": "1.0", "createSurface": {"surfaceId": "s"}}, {"version": "1.0", "updateDataModel": {"surfaceId": "t", "value": 1}}]"#,
       "message 1 updates another surface's data"),
    ]
    for (said, why) in refused {
      XCTAssertEqual(Surface.of(try messages(said)), .failure(NoSurface(why: why)), said)
    }
  }

  // 「[Opus 5.5] What the island does not draw is said, and what is around it is drawn.」
  func testWhatIsNotDrawnIsSaid() throws {
    let said = try messages("""
      [{"version": "1.0", "createSurface": {"surfaceId": "s", "components": [
        {"id": "root", "component": "Pill", "title": "t", "child": "roll"},
        {"id": "roll", "component": "Roll", "children": ["a", "b"]},
        {"id": "a", "component": "Table"},
        {"id": "b", "component": "Approval", "title": "drawn", "options": [{"label": "y"}, {"label": "n"}]}]}}]
      """)
    let shown = try Surface.of(said).get().shown
    XCTAssertEqual(shown.notDrawn, ["a is Table, not an Approval"])
    XCTAssertEqual(shown.lead?.title, "drawn")
  }
}

final class APressIsA2UIsAction: XCTestCase {
  func testAPressWritesWhatStandsAndSendsTheContextReadThen() throws {
    let surface = try Surface.of(messages(waits)).get()
    let lead = try XCTUnwrap(surface.shown.lead)
    let cancel = try XCTUnwrap(lead.options.last)
    let at = Date(timeIntervalSince1970: 1_795_000_000)
    let action = try XCTUnwrap(surface.action(lead, cancel, at: at))
    XCTAssertEqual(action["version"], .string("1.0"))
    let said = try XCTUnwrap(action["action"])
    XCTAssertEqual(said["name"], .string("decided"))
    XCTAssertEqual(said["surfaceId"], .string("laye/waits-on/birch"))
    XCTAssertEqual(said["sourceComponentId"], .string("first"))
    XCTAssertEqual(said["timestamp"], .string("2026-11-18T11:06:40Z"))
    XCTAssertEqual(said["context"]?["collection"], .string("a"))
    XCTAssertEqual(
      said["context"]?["stands"],
      .object(["option": .string("cancel"), "says": .string("canceled"), "settles": .string("now")]))
  }

  func testAnOptionThatHoldsOptionsOpensThemAndThePressSaysUnderWhich() throws {
    let surface = try Surface.of(
      messages(
        waits.replacingOccurrences(
          of: #"{"label": "delay", "mark": "later"}"#,
          with: #"{"label": "delay", "mark": "later", "options": [{"label": "30m"}, {"label": "1d"}]}"#))
    ).get()
    let lead = try XCTUnwrap(surface.shown.lead)
    let opened = lead.opened([1])
    XCTAssertEqual(opened.options.map(\.label), ["30m", "1d"])
    XCTAssertEqual(opened.title, lead.title)
    let action = try XCTUnwrap(surface.action(opened, opened.options[1], at: Date()))
    XCTAssertEqual(
      action["action"]?["context"]?["stands"],
      .object(["option": .string("1d"), "says": .string("1d"), "under": .array([.string("delay")])]))
    XCTAssertEqual(lead.opened([0]), lead, "an option that holds none opens nothing")
    XCTAssertEqual(lead.opened([9]), lead)
    XCTAssertNotEqual(asksOf(surface, lead, 0), asksOf(surface, opened, 0))
  }

  // "but when i pressed once on delay, the thing went smaller, so i had to bring the island back in order to also press 2h"
  @available(iOS 17.2, *)
  func testTheIslandKnowsAnAlertHoldsItOpen() throws {
    let sent = 1_798_295_794.0
    let state = try JSONDecoder().decode(
      WaitsAttributes.ContentState.self, from: Data(#"{"a2ui": [], "alerted": 1798295794}"#.utf8))
    XCTAssertTrue(state.openByAlert(at: Date(timeIntervalSince1970: sent + 6)))
    XCTAssertFalse(state.openByAlert(at: Date(timeIntervalSince1970: sent + 9)))
    XCTAssertFalse(WaitsAttributes.ContentState(a2ui: []).openByAlert(at: Date(timeIntervalSince1970: sent)))
  }

  func testAnApprovalWithNoEventSendsNothing() throws {
    let said = try messages("""
      [{"version": "1.0", "createSurface": {"surfaceId": "s", "components": [
        {"id": "root", "component": "Pill", "title": "t", "child": "a"},
        {"id": "a", "component": "Approval", "title": "x", "options": [{"label": "y"}, {"label": "n"}]}]}}]
      """)
    let surface = try Surface.of(said).get()
    let lead = try XCTUnwrap(surface.shown.lead)
    XCTAssertNil(surface.action(lead, lead.options[0], at: Date()))
  }

  // 「[Opus 5.5] One mark for each kind of option, and none mistaken for another.」
  func testEachOptionHasItsOwnMark() {
    let of = { (mark: String?, means: String?) in markOf(Option(label: "", means: means, mark: mark, says: "")) }
    XCTAssertEqual(of(nil, "yes"), "checkmark")
    XCTAssertEqual(of(nil, "no"), "nosign")
    XCTAssertEqual(of("later", nil), "clock.arrow.circlepath")
    XCTAssertEqual(of("merge", "yes"), "arrow.triangle.merge")
    XCTAssertNil(of(nil, nil), "an option without a sign is drawn with its text")
    XCTAssertEqual(of("wave", nil), "questionmark.square.dashed")
    XCTAssertEqual(Set(["yes", "no", "merge", "later"].map { of($0, nil) }).count, 4)
  }
}

// "the error has personality, the live activity changes, it needs to being me to the app wth the full callchain"
// 「[Opus 5.5] A kept Error is read as sacred-error's render reads one: its rows, and the trace that fits.」
final class AKeptErrorIsReadAsTheRenderReadsIt: XCTestCase {
  func testItsRowsAreTheRenders() throws {
    let said = """
      {"severity": "warn", "title": "nothing waits", "why": "canceled", "location": "collected.rs:682",
       "context": {"surface": "collected", "region": "did:key:zA"},
       "trace": ["one", "two", "three"]}
      """
    let kept = try XCTUnwrap(keptOf(try JSONDecoder().decode(JSON.self, from: Data(said.utf8))))
    XCTAssertEqual(kept.severity, "warn")
    XCTAssertEqual(kept.title, "nothing waits")
    XCTAssertEqual(kept.why, "canceled")
    XCTAssertEqual(kept.place, "collected · did:key:zA")
    XCTAssertEqual(kept.location, "collected.rs:682")
    let fits = traceIn(kept, room: 2)
    XCTAssertEqual(fits.above, 1)
    XCTAssertEqual(fits.shown, ["two", "three"])
  }

  // 「[Claude] As QNTX keeps an Error now, in the shape of error.proto: its place stands beside its title, its」
  // 「[Claude] why is its chain, and its trace is what it passed.」
  func testAnErrorInTheShapeOfErrorProtoIsReadAsTheRenderReadsIt() throws {
    let said = """
      {"id": "qntx-1798673633861-1", "at": "2026-12-30T23:33:53.861951185Z", "severity": "SEVERITY_PANIC",
       "title": "Sentry refuses this node's errors", "surface": "sentry", "region": "usage",
       "chain": [{"source": "qntx", "location": "server.sentryShown:56", "message": "usage_exceeded for the organization"}],
       "passed": [{"location": "server.HandlePhones:12", "message": "the island asked"}]}
      """
    let kept = try XCTUnwrap(keptOf(try JSONDecoder().decode(JSON.self, from: Data(said.utf8))))
    XCTAssertEqual(kept.severity, "panic")
    XCTAssertEqual(kept.title, "Sentry refuses this node's errors")
    XCTAssertEqual(kept.why, "usage_exceeded for the organization")
    XCTAssertEqual(kept.place, "sentry · usage")
    XCTAssertEqual(kept.location, "server.sentryShown:56")
    XCTAssertEqual(kept.trace, ["the island asked"])
  }

  // 「[Claude] What is kept in that shape and is no Error whole, here one that says no severity, is read for」
  // 「[Claude] what it says, and drawn as an error.」
  func testWhatIsKeptInThatShapeAndIsNoErrorIsReadForWhatItSays() throws {
    let said = #"{"title": "nothing waits", "surface": "collected", "chain": [{"location": "collected.rs:682", "message": "canceled"}]}"#
    let kept = try XCTUnwrap(keptOf(try JSONDecoder().decode(JSON.self, from: Data(said.utf8))))
    XCTAssertEqual(kept.severity, "error")
    XCTAssertEqual(kept.title, "nothing waits")
    XCTAssertEqual(kept.why, "canceled")
    XCTAssertEqual(kept.place, "collected")
    XCTAssertEqual(kept.location, "collected.rs:682")
    XCTAssertEqual(kept.trace, [])
  }

  // 「[Opus 5.5] Nothing kept, nothing drawn; kept, never drawn as nothing.」
  func testNothingKeptIsNoneAndWhatIsKeptIsNeverBlank() throws {
    XCTAssertNil(keptOf(nil))
    let kept = try XCTUnwrap(keptOf(.object([:])))
    XCTAssertFalse(kept.title.isEmpty)
    XCTAssertEqual(kept.severity, "error")
  }
}
