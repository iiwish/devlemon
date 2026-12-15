package cleaner

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"devlemon/internal/i18n"
	"devlemon/internal/model"
)

// Count regular file content, not directory entries. Allocated blocks are
// not necessarily exclusive: snapshots and CoW clones can share them.
type Space struct {
	LogicalBytes   int64 `json:"logical_bytes"`
	AllocatedBytes int64 `json:"allocated_bytes"`
}

func (s *Space) add(v Space) {
	s.LogicalBytes += v.LogicalBytes
	s.AllocatedBytes += v.AllocatedBytes
}

type linkCounts map[[2]uint64]uint64

// Charge the estimate to the last selected link only. An inode with even
// one link outside the plan contributes zero to the reclaim estimate.
func (links linkCounts) record(s *Space, st *syscall.Stat_t) int64 {
	blocks := st.Blocks * 512
	var prior uint64
	if st.Nlink > 1 {
		key := [2]uint64{uint64(st.Dev), st.Ino}
		prior = links[key]
		links[key]++
	}
	if prior == 0 {
		s.LogicalBytes += st.Size
		s.AllocatedBytes += blocks
	}
	if prior+1 != uint64(st.Nlink) {
		return 0
	}
	return blocks
}

type Volume struct {
	Device    uint64 `json:"device"`
	Reference string `json:"reference_path"`
	Before    *int64 `json:"available_before_bytes"`
	After     *int64 `json:"available_after_bytes"`
	Net       *int64 `json:"net_available_bytes"`
}

func planVolumes(batches [][]target) []Volume {
	seen := map[uint64]bool{}
	var out []Volume
	for _, batch := range batches {
		for _, t := range batch {
			dev := uint64(t.info.Sys().(*syscall.Stat_t).Dev)
			if seen[dev] {
				continue
			}
			seen[dev] = true
			out = append(out, Volume{Device: dev, Reference: filepath.Dir(t.path)})
		}
	}
	return out
}

// Parent pruning can remove the reference itself. Walk up only on ENOENT,
// and never substitute a different filesystem after a detach.
func (v Volume) available() *int64 {
	for path := v.Reference; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && path != "/" {
			continue
		}
		if err != nil || !info.IsDir() || uint64(info.Sys().(*syscall.Stat_t).Dev) != v.Device {
			return nil
		}
		var stat syscall.Statfs_t
		if syscall.Statfs(path, &stat) != nil {
			return nil
		}
		available := int64(stat.Bavail) * int64(stat.Bsize)
		return &available
	}
}

func (v *Volume) finish(after *int64) {
	v.After = after
	if v.Before != nil && after != nil {
		net := *after - *v.Before
		v.Net = &net
	}
}

func (v Volume) Change() string {
	if v.Net == nil {
		return i18n.T("Unavailable", "无法测量")
	}
	if *v.Net < 0 {
		return "-" + model.FormatBytes(-*v.Net)
	}
	if *v.Net == 0 {
		return "0 B"
	}
	return fmt.Sprintf("+%s", model.FormatBytes(*v.Net))
}
