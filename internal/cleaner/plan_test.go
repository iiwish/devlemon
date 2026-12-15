package cleaner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"devlemon/internal/model"
	"devlemon/internal/probe"
)

func fixture(t *testing.T) (*Plan, string, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	a, b := filepath.Join(root, "cache"), filepath.Join(root, "deps")
	mkfileT(t, filepath.Join(a, "part"))
	mkfileT(t, filepath.Join(b, "lib"))
	p, err := Prepare(t.Context(), []*model.Item{{ID: "pair", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{b, a}, SizeBytes: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Review(), a) || !strings.Contains(p.Review(), b) {
		t.Fatal(p.Review())
	}
	return p, a, b
}

func TestPlanRejectsEntireBatch(t *testing.T) {
	for _, mode := range []string{"denied", "tampered", "expired", "missing", "added", "replaced", "link", "busy", "unknown", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			p, a, b := fixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			check := idleFixture
			ask := func(_ context.Context, p *Plan) error {
				switch mode {
				case "denied":
					return errors.New("cancel")
				case "tampered":
					p.Actions[0].Paths[0] = t.TempDir()
				case "expired":
					p.created = time.Now().Add(-time.Hour)
				case "missing":
					return os.Remove(filepath.Join(b, "lib"))
				case "added":
					mkfileT(t, filepath.Join(b, "models", "file.onnx"))
				case "replaced":
					if err := os.Rename(filepath.Join(b, "lib"), b+".bak"); err != nil {
						t.Fatal(err)
					}
					mkfileT(t, filepath.Join(b, "lib"))
				case "link":
					if err := os.Rename(b, b+".bak"); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(b+".bak", b); err != nil {
						t.Fatal(err)
					}
				case "cancelled":
					cancel()
				}
				return nil
			}
			if mode == "busy" {
				check = func(context.Context) (probe.Usage, error) {
					used := probe.Usage{}
					used.Record(filepath.Join(b, "lib"))
					return used, nil
				}
			}
			if mode == "unknown" {
				check = func(context.Context) (probe.Usage, error) { return nil, errors.New("denied") }
			}
			r, err := p.execute(ctx, ask, check)
			count := 0
			if r != nil {
				count = r.CleanedCount
			}
			if mode == "busy" && (r == nil || r.Actions[0].Results[1].Status != "blocked") {
				t.Fatal("missing busy target in receipt")
			}
			if err == nil || count != 0 || !exists(filepath.Join(a, "part")) {
				t.Fatalf("count=%d error=%v", count, err)
			}
		})
	}
}

func TestPlanDeletesOnlyListedTargets(t *testing.T) {
	p, a, b := fixture(t)
	other := a + ".keep"
	mkfileT(t, other)
	r, err := p.execute(t.Context(), approveFixture, idleFixture)
	if err != nil || r.CompletedEstimate != p.EstimatedBytes || r.CleanedCount != 1 || exists(a) || exists(b) || !exists(other) {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err = p.execute(t.Context(), approveFixture, idleFixture); err == nil {
		t.Fatal("replayed removed files")
	}
}

func TestPlanRejectsInvalidSelection(t *testing.T) {
	_, a, b := fixture(t)
	link := a + ".link"
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	for _, it := range []*model.Item{
		{ID: "command", CleanType: model.CleanTypeCommand, CleanCommand: []string{"echo", "x"}},
		{ID: "running", CleanType: model.CleanTypeRemovePath, CleanPath: a, Running: true},
		{ID: "protected", CleanType: model.CleanTypeRemovePath, CleanPath: a, IsProtected: true},
		{ID: "link", CleanType: model.CleanTypeRemovePath, CleanPath: link},
		{ID: "traversal", CleanType: model.CleanTypeRemovePath, CleanPath: b + "/../cache"},
		{ID: "overlap", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{a, filepath.Join(a, "part")}},
	} {
		if _, err := Prepare(t.Context(), []*model.Item{it}); err == nil {
			t.Error(it.ID)
		}
	}
}

func TestPlanDoesNotEraseLateArrivals(t *testing.T) {
	p, a, _ := fixture(t)
	late := filepath.Join(a, "new")
	_, err := p.execute(t.Context(), approveFixture, func(context.Context) (probe.Usage, error) {
		mkfileT(t, late)
		return probe.Usage{}, nil
	})
	if err == nil || !exists(late) {
		t.Fatal("late file lost")
	}
}
