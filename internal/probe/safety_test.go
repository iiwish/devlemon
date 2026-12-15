package probe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"devlemon/internal/config"
	"devlemon/internal/model"
)

func largeFixture(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(110 << 20); err != nil {
		t.Fatal(err)
	}
}

func TestAgentContainersAndMixedOutputs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := filepath.Join(home, "Projects", "foo")
	claude := filepath.Join(repo, ".claude/worktrees/fix")
	codex := filepath.Join(home, ".codex/worktrees/ab12/foo")
	for _, dir := range []string{claude, codex} {
		largeFixture(t, filepath.Join(dir, ".build/ios-ui-derived-data/Build/Intermediates.noindex/module.o"))
		largeFixture(t, filepath.Join(dir, ".build/Mixed/meeting.wav"))
	}
	if err := exec.Command("/usr/bin/git", "init", "-q", repo).Run(); err != nil {
		t.Fatal(err)
	}
	largeFixture(t, filepath.Join(repo, ".git/objects/node_modules/package.dat"))
	largeFixture(t, filepath.Join(repo, ".local/cache/go-build/trim.txt"))
	largeFixture(t, filepath.Join(repo, ".build/Model.noindex/speech.onnx"))
	largeFixture(t, filepath.Join(repo, ".build/Local.noindex/Build/Products/Release/model.gguf"))
	largeFixture(t, filepath.Join(repo, ".build/Local.noindex/ModuleCache.noindex/mod.pcm"))
	if err := os.Symlink(repo, filepath.Join(repo, ".claude/worktrees/cycle")); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.DiscoverWorkspaces()
	cfg.AddWorkspacePath(repo)
	group, err := NewWorkspaceProbe().Scan(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	var count, blocked int
	for _, it := range group.Items {
		if ids[it.ID] || strings.Contains(it.Path, "/.git/") {
			t.Fatal(it)
		}
		ids[it.ID] = true
		if it.IsProtected {
			blocked++
			if it.CleanPath != "" || it.ReclaimableSize() != 0 || it.ProtectReason == "" {
				t.Fatal(it)
			}
		} else if strings.HasSuffix(it.Path, "Intermediates.noindex") {
			count++
			if it.Worktree != claude && it.Worktree != codex {
				t.Fatal(it)
			}
		} else if !strings.HasSuffix(it.Path, "/go-build") && !strings.HasSuffix(it.Path, "/ModuleCache.noindex") {
			t.Fatal(it)
		}
	}
	if count != 2 || blocked != 4 || group.TotalReclaimableBytes != 4*(110<<20) || group.TotalSizeBytes != 8*(110<<20) {
		for _, it := range group.Items {
			t.Logf("%+v", it)
		}
		t.Fatalf("count=%d protected=%d total=%d reclaimable=%d", count, blocked, group.TotalSizeBytes, group.TotalReclaimableBytes)
	}
}

func TestLinkedWorktreeAndTrackedFiles(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	wt := filepath.Join(base, "external", "wt")
	git := func(args ...string) {
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "HOME="+base)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	git("init", "-q", repo)
	git("-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-qm", "fixture")
	git("-C", repo, "worktree", "add", "--detach", wt, "HEAD")
	dir := filepath.Join(wt, "node_modules")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.js"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	git("-C", wt, "add", "-f", "node_modules/tracked.js")
	if WorkspaceRisk(t.Context(), dir) == "" {
		t.Error("tracked file not protected")
	}
	linked := linkedRoots(repo)
	real, _ := filepath.EvalSymlinks(wt)
	if !slices.Contains(linked, real) && !slices.Contains(linked, wt) {
		t.Fatalf("linked=%v", linked)
	}
}

func TestRuntimeReportProtection(t *testing.T) {
	used := Usage{}
	used.Record("/repo/build/Products/helper")
	used.Record("/npm/_npx/tool/index.js")
	if !used.Busy("/repo/build") || used.Busy("/repo/build2") || !used.Busy("/npm/_npx") {
		t.Fatal(used)
	}
	for _, unavailable := range []bool{false, true} {
		busy := &model.Item{CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{"/other", "/repo/build"}, SizeBytes: 9}
		free := &model.Item{CleanType: model.CleanTypeRemovePath, CleanPath: "/repo/build2", SizeBytes: 7}
		cmd := &model.Item{CleanType: model.CleanTypeCommand, SizeBytes: 20}
		g := &model.Group{Items: []*model.Item{busy, free, cmd}}
		report := &model.ScanReport{Groups: []*model.Group{g}}
		var err error
		if unavailable {
			err = errors.New("denied")
		}
		ProtectReport(report, used, err)
		if !busy.IsProtected || !busy.Running || !cmd.IsProtected || free.IsProtected != unavailable || report.TotalReclaimableBytes != free.ReclaimableSize() || g.TotalReclaimableBytes != report.TotalReclaimableBytes {
			t.Fatal(report)
		}
	}
}

func TestOpenFileIntegration(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "in-use 开发 ")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	usage, err := CurrentUsage(context.Background())
	if err != nil {
		t.Skipf("process table inaccessible: %v", err)
	}
	if !usage.Busy(f.Name()) || !usage.Busy(filepath.Dir(f.Name())) {
		t.Fatal("live file missed")
	}
}
