package probe

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"devlemon/internal/config"
)

func TestInspectNodeModules(t *testing.T) {
	tempDir := t.TempDir()

	// 1. pnpm 项目 (.modules.yaml)
	pnpmProj := filepath.Join(tempDir, "pnpm_app")
	pnpmNM := filepath.Join(pnpmProj, "node_modules")
	if err := os.MkdirAll(filepath.Join(pnpmNM, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pnpmNM, ".modules.yaml"), []byte("packageManager: pnpm"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 在 .cache 中写入 2MB 假缓存
	cacheFile := filepath.Join(pnpmNM, ".cache", "test.cache")
	if err := os.WriteFile(cacheFile, make([]byte, 2*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	info := inspectNodeModules(pnpmNM, 100*1024*1024)
	if info.pkgManager != "pnpm" {
		t.Errorf("expected pkgManager pnpm, got %s", info.pkgManager)
	}
	if !info.isShared {
		t.Errorf("expected isShared true for pnpm, got false")
	}
	if info.reclaimableBytes < 2*1024*1024 || info.reclaimableBytes >= 100*1024*1024 {
		t.Errorf("expected reclaimableBytes around 2MB, got %d", info.reclaimableBytes)
	}

	// 2. pnpm 项目 (无 .modules.yaml，但在根目录有 pnpm-lock.yaml)
	pnpmProj2 := filepath.Join(tempDir, "pnpm_app2")
	pnpmNM2 := filepath.Join(pnpmProj2, "node_modules")
	if err := os.MkdirAll(pnpmNM2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pnpmProj2, "pnpm-lock.yaml"), []byte("lockfileVersion: '9.0'"), 0o644); err != nil {
		t.Fatal(err)
	}
	info2 := inspectNodeModules(pnpmNM2, 50*1024*1024)
	if info2.pkgManager != "pnpm" || !info2.isShared {
		t.Errorf("expected pnpm shared for pnpm-lock.yaml, got %+v", info2)
	}

	// 3. Yarn 项目 (yarn.lock)
	yarnProj := filepath.Join(tempDir, "yarn_app")
	yarnNM := filepath.Join(yarnProj, "node_modules")
	if err := os.MkdirAll(yarnNM, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarnProj, "yarn.lock"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	infoYarn := inspectNodeModules(yarnNM, 60*1024*1024)
	if infoYarn.pkgManager != "yarn" || infoYarn.isShared {
		t.Errorf("expected yarn exclusive, got %+v", infoYarn)
	}
	if infoYarn.reclaimableBytes != 60*1024*1024 {
		t.Errorf("expected full nominal size reclaimable for yarn, got %d", infoYarn.reclaimableBytes)
	}

	// 4. npm 项目 (package-lock.json)
	npmProj := filepath.Join(tempDir, "npm_app")
	npmNM := filepath.Join(npmProj, "node_modules")
	if err := os.MkdirAll(npmNM, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(npmProj, "package-lock.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	infoNpm := inspectNodeModules(npmNM, 80*1024*1024)
	if infoNpm.pkgManager != "npm" || infoNpm.isShared {
		t.Errorf("expected npm exclusive, got %+v", infoNpm)
	}
	if infoNpm.reclaimableBytes != 80*1024*1024 {
		t.Errorf("expected full nominal size reclaimable for npm, got %d", infoNpm.reclaimableBytes)
	}
}

func TestWorkspaceProbeScanSortingAndReclaimable(t *testing.T) {
	tempDir := t.TempDir()

	// 创建一个 pnpm 项目和一个 npm 项目
	pnpmProj := filepath.Join(tempDir, "my_pnpm")
	pnpmNM := filepath.Join(pnpmProj, "node_modules")
	_ = os.MkdirAll(pnpmNM, 0o755)
	_ = os.WriteFile(filepath.Join(pnpmNM, ".modules.yaml"), []byte("packageManager: pnpm"), 0o644)
	// 写入大文件超过 100MB 阈值
	_ = os.WriteFile(filepath.Join(pnpmNM, "big.bin"), make([]byte, 105*1024*1024), 0o644)

	npmProj := filepath.Join(tempDir, "my_npm")
	npmNM := filepath.Join(npmProj, "node_modules")
	_ = os.MkdirAll(npmNM, 0o755)
	_ = os.WriteFile(filepath.Join(npmProj, "package-lock.json"), []byte("{}"), 0o644)
	_ = os.WriteFile(filepath.Join(npmNM, "big.bin"), make([]byte, 105*1024*1024), 0o644)

	// 创建一个 build 产物目录
	buildProj := filepath.Join(tempDir, "my_build")
	buildDir := filepath.Join(buildProj, ".build")
	_ = os.MkdirAll(buildDir, 0o755)
	_ = os.WriteFile(filepath.Join(buildDir, "big.bin"), make([]byte, 105*1024*1024), 0o644)

	cfg := &config.Config{
		WorkspacePaths: []string{tempDir},
		TargetDirNames: []string{".build", "node_modules"},
		MaxDepth:       4,
		DormancyDays:   30,
	}

	probe := NewWorkspaceProbe()
	group, err := probe.Scan(context.Background(), cfg)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}

	if len(group.Items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(group.Items))
	}

	// 验证排序：
	// 1. .build 在最前面
	// 2. npm (独占存储) 在第二
	// 3. pnpm (共享存储) 在第三
	if !strings.HasSuffix(group.Items[0].Title, "my_build / .build") {
		t.Errorf("item[0] should be build artifact, got %s", group.Items[0].Title)
	}
	if !strings.HasSuffix(group.Items[1].Title, "my_npm / node_modules") {
		t.Errorf("item[1] should be npm exclusive node_modules, got %s", group.Items[1].Title)
	}
	if !strings.HasSuffix(group.Items[2].Title, "my_pnpm / node_modules") {
		t.Errorf("item[2] should be pnpm shared node_modules, got %s", group.Items[2].Title)
	}

	// 验证 pnpm 的属性
	pnpmItem := group.Items[2]
	if !pnpmItem.IsSharedStorage {
		t.Errorf("pnpm item should have IsSharedStorage true")
	}
	if pnpmItem.PackageManager != "pnpm" {
		t.Errorf("pnpm item should have PackageManager pnpm")
	}
	if pnpmItem.ReclaimableBytes >= pnpmItem.SizeBytes {
		t.Errorf("pnpm item reclaimable (%d) should be much less than nominal size (%d)", pnpmItem.ReclaimableBytes, pnpmItem.SizeBytes)
	}

	// 验证 TotalReclaimableBytes 远小于 TotalSizeBytes
	if group.TotalReclaimableBytes >= group.TotalSizeBytes {
		t.Errorf("group TotalReclaimableBytes (%d) should be less than TotalSizeBytes (%d)", group.TotalReclaimableBytes, group.TotalSizeBytes)
	}
}
