import Foundation

public enum CLIBridgeError: LocalizedError {
    case binaryNotFound
    case executionFailed(String)
    case decodingFailed(Error)
    case cancelled

    public var errorDescription: String? {
        switch self {
        case .binaryNotFound:
            return "未找到 devlemon 核心引擎二进制可执行文件"
        case .executionFailed(let msg):
            return "执行核心引擎命令失败: \(msg)"
        case .decodingFailed(let err):
            return "解析数据失败: \(err.localizedDescription)"
        case .cancelled:
            return "操作已由用户手动停止"
        }
    }
}

public final class CLIBridge: @unchecked Sendable {
    public static let shared = CLIBridge()

    private var runningProcesses: [UUID: Process] = [:]
    private var cancelledTaskIDs: Set<UUID> = []
    private let processLock = NSLock()

    private init() {}

    /// 取消当前所有正在执行的后台任务进程
    public func cancelActiveOperation() {
        processLock.lock()
        defer { processLock.unlock() }
        for (id, proc) in runningProcesses {
            cancelledTaskIDs.insert(id)
            if proc.isRunning {
                proc.terminate()
            }
        }
        runningProcesses.removeAll()
    }

    /// 寻找 devlemon 引擎可执行文件的绝对路径
    public func resolveBinaryPath() -> String? {
        let execURL = Bundle.main.executableURL

        // 1. App Bundle Contents/Helpers (规范标准路径，规避与 Contents/MacOS/DevLemon 的大小写冲突)
        if let bundleURL = Bundle.main.bundleURL as URL? {
            let helperInHelpers = bundleURL.appendingPathComponent("Contents/Helpers/devlemon").path
            if FileManager.default.isExecutableFile(atPath: helperInHelpers) {
                return helperInHelpers
            }
        }
        if let execURL = execURL {
            let macosDir = execURL.deletingLastPathComponent()
            let helpersDir = macosDir.deletingLastPathComponent().appendingPathComponent("Helpers")
            let helperInHelpers = helpersDir.appendingPathComponent("devlemon").path
            if FileManager.default.isExecutableFile(atPath: helperInHelpers) {
                return helperInHelpers
            }
        }

        // 2. App Bundle Resources
        if let bundlePath = Bundle.main.path(forResource: "devlemon", ofType: nil) {
            if FileManager.default.isExecutableFile(atPath: bundlePath) {
                return bundlePath
            }
        }

        // 3. 检查系统标准路径
        let standardPaths = [
            "/usr/local/bin/devlemon",
            "/opt/homebrew/bin/devlemon"
        ]

        for path in standardPaths {
            if FileManager.default.isExecutableFile(atPath: path) {
                return path
            }
        }

        // 4. 环境变量 PATH 查找 (排除当前主程序自身)
        if let pathEnv = ProcessInfo.processInfo.environment["PATH"] {
            for dir in pathEnv.split(separator: ":") {
                let candidate = String(dir) + "/devlemon"
                if FileManager.default.isExecutableFile(atPath: candidate) {
                    if let execPath = execURL?.path, (candidate as NSString).standardizingPath == (execPath as NSString).standardizingPath {
                        continue
                    }
                    return candidate
                }
            }
        }

        return nil
    }

    /// 执行扫描任务
    public func scan(safeOnly: Bool = false, workspaces: [String] = []) async throws -> ScanReport {
        guard let binaryPath = resolveBinaryPath() else {
            throw CLIBridgeError.binaryNotFound
        }

        var arguments = ["scan", "--json"]
        if safeOnly {
            arguments.append("--safe")
        }
        if !workspaces.isEmpty {
            arguments.append(contentsOf: ["--workspace", workspaces.joined(separator: ",")])
        }

        let outputData = try await runProcess(binaryPath: binaryPath, arguments: arguments)
        do {
            let decoder = JSONDecoder()
            decoder.dateDecodingStrategy = .iso8601
            let report = try decoder.decode(ScanReport.self, from: outputData)
            return report
        } catch {
            throw CLIBridgeError.decodingFailed(error)
        }
    }

    func latestPendingReceipt() async -> PendingReceipt? {
        // Automatic startup checks must never run a binary from PATH.
        let helper = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/devlemon")
        guard FileManager.default.isExecutableFile(atPath: helper.path),
              let data = try? await runProcess(binaryPath: helper.path, arguments: ["receipt", "--json"])
        else { return nil }
        return PendingReceipt(data: data)
    }

    /// 执行清理任务
    public func clean(items: [String]? = nil, safeOnly: Bool = false, dryRun: Bool = false) async throws -> CleanResult {
        guard let binaryPath = resolveBinaryPath() else {
            throw CLIBridgeError.binaryNotFound
        }

        // An older CLI must reject the request rather than delete without review.
        var arguments = ["clean", "--json", "--review"]
        if let items = items, !items.isEmpty {
            arguments.append(contentsOf: ["--items", items.joined(separator: ",")])
        } else if safeOnly {
            arguments.append("--safe")
        } else {
            throw CLIBridgeError.executionFailed("未选择清理项目")
        }

        if dryRun {
            arguments.append("--dry-run")
        }

        let outputData = try await runProcess(binaryPath: binaryPath, arguments: arguments)
        do {
            let decoder = JSONDecoder()
            let result = try decoder.decode(CleanResult.self, from: outputData)
            return result
        } catch {
            throw CLIBridgeError.decodingFailed(error)
        }
    }

    private func runProcess(binaryPath: String, arguments: [String]) async throws -> Data {
        let taskID = UUID()
        return try await withCheckedThrowingContinuation { continuation in
            DispatchQueue.global(qos: .userInitiated).async {
                let process = Process()
                process.executableURL = URL(fileURLWithPath: binaryPath)
                process.arguments = arguments

                let stdoutPipe = Pipe()
                let stderrPipe = Pipe()
                process.standardOutput = stdoutPipe
                process.standardError = stderrPipe

                if arguments.first != "receipt" {
                    self.processLock.lock()
                    self.runningProcesses[taskID] = process
                    self.processLock.unlock()
                }

                do {
                    try process.run()
                    let data = stdoutPipe.fileHandleForReading.readDataToEndOfFile()
                    let errData = stderrPipe.fileHandleForReading.readDataToEndOfFile()
                    process.waitUntilExit()

                    self.processLock.lock()
                    let wasCancelled = self.cancelledTaskIDs.contains(taskID)
                    self.cancelledTaskIDs.remove(taskID)
                    self.runningProcesses.removeValue(forKey: taskID)
                    self.processLock.unlock()

                    if wasCancelled {
                        continuation.resume(throwing: CLIBridgeError.cancelled)
                    } else if process.terminationStatus == 0 ||
                                (arguments.first == "clean" && (try? JSONDecoder().decode(CleanResult.self, from: data)) != nil) {
                        continuation.resume(returning: data)
                    } else {
                        let errStr = String(data: errData, encoding: .utf8) ?? "Unknown error"
                        continuation.resume(throwing: CLIBridgeError.executionFailed(errStr))
                    }
                } catch {
                    self.processLock.lock()
                    self.cancelledTaskIDs.remove(taskID)
                    self.runningProcesses.removeValue(forKey: taskID)
                    self.processLock.unlock()
                    continuation.resume(throwing: CLIBridgeError.executionFailed(error.localizedDescription))
                }
            }
        }
    }
}
