package probe

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"devlemon/internal/config"
	"devlemon/internal/i18n"
	"devlemon/internal/model"
)

type WorkspaceProbe struct{}

func NewWorkspaceProbe() *WorkspaceProbe {
	return &WorkspaceProbe{}
}

func (p *WorkspaceProbe) Name() string {
	return "Project Workspace & Build Artifact Probe"
}

func (p *WorkspaceProbe) Category() model.Category {
	return model.CategoryWorkspaceBuild
}

type candidateDir struct {
	worktree     string
	size, listed int64
	reason       string
	path         string
	modTime      time.Time
	projectName  string
	baseName     string
}

type nodeModulesInfo struct {
	pkgManager       string
	isShared         bool
	reclaimableBytes int64
}

// inspectNodeModules 识别 node_modules 的包管理器及真实物理存储模式。
// pnpm 借助 APFS 写时复制克隆与全局 store 共享数据块，其 node_modules 绝大部分体积为共享名义体积；
// 真正属于该项目独占物理空间的主要为 node_modules/.cache 及本地构建缓存。
// npm / yarn v1 等传统包管理器则为独立实体文件，属于独占存储。
func inspectNodeModules(nmPath string, nominalSize int64) nodeModulesInfo {
	isPnpm := false
	if _, err := os.Stat(filepath.Join(nmPath, ".modules.yaml")); err == nil {
		isPnpm = true
	} else if fi, err := os.Stat(filepath.Join(nmPath, ".pnpm")); err == nil && fi.IsDir() {
		isPnpm = true
	}

	projectDir := filepath.Dir(nmPath)
	if !isPnpm {
		if _, err := os.Stat(filepath.Join(projectDir, "pnpm-lock.yaml")); err == nil {
			isPnpm = true
		} else if _, err := os.Stat(filepath.Join(projectDir, "pnpm-workspace.yaml")); err == nil {
			isPnpm = true
		}
	}

	if isPnpm {
		var reclaimable int64
		cachePath := filepath.Join(nmPath, ".cache")
		if fi, err := os.Lstat(cachePath); err == nil && fi.IsDir() {
			reclaimable = FastDirSize(cachePath)
		}
		// 加上基础目录元数据估算（1MB），但不超过 nominalSize
		if reclaimable < 1*1024*1024 {
			reclaimable = 1 * 1024 * 1024
		}
		if reclaimable > nominalSize {
			reclaimable = nominalSize
		}
		return nodeModulesInfo{
			pkgManager:       "pnpm",
			isShared:         true,
			reclaimableBytes: reclaimable,
		}
	}

	// 检查 Yarn
	if _, err := os.Stat(filepath.Join(projectDir, "yarn.lock")); err == nil {
		return nodeModulesInfo{
			pkgManager:       "yarn",
			isShared:         false,
			reclaimableBytes: nominalSize,
		}
	}

	// 检查 Bun
	if _, err := os.Stat(filepath.Join(projectDir, "bun.lockb")); err == nil {
		return nodeModulesInfo{
			pkgManager:       "bun",
			isShared:         false,
			reclaimableBytes: nominalSize,
		}
	} else if _, err := os.Stat(filepath.Join(projectDir, "bun.lock")); err == nil {
		return nodeModulesInfo{
			pkgManager:       "bun",
			isShared:         false,
			reclaimableBytes: nominalSize,
		}
	}

	// 检查 npm 或默认独占
	pkg := "npm"
	if _, err := os.Stat(filepath.Join(projectDir, "package-lock.json")); err != nil {
		if _, err := os.Stat(filepath.Join(projectDir, "package.json")); err != nil {
			pkg = "node"
		}
	}

	return nodeModulesInfo{
		pkgManager:       pkg,
		isShared:         false,
		reclaimableBytes: nominalSize,
	}
}

func (p *WorkspaceProbe) Scan(ctx context.Context, cfg *config.Config) (*model.Group, error) {
	group := &model.Group{
		ID:       "workspace_builds",
		Title:    i18n.T("📂 Workspace Builds & Dependencies (target, .build, node_modules)", "📂 项目构建产物与依赖（target/、.build、node_modules）"),
		Category: model.CategoryWorkspaceBuild,
		Items:    make([]*model.Item, 0),
	}

	candidates := discoverBuilds(ctx, cfg)
	if len(candidates) == 0 {
		return group, nil
	}

	now := time.Now()
	dormancyDuration := time.Duration(cfg.DormancyDays) * 24 * time.Hour

	workerCount := 16
	jobs := make(chan candidateDir, len(candidates))
	results := make(chan *model.Item, len(candidates))

	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				if ctx.Err() != nil {
					return
				}
				size := c.size
				if size == 0 {
					size = FastDirSize(c.path) - c.listed
				}
				if size > 100<<20 || (size > 0 && (c.size != 0 || c.listed != 0)) {
					daysAgo := int(now.Sub(c.modTime) / (24 * time.Hour))
					isDormant := now.Sub(c.modTime) >= dormancyDuration

					var desc string
					var pkgMgr string
					var isShared bool
					reclaimable := size

					if c.baseName == "node_modules" {
						info := inspectNodeModules(c.path, size)
						pkgMgr = info.pkgManager
						isShared = info.isShared
						reclaimable = info.reclaimableBytes

						if isShared {
							desc = fmt.Sprintf(i18n.T(
								"Node.js dependencies for [%s] managed by pnpm (APFS CoW clone / shared store, modified %d days ago). Deleting mainly cleans local cache (%s); run 'pnpm store prune' to reclaim physical store space.",
								"项目 [%s] 的依赖目录（pnpm 共享存储，APFS 克隆，距最后修改约 %d 天）。删除主要清理本地缓存（约 %s）；若需彻底释放物理空间需执行 pnpm store prune",
							), c.projectName, daysAgo, model.FormatBytes(reclaimable))
						} else {
							desc = fmt.Sprintf(i18n.T(
								"Node.js dependencies for [%s] managed by %s (modified %d days ago). Estimated size: %s.",
								"项目 [%s] 的依赖目录（%s，距最后修改约 %d 天）。预估占用 %s",
							), c.projectName, pkgMgr, daysAgo, model.FormatBytes(size))
						}
					} else {
						if isDormant {
							desc = fmt.Sprintf(i18n.T("Build artifacts for [%s], modified %d days ago (Dormant)", "项目 [%s] 的中间构建产物，距最后修改约 %d 天（已休眠）"), c.projectName, daysAgo)
						} else {
							desc = fmt.Sprintf(i18n.T("Build artifacts for [%s], modified %d days ago (Recently active, recompilation takes time)", "项目 [%s] 的中间构建产物，距最后修改约 %d 天（近期活跃，重新编译将耗时）"), c.projectName, daysAgo)
						}
					}

					item := &model.Item{
						ID:               fmt.Sprintf("build_%x", sha256.Sum256([]byte(c.path))),
						Worktree:         c.worktree,
						Title:            fmt.Sprintf("%s / %s", c.projectName, c.baseName),
						Description:      desc,
						Path:             c.path,
						SizeBytes:        size,
						SizeFormatted:    model.FormatBytes(size),
						ReclaimableBytes: reclaimable,
						PackageManager:   pkgMgr,
						IsSharedStorage:  isShared,
						Risk:             model.RiskRebuildable,
						Category:         model.CategoryWorkspaceBuild,
						IsProtected:      false,
						CleanType:        model.CleanTypeRemovePath,
						CleanPath:        c.path,
					}
					reason := c.reason
					if reason == "" {
						reason = WorkspaceRisk(ctx, c.path)
					}
					if reason != "" {
						item.Protect(reason)
						item.Description = reason
						item.Risk = model.RiskCaution
						item.CleanPath, item.CleanType = "", ""
					}
					results <- item
				}
			}
		}()
	}

	for _, c := range candidates {
		jobs <- c
	}
	close(jobs)

	wg.Wait()
	close(results)

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for item := range results {
		group.Items = append(group.Items, item)
		group.TotalSizeBytes += item.SizeBytes
		group.TotalReclaimableBytes += item.ReclaimableSize()
	}

	// 智能排序规则：
	// 1. 优先展示真正的编译器构建产物 (target, .build, DerivedData, .next, build 等)
	// 2. node_modules 排在后面；且独占存储的 (npm/yarn) 排在共享克隆存储的 (pnpm) 前面
	// 3. 在同一类别下，按体积 (SizeBytes) 从大到小降序排列
	sort.Slice(group.Items, func(i, j int) bool {
		isNodeI := strings.HasSuffix(group.Items[i].Path, "/node_modules")
		isNodeJ := strings.HasSuffix(group.Items[j].Path, "/node_modules")
		if isNodeI != isNodeJ {
			// 纯构建产物靠前，node_modules 靠后
			return !isNodeI
		}
		if isNodeI && isNodeJ {
			// 同为 node_modules：独占物理空间的 (npm/yarn) 排在共享克隆的 (pnpm) 前面
			if group.Items[i].IsSharedStorage != group.Items[j].IsSharedStorage {
				return !group.Items[i].IsSharedStorage
			}
		}
		// 同类下按体积从大到小排序
		return group.Items[i].SizeBytes > group.Items[j].SizeBytes
	})

	return group, nil
}
