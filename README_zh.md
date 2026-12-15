<p align="center">
  <br>
  <h1 align="center">🍋 DevLemon (柠檬清理 CLI)</h1>
  <p align="center">
    <strong>专为开发者与 AI 时代打造的极简、轻量、具备运行态感知能力的智能磁盘清理工具。</strong>
  </p>
  <p align="center">
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square" alt="License"></a>
    <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8.svg?style=flat-square&logo=go" alt="Go Version"></a>
    <a href="https://apple.com/macos"><img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux-lightgrey.svg?style=flat-square&logo=apple" alt="Platform"></a>
    <a href="https://github.com/iiwish/devlemon/releases"><img src="https://img.shields.io/badge/source-v0.3.0-emerald.svg?style=flat-square" alt="Source version"></a>
    <a href="#readme"><img src="https://img.shields.io/badge/alias-dl-yellow.svg?style=flat-square" alt="Alias"></a>
  </p>
  <p align="center">
    <a href="README.md">English</a> •
    <a href="#-快速开始">快速开始</a> •
    <a href="#-全屏交互式终端-tui">终端 TUI</a> •
    <a href="#工作树混合目录与清理授权">清理计划</a> •
    <a href="#-指令速查与实战技巧">使用技巧</a> •
    <a href="#-项目路线图">路线图</a>
  </p>
  <br>
</p>

---

## 🚀 快速开始

### 1. 通过 Homebrew 一键安装（推荐）

```bash
brew install iiwish/tap/devlemon
```

> 💡 **提示**：安装后会自动配置短别名 **`dl`**，敲击两键即可随时启动！

### 2. 启动交互式 TUI 仪表盘（无需任何参数）

在终端中直接输入 **`dl`**：

```bash
dl
```

也可以在仓库根目录构建（Go 1.26+，Linux 需要 lsof）。使用 `./devlemon` 替代下文的 `dl`：
```bash
go build -o devlemon ./cmd/devlemon
```

### 3. 常用速查命令

| 指令 | 作用 |
| :--- | :--- |
| **`dl`** 或 `devlemon` | 启动全屏交互式 Bubble Tea 终端仪表盘 (默认) |
| **`dl scan`** | 快速扫描并输出格式化摘要报告 |
| **`dl scan --json`** | 输出标准 JSON 格式 (供脚本调用或原生 GUI 渲染) |
| **`dl plan --items <ID> --json`** | 查看指定项目的具体路径、风险、估算及计划指纹 |
| **`dl clean --safe`** | 核对系统维护组低风险项，确认后执行 |
| **`dl clean --dry-run`** | 预演模式，仅模拟清理过程，不真正删除任何文件 |
| **`dl analyze ~/Library`** | 分析目录占用，按体积列出最大的子项（默认主目录） |

### 4. 运行 macOS 原生 SwiftUI 客户端 (菜单栏浮窗 + 深度清理)

```bash
make app      # 编译并打包出独立的 build/DevLemon.app (支持直接启动与 Notarization 公证)
make run-app  # 一键启动运行原生客户端
```

原生 App 亮点：
- 🍋 **状态栏常驻监测**：超平滑贝塞尔波形网速曲线、CPU/内存/磁盘精准度量。
- ⚡️ **快速核对**：从菜单栏查看系统缓存并确认计划。
- 📱 **应用垃圾与缓存深探**：覆盖 Xcode、VSCode、微信、企业微信、飞书、钉钉及主流音乐客户端临时缓存，严格物理隔离保护聊天记录与关键凭证。
- 🛡️ **保守预选策略**：默认仅勾选低风险系统维护缓存，应用与工程依赖由用户知情按需选定，告别误删恐惧。
- 🔍 **动态搜索与体积排序**：支持关键字即时筛选，一键按占用空间倒序排列，快速擒获磁盘黑洞。
- 🔒 **100% 本地离线运行**：零遥测、零数据回传、包含 Apple Privacy Manifest，详见 [隐私政策 (PRIVACY.md)](PRIVACY.md)。

---

## ⚡ 诞生背景：为什么需要 DevLemon？

现代开发者和 AI 辅助工作流每天都在无声无息地吞噬数十乃至上百 GB 的磁盘空间：
* **Docker & OrbStack**：难以察觉的 BuildKit 构建缓存层和已销毁容器残留的匿名 Volume，动辄堆积 **50GB ~ 100GB+**。
* **现代 AI 编程助手**：Cursor、Codex、Claude Code、Ollama 等工具在本地静默生成海量缓存、浏览器测试包与临时模型。
* **语言编译与依赖**：Rust `target/`、Swift `.build/`、Next.js `.next/` 以及前端 `node_modules` 分散在几十个历史工程中，每个都是空间黑洞。
* **iOS / Android 模拟器**：多台设备的测试数据与快速启动快照随时间膨胀到数十 GB；运行中的模拟器自动加锁保护。
* **工具链与 SDK 旧版本**：rustup 为各项目固定安装的 Rust 工具链、没有模拟器在用的 Android 系统镜像、旧版 NDK / build-tools / Gradle Wrapper、旧版 pnpm 留下的存储，每项都是 GB 级。
* **各语言包管理器缓存**：npm、pnpm、Yarn、Bun、Cargo、Go、Gradle、Maven、pip、uv、Composer、Deno，以及 Hugging Face / PyTorch / Whisper 的模型缓存。

而传统清理工具（如 CleanMyMac 或普通系统清理器）存在**严重的“上下文盲区”**：
> 💥 *它们要么根本识别不出容器和编译缓存，要么粗暴抹掉所有 iOS 模拟器，强行掐死您正在运行的测试进程与登录态！*

**DevLemon** 具备**运行态避让保护机制（Active State Shield）**，真正理解开发者的工作栈：知道什么正在运行、什么已经休眠、什么是可以随时安全回收的。

---

## 🖥️ 全屏交互式终端 TUI

运行 `dl`，按 Tab 切换分组，空格选择项目，D 预演，Enter 请求确认。受保护项显示保护原因。可通过 `DEVLEMON_LANG=en` 或 `DEVLEMON_LANG=zh` 选择界面语言。

## 工作树、混合目录与清理授权

运行清理示例前，请用 `dl help` 确认当前版本包含 `plan`。可使用 `go build -o devlemon ./cmd/devlemon` 从源码构建，以 `./devlemon` 替换示例中的 `dl`。

扫描范围包括自动发现和指定的工作区、Codex 与 Claude 工作树、工作区中 Git 注册的关联检出目录。工作树本身不是清理目标。`worktree` 标识所属检出目录，`is_protected` 和 `protect_reason` 标识不可选项及原因。

DevLemon 单列可识别的编译子目录，保留混合目录里的未核实内容。Git 已跟踪文件、部分模型、数据库、录音和发布归档触发保护。目录修改时间只供参考。文件占用检测依赖当前用户可见的进程和 `lsof`；检测失败时禁止执行。命令范围无法限定到文件的项目仅供人工核查，包括 Docker prune、模拟器抹除和清空废纸篓。

```bash
dl scan --json
dl plan --items "$IDS" --json
dl clean --items "$IDS" --plan-id "$PLAN_ID" --json
```

`IDS` 是逗号分隔的扫描结果 ID，`PLAN_ID` 来自预览的 `plan_id`。每次调用使用相同的工作区参数。CLI 从本地扫描重建计划，不接受外部删除路径。JSON 清理需要指纹，或使用 `--review` 直接请求交互核对。指纹不代表授权。

macOS 上 CLI、TUI 和客户端均显示包含具体路径的确认框，默认取消。确认后复核文件元数据与占用情况，计划在本次交互开始后十分钟内有效。清理不修改系统快照。空间为估算值，受共享块和快照影响。占用检查是时间点快照，并非持续锁；执行期间如发生错误，已删除的文件不能自动回滚。请先停止相关构建。


## 空间核算与清理收据

扫描结果是初筛估算。计划按设备和 inode 去重计算普通文件逻辑大小与分配块；存在计划外硬链接的文件不计入预计回收量。APFS 克隆、快照和其他写入会影响实际结果。

用户授权后，执行记录按目标路径保存在 `~/.local/state/devlemon/receipts/`。使用 `dl receipt` 查看最近一份，或用 `dl receipt --id "$RECEIPT_ID" --json` 指定收据。`actions[].results` 区分已删除、部分完成、失败和待执行路径。中断时的进行中记录不能证明成功。`completed_estimate_bytes` 仅含完整完成项的估算；`volumes[].net_available_bytes` 为各卷实际可用空间净变化，可为负数，无法测量时为 null。共享空间的卷不可直接相加。恢复建议仅供参考，不会自动执行。

[官方只读 Skill](skills/devlemon/SKILL.md) 支持 Codex 和 Claude Code。将整个 `skills/devlemon` 目录安装到 `~/.codex/skills/` 或 `~/.claude/skills/`，保留已有自定义文件。使用帮助中同时包含 `plan`、`receipt` 的可信 CLI。Skill 仅扫描、预览和核查收据，不执行删除。

## 📖 指令速查与实战技巧

### 1. 启动全屏交互终端（最推荐）
```bash
dl
```

### 2. 命令行快速扫描
```bash
dl scan
```

### 3. 核对低风险缓存
仅选择系统维护组内的低风险且未受保护项：
```bash
dl clean --safe
```

### 4. 模拟预演（Dry-Run）
预先查看可释放空间与清理条目，不改动任何实际数据：
```bash
dl clean --dry-run
```

### 5. 添加自定义工作区根目录
```bash
dl scan --workspace ~/Projects,~/Developer
```

### 6. 输出标准 JSON 格式
无缝对接 CI 流程、自动化脚本或 macOS 菜单栏原生应用：
```bash
dl scan --json | jq '.total_reclaimable_bytes'
```

---

## ⚙️ 进阶配置（可选）

DevLemon 支持**开箱即用零配置**。若您有特殊深度或白名单需求，可在 `~/.config/devlemon/config.yaml` 中配置：

```yaml
# 自定义工作区扫描根目录
workspace_paths:
  - ~/Developer
  - ~/Projects

# 项目休眠判定阈值（单位：天，默认 7 天）
dormancy_days: 14

# 目标清理目录特征名称
target_dir_names:
  - target         # Rust / Cargo
  - .build         # Swift Package Manager
  - node_modules   # Node.js
  - build          # C++ / CMake / Gradle
  - .next          # Next.js
  - DerivedData    # Xcode

# 目录探测最大递归深度
max_depth: 3
```

### 自定义清理规则

缓存类清理项由 YAML 规则描述。在 `~/.config/devlemon/rules.d/` 下新建 `.yaml` 文件即可添加自己的缓存目录，或禁用、覆盖内置规则：

```yaml
group: package_caches
rules:
  - id: my_tool_cache
    title: {en: "My Tool Cache", zh: "My Tool 下载缓存"}
    paths: ["~/.my-tool/cache"]
    risk: rebuildable
```

运行 `dl rules` 查看当前生效的规则，`dl rules check <文件>` 校验规则文件。完整格式与路径安全限制见 [docs/RULES.md](docs/RULES.md)。欢迎通过 PR 为更多工具贡献内置规则，只需修改 YAML。

---

## 🗺️ 项目路线图

- [x] 超高性能 Go 核心引擎
- [x] Docker BuildKit 编译缓存与孤立数据卷分析
- [x] iOS 模拟器运行态避让保护（Active State Shield）
- [x] 零配置代码工程自动聚类嗅探器
- [x] 16-Worker 异步并发目录测速池
- [x] 交互式终端 TUI 仪表盘（支持 Tab 快速跳跃与动态视口）
- [x] 官方 Homebrew Tap 支持与 `dl` 极速短命令别名
- [x] 系统环境自动语言识别（中英文自适应）
- [x] **macOS 原生菜单栏 App**（参考柠檬 Lite 设计的 SwiftUI 状态栏常驻浮窗 + 深度清理窗口）
- [ ] AI 时代专项大模型缓存嗅探（Ollama 模型权重、HuggingFace 断点缓存、Claude Code/Cursor 临时文件）
- [ ] Linux 系统与工具链支持（systemd 日志、pacman/apt 缓存、podman）

---

## 🤝 参与贡献

热烈欢迎提交 Issue 和 Pull Request！详情请参阅 [CONTRIBUTING.md](CONTRIBUTING.md)。

---

## 📄 开源协议

本项目采用 **MIT 开源协议**。详情请参阅 [`LICENSE`](LICENSE) 文件。

<p align="center">
  献给所有热爱清爽电脑与快速代码的开发者。🍋
</p>
