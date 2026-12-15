package cleaner

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"devlemon/internal/i18n"
	"devlemon/internal/model"
)

type Recovery struct {
	Note       string `json:"note"`
	Directory  string `json:"directory,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Suggestions are display-only constants. Do not interpolate paths, package
// names, command lines or contents of files from the scanned project.
func recoveryFor(it *model.Item) Recovery {
	manual := Recovery{Note: i18n.T("No automatic restore. Use an independent backup if needed.", "无法自动恢复，如需找回请使用独立备份。")}
	if it.Risk == model.RiskCaution {
		return manual
	}
	if it.Category == model.CategoryWorkspaceBuild {
		dir := filepath.Dir(it.CleanPath)
		note := i18n.T("Rebuild from a trusted checkout. Generated output may differ.", "仅在可信项目中重新构建，产物可能与原文件不同。")
		if filepath.Base(it.CleanPath) == "node_modules" {
			switch it.PackageManager {
			case "pnpm":
				return Recovery{note, dir, "pnpm install --frozen-lockfile"}
			case "npm":
				if _, err := os.Stat(filepath.Join(dir, "package-lock.json")); err == nil {
					return Recovery{note, dir, "npm ci"}
				}
			case "yarn":
				return Recovery{note, dir, "yarn install"}
			case "bun":
				return Recovery{note, dir, "bun install --frozen-lockfile"}
			}
		}
		if filepath.Base(dir) == "target" {
			project := filepath.Dir(dir)
			if _, err := os.Stat(filepath.Join(project, "Cargo.toml")); err == nil {
				switch filepath.Base(it.CleanPath) {
				case "release":
					return Recovery{note, project, "cargo build --release"}
				case "debug":
					return Recovery{note, project, "cargo build"}
				}
			}
		}
		return Recovery{Note: note}
	}
	switch it.ID {
	case "go_build_cache", "npx_cache", "npm_cache", "pnpm_cache":
		return Recovery{Note: i18n.T("The tool can repopulate this cache on next use. Downloads may be required.", "下次使用工具时可重新生成缓存，可能需要联网下载。")}
	case "playwright_browsers":
		return Recovery{Note: i18n.T("Reinstall browsers with the project's Playwright version.", "使用项目对应版本的 Playwright 重新安装浏览器。")}
	}
	return manual
}

type PathResult struct {
	Path           string   `json:"path"`
	Status         string   `json:"status"`
	RemovedEntries int      `json:"removed_entries"`
	Pruned         []string `json:"pruned,omitempty"`
	Error          string   `json:"error,omitempty"`
}

type ActionResult struct {
	Action
	Status  string       `json:"status"`
	Results []PathResult `json:"results"`
}

type Receipt struct {
	Space
	ID                string         `json:"receipt_id"`
	Path              string         `json:"receipt_path"`
	PlanID            string         `json:"plan_id"`
	Started           time.Time      `json:"started_at"`
	Finished          *time.Time     `json:"finished_at,omitempty"`
	Status            string         `json:"status"`
	EstimatedBytes    int64          `json:"estimated_bytes"`
	CompletedEstimate int64          `json:"completed_estimate_bytes"`
	CleanedCount      int            `json:"cleaned_count"`
	Volumes           []Volume       `json:"volumes"`
	Actions           []ActionResult `json:"actions"`
	Errors            []string       `json:"errors"`
}

func receiptDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("invalid home directory")
	}
	return filepath.Join(home, ".local", "state", "devlemon", "receipts"), nil
}

func newReceipt(p *Plan) (*Receipt, error) {
	dir, err := receiptDir()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := now.Format("20060102T150405.000000000Z") + "-" + strings.ToLower(rand.Text())
	r := &Receipt{
		Space: p.Space, ID: id, PlanID: p.ID, Started: now, Status: "in_progress",
		EstimatedBytes: p.EstimatedBytes, Errors: []string{}, Volumes: []Volume{},
		Path: filepath.Join(dir, id+".json"),
	}
	for _, a := range p.Actions {
		row := ActionResult{Action: a, Status: "pending"}
		for _, path := range a.Paths {
			if path == dir || strings.HasPrefix(dir, path+"/") || strings.HasPrefix(path, dir+"/") {
				return nil, fmt.Errorf("receipt storage overlaps cleanup")
			}
			row.Results = append(row.Results, PathResult{Path: path, Status: "pending"})
		}
		r.Actions = append(r.Actions, row)
	}
	return r, nil
}

func (r *Receipt) save() error {
	dir := filepath.Dir(r.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := canonical(dir); err != nil {
		return err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("receipt directory must be private: %q", dir)
	}
	// A crash leaves either the previous checkpoint or the complete new one.
	f, err := os.CreateTemp(dir, ".checkpoint-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(r)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), r.Path)
}

var idPattern = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{9}Z-[a-z2-7]{26}$`)

func ReadReceipt(id string) (*Receipt, error) {
	dir, err := receiptDir()
	if err != nil {
		return nil, err
	}
	if err := canonical(dir); err != nil {
		return nil, err
	}
	if id == "" {
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".json") {
				name := strings.TrimSuffix(f.Name(), ".json")
				if idPattern.MatchString(name) {
					id = name
				}
			}
		}
	}
	if !idPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid or missing receipt ID")
	}
	path := filepath.Join(dir, id+".json")
	if err := canonical(path); err != nil {
		return nil, err
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid receipt file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r Receipt
	if err = json.NewDecoder(io.LimitReader(f, 64<<20)).Decode(&r); err != nil {
		return nil, err
	}
	if r.ID != id || r.Path != path {
		return nil, fmt.Errorf("receipt identity mismatch")
	}
	return &r, nil
}

func (r *Receipt) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, i18n.T("%s: %d complete; estimated for completed items: %s\n", "%s：已完成 %d 项，完成项估算 %s\n"), r.Status, r.CleanedCount, model.FormatBytes(r.CompletedEstimate))
	for _, v := range r.Volumes {
		fmt.Fprintf(&b, i18n.T("Volume %d · net available change: %s\n", "卷 %d · 可用空间净变化：%s\n"), v.Device, v.Change())
	}
	fmt.Fprintf(&b, i18n.T("Receipt: %q\n", "清理收据：%q\n"), r.Path)
	return b.String()
}

func (r *Receipt) Details() string {
	var b strings.Builder
	b.WriteString(r.Summary())
	for _, a := range r.Actions {
		fmt.Fprintf(&b, "[%s] %q\n", a.Status, a.Title)
		for _, p := range a.Results {
			fmt.Fprintf(&b, "  %s %q (%d)\n", p.Status, p.Path, p.RemovedEntries)
			for _, d := range p.Pruned {
				fmt.Fprintf(&b, "  pruned %q\n", d)
			}
		}
		if a.Status == "removed" || a.Status == "partial" {
			fmt.Fprintf(&b, "  %s\n", a.Recovery.Note)
			if a.Recovery.Suggestion != "" {
				fmt.Fprintf(&b, "  %q: %q\n", a.Recovery.Directory, a.Recovery.Suggestion)
			}
		}
	}
	for _, msg := range r.Errors {
		fmt.Fprintf(&b, "  %q\n", msg)
	}
	return b.String()
}
