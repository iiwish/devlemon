package probe

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"devlemon/internal/config"
	"devlemon/internal/i18n"
)

// Agent containers are discovery roots, never removal targets. A linked
// checkout gets its own depth budget even when nested under an opaque ID.
func discoverBuilds(ctx context.Context, cfg *config.Config) []candidateDir {
	type root struct {
		path     string
		worktree bool
	}
	var queue []root
	queued := map[string]bool{}
	enqueue := func(path string, wt bool) {
		path, err := filepath.Abs(path)
		if err != nil || queued[usageKey(path)] {
			return
		}
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return
		}
		queued[usageKey(path)] = true
		queue = append(queue, root{path, wt})
	}
	addContainer := func(container string) {
		info, err := os.Lstat(container)
		if err != nil || !info.IsDir() {
			return
		}
		entries, _ := os.ReadDir(container)
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			path := filepath.Join(container, e.Name())
			if filepath.Base(filepath.Dir(container)) == ".codex" && !hasMarker(path, ".git", "package.json", "Cargo.toml", "Package.swift", ".build", "node_modules") {
				repos, _ := os.ReadDir(path)
				for _, repo := range repos {
					if repo.IsDir() && !strings.HasPrefix(repo.Name(), ".") {
						enqueue(filepath.Join(path, repo.Name()), true)
					}
				}
			} else {
				enqueue(path, true)
			}
		}
	}
	for _, ws := range cfg.WorkspacePaths {
		if isContainer(ws) {
			addContainer(ws)
		} else {
			enqueue(ws, false)
		}
	}
	seen := map[string]bool{}
	var out []candidateDir
	collect := func(path, rel string, r root) {
		key := usageKey(path)
		if seen[key] {
			return
		}
		seen[key] = true
		wt := ""
		if r.worktree {
			wt = r.path
		}
		out = append(out, buildCandidates(path, filepath.Dir(filepath.Join(filepath.Base(r.path), rel)), wt)...)
	}
	for len(queue) > 0 && ctx.Err() == nil {
		r := queue[0]
		queue = queue[1:]
		_ = filepath.WalkDir(r.path, func(path string, d os.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || !d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(r.path, path)
			depth := strings.Count(rel, "/") + 1
			if rel != "." {
				if isContainer(path) {
					addContainer(path)
					return filepath.SkipDir
				}
				if d.Name() == ".claude" || d.Name() == ".codex" {
					addContainer(filepath.Join(path, "worktrees"))
					return filepath.SkipDir
				}
				if d.Name() == ".local" && slices.Contains(cfg.TargetDirNames, "go-build") {
					cache := filepath.Join(path, "cache")
					if info, e := os.Lstat(cache); e == nil && info.IsDir() {
						collect(filepath.Join(cache, "go-build"), filepath.Join(rel, "cache", "go-build"), r)
					}
					return filepath.SkipDir
				}
				if strings.HasPrefix(d.Name(), ".") && d.Name() != ".build" && d.Name() != ".next" {
					return filepath.SkipDir
				}
				if depth > cfg.MaxDepth {
					return filepath.SkipDir
				}
				if slices.Contains(cfg.TargetDirNames, d.Name()) {
					collect(path, rel, r)
					return filepath.SkipDir
				}
			}
			if git, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
				if git.IsDir() {
					for _, linked := range linkedRoots(path) {
						enqueue(linked, true)
					}
				} else if git.Mode().IsRegular() && rel != "." && !r.worktree {
					enqueue(path, true)
					return filepath.SkipDir
				}
			}
			return nil
		})
	}
	return out
}

func isContainer(path string) bool {
	parent := filepath.Base(filepath.Dir(path))
	return filepath.Base(path) == ".worktrees" || (filepath.Base(path) == "worktrees" && (parent == ".claude" || parent == ".codex"))
}

// Read Git's reciprocal links without invoking project code. Stale entries
// and unverified paths in a copied .git directory are ignored.
func linkedRoots(repo string) []string {
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return nil
	}
	dir := filepath.Join(repo, ".git", "worktrees")
	entries, _ := os.ReadDir(dir)
	var roots []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		admin := filepath.Join(dir, e.Name())
		gitfile := readLinkFile(filepath.Join(admin, "gitdir"))
		if !filepath.IsAbs(gitfile) || filepath.Base(gitfile) != ".git" {
			continue
		}
		if readLinkFile(gitfile) == "gitdir: "+admin {
			roots = append(roots, filepath.Dir(gitfile))
		}
	}
	return roots
}

func readLinkFile(path string) string {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 8192 {
		return ""
	}
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func hasMarker(dir string, names ...string) bool {
	for _, name := range names {
		if fi, err := os.Lstat(filepath.Join(dir, name)); err == nil && fi.Mode()&os.ModeSymlink == 0 {
			return true
		}
	}
	return false
}

func buildCandidates(path, project, wt string) []candidateDir {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return nil
	}
	base := filepath.Base(path)
	parent := filepath.Dir(path)
	top := candidateDir{path: path, baseName: base, projectName: project, worktree: wt, modTime: info.ModTime()}
	var out []candidateDir
	// Split only known compiler layouts. Unknown siblings (models, exports,
	// tests, archives, etc.) stay in the protected remainder, not in a parent action.
	add := func(rel string) {
		p := filepath.Join(path, rel)
		fi, err := os.Lstat(p)
		if err != nil || !fi.IsDir() {
			return
		}
		if real, e := filepath.EvalSymlinks(p); e != nil || usageKey(real) != usageKey(p) {
			return
		}
		size := FastDirSize(p)
		if size <= 10<<20 {
			return
		}
		out = append(out, candidateDir{path: p, projectName: project, baseName: filepath.Join(base, rel), modTime: fi.ModTime(), worktree: wt, size: size})
		top.listed += size
	}
	xcode := func(prefix string) {
		dir := filepath.Join(path, prefix)
		if !hasMarker(dir, "Build", "ModuleCache.noindex", "Index.noindex", "SDKStatCaches.noindex") {
			return
		}
		for _, child := range []string{"Build/Intermediates.noindex", "Build/Products", "Index.noindex", "ModuleCache.noindex", "SDKStatCaches.noindex", "SDKExplicitPrecompiledModules"} {
			add(filepath.Join(prefix, child))
		}
	}
	verified := false
	switch base {
	case "node_modules":
		verified = hasMarker(parent, "package.json", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock") || hasMarker(path, ".modules.yaml", ".package-lock.json", ".pnpm")
	case ".next":
		verified = hasMarker(parent, "package.json") && hasMarker(path, "cache", "BUILD_ID", "server")
	case "go-build":
		verified = hasMarker(path, "README", "trim.txt") && filepath.Base(parent) == "cache" && filepath.Base(filepath.Dir(parent)) == ".local"
	case "target":
		if hasMarker(parent, "Cargo.toml") || hasMarker(path, ".rustc_info.json") {
			for _, child := range []string{"debug", "release"} {
				if hasMarker(filepath.Join(path, child), "deps", ".fingerprint", "incremental") {
					add(child)
				}
			}
		} else if hasMarker(parent, "pom.xml") {
			for _, child := range []string{"classes", "test-classes", "generated-sources"} {
				add(child)
			}
		}
	case "build", ".build", "DerivedData":
		xcode("")
		entries, _ := os.ReadDir(path)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasSuffix(name, ".noindex") || strings.HasSuffix(strings.ToLower(name), "derived-data") || strings.HasSuffix(name, "DerivedData") {
				xcode(name)
			}
			if base == ".build" && hasMarker(parent, "Package.swift") && (strings.HasPrefix(name, "arm64-") || strings.HasPrefix(name, "x86_64-") || strings.HasPrefix(name, "aarch64-")) {
				for _, mode := range []string{"debug", "release"} {
					add(filepath.Join(name, mode))
				}
			}
		}
		if base == "build" && hasMarker(parent, "build.gradle", "build.gradle.kts") {
			for _, child := range []string{"intermediates", "tmp", "generated", "kotlin", "classes"} {
				add(child)
			}
		}
	}
	if !verified {
		top.reason = i18n.T("Unverified or mixed contents; excludes separately listed build outputs", "包含未核实或混合内容；占用不含单列的编译产物")
	}
	return append(out, top)
}
