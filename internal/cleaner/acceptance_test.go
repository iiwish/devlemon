package cleaner

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"devlemon/internal/config"
	"devlemon/internal/i18n"
	"devlemon/internal/model"
	"devlemon/internal/probe"
)

func mixedWorkspace(t *testing.T) (*Plan, string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	build := filepath.Join(home, "DevLemon QA", ".build")
	cache := filepath.Join(build, "QA.noindex", "ModuleCache.noindex")
	modelPath := filepath.Join(build, "models", "keep.onnx")
	mkfileT(t, modelPath)
	mkfileT(t, filepath.Join(cache, "example.pcm"))
	if err := os.WriteFile(filepath.Join(cache, "example.pcm"), bytes.Repeat([]byte("cache!"), 2<<20), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.AddWorkspacePath(home)
	group, err := probe.NewWorkspaceProbe().Scan(t.Context(), cfg)
	if err != nil || len(group.Items) != 2 {
		t.Fatalf("unexpected scan: %+v, %v", group, err)
	}
	var selected []*model.Item
	for _, item := range group.Items {
		switch item.Path {
		case build:
			if _, err := Prepare(t.Context(), []*model.Item{item}); !item.IsProtected || err == nil {
				t.Fatal("mixed parent must be protected")
			}
		case cache:
			selected = append(selected, item)
		default:
			t.Fatal(item.Path)
		}
	}
	p, err := Prepare(t.Context(), selected)
	if err != nil || len(p.Actions) != 1 || len(p.Actions[0].Paths) != 1 || p.Actions[0].Paths[0] != cache || p.Actions[0].PruneEmptyUpTo != "" {
		t.Fatalf("unexpected plan: %+v, %v", p, err)
	}
	return p, cache, modelPath
}

func checkMixedResult(t *testing.T, p *Plan, r *Receipt, err error, cache, keep string) {
	t.Helper()
	if err != nil || r == nil || r.Status != "completed" || exists(cache) {
		t.Fatalf("cleanup: %+v, %v", r, err)
	}
	data, err := os.ReadFile(keep)
	if err != nil || string(data) != "x" {
		t.Fatal("protected data changed")
	}
	saved, err := ReadReceipt(r.ID)
	if err != nil || saved.PlanID != p.ID || saved.CleanedCount != 1 || saved.Actions[0].Results[0].Path != cache || saved.Actions[0].Results[0].Status != "removed" {
		t.Fatalf("receipt: %+v, %v", saved, err)
	}
}

func TestMixedWorkspaceCleanup(t *testing.T) {
	p, cache, keep := mixedWorkspace(t)
	r, err := p.execute(t.Context(), approveFixture, idleFixture)
	checkMixedResult(t, p, r, err, cache, keep)
}

func TestNativeApproval(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("DEVLEMON_TEST_DIALOGS") != "1" {
		t.Skip("interactive macOS test: cancel first, approve second")
	}
	p, cache, keep := mixedWorkspace(t)
	dir, err := receiptDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Log("1/2: Cancel")
	r, err := p.Execute(t.Context())
	if err == nil || err.Error() != i18n.T("Cleanup not authorized", "清理未获授权") || r != nil || !exists(filepath.Join(cache, "example.pcm")) || !exists(keep) || exists(dir) {
		t.Fatalf("cancellation: %+v, %v", r, err)
	}
	t.Logf("Cancelled (%v). 2/2: Delete permanently", err)
	r, err = p.Execute(t.Context())
	checkMixedResult(t, p, r, err, cache, keep)
}

func TestInterruptedCheckpoint(t *testing.T) {
	p, a, b := fixture(t)
	r, err := newReceipt(p)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate process exit without the final save. Even if both removals
	// happened, only the first is known to have finished on disk.
	if err := p.run(t.Context(), idleFixture, r); err != nil {
		t.Fatal(err)
	}
	saved, err := ReadReceipt(r.ID)
	if err != nil || saved.Status != "in_progress" || saved.Finished != nil || saved.CleanedCount != 0 || saved.CompletedEstimate != 0 || exists(a) || exists(b) {
		t.Fatalf("unexpected checkpoint: %+v, %v", saved, err)
	}
	results := saved.Actions[0].Results
	if results[0].Status != "removed" || results[1].Status != "deleting" {
		t.Fatal(results)
	}
}
