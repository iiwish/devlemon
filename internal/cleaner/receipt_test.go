package cleaner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"devlemon/internal/model"
	"devlemon/internal/probe"
)

func TestReceiptRoundTrip(t *testing.T) {
	p, a, b := fixture(t)
	dir, _ := receiptDir()
	if exists(dir) {
		t.Fatal("preview persisted data")
	}
	if r, err := p.execute(t.Context(), func(context.Context, *Plan) error { return errors.New("cancelled") }, idleFixture); err == nil || r != nil || exists(dir) {
		t.Fatal("cancelled plan created a receipt")
	}
	r, err := p.execute(t.Context(), approveFixture, idleFixture)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "completed" || r.CleanedCount != 1 || r.PlanID != p.ID || len(r.Volumes) != 1 || r.Volumes[0].Before == nil || r.Volumes[0].After == nil {
		t.Fatalf("%+v", r)
	}
	v := r.Volumes[0]
	if v.Net == nil || *v.Net != *v.After-*v.Before {
		t.Fatal("not the observed delta")
	}
	for _, id := range []string{"", r.ID} {
		saved, err := ReadReceipt(id)
		if err != nil {
			t.Fatal(err)
		}
		if saved.ID != r.ID || saved.Finished == nil || len(saved.Actions) != 1 || len(saved.Actions[0].Results) != 2 {
			t.Fatal(saved)
		}
		for i, path := range []string{a, b} {
			entry := saved.Actions[0].Results[i]
			if entry.Path != path || entry.Status != "removed" || entry.RemovedEntries != 2 {
				t.Fatal(entry)
			}
		}
	}
	for _, path := range []string{dir, r.Path} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm()&0077 != 0 {
			t.Fatal("unsafe permissions", path)
		}
	}
	if _, err := ReadReceipt("../" + r.ID); err == nil {
		t.Fatal("traversal")
	}
}

func TestPartialReceipt(t *testing.T) {
	p, a, b := fixture(t)
	r, err := p.execute(t.Context(), approveFixture, func(context.Context) (probe.Usage, error) {
		// A target is replaced after preflight, before its turn.
		if err := os.Rename(b, b+"-old"); err != nil {
			t.Fatal(err)
		}
		mkfileT(t, filepath.Join(b, "keep"))
		return probe.Usage{}, nil
	})
	if err == nil || r.Status != "partial" || exists(a) || !exists(filepath.Join(b, "keep")) || r.CompletedEstimate != 0 || r.CleanedCount != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	saved, err := ReadReceipt(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	results := saved.Actions[0].Results
	if results[0].Status != "removed" || results[1].Status != "failed" || results[1].Error == "" || len(saved.Errors) == 0 {
		t.Fatal(results)
	}
}

func TestUnavailableJournalBlocksWrites(t *testing.T) {
	p, a, b := fixture(t)
	mkfileT(t, filepath.Join(os.Getenv("HOME"), ".local"))
	r, err := p.execute(t.Context(), approveFixture, idleFixture)
	if err == nil || r.Path != "" || !exists(a) || !exists(b) {
		t.Fatal("cleanup without a durable journal")
	}
}

func TestSharedBlocksAndSparseFile(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	if err := os.WriteFile(a, make([]byte, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	item := func(path string) *model.Item {
		return &model.Item{ID: filepath.Base(path), CleanType: model.CleanTypeRemovePath, CleanPath: path, SizeBytes: 1 << 20}
	}
	single, err := Prepare(t.Context(), []*model.Item{item(a)})
	if err != nil || single.EstimatedBytes != 0 {
		t.Fatal(single, err)
	}
	pair, err := Prepare(t.Context(), []*model.Item{item(b), item(a)})
	if err != nil || pair.LogicalBytes != 1<<20 || pair.AllocatedBytes != single.AllocatedBytes || pair.EstimatedBytes != min(pair.AllocatedBytes, 1<<20) {
		t.Fatal(pair, err)
	}
	if err := os.Truncate(a, 128<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	sparse := item(a)
	sparse.SizeBytes = 128 << 20
	p, err := Prepare(t.Context(), []*model.Item{sparse})
	if err != nil || p.EstimatedBytes > p.AllocatedBytes || p.LogicalBytes != 128<<20 {
		t.Fatal(p, err)
	}
}

func TestSignedVolumeDeltas(t *testing.T) {
	before, after := int64(200), int64(80)
	v := Volume{Before: &before}
	v.finish(&after)
	if *v.Net != -120 || !strings.HasPrefix(v.Change(), "-") {
		t.Fatal(v)
	}
	missing := Volume{}
	missing.finish(&after)
	if missing.Net != nil {
		t.Fatal("missing sample counted as zero")
	}
}

func TestRecoveryIsAdvisory(t *testing.T) {
	dir := t.TempDir()
	mkfileT(t, filepath.Join(dir, "package-lock.json"))
	it := &model.Item{Category: model.CategoryWorkspaceBuild, CleanPath: filepath.Join(dir, "node_modules"), PackageManager: "npm", Risk: model.RiskRebuildable}
	if got := recoveryFor(it); got.Directory != dir || got.Suggestion != "npm ci" {
		t.Fatal(got)
	}
	it.PackageManager = "untrusted && run"
	if got := recoveryFor(it); got.Suggestion != "" {
		t.Fatal(got)
	}
	it.PackageManager = "pnpm"
	it.Risk = model.RiskCaution
	if got := recoveryFor(it); got.Suggestion != "" || got.Note == "" {
		t.Fatal(got)
	}
}
