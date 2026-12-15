<p align="center">
  <br>
  <h1 align="center">🍋 DevLemon</h1>
  <p align="center">
    <strong>The intelligent, context-aware disk cleanup tool built for developers and the AI era.</strong>
  </p>
  <p align="center">
    <a href="https://github.com/iiwish/devlemon/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square" alt="License"></a>
    <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8.svg?style=flat-square&logo=go" alt="Go Version"></a>
    <a href="https://apple.com/macos"><img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux-lightgrey.svg?style=flat-square&logo=apple" alt="Platform"></a>
    <a href="https://github.com/iiwish/devlemon/releases"><img src="https://img.shields.io/badge/source-v0.3.0-emerald.svg?style=flat-square" alt="Source version"></a>
    <a href="#readme"><img src="https://img.shields.io/badge/alias-dl-yellow.svg?style=flat-square" alt="Alias"></a>
  </p>
  <p align="center">
    <a href="README_zh.md">简体中文</a> •
    <a href="#-quick-start">Quick Start</a> •
    <a href="#-interactive-tui-experience">Interactive TUI</a> •
    <a href="#worktrees-mixed-directories-and-approval">Cleanup plans</a> •
    <a href="#-usage--recipes">Usage</a> •
    <a href="#-roadmap">Roadmap</a>
  </p>
  <br>
</p>

---

## 🚀 Quick Start

### 1. Install via Homebrew (macOS & Linux)

```bash
brew install iiwish/tap/devlemon
```

> 💡 **Tip**: Both `devlemon` and the ultra-short alias **`dl`** are installed automatically!

### 2. Launch Interactive TUI (Zero Arguments)

Simply type **`dl`** in your terminal:

```bash
dl
```

Or build in the repository root with Go 1.26+ (Linux requires lsof). Use `./devlemon` instead of `dl` below:
```bash
go build -o devlemon ./cmd/devlemon
```

### 3. Cheat Sheet

| Command | Action |
| :--- | :--- |
| **`dl`** or `devlemon` | Launch fullscreen interactive TUI dashboard (default) |
| **`dl scan`** | Run non-interactive terminal scan & print summary report |
| **`dl scan --json`** | Output machine-readable JSON (for scripts / native GUI) |
| **`dl plan --items <ID> --json`** | Preview paths, risk, estimates and plan fingerprint |
| **`dl clean --safe`** | Review low-risk system maintenance items before deletion |
| **`dl clean --dry-run`** | Simulate cleanup without deleting any data |
| **`dl analyze ~/Library`** | Show the largest items under a directory (default: home) |

### 4. Native macOS Client (MenuBar Extra + Deep Clean)

```bash
make app      # Build self-contained build/DevLemon.app (Supports Direct & Apple Notarization)
make run-app  # Launch the native macOS app
```

Features:
- 🍋 **MenuBar Live Monitor**: Real-time smooth Bézier waveform network graph, CPU, RAM and SSD gauges.
- ⚡️ **Quick Safe Clean**: Review system cache cleanup from the menu bar.
- 📱 **App Caches & Garbage**: Deep detection for Xcode, VSCode, WeChat, Lark, DingTalk, and music streamers while strictly protecting chats and credentials.
- 🛡️ **Conservative Pre-selection**: Only low-risk system caches are pre-checked by default; dependency items require explicit confirmation.
- 🔍 **Filter & Sort**: Dynamic text search and sort-by-size toggle.
- 🔒 **100% Local & Privacy-First**: Zero telemetry, zero cloud tracking, includes Apple Privacy Manifest. See [Privacy Policy](PRIVACY.md).

---

## ⚡ The Problem

Modern developers and AI workflows churn through gigabytes of disk space daily:
* **Docker & OrbStack**: Hidden BuildKit cache layers and orphaned volumes eat **50GB–100GB+**.
* **Modern AI Workflows**: Agents (Cursor, Codex, Claude Code, Ollama, UV) quietly leave massive worktrees, runtime browser dumps, and model caches.
* **Build Targets**: Rust `target/`, Swift `.build/`, Next.js `.next/`, and `node_modules` silently multiply across dozens of forgotten projects.
* **iOS / Android Emulators**: Device data and Quick Boot snapshots grow into tens of gigabytes; running simulators and emulators are automatically shielded.
* **Old Toolchains & SDKs**: Rust toolchains pinned by individual projects, Android system images no emulator uses, older NDK / build-tools / Gradle wrappers, and stores left behind by older pnpm versions — each often gigabytes.
* **Package Manager Caches**: npm, pnpm, Yarn, Bun, Cargo, Go, Gradle, Maven, pip, uv, Composer, Deno, plus Hugging Face / PyTorch / Whisper model caches.

Traditional cleanup utilities (CleanMyMac, legacy cleaners) are **context-blind**:
> 💥 *They either miss developer caches entirely, or blindly wipe active Xcode simulators and kill ongoing container workflows!*

**DevLemon** is built from the ground up with **Active State Shielding**—it understands what is running, what is dormant, and what can be safely reclaimed without breaking your flow.

---

## 🖥️ Interactive TUI Experience

Run `dl`, use Tab to jump between categories, Space to select items, D to preview and Enter to request approval. Protected items display the reason instead of a checkbox. Set `DEVLEMON_LANG=en` or `DEVLEMON_LANG=zh` to select the interface language.

## Worktrees, mixed directories and approval

Use a build with the `plan` command. Check `dl help` before using any cleanup examples. Build from source with `go build -o devlemon ./cmd/devlemon` and use `./devlemon` in place of `dl`.

DevLemon discovers configured and detected workspaces, Codex and Claude worktrees, and linked checkouts registered with Git in those workspaces. Worktree roots are not cleanup targets. Reports identify the checkout with `worktree` and exclusions with `is_protected` and `protect_reason`.

Recognized compiler subdirectories are listed separately from unverified contents. Git-tracked files and recognized models, databases, recordings and release archives trigger protection. Age is informational. Open-file checks use visible current-user processes and `lsof`; failed checks block deletion. Commands with unbounded scope, including Docker prune, simulator erase and emptying Trash, are manual-review only.

```bash
dl scan --json
dl plan --items "$IDS" --json
dl clean --items "$IDS" --plan-id "$PLAN_ID" --json
```

Use comma-separated scan IDs in `IDS`, the preview's `plan_id` in `PLAN_ID`, and the same workspace flags throughout. Plans are reconstructed locally, never imported as deletion paths. JSON cleanup needs a fingerprint or `--review` for interactive review. A fingerprint is not consent.

On macOS the CLI, TUI and app show a path-level confirmation dialog defaulting to cancel. The interactive plan expires after ten minutes. File metadata and usage are checked again after approval. System snapshots are left alone. Shared blocks and snapshots affect actual space recovered. Usage checks are point-in-time, not locks; stop related builds first. Interrupted deletions cannot be rolled back automatically.


## Space accounting and receipts

The plan reports logical and allocated regular-file bytes, counting each hard-linked inode once. An external hard link prevents an estimated gain. Shared APFS blocks, snapshots and concurrent writes can change results. Scan totals are preliminary; use the plan for selection-specific estimates.

After approval, DevLemon checkpoints each target under `~/.local/state/devlemon/receipts/`. Read the latest with `dl receipt` or a specific one with `dl receipt --id "$RECEIPT_ID" --json`. Review `actions[].results` for partial, failed or pending targets. An in-progress receipt cannot prove completion. `completed_estimate_bytes` counts only fully completed items; `volumes[].net_available_bytes` is the observed signed change (null if unavailable), not a guaranteed saving. Do not add changes across shared volumes. Recovery hints are never executed.

The [official read-only Skill](skills/devlemon/SKILL.md) supports Codex and Claude Code. Install the entire `skills/devlemon` folder under `~/.codex/skills/` or `~/.claude/skills/` without overwriting local customizations. Use a trusted CLI whose help lists both `plan` and `receipt`. The Skill reviews scans, previews and receipts; it never performs deletion.

## 📖 Usage & Recipes

### 1. Interactive Dashboard (Recommended)
```bash
dl
```

### 2. Fast Terminal Scan
```bash
dl scan
```

### 3. Review low-risk caches
Select only unprotected low-risk system maintenance items:
```bash
dl clean --safe
```

### 4. Dry-Run Mode
Simulate what would be cleaned without touching anything:
```bash
dl clean --dry-run
```

### 5. Custom Workspace Directory
```bash
dl scan --workspace ~/Projects,~/Developer
```

### 6. JSON Output (For Automation & GUI)
Pipe structured scan results into your scripts, CI, or native macOS apps:
```bash
dl scan --json | jq '.total_reclaimable_bytes'
```

---

## ⚙️ Configuration (Optional)

DevLemon works **zero-config out of the box**. If you want custom behavior, place `~/.config/devlemon/config.yaml`:

```yaml
# Add custom project workspace roots
workspace_paths:
  - ~/Developer
  - ~/Projects

# Threshold for dormant projects (default: 7 days)
dormancy_days: 14

# Candidate directory names; verification is still required
target_dir_names:
  - target         # Rust / Cargo
  - .build         # Swift Package Manager
  - node_modules   # Node.js
  - build          # C++ / CMake / Gradle
  - .next          # Next.js
  - DerivedData    # Xcode

# Max directory depth to search
max_depth: 3
```

### Custom Cleanup Rules

Cache items are described by YAML rules. Drop a `.yaml` file into `~/.config/devlemon/rules.d/` to add your own cache directories, or to disable / override built-in rules:

```yaml
group: package_caches
rules:
  - id: my_tool_cache
    title: {en: "My Tool Cache"}
    paths: ["~/.my-tool/cache"]
    risk: rebuildable
```

Run `dl rules` to list active rules and `dl rules check <file>` to validate a rule file. See [docs/RULES.md](docs/RULES.md) (Chinese) for the full format and path safety limits. Built-in rules for more tools are welcome as PRs — only YAML is needed.

---

## 🗺️ Roadmap

- [x] High-performance Go core
- [x] Docker BuildKit and dangling volume inspection
- [x] iOS Simulator Active State Shield
- [x] Zero-config project workspace clustering sniffer
- [x] 16-worker parallel sizing pool
- [x] Dynamic Bubble Tea TUI Dashboard with Tab jump navigation
- [x] Official Homebrew tap with `dl` short command
- [x] Automatic system language detection (EN / ZH)
- [x] **Native macOS Menu Bar App** (SwiftUI status bar monitor & popover inspired by Lemon Lite)
- [ ] AI-Era artifact probe (Ollama weights, HuggingFace cache, Cursor temporary files)
- [ ] Linux system cache probes (systemd journal, pacman/apt cache, podman)

---

## 🤝 Contributing

Contributions are warmly welcomed! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for details.

1. Fork the Project
2. Create your Feature Branch (`git checkout -b feature/AmazingProbe`)
3. Commit your Changes (`git commit -m 'Add some AmazingProbe'`)
4. Push to the Branch (`git push origin feature/AmazingProbe`)
5. Open a Pull Request

---

## 📄 License

Distributed under the **MIT License**. See [`LICENSE`](LICENSE) for more information.

<p align="center">
  Crafted with care for developers who love clean machines and fast code. 🍋
</p>
