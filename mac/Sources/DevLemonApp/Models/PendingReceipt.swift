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
        guard Self.comparablePath(header.receipt_path) == Self.comparablePath(expected.path) else { return nil }
        file = expected
    }

    // Foundation shortens these macOS aliases; the Go helper keeps HOME verbatim.
    // Don't resolve arbitrary symlinks or accept traversal in journal paths.
    private static func comparablePath(_ path: String) -> String {
        if path.hasPrefix("/tmp/") || path.hasPrefix("/var/") { return "/private" + path }
        return path
    }
}
