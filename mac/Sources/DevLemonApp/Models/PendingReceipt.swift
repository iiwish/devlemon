import Foundation

// Only the bundled CLI reads the journal and validates the latest receipt's
// identity. Do not infer completion from individual checkpoint counters.
struct PendingReceipt: Equatable {
    let file: URL

    private struct Header: Decodable {
        let receipt_id: String
        let receipt_path: String
        let status: String
        let finished_at: String?
    }

    init?(data: Data, home: URL = FileManager.default.homeDirectoryForCurrentUser) {
        guard let header = try? JSONDecoder().decode(Header.self, from: data),
              header.status == "in_progress", header.finished_at == nil,
              !header.receipt_id.isEmpty, !header.receipt_id.contains("/") else { return nil }
        let expected = home.appendingPathComponent(".local/state/devlemon/receipts")
            .appendingPathComponent(header.receipt_id + ".json")
        guard header.receipt_path == expected.path else { return nil }
        file = expected
    }
}
