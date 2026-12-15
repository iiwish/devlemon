package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"devlemon/internal/model"
	"devlemon/internal/probe"
)

func TestValidateRemovePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}

	bad := []string{
		"",
		"relative/path",
		"/",
		"/Users",
		"/var/folders",
		home,
		filepath.Dir(home),
		home + "/",
	}
	for _, p := range bad {
		if err := validateRemovePath(p); err == nil {
			t.Errorf("validateRemovePath(%q) should be rejected", p)
		}
	}

	good := []string{
		filepath.Join(home, "Library", "Caches", "SomeApp"),
		filepath.Join(home, "Library", "Application Support", "Claude", "GPUCache"),
	}
	for _, p := range good {
		if err := validateRemovePath(p); err != nil {
			t.Errorf("validateRemovePath(%q) unexpected error: %v", p, err)
		}
	}
}

func mkfileT(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestPruneEmptyParentsAfterClean(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sdk := filepath.Join(t.TempDir(), "sdk")
	base := filepath.Join(sdk, "system-images")
	img := filepath.Join(base, "android-36", "google_apis", "arm64-v8a")
	mkfileT(t, filepath.Join(img, "system.img"))
	// 另一个镜像：android-34 不应受影响
	other := filepath.Join(base, "android-34", "google_apis", "arm64-v8a", "system.img")
	mkfileT(t, other)
	// 访达留下的 .DS_Store 不阻止清理
	mkfileT(t, filepath.Join(base, "android-36", ".DS_Store"))

	item := &model.Item{ID: "img", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{img}, PruneEmptyUpTo: base}
	if err := cleanFixture(item, false); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(base, "android-36")) {
		t.Error("empty android-36 / google_apis should be removed")
	}
	if !exists(base) || !exists(other) {
		t.Error("boundary and sibling images must be kept")
	}

	// 只剩最后一个镜像时，system-images 变空也必须保留
	last := filepath.Join(base, "android-34", "google_apis", "arm64-v8a")
	item = &model.Item{ID: "last", CleanType: model.CleanTypeRemovePath, CleanPath: last, PruneEmptyUpTo: base}
	if err := cleanFixture(item, false); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(base, "android-34")) || !exists(base) {
		t.Error("parents up to (but excluding) the boundary should be pruned")
	}
}

func TestPruneEmptyParentsStopsSafely(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	base := filepath.Join(root, "base")
	target := filepath.Join(base, "a", "b", "c")
	mkfileT(t, filepath.Join(target, "f"))
	mkfileT(t, filepath.Join(base, "a", "keep.txt")) // a 非空：只删到 b 为止

	item := &model.Item{ID: "x", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{target}, PruneEmptyUpTo: base}
	if err := cleanFixture(item, false); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(base, "a", "b")) {
		t.Error("empty b should be removed")
	}
	if !exists(filepath.Join(base, "a", "keep.txt")) {
		t.Error("non-empty parent must stop pruning")
	}

	// 边界不是被删路径的上级：不做任何处理
	outside := filepath.Join(root, "other", "x", "y")
	mkfileT(t, filepath.Join(outside, "f"))
	item = &model.Item{ID: "y", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{outside}, PruneEmptyUpTo: base}
	if err := cleanFixture(item, false); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(root, "other", "x")) {
		t.Error("unrelated boundary must not prune anything")
	}

	// 未设置边界：保持原行为
	plain := filepath.Join(base, "p", "q")
	mkfileT(t, filepath.Join(plain, "f"))
	item = &model.Item{ID: "z", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{plain}}
	if err := cleanFixture(item, false); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(base, "p")) {
		t.Error("without a boundary no parent may be removed")
	}

	// 预演模式不删除任何东西
	dry := filepath.Join(base, "d", "e")
	mkfileT(t, filepath.Join(dry, "f"))
	item = &model.Item{ID: "d", CleanType: model.CleanTypeRemovePaths, CleanPaths: []string{dry}, PruneEmptyUpTo: base}
	if err := cleanFixture(item, true); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(dry, "f")) {
		t.Error("dry run must not delete")
	}
}

func approveFixture(context.Context, *Plan) error      { return nil }
func idleFixture(context.Context) (probe.Usage, error) { return probe.Usage{}, nil }

func cleanFixture(item *model.Item, dry bool) error {
	ctx := context.Background()
	p, err := Prepare(ctx, []*model.Item{item})
	if err != nil || dry {
		return err
	}
	_, err = p.execute(ctx, approveFixture, idleFixture)
	return err
}
