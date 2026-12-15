package main

import (
	"testing"

	"devlemon/internal/model"
)

func TestExplicitIDsCannotExpandSelection(t *testing.T) {
	cache := &model.Item{ID: "cache", Risk: model.RiskSafe, Category: model.CategorySystemCache}
	deps := &model.Item{ID: "deps", Risk: model.RiskRebuildable, Category: model.CategoryWorkspaceBuild}
	busy := &model.Item{ID: "busy", Running: true}
	protected := &model.Item{ID: "protected", IsProtected: true}
	report := &model.ScanReport{Groups: []*model.Group{{Items: []*model.Item{cache, deps, busy, protected}}}}
	for _, bad := range []string{"cache,", "cache,missing", "cache,cache", "cache,busy", "protected", "cache,deps"} {
		if _, err := selectItems(report, bad, true); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	got, err := selectItems(report, "deps", false)
	if err != nil || len(got) != 1 || got[0] != deps {
		t.Fatal(got, err)
	}
	got, err = selectItems(report, "", true)
	if err != nil || len(got) != 1 || got[0] != cache {
		t.Fatal(got, err)
	}
	report.Groups[0].Items = append(report.Groups[0].Items, deps)
	if _, err := selectItems(report, "deps", false); err == nil {
		t.Fatal("ambiguous item ID")
	}
}
