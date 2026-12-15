package cleaner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"devlemon/internal/i18n"
	"devlemon/internal/model"
	"devlemon/internal/probe"
)

// Plans are constructed only from a fresh local scan. Never deserialize an
// agent-supplied plan into executable paths or command arguments.
type Plan struct {
	Space
	ID             string   `json:"plan_id"`
	EstimatedBytes int64    `json:"estimated_bytes"`
	Actions        []Action `json:"actions"`
	created        time.Time
}

type Action struct {
	Space
	Recovery       Recovery        `json:"recovery"`
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Risk           model.RiskLevel `json:"risk"`
	Category       model.Category  `json:"category"`
	Paths          []string        `json:"paths"`
	PruneEmptyUpTo string          `json:"prune_empty_up_to,omitempty"`
	EstimatedBytes int64           `json:"estimated_bytes"`
	Snapshot       string          `json:"snapshot"`
}

func (p *Plan) digest() string {
	data, _ := json.Marshal(p.Actions)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func Prepare(ctx context.Context, items []*model.Item) (*Plan, error) {
	p := &Plan{created: time.Now(), Actions: []Action{}}
	ids := map[string]bool{}
	seen := map[string]bool{}
	for _, item := range items {
		if item == nil || item.ID == "" || ids[item.ID] {
			return nil, errors.New("invalid or ambiguous item ID")
		}
		ids[item.ID] = true
		paths := slices.Clone(item.RemovalPaths())
		if item.IsProtected || item.Running || len(paths) == 0 {
			return nil, fmt.Errorf("%s: %s %s", item.ID, i18n.T("protected or unsupported", "受保护或不支持"), item.ProtectReason)
		}
		sort.Strings(paths)
		a := Action{
			Recovery: recoveryFor(item),
			ID:       item.ID, Title: item.Title, Risk: item.Risk, Category: item.Category,
			Paths: paths, PruneEmptyUpTo: item.PruneEmptyUpTo, EstimatedBytes: item.ReclaimableSize(),
		}
		for _, path := range paths {
			if err := validateRemovePath(path); err != nil {
				return nil, err
			}
			key, err := filepath.EvalSymlinks(path)
			if err != nil {
				return nil, err
			}
			if seen[key] {
				return nil, fmt.Errorf("duplicate path: %q", path)
			}
			seen[key] = true
		}
		p.Actions = append(p.Actions, a)
	}
	for path := range seen {
		for dir := filepath.Dir(path); dir != "/"; dir = filepath.Dir(dir) {
			if seen[dir] {
				return nil, fmt.Errorf("overlapping targets: %q, %q", dir, path)
			}
		}
	}
	sort.Slice(p.Actions, func(i, j int) bool { return p.Actions[i].ID < p.Actions[j].ID })
	links := linkCounts{}
	for i := range p.Actions {
		a := &p.Actions[i]
		sum, err := snapshot(ctx, a, nil, links)
		if err != nil {
			return nil, err
		}
		a.Snapshot = sum
		p.EstimatedBytes += a.EstimatedBytes
		p.Space.add(a.Space)
	}
	p.ID = p.digest()
	return p, nil
}

// Retain names only on the final pass. A file created during cleanup is not
// in the manifest and prevents removal of its parent rather than being erased.
type entry struct {
	name           string
	inode          uint64
	size, modified int64
	dir            bool
}
type target struct {
	path    string
	info    fs.FileInfo
	entries []entry
}

func canonical(path string) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// Darwin exposes /var and /tmp through /private.
	if real != path && !((strings.HasPrefix(path, "/var/") || strings.HasPrefix(path, "/tmp/")) && real == "/private"+path) {
		return fmt.Errorf("symlink in target path: %q", path)
	}
	return nil
}

func snapshot(ctx context.Context, a *Action, targets *[]target, links linkCounts) (string, error) {
	h := sha256.New()
	var estimate int64
	for _, path := range a.Paths {
		if err := canonical(path); err != nil {
			return "", err
		}
		if a.Category == model.CategoryWorkspaceBuild {
			if reason := probe.WorkspaceRisk(ctx, path); reason != "" {
				return "", fmt.Errorf("%s: %s", path, reason)
			}
		}
		t := target{path: path}
		err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			st := info.Sys().(*syscall.Stat_t)
			if p == path {
				t.info = info
				parent, err := os.Stat(filepath.Dir(path))
				if err != nil {
					return err
				}
				if parent.Sys().(*syscall.Stat_t).Dev != st.Dev {
					return fmt.Errorf("refusing mount point: %q", path)
				}
				if !info.IsDir() && !info.Mode().IsRegular() {
					return fmt.Errorf("invalid target: %q", p)
				}
			}
			if st.Dev != t.info.Sys().(*syscall.Stat_t).Dev || strings.EqualFold(d.Name(), ".git") || info.Mode()&(os.ModeSocket|os.ModeDevice|os.ModeNamedPipe) != 0 {
				return fmt.Errorf("protected entry: %q", p)
			}
			name := strings.TrimPrefix(p, path)
			name = strings.TrimPrefix(name, "/")
			fmt.Fprintf(h, "%q:%d:%d:%d:%d:%d:%d:%d\n", name, st.Dev, st.Ino, info.Mode(), info.Size(), info.ModTime().UnixNano(), st.Nlink, st.Blocks)
			if links != nil && info.Mode().IsRegular() {
				estimate += links.record(&a.Space, st)
			}
			if targets != nil {
				t.entries = append(t.entries, entry{name, st.Ino, info.Size(), info.ModTime().UnixNano(), info.IsDir()})
			}
			return nil
		})
		if err != nil {
			return "", err
		}
		if targets != nil {
			*targets = append(*targets, t)
		}
	}
	if links != nil {
		// The scanner may already have discounted shared package stores.
		a.EstimatedBytes = min(a.EstimatedBytes, estimate)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (t target) remove(ctx context.Context, result *PathResult) error {
	if err := canonical(t.path); err != nil {
		return err
	}
	parent, err := os.OpenRoot(filepath.Dir(t.path))
	if err != nil {
		return err
	}
	defer parent.Close()
	base := filepath.Base(t.path)
	info, err := parent.Lstat(base)
	if err != nil || !os.SameFile(info, t.info) {
		return fmt.Errorf("target changed: %q", t.path)
	}
	if !info.ModTime().Equal(t.info.ModTime()) {
		return fmt.Errorf("target modified: %q", t.path)
	}
	if info.IsDir() {
		root, err := parent.OpenRoot(base)
		if err != nil {
			return err
		}
		defer root.Close()
		fi, err := root.Stat(".")
		if err != nil || !os.SameFile(fi, t.info) {
			return fmt.Errorf("directory changed: %q", t.path)
		}
		for i := len(t.entries) - 1; i >= 1; i-- {
			e := t.entries[i]
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fi, err := root.Lstat(e.name)
			if err != nil || fi.Sys().(*syscall.Stat_t).Ino != e.inode || (!e.dir && (fi.Size() != e.size || fi.ModTime().UnixNano() != e.modified)) {
				return fmt.Errorf("entry changed: %q", e.name)
			}
			if err := root.Remove(e.name); err != nil {
				return err
			}
			result.RemovedEntries++
		}
	} else if info.Size() != t.info.Size() {
		return fmt.Errorf("file changed: %q", t.path)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := parent.Remove(base); err != nil {
		return err
	}
	result.RemovedEntries++
	return nil
}

type usageCheck func(context.Context) (probe.Usage, error)

func (p *Plan) Execute(ctx context.Context) (*Receipt, error) {
	return p.execute(ctx, confirm, probe.CurrentUsage)
}

func (p *Plan) execute(ctx context.Context, ask func(context.Context, *Plan) error, check usageCheck) (*Receipt, error) {
	if len(p.Actions) == 0 || p.ID != p.digest() {
		return nil, errors.New("invalid plan")
	}
	id := p.ID
	if err := ask(ctx, p); err != nil {
		return nil, err
	}
	if p.digest() != id || time.Since(p.created) > 10*time.Minute {
		return nil, errors.New(i18n.T("Plan changed or expired", "计划已改变或过期"))
	}
	r, err := newReceipt(p)
	if err != nil {
		return nil, err
	}
	err = p.run(ctx, check, r)
	for i := range r.Volumes {
		v := &r.Volumes[i]
		v.finish(v.available())
	}
	finished := time.Now().UTC()
	r.Finished = &finished
	r.Status = "completed"
	if err != nil {
		r.Status = "failed"
		for _, a := range r.Actions {
			if a.Status == "removed" || a.Status == "partial" {
				r.Status = "partial"
			}
		}
		r.Errors = append(r.Errors, err.Error())
	}
	if saveErr := r.save(); saveErr != nil {
		err = errors.Join(err, fmt.Errorf("receipt: %w", saveErr))
		r.Errors = append(r.Errors, saveErr.Error())
		r.Path = ""
	}
	return r, err
}

func (p *Plan) run(ctx context.Context, check usageCheck, r *Receipt) error {
	// Preflight the entire batch before the first write to any target.
	batches := make([][]target, len(p.Actions))
	for i := range p.Actions {
		a := &p.Actions[i]
		sum, err := snapshot(ctx, a, &batches[i], nil)
		if err != nil || sum != a.Snapshot {
			r.Actions[i].Status = "blocked"
			if err != nil {
				return err
			}
			return fmt.Errorf("%s: %s", a.ID, i18n.T("files changed; scan again", "文件有变化，请重新扫描"))
		}
	}
	used, err := r.checkUsage(ctx, check)
	if err != nil {
		return err
	}
	checkedAt := time.Now()
	r.Volumes = planVolumes(batches)
	if err := r.save(); err != nil {
		return err
	}
	for i := range r.Volumes {
		v := &r.Volumes[i]
		v.Before = v.available()
	}
	for i, a := range p.Actions {
		row := &r.Actions[i]
		for j, t := range batches[i] {
			if time.Since(checkedAt) > 2*time.Second {
				used, err = r.checkUsage(ctx, check)
				if err != nil {
					if j > 0 {
						row.Status = "partial"
					}
					return err
				}
				checkedAt = time.Now()
			}
			result := &row.Results[j]
			row.Status = "in_progress"
			result.Status = "deleting"
			if err := r.save(); err != nil {
				result.Status = "pending"
				row.Status = "pending"
				if j > 0 {
					row.Status = "partial"
				}
				return err
			}
			if err := t.remove(ctx, result); err != nil {
				result.Status = "failed"
				if result.RemovedEntries > 0 {
					result.Status = "partial"
				}
				row.Status = result.Status
				if j > 0 {
					row.Status = "partial"
				}
				result.Error = err.Error()
				return fmt.Errorf("%s %q: %w", a.ID, t.path, err)
			}
			result.Status = "removed"
			if a.PruneEmptyUpTo != "" {
				pruneEmptyParents(t.path, a.PruneEmptyUpTo, used, result)
			}
		}
		row.Status = "removed"
		r.CompletedEstimate += a.EstimatedBytes
		r.CleanedCount++
	}
	return nil
}

func (r *Receipt) checkUsage(ctx context.Context, check usageCheck) (probe.Usage, error) {
	used, err := check(ctx)
	if err != nil || used == nil {
		return nil, fmt.Errorf("%s: %v", i18n.T("Cannot verify open files", "无法核实文件占用"), err)
	}
	for i := range r.Actions {
		a := &r.Actions[i]
		for j := range a.Results {
			res := &a.Results[j]
			if res.Status == "pending" && used.Busy(res.Path) {
				a.Status = "blocked"
				res.Status = "blocked"
				res.Error = i18n.T("File in use", "文件正在使用")
				return nil, fmt.Errorf("%s: %q", res.Error, res.Path)
			}
		}
	}
	return used, nil
}
