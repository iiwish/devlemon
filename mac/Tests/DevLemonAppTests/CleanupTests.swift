import XCTest
@testable import DevLemonApp

final class CleanupTests: XCTestCase {
    private let home = URL(fileURLWithPath: "/example")
    private let directory = "/example/.local/state/devlemon/receipts/"

    private func pending(_ id: String = "sample", status: String = "in_progress",
                         path: String? = nil, finished: Bool = false) throws -> PendingReceipt? {
        var header = ["receipt_id": id, "receipt_path": path ?? directory + id + ".json", "status": status]
        if finished { header["finished_at"] = "2026-12-15T01:02:03Z" }
        return PendingReceipt(data: try JSONEncoder().encode(header), home: home)
    }

    @MainActor
    func testQuickResultsAreIndependentOfMainWindow() async throws {
        let cases: [(String, [String], CleanupOutcome, String)] = [
            ("completed", [], .completed, "清理完成"),
            ("partial", ["busy"], .partial, "部分完成"),
            ("failed", ["blocked"], .failed, "清理失败"),
            ("empty", [], .empty, "无可清理项"),
            ("completed", ["journal unavailable"], .unverified, "结果待核对"),
            ("in_progress", [], .unverified, "结果待核对"),
            ("unknown", [], .unverified, "结果待核对")
        ]
        let state = AppState()
        let main = try JSONDecoder().decode(CleanResult.self, from: Data(#"{"status":"completed","cleaned_count":9}"#.utf8))
        state.lastCleanResult = main
        for (status, errors, expected, title) in cases {
            let payload: [String: Any] = [
                "status": status, "errors": errors, "cleaned_count": 0, "receipt_path": "quick.json"
            ]
            let result = try JSONDecoder().decode(CleanResult.self, from: JSONSerialization.data(withJSONObject: payload))
            state.safeReclaimableBytes = 400
            state.finishQuickClean(result)
            guard case .result(let shown) = state.quickCleanStatus else {
                return XCTFail("Result hidden for \(status)")
            }
            XCTAssertEqual(shown.outcome, expected)
            XCTAssertEqual(shown.outcome.title, title)
            XCTAssertEqual(shown.success, expected == .completed)
            XCTAssertEqual(shown.outcome.icon.hasPrefix("checkmark"), expected == .completed)
            XCTAssertEqual(shown.outcome.tint == .green, expected == .completed)
            XCTAssertEqual(shown.receiptPath, "quick.json")
            XCTAssertEqual(shown.errors, errors)
            XCTAssertEqual(state.lastCleanResult, main)
            XCTAssertEqual(state.safeReclaimableBytes, [.completed, .empty].contains(expected) ? 0 : 400)
        }
    }

    func testOnlyUnfinishedLocalReceiptIsEligible() throws {
        XCTAssertEqual(try pending()?.file.path, directory + "sample.json")
        for status in ["empty", "completed", "failed", "partial", "unknown"] {
            XCTAssertNil(try pending(status: status))
        }
        XCTAssertNil(try pending(finished: true))
        XCTAssertNil(try pending("../escape"))
        XCTAssertNil(try pending(path: "/other/receipt.json"))
        XCTAssertNil(try pending(path: directory + "another.json"))
        XCTAssertNil(PendingReceipt(data: Data("invalid".utf8), home: home))
    }

    func testDarwinHomeAliasesMatchWithoutAcceptingForeignPaths() throws {
        for root in ["/tmp/test", "/var/folders/test"] {
            let base = URL(fileURLWithPath: root)
            let path = root + "/.local/state/devlemon/receipts/example.json"
            func receipt(_ stored: String) throws -> PendingReceipt? {
                let header = ["status": "in_progress", "receipt_id": "example", "receipt_path": stored]
                return PendingReceipt(data: try JSONEncoder().encode(header), home: base)
            }
            XCTAssertEqual(try receipt("/private" + path)?.file.path, path)
            XCTAssertNil(try receipt("/private/other" + path))
            XCTAssertNil(try receipt("/private" + root + "/../other/" + path))
        }
    }

    @MainActor
    func testNoticeNeverStartsCleanupAndDismissalIsSessionScoped() async throws {
        let first = try XCTUnwrap(pending())
        let next = try XCTUnwrap(pending("next"))
        let state = AppState()
        await state.checkLastReceipt { nil }
        XCTAssertNil(state.pendingReceipt)
        await state.checkLastReceipt { first }
        XCTAssertEqual(state.pendingReceipt, first)
        state.dismissPendingReceipt()
        await state.checkLastReceipt { first }
        XCTAssertNil(state.pendingReceipt)
        await state.checkLastReceipt { next }
        XCTAssertEqual(state.pendingReceipt, next)
        XCTAssertTrue(state.currentStage == .idle)
        XCTAssertTrue(state.selectedItemIDs.isEmpty)
        XCTAssertEqual(state.quickCleanStatus, .idle)
        XCTAssertNil(state.lastCleanResult)
        let relaunched = AppState()
        await relaunched.checkLastReceipt { first }
        XCTAssertEqual(relaunched.pendingReceipt, first)
    }
}
