package model

import (
	"fmt"
	"time"
)

// RiskLevel 风险等级定义
type RiskLevel string

const (
	// RiskSafe 100% 安全：纯临时下载或编译缓存，删除后无任何副作用，按需自动重新下载生成
	RiskSafe RiskLevel = "safe"
	// RiskRebuildable 可重构产物：如本地代码的 target/、.build/、node_modules，需重新编译但绝不丢失代码
	RiskRebuildable RiskLevel = "rebuildable"
	// RiskCaution 需谨慎确认：如重置已关机的旧模拟器沙盒（应用数据将被抹掉）
	RiskCaution RiskLevel = "caution"
)

// Category 类别定义
type Category string

const (
	CategoryDocker         Category = "docker"
	CategorySimulator      Category = "simulator"
	CategoryPackageCache   Category = "package_cache"
	CategoryWorkspaceBuild Category = "workspace_build"
	CategorySystemCache    Category = "system_cache"
	CategoryAppCache       Category = "app_cache"
	CategoryAIEraCache     Category = "ai_cache"
)

// CleanType 清理方式
type CleanType string

const (
	CleanTypeRemovePath CleanType = "remove_path"
	CleanTypeCommand    CleanType = "command"
	// CleanTypeRemovePaths 逐个删除 CleanPaths 中的路径（不经过 shell，规避参数长度上限）
	CleanTypeRemovePaths CleanType = "remove_paths"
)

// Item 可清理项或受保护项的最小单元
type Item struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Path          string    `json:"path,omitempty"`
	SizeBytes     int64     `json:"size_bytes"`
	SizeFormatted string    `json:"size_formatted"`
	Risk          RiskLevel `json:"risk"`
	Category      Category  `json:"category"`

	// 运行态保护机制
	IsProtected   bool   `json:"is_protected"`
	ProtectReason string `json:"protect_reason,omitempty"`
	// Running 所属应用运行中，因此不进入快速清理（UI 据此提示被跳过的体积）
	Running  bool   `json:"running,omitempty"`
	Worktree string `json:"worktree,omitempty"`

	// 清理动作定义
	CleanType    CleanType `json:"clean_type"`
	CleanPath    string    `json:"clean_path,omitempty"`
	CleanCommand []string  `json:"clean_command,omitempty"`
	CleanPaths   []string  `json:"clean_paths,omitempty"`
	// PruneEmptyUpTo 删除路径后，逐层删除因此变空的上级目录，直到该目录为止（不含该目录本身）；为空表示不处理
	PruneEmptyUpTo string `json:"prune_empty_up_to,omitempty"`

	// 依赖包管理器与存储属性（针对 node_modules 等共享/克隆依赖）
	PackageManager   string `json:"package_manager,omitempty"`   // "pnpm", "npm", "yarn", "bun" 等
	IsSharedStorage  bool   `json:"is_shared_storage,omitempty"` // 是否与全局存储共享底层数据块（如 pnpm CoW 克隆）
	ReclaimableBytes int64  `json:"reclaimable_bytes,omitempty"` // 预估删除后实际可释放的物理磁盘字节数
}

// ReclaimableSize 返回该项在删除后实际预估能释放的物理磁盘字节数。
// 对于 pnpm 等与全局 Store 共享 APFS 克隆块的依赖项，返回其独占缓存体积（而非名义总体积）；
// 对于传统独占文件，返回其实际占用体积 SizeBytes。
func (it *Item) ReclaimableSize() int64 {
	if it.IsProtected || it.Running {
		return 0
	}
	if it.ReclaimableBytes > 0 {
		return it.ReclaimableBytes
	}
	if it.IsSharedStorage {
		return 0
	}
	return it.SizeBytes
}

func (it *Item) RemovalPaths() []string {
	switch it.CleanType {
	case CleanTypeRemovePath:
		return []string{it.CleanPath}
	case CleanTypeRemovePaths:
		return it.CleanPaths
	}
	return nil
}

func (it *Item) Protect(reason string) {
	it.IsProtected = true
	it.ProtectReason = reason
	it.ReclaimableBytes = 0
}

// Group 归类组
type Group struct {
	ID                    string   `json:"id"`
	Title                 string   `json:"title"`
	Category              Category `json:"category"`
	TotalSizeBytes        int64    `json:"total_size_bytes"`
	TotalReclaimableBytes int64    `json:"total_reclaimable_bytes"`
	Items                 []*Item  `json:"items"`
}

// ScanReport 总体扫描报告（也是后续向 SwiftUI 暴露的标准数据模型）
type ScanReport struct {
	DiskTotal             int64     `json:"disk_total_bytes"`
	DiskFree              int64     `json:"disk_free_bytes"`
	DiskUsed              int64     `json:"disk_used_bytes"`
	DiskCapacityPercent   int       `json:"disk_capacity_percent"`
	TotalReclaimableBytes int64     `json:"total_reclaimable_bytes"`
	Groups                []*Group  `json:"groups"`
	ScannedAt             time.Time `json:"scanned_at"`
}

// FormatBytes 字节格式化工具函数
func FormatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
