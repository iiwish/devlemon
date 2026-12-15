import Foundation
import AppKit

public final class CLIInstaller: ObservableObject {
    public static let shared = CLIInstaller()

    @Published public var isInstalled = false
    @Published public var installedPath = ""

    private let directory = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".local/bin")
    private let names = ["devlemon", "dl"]

    private init() {
        checkStatus()
    }

    private var helper: String? {
        let path = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/devlemon").path
        return FileManager.default.isExecutableFile(atPath: path) ? path : nil
    }

    public func checkStatus() {
        installedPath = ""
        isInstalled = false
        guard let helper else { return }
        for base in [directory.path, "/usr/local/bin"] {
            if names.allSatisfy({ name in
                (try? FileManager.default.destinationOfSymbolicLink(atPath: base + "/" + name)) == helper
            }) {
                installedPath = base
                isInstalled = true
                return
            }
        }
    }

    @discardableResult
    public func reinstall() -> (success: Bool, message: String) {
        guard let helper else { return (false, "未找到应用内置引擎") }
        defer { checkStatus() }
        do {
            let manager = FileManager.default
            try manager.createDirectory(at: directory, withIntermediateDirectories: true)
            let entries = try manager.contentsOfDirectory(atPath: directory.path)
            var missing: [String] = []
            for name in names {
                let path = directory.appendingPathComponent(name).path
                if !entries.contains(name) {
                    missing.append(path)
                } else if (try? manager.destinationOfSymbolicLink(atPath: path)) != helper {
                    return (false, "已保留同名文件或链接：" + path)
                }
            }
            // Creation itself fails if a different file appears after preflight.
            for path in missing {
                try manager.createSymbolicLink(atPath: path, withDestinationPath: helper)
            }
            return (true, "已链接至 ~/.local/bin")
        } catch {
            return (false, error.localizedDescription)
        }
    }
}
