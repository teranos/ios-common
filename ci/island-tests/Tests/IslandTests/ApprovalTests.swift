import SacredError
import XCTest

@testable import Island

// "so an approval is its own thing, and should be an rns thing, and should require face id"
final class AnApproval: XCTestCase {
  // 「[Opus 5.6] The state as remote-notification-service writes it (approval.go, Ask).」
  func testItIsReadAsTheServiceStartsIt() throws {
    let said = Data(#"{"a2ui":[],"approval":{"question":"Water the garden?","word":"garden"}}"#.utf8)
    let state = try JSONDecoder().decode(WaitsAttributes.ContentState.self, from: said)
    XCTAssertEqual(state.approval, Approves(word: "garden", question: "Water the garden?", stands: nil))
  }

  // 「[Opus 5.6] The same reasons are read from the service's own answers in its wire_test.go.」
  func testWhatTheServiceAnswersAPress() {
    func refused(_ reason: String) -> Data { Data(#"{"code":"not_found","details":[{"debug":{"reason":"\#(reason)"}}]}"#.utf8) }
    guard case .taken = ServiceTokens.heard(200, Data(#"{"closes":"2027-01-15T08:00:05Z"}"#.utf8)) else {
      return XCTFail("a press taken is not read as taken")
    }
    for reason in ["REASON_PAST_ITS_TIME", "REASON_ENDED", "REASON_ANSWERED_ALREADY", "REASON_NOT_GOING"] {
      guard case .over(let failure, let says) = ServiceTokens.heard(404, refused(reason)) else {
        XCTFail("\(reason) does not end it")
        continue
      }
      XCTAssertTrue(failure.why.contains(reason), failure.why)
      XCTAssertFalse(says.isEmpty)
    }
    for (status, reason) in [(400, "REASON_NO_FACE"), (409, "REASON_AGAIN"), (429, "")] {
      guard case .no = ServiceTokens.heard(status, refused(reason)) else {
        XCTFail("\(status) \(reason) cannot be pressed again")
        continue
      }
    }
    // 「[Opus 5.6] Broken, it may have kept the press: that is not known.」
    guard case .silent = ServiceTokens.heard(500, refused("REASON_FAILED")) else {
      return XCTFail("a broken service is read as one that said no")
    }
  }

  func testNoneStandsNoneIsPressed() {
    guard case .failure(let refused) = approvalInHand("nothing") else { return XCTFail("nothing was taken in hand") }
    XCTAssertEqual(refused.title, "an approval was not pressed")
  }
}
