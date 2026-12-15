package probe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"devlemon/internal/i18n"
	"devlemon/internal/model"
)

// Usage indexes ancestors of open files, working directories, binaries and
// absolute argv paths. Never serialize raw process arguments in a report.
type Usage map[string]bool

func usageKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "darwin" {
		path = strings.ToLower(path)
		if strings.HasPrefix(path, "/system/volumes/data/") {
			path = strings.TrimPrefix(path, "/system/volumes/data")
		}
		for _, alias := range []string{"/var/", "/tmp/", "/etc/"} {
			if strings.HasPrefix(path, alias) {
				return "/private" + path
			}
		}
	}
	return path
}

func (u Usage) Record(path string) {
	if !filepath.IsAbs(path) {
		return
	}
	for p := usageKey(path); p != "/" && !u[p]; p = filepath.Dir(p) {
		u[p] = true
	}
}

func (u Usage) Busy(path string) bool { return u[usageKey(path)] }

func CurrentUsage(ctx context.Context) (Usage, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	bin := "/usr/sbin/lsof"
	if runtime.GOOS != "darwin" {
		bin = "/usr/bin/lsof"
	}
	cmd := exec.CommandContext(ctx, bin, "-nP", "-u", strconv.Itoa(os.Getuid()), "-F0n")
	var warnings bytes.Buffer
	cmd.Stderr = &warnings
	data, err := cmd.Output()
	if err != nil || warnings.Len() > 0 {
		return nil, fmt.Errorf("lsof: %v %s", err, strings.TrimSpace(warnings.String()))
	}
	used := Usage{}
	for field := range bytes.SplitSeq(data, []byte{0}) {
		field = bytes.TrimPrefix(field, []byte("\n"))
		if bytes.HasPrefix(field, []byte("n/")) {
			used.Record(string(field[1:]))
		}
	}
	args, ok := processArgs(func(string) bool { return true })
	if len(used) == 0 || !ok || ctx.Err() != nil {
		return nil, fmt.Errorf("process information unavailable")
	}
	for _, argv := range args {
		for _, arg := range argv {
			if strings.HasPrefix(arg, "-") {
				_, arg, _ = strings.Cut(arg, "=")
			}
			used.Record(arg)
		}
	}
	return used, nil
}

func ProtectReport(report *model.ScanReport, used Usage, usageErr error) {
	report.TotalReclaimableBytes = 0
	for _, g := range report.Groups {
		g.TotalReclaimableBytes = 0
		for _, item := range g.Items {
			if item.IsProtected && item.Path != "" && used.Busy(item.Path) {
				item.Running = true
			}
			if !item.IsProtected {
				paths := item.RemovalPaths()
				if len(paths) == 0 && item.Path != "" {
					paths = []string{item.Path}
				}
				for _, p := range paths {
					if used.Busy(p) {
						item.Running = true
						break
					}
				}
				switch {
				case item.Running:
					item.Protect(i18n.T("In use by a running process", "运行中的进程正在使用此项"))
				case item.CleanType == model.CleanTypeCommand:
					item.Protect(i18n.T("Manual review: command scope cannot be pinned to files", "需手动核对：命令的作用范围无法限定到具体文件"))
				case usageErr != nil || used == nil:
					item.Protect(i18n.T("Cannot verify open files; check lsof and process permissions", "无法核实占用情况，请检查 lsof 及进程访问权限"))
				}
			}
			g.TotalReclaimableBytes += item.ReclaimableSize()
		}
		report.TotalReclaimableBytes += g.TotalReclaimableBytes
	}
}
