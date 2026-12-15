package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"devlemon/internal/analyze"
	"devlemon/internal/cleaner"
	"devlemon/internal/config"
	"devlemon/internal/engine"
	"devlemon/internal/i18n"
	"devlemon/internal/model"
	"devlemon/internal/reporter"
	"devlemon/internal/rules"
	"devlemon/internal/tui"
	"devlemon/internal/version"
)

func main() {
	// 如果不带参数直接运行 devlemon，或显式指定 tui / -i，默认启动全屏交互式 TUI
	if len(os.Args) == 1 || (len(os.Args) >= 2 && (os.Args[1] == "tui" || os.Args[1] == "-i")) {
		cfg := loadConfig()
		cfg.DiscoverWorkspaces()
		if err := tui.RunTUI(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", i18n.T("TUI error", "TUI 启动异常"), err)
			os.Exit(1)
		}
		return
	}

	subcommand := os.Args[1]

	switch subcommand {
	case "tui", "-i":
		cfg := loadConfig()
		cfg.DiscoverWorkspaces()
		_ = tui.RunTUI(cfg)
	case "scan":
		handleScan(os.Args[2:])
	case "plan", "clean":
		handleClean(os.Args[2:], subcommand == "plan")
	case "receipt":
		handleReceipt(os.Args[2:])
	case "analyze":
		handleAnalyze(os.Args[2:])
	case "rules":
		handleRules(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Printf("devlemon %s (%s/%s)\n", version.Version, runtime.GOOS, runtime.GOARCH)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Printf(i18n.T("Unknown command: %s\n", "未知指令: %s\n"), subcommand)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	if i18n.IsChinese() {
		fmt.Println(`🍋 DevLemon - 极简轻量级开发者智能磁盘清理工具

使用方式:
  devlemon <command> [options] 或 dl <command> [options]

指令列表:
  tui     启动全屏交互式终端仪表盘 (默认)
  scan    扫描当前系统的可清理缓存与构建产物
  plan    只读预览路径和计划指纹
  receipt 查看本地清理收据与恢复提示（--id 指定收据，默认最新）
  clean   按 --items 或 --safe 生成计划，确认后执行
  analyze 分析目录占用，按体积列出最大的子项 (默认主目录)
  rules   列出清理规则；rules check <文件> 校验规则文件
  version 查看版本信息

参数:
  --workspace <path>    添加自定义代码工作区路径（多个路径用逗号分隔）
  --json                输出标准 JSON 格式 (供后续 SwiftUI 原生界面或脚本调用)
  --safe                仅扫描系统维护组，清理仅含未受保护的低风险项
  --items <ids>         plan / clean 指定扫描结果 ID，逗号分隔
  --plan-id <sha256>    clean 复核预览指纹，仍需用户确认
  --dry-run             预演模式，仅模拟清理过程，不真正执行删除操作

示例:
  dl                      # 启动全屏交互 TUI
  dl scan                 # 快速扫描并输出报告
  dl analyze ~/Library    # 查看 ~/Library 下哪些目录最占空间
  dl scan --json          # 输出机器可读 JSON
  dl clean --safe         # 快速清理安全缓存
  dl clean --dry-run      # 模拟预演`)
	} else {
		fmt.Println(`🍋 DevLemon - Intelligent, Context-Aware Disk Cleanup Tool for Developers

Usage:
  devlemon <command> [options] or dl <command> [options]

Commands:
  tui     Launch interactive fullscreen terminal dashboard (default)
  scan    Scan reclaimable caches and build artifacts
  plan    Preview exact paths and a plan fingerprint
  receipt Read a local cleanup receipt and recovery hints (--id, default latest)
  clean   Review and approve --items or --safe
  analyze Show the largest items under a directory (default: home)
  rules   List cleanup rules; rules check <file> validates rule files
  version Show version information

Options:
  --workspace <path>    Add custom project workspace path (e.g. --workspace ~/Projects)
  --json                Output result in standard JSON format
  --safe                Scan system maintenance only; clean low-risk items only
  --items <ids>         Comma-separated scan IDs for plan / clean
  --plan-id <sha256>    Require matching preview before user confirmation
  --dry-run             Dry-run mode, simulate cleanup without deleting data

Examples:
  dl                      # Launch interactive TUI
  dl scan                 # Scan and display terminal summary
  dl analyze ~/Library    # Find what takes up space in ~/Library
  dl scan --json          # Output machine-readable JSON
  dl clean --safe         # Review system cache cleanup
  dl clean --dry-run      # Simulate cleanup`)
	}
}

// loadConfig 默认配置 + 用户配置文件 (~/.config/devlemon/config.yaml)。配置文件有误时提示并使用默认配置
func loadConfig() *config.Config {
	cfg := config.DefaultConfig()
	if err := cfg.LoadUserFile(); err != nil {
		fmt.Fprintf(os.Stderr, "devlemon: %s: %v\n", i18n.T("ignoring config file", "配置文件有误，已忽略"), err)
	}
	return cfg
}

func handleScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	jsonMode := fs.Bool("json", false, "输出 JSON 格式")
	safeOnly := fs.Bool("safe", false, "仅扫描系统维护组")
	var workspaces string
	fs.StringVar(&workspaces, "workspace", "", "指定扫描的工作区根目录 (多个目录用逗号隔开)")

	_ = fs.Parse(args)

	cfg := loadConfig()
	cfg.SafeOnly = *safeOnly
	// 快速清理只扫描系统缓存，不遍历主目录寻找工作区
	if !cfg.SafeOnly {
		cfg.DiscoverWorkspaces()
	}
	if workspaces != "" {
		for _, w := range strings.Split(workspaces, ",") {
			cfg.AddWorkspacePath(strings.TrimSpace(w))
		}
	}

	ctx := context.Background()
	eng := engine.NewEngine(cfg)

	report, err := eng.Scan(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "扫描出错: %v\n", err)
		os.Exit(1)
	}

	if *jsonMode {
		r := reporter.NewJSONReporter(os.Stdout)
		_ = r.Render(report)
	} else {
		r := reporter.NewTerminalReporter(os.Stdout)
		r.Render(report)
	}
}

func handleClean(args []string, preview bool) {
	fs := flag.NewFlagSet("clean", flag.ExitOnError)
	safe := fs.Bool("safe", false, "仅系统缓存")
	dry := fs.Bool("dry-run", false, "预览计划")
	jsonMode := fs.Bool("json", false, "JSON")
	ids := fs.String("items", "", "Item IDs")
	workspace := fs.String("workspace", "", "Workspace roots")
	expected := fs.String("plan-id", "", "Require matching preview digest")
	review := fs.Bool("review", false, "Request interactive plan review")
	_ = fs.Parse(args)
	preview = preview || *dry
	fail := func(err error) {
		if *jsonMode {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"error": err.Error()})
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !preview && *jsonMode && !*review && *expected == "" {
		fail(fmt.Errorf("%s", i18n.T("JSON cleanup needs --plan-id or --review", "JSON 清理需使用 --plan-id 或 --review")))
	}
	if fs.NArg() != 0 || (!preview && *ids == "" && !*safe) || (preview && *expected != "") {
		fail(fmt.Errorf("%s", i18n.T("Use plan for preview; clean requires --items or --safe", "使用 plan 预览；clean 需指定 --items 或 --safe")))
	}
	cfg := loadConfig()
	cfg.SafeOnly = *safe
	if !*safe {
		cfg.DiscoverWorkspaces()
	}
	for _, w := range strings.Split(*workspace, ",") {
		cfg.AddWorkspacePath(strings.TrimSpace(w))
	}
	ctx := context.Background()
	report, err := engine.NewEngine(cfg).Scan(ctx)
	if err != nil {
		fail(err)
	}
	targets, err := selectItems(report, *ids, *safe)
	if err != nil {
		fail(err)
	}
	plan, err := cleaner.Prepare(ctx, targets)
	if err != nil {
		fail(err)
	}
	if *expected != "" && *expected != plan.ID {
		fail(fmt.Errorf("%s", i18n.T("Plan mismatch; review a new preview", "计划不匹配，请重新预览")))
	}
	if preview {
		if *jsonMode {
			_ = json.NewEncoder(os.Stdout).Encode(struct {
				*cleaner.Plan
				Status         string   `json:"status"`
				DryRun         bool     `json:"dry_run"`
				FreedBytes     int64    `json:"freed_bytes"`
				FreedFormatted string   `json:"freed_formatted"`
				CleanedCount   int      `json:"cleaned_count"`
				Errors         []string `json:"errors"`
			}{plan, "preview", true, 0, model.FormatBytes(0), 0, []string{}})
		} else {
			fmt.Printf("%s\n%s: %s\n%s", plan.ID, i18n.T("Estimated", "预计释放"), model.FormatBytes(plan.EstimatedBytes), plan.Review())
		}
		return
	}
	if len(targets) == 0 {
		if *jsonMode {
			fmt.Println(`{"status":"empty","cleaned_count":0,"completed_estimate_bytes":0,"volumes":[],"actions":[],"errors":[]}`)
		} else {
			fmt.Println(i18n.T("No eligible items", "没有符合条件的清理项"))
		}
		return
	}
	r, err := plan.Execute(ctx)
	if r == nil {
		fail(err)
	}
	if *jsonMode {
		_ = json.NewEncoder(os.Stdout).Encode(r)
	} else {
		fmt.Print(r.Details())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func handleReceipt(args []string) {
	fs := flag.NewFlagSet("receipt", flag.ExitOnError)
	id := fs.String("id", "", "receipt ID")
	asJSON := fs.Bool("json", false, "JSON")
	_ = fs.Parse(args)
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(2)
	}
	r, err := cleaner.ReadReceipt(*id)
	if err != nil {
		if *asJSON {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"error": err.Error()})
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(r)
	} else {
		fmt.Print(r.Details())
	}
}

func selectItems(report *model.ScanReport, ids string, safe bool) ([]*model.Item, error) {
	requested := map[string]bool{}
	if ids != "" {
		for _, raw := range strings.Split(ids, ",") {
			id := strings.TrimSpace(raw)
			if id == "" || requested[id] {
				return nil, fmt.Errorf("invalid or duplicate ID: %q", id)
			}
			requested[id] = true
		}
	}
	seen := map[string]bool{}
	var targets []*model.Item
	for _, g := range report.Groups {
		for _, it := range g.Items {
			if ids != "" && !requested[it.ID] {
				continue
			}
			if seen[it.ID] {
				return nil, fmt.Errorf("ambiguous ID: %q", it.ID)
			}
			seen[it.ID] = true
			if it.IsProtected || it.Running || (safe && (it.Risk != model.RiskSafe || it.Category != model.CategorySystemCache)) {
				if ids != "" {
					return nil, fmt.Errorf("%s: %s %s", it.ID, i18n.T("not eligible", "不可清理"), it.ProtectReason)
				}
				continue
			}
			targets = append(targets, it)
		}
	}
	for id := range requested {
		if !seen[id] {
			return nil, fmt.Errorf("%s: %q", i18n.T("Missing item", "找不到目标"), id)
		}
	}
	return targets, nil
}

func handleAnalyze(args []string) {
	fs := flag.NewFlagSet("analyze", flag.ExitOnError)
	jsonMode := fs.Bool("json", false, "输出 JSON 格式")
	top := fs.Int("top", 20, "显示最大的前 N 项")
	// 允许路径写在参数前面：dl analyze ~/Library --top 10
	var dir string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		dir, args = args[0], args[1:]
	}
	_ = fs.Parse(args)
	if dir == "" {
		dir = fs.Arg(0)
	}
	if dir == "" {
		dir = "~"
	}
	dir = config.ExpandHome(dir)

	res, err := analyze.Dir(context.Background(), dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", i18n.T("Analyze failed", "分析失败"), err)
		os.Exit(1)
	}
	if *top > 0 && len(res.Entries) > *top {
		res.Entries = res.Entries[:*top]
	}
	if *jsonMode {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return
	}

	fmt.Printf("\n📊 %s  \033[1m%s\033[0m\n", res.Path, model.FormatBytes(res.SizeBytes))
	fmt.Println(strings.Repeat("─", 65))
	for _, e := range res.Entries {
		pct := 0.0
		if res.SizeBytes > 0 {
			pct = float64(e.SizeBytes) / float64(res.SizeBytes) * 100
		}
		bar := strings.Repeat("█", int(pct/5+0.5))
		name := e.Name
		if e.IsDir {
			name += "/"
		}
		fmt.Printf("%10s %5.1f%%  %-20s %s\n", model.FormatBytes(e.SizeBytes), pct, bar, name)
	}
	fmt.Println()
}

func handleRules(args []string) {
	if len(args) > 0 && args[0] == "check" {
		os.Exit(checkRuleFiles(args[1:]))
	}

	set, err := rules.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", i18n.T("Failed to load built-in rules", "内置规则加载失败"), err)
		os.Exit(1)
	}
	fmt.Printf("\n📜 %s: %s\n", i18n.T("User rules directory", "用户规则目录"), rules.UserRulesDir())
	fmt.Println(strings.Repeat("─", 65))
	for _, group := range []string{rules.GroupAppCaches, rules.GroupPackageCaches} {
		fmt.Printf("\n[%s]\n", group)
		for _, r := range set.ForGroup(group) {
			source := "builtin"
			if !strings.HasPrefix(r.Source, "builtin/") {
				source = "user"
			}
			fmt.Printf("  %-28s %-11s %-7s %s\n", r.ID, r.Risk, source, r.Title.String())
		}
	}
	if len(set.Warnings) > 0 {
		fmt.Printf("\n⚠️  %s\n", i18n.T("Skipped user rules:", "已跳过的用户规则："))
		for _, w := range set.Warnings {
			fmt.Println("  - " + w)
		}
	}
	fmt.Println()
}

// checkRuleFiles 校验规则文件（供贡献者与 CI 使用），返回进程退出码
func checkRuleFiles(paths []string) int {
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, i18n.T("Usage: devlemon rules check <file.yaml>...", "用法: devlemon rules check <规则文件.yaml>..."))
		return 2
	}
	failed := false
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err == nil {
			var rs []rules.Rule
			if rs, err = rules.ParseFile(data, path); err == nil {
				var errs []string
				for _, r := range rs {
					if !r.IsEnabled() {
						continue
					}
					if verr := r.Validate(); verr != nil {
						errs = append(errs, verr.Error())
					}
				}
				if len(errs) == 0 {
					fmt.Printf("✅ %s (%d %s)\n", path, len(rs), i18n.T("rules", "条规则"))
					continue
				}
				err = fmt.Errorf("%s", strings.Join(errs, "\n   "))
			}
		}
		failed = true
		fmt.Printf("❌ %s\n   %v\n", path, err)
	}
	if failed {
		return 1
	}
	return 0
}
