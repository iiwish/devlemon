package cleaner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"devlemon/internal/probe"
)

// pruneEmptyParents 删除 removed 后，从其上级目录开始逐层删除空目录，直到 boundary 为止（boundary 本身保留）。
// boundary 必须是 removed 的上级目录，否则不做任何事。只用 os.Remove 删除空目录，遇到非空目录立即停止；
// 仅含 .DS_Store（访达自动生成的元数据）的目录视为空目录
func pruneEmptyParents(removed, boundary string, used probe.Usage, result *PathResult) {
	if boundary == "" {
		return
	}
	boundary = filepath.Clean(boundary)
	dir := filepath.Dir(filepath.Clean(removed))
	for dir != boundary && strings.HasPrefix(dir, boundary+string(filepath.Separator)) {
		if used.Busy(dir) || canonical(dir) != nil || validateRemovePath(dir) != nil {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		if len(entries) == 1 && entries[0].Name() == ".DS_Store" && entries[0].Type().IsRegular() {
			if os.Remove(filepath.Join(dir, ".DS_Store")) != nil {
				return
			}
			result.Pruned = append(result.Pruned, filepath.Join(dir, ".DS_Store"))
		} else if len(entries) > 0 {
			return
		}
		if os.Remove(dir) != nil {
			return
		}
		result.Pruned = append(result.Pruned, dir)
		dir = filepath.Dir(dir)
	}
}

// validateRemovePath 删除前的最后一道防线：必须是绝对路径，且不能是根目录、用户主目录或其直接上级
func validateRemovePath(p string) error {
	clean := filepath.Clean(p)
	if p == "" || clean != p || !filepath.IsAbs(clean) || clean == "/" {
		return fmt.Errorf("非法删除路径: %q", p)
	}
	if home, err := os.UserHomeDir(); err == nil {
		home = filepath.Clean(home)
		if clean == home || strings.HasPrefix(home, clean+string(filepath.Separator)) || clean == filepath.Join(home, "Library") || clean == filepath.Join(home, ".git") {
			return fmt.Errorf("拒绝删除用户主目录或其上级: %s", clean)
		}
	}
	for _, part := range strings.Split(p, "/") {
		if strings.EqualFold(part, ".git") {
			return fmt.Errorf("Git metadata: %s", p)
		}
	}
	// 至少位于三级目录之下，杜绝 /Users、/var/folders 等顶层目录被误删
	if strings.Count(clean, string(filepath.Separator)) < 3 {
		return fmt.Errorf("删除路径层级过浅: %s", clean)
	}
	return nil
}
