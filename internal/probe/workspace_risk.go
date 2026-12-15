package probe

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"devlemon/internal/i18n"
)

// WorkspaceRisk is also run before deletion. Use the index, not git status:
// ignored build folders can still contain tracked files.
func WorkspaceRisk(ctx context.Context, path string) string {
	unknown := i18n.T("Cannot verify project contents or Git index", "无法核实项目内容或 Git 索引")
	if !filepath.IsAbs(path) {
		return unknown
	}
	for dir := filepath.Dir(path); dir != "/"; dir = filepath.Dir(dir) {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return unknown
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return unknown
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/git", "--no-optional-locks", "--literal-pathspecs", "-c", "core.fsmonitor=false", "-C", dir, "ls-files", "--cached", "-z", "--", rel)
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		out, err := cmd.Output()
		if err != nil {
			return unknown
		}
		if len(out) > 0 {
			return i18n.T("Contains Git-tracked files", "包含 Git 已跟踪文件")
		}
		break
	}
	var reason string
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := strings.ToLower(d.Name())
		if name == "build.db" && filepath.Base(filepath.Dir(p)) == "XCBuildData" {
			return nil
		}
		switch name {
		case ".git", ".hg", ".svn", ".env", "production-meetings", "recordings", "backups", "evidence", "datasets", "checkpoints", "testflight", "archives", "private-data":
			reason = i18n.T("Project metadata or user data found", "包含项目元数据或用户数据")
		}
		if strings.HasPrefix(name, ".env.") || strings.HasSuffix(name, ".xcarchive") {
			reason = i18n.T("Configuration or release archive", "含配置或发布归档")
		}
		switch filepath.Ext(name) {
		case ".safetensors", ".gguf", ".onnx", ".ckpt", ".pth", ".pt", ".mlmodel", ".mlmodelc", ".mlpackage", ".tflite",
			".sqlite", ".sqlite3", ".db", ".sql", ".dump", ".pem", ".p12", ".key", ".ipa", ".dmg", ".wav", ".m4a", ".mov", ".mp4", ".xcresult",
			".aab", ".apk", ".flac", ".mp3", ".parquet", ".bak", ".zip", ".7z", ".tar", ".tgz", ".keystore":
			reason = i18n.T("Model, database, recording, credential or release artifact", "含模型、数据库、录音、凭据或发布产物")
		case ".bin":
			if strings.Contains(name, "model") || strings.Contains(name, "weight") {
				reason = i18n.T("Possible model weights", "可能包含模型权重")
			}
		}
		if reason != "" {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return unknown
	}
	return reason
}
