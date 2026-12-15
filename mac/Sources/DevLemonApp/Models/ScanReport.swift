import Foundation
import SwiftUI

public enum RiskLevel: String, Codable, CaseIterable {
    case safe = "safe"
    case rebuildable = "rebuildable"
    case caution = "caution"

    public var title: String {
        switch self {
        case .safe: return "安全"
        case .rebuildable: return "可重构"
        case .caution: return "谨慎"
        }
    }

    public var color: Color {
        switch self {
        case .safe: return Color.green
        case .rebuildable: return Color.orange
        case .caution: return Color.red
        }
    }
}

public enum ItemCategory: String, Codable, CaseIterable {
    case docker = "docker"
    case simulator = "simulator"
    case packageCache = "package_cache"
    case workspaceBuild = "workspace_build"
    case systemCache = "system_cache"
    case appCache = "app_cache"
    case aiCache = "ai_cache"

    public var displayName: String {
        switch self {
        case .docker: return "Docker 容器"
        case .simulator: return "模拟器沙盒"
        case .packageCache: return "包管理缓存"
        case .workspaceBuild: return "项目构建产物"
        case .systemCache: return "系统维护垃圾"
        case .appCache: return "应用垃圾与缓存"
        case .aiCache: return "AI 模型与工具"
        }
    }

    public var iconName: String {
        switch self {
        case .docker: return "shippingbox.fill"
        case .simulator: return "iphone"
        case .packageCache: return "shippingbox"
        case .workspaceBuild: return "hammer.fill"
        case .systemCache: return "trash.fill"
        case .appCache: return "square.grid.2x2.fill"
        case .aiCache: return "brain.head.profile"
        }
    }
}

public struct Item: Codable, Identifiable, Hashable, Equatable {
    public var id: String
    public var title: String
    public var description: String
    public var path: String?
    public var sizeBytes: Int64
    public var sizeFormatted: String
    public var risk: RiskLevel
    public var category: ItemCategory
    public var isProtected: Bool
    public var protectReason: String?
    /// 所属应用运行中，快速清理已跳过
    public var running: Bool?
    public var worktree: String?
    public var packageManager: String?
    public var isSharedStorage: Bool?
    public var reclaimableBytes: Int64?

    enum CodingKeys: String, CodingKey {
        case id
        case title
        case description
        case path
        case sizeBytes = "size_bytes"
        case sizeFormatted = "size_formatted"
        case risk
        case category
        case isProtected = "is_protected"
        case protectReason = "protect_reason"
        case running
        case worktree
        case packageManager = "package_manager"
        case isSharedStorage = "is_shared_storage"
        case reclaimableBytes = "reclaimable_bytes"
    }

    public var actualReclaimableBytes: Int64 {
        if isProtected || running == true { return 0 }
        if let rec = reclaimableBytes, rec > 0 {
            return rec
        }
        if isSharedStorage == true {
            return 0
        }
        return sizeBytes
    }

    public static func == (lhs: Item, rhs: Item) -> Bool {
        lhs.id == rhs.id
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(id)
    }
}

public struct Group: Codable, Identifiable {
    public var id: String
    public var title: String
    public var category: ItemCategory
    public var totalSizeBytes: Int64
    public var totalReclaimableBytes: Int64
    public var items: [Item]

    enum CodingKeys: String, CodingKey {
        case id
        case title
        case category
        case totalSizeBytes = "total_size_bytes"
        case totalReclaimableBytes = "total_reclaimable_bytes"
        case items
    }
}

public struct ScanReport: Codable {
    public var diskTotalBytes: Int64
    public var diskFreeBytes: Int64
    public var diskUsedBytes: Int64
    public var diskCapacityPercent: Int
    public var totalReclaimableBytes: Int64
    public var groups: [Group]

    enum CodingKeys: String, CodingKey {
        case diskTotalBytes = "disk_total_bytes"
        case diskFreeBytes = "disk_free_bytes"
        case diskUsedBytes = "disk_used_bytes"
        case diskCapacityPercent = "disk_capacity_percent"
        case totalReclaimableBytes = "total_reclaimable_bytes"
        case groups
    }

    public var totalReclaimableFormatted: String {
        ByteFormatter.format(totalReclaimableBytes)
    }
}

public struct VolumeChange: Codable, Equatable {
    public let device: UInt64
    public let before: Int64?
    public let after: Int64?
    public let net: Int64?

    enum CodingKeys: String, CodingKey {
        case device
        case before = "available_before_bytes"
        case after = "available_after_bytes"
        case net = "net_available_bytes"
    }

    public var changeText: String {
        guard let net else { return "未能测量" }
        let sign = net < 0 ? "-" : net > 0 ? "+" : ""
        return sign + ByteFormatter.format(abs(net))
    }
}

enum CleanupOutcome: Equatable {
    case completed, partial, failed, empty, unverified

    var title: String {
        switch self {
        case .completed: return "清理完成"
        case .partial: return "部分完成"
        case .failed: return "清理失败"
        case .empty: return "无可清理项"
        case .unverified: return "结果待核对"
        }
    }

    var icon: String {
        switch self {
        case .completed: return "checkmark.circle.fill"
        case .failed: return "xmark.circle.fill"
        case .empty: return "info.circle"
        case .partial, .unverified: return "exclamationmark.triangle.fill"
        }
    }

    var tint: Color {
        switch self {
        case .completed: return .green
        case .failed: return .red
        case .empty: return .secondary
        case .partial, .unverified: return .orange
        }
    }
}

public struct CleanResult: Codable, Equatable {
    public let status: String
    public let completedEstimate: Int64?
    public let receiptPath: String?
    public let volumes: [VolumeChange]?
    public let cleanedCount: Int
    public let errors: [String]?

    enum CodingKeys: String, CodingKey {
        case status, volumes, errors
        case completedEstimate = "completed_estimate_bytes"
        case receiptPath = "receipt_path"
        case cleanedCount = "cleaned_count"
    }

    var outcome: CleanupOutcome {
        switch status {
        case "completed": return errors?.isEmpty == false ? .unverified : .completed
        case "partial": return .partial
        case "failed": return .failed
        case "empty": return .empty
        default: return .unverified
        }
    }

    public var success: Bool { outcome == .completed }

    public var changeText: String {
        guard success else { return outcome.title }
        guard let volumes, !volumes.isEmpty else { return "未能测量" }
        return volumes.count == 1 ? volumes[0].changeText : "\(volumes.count) 个卷"
    }
}

public enum ByteFormatter {
    public static func format(_ bytes: Int64) -> String {
        let b = Double(bytes)
        let kb = b / 1024
        let mb = kb / 1024
        let gb = mb / 1024
        let tb = gb / 1024

        if tb >= 1.0 {
            return String(format: "%.2f TB", tb)
        } else if gb >= 1.0 {
            return String(format: "%.2f GB", gb)
        } else if mb >= 1.0 {
            return String(format: "%.2f MB", mb)
        } else if kb >= 1.0 {
            return String(format: "%.2f KB", kb)
        } else {
            return "\(bytes) B"
        }
    }
}
