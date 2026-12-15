package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"devlemon/internal/cleaner"
	"devlemon/internal/config"
	"devlemon/internal/engine"
	"devlemon/internal/i18n"
	"devlemon/internal/model"
	"devlemon/internal/version"
)

type state int

const (
	stateScanning state = iota
	stateDashboard
	stateCleaning
	stateDone
)

type scanDoneMsg struct {
	report *model.ScanReport
	err    error
}

type cleanDoneMsg struct {
	summary      string
	freedBytes   int64
	successCount int
	errs         []error
	isDryRun     bool
}

// FlatItem 用于列表扁平化展示的条目
type FlatItem struct {
	IsHeader  bool
	Group     *model.Group
	Item      *model.Item
	IsChecked bool
}

type Model struct {
	cfg       *config.Config
	state     state
	report    *model.ScanReport
	flatItems []FlatItem
	cursor    int
	width     int
	height    int
	statusMsg string

	// 动态旋转动画 Spinner
	spinner spinner.Model

	// 清理结果统计
	cleanedBytes int64
	summary      string
	cleanedCount int
	isDryRun     bool
}

func NewModel(cfg *config.Config) Model {
	s := spinner.NewModel()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#FACC15")) // 经典柠檬黄

	return Model{
		cfg:       cfg,
		state:     stateScanning,
		cursor:    0,
		flatItems: make([]FlatItem, 0),
		spinner:   s,
		height:    24, // 默认初始高度
		width:     80,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		spinner.Tick,
		m.startScanCmd(),
	)
}

func (m Model) startScanCmd() tea.Cmd {
	return func() tea.Msg {
		eng := engine.NewEngine(m.cfg)
		report, err := eng.Scan(context.Background())
		return scanDoneMsg{report: report, err: err}
	}
}

func (m Model) startCleanCmd(isDryRun bool) tea.Cmd {
	return func() tea.Msg {
		var targets []*model.Item
		for _, fi := range m.flatItems {
			if !fi.IsHeader && fi.IsChecked && fi.Item != nil && !fi.Item.IsProtected {
				targets = append(targets, fi.Item)
			}
		}

		ctx := context.Background()
		plan, err := cleaner.Prepare(ctx, targets)
		if err != nil {
			return cleanDoneMsg{errs: []error{err}}
		}
		freed, count := plan.EstimatedBytes, len(targets)
		var errs []error
		var summary string
		if !isDryRun {
			var r *cleaner.Receipt
			r, err = plan.Execute(ctx)
			freed, count = 0, 0
			if r != nil {
				freed, count = r.CompletedEstimate, r.CleanedCount
				summary = r.Summary()
			}
			if err != nil {
				errs = append(errs, err)
			}
		}
		return cleanDoneMsg{
			freedBytes:   freed,
			summary:      summary,
			successCount: count,
			errs:         errs,
			isDryRun:     isDryRun,
		}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		if m.state == stateScanning || m.state == stateCleaning {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}

	case scanDoneMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf(i18n.T("Scan failed: %v", "扫描失败: %v"), msg.err)
			m.state = stateDashboard
			return m, nil
		}
		m.report = msg.report
		m.statusMsg = ""
		m.flatItems = buildFlatItems(m.report)
		m.state = stateDashboard
		m.cursor = 0
		m.skipHeadersDown()
		return m, nil

	case cleanDoneMsg:
		m.summary = msg.summary
		if len(msg.errs) > 0 {
			m.statusMsg = fmt.Sprintf(i18n.T("Completed %d · %v", "已完成 %d 项 · %v"), msg.successCount, msg.errs[0])
			m.statusMsg += "\n" + msg.summary
			m.state = stateDashboard
			return m, nil
		}
		m.cleanedBytes = msg.freedBytes
		m.cleanedCount = msg.successCount
		m.isDryRun = msg.isDryRun
		m.state = stateDone
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		// 退出：支持 Esc (免输入法拦截)、Ctrl+C、Ctrl+Q、以及常见输入法首字 "去"/"七"/"期"
		case "esc", "ctrl+c", "ctrl+q", "q", "Q", "去", "七", "期", "请":
			return m, tea.Quit

		case "up", "k":
			if m.state == stateDashboard {
				m.moveCursorUp()
			}

		case "down", "j":
			if m.state == stateDashboard {
				m.moveCursorDown()
			}

		// Tab 键：支持在各大分类组之间秒级快速跳转！
		case "tab":
			if m.state == stateDashboard {
				m.jumpToNextGroup()
			}

		case "shift+tab":
			if m.state == stateDashboard {
				m.jumpToPrevGroup()
			}

		case " ":
			if m.state == stateDashboard && len(m.flatItems) > 0 {
				fi := &m.flatItems[m.cursor]
				if !fi.IsHeader && fi.Item != nil && !fi.Item.IsProtected {
					fi.IsChecked = !fi.IsChecked
				}
			}

		// 全选安全项：支持 Ctrl+A (免输入法拦截)、a、A、以及输入法首字 "啊"/"按"
		case "ctrl+a", "a", "A", "啊", "按":
			if m.state == stateDashboard {
				m.toggleSelectAllSafe()
			}

		case "enter":
			if m.state == stateDashboard {
				if m.selectedCount() > 0 {
					m.state = stateCleaning
					cmds = append(cmds, spinner.Tick, m.startCleanCmd(false))
				}
			} else if m.state == stateDone {
				m.state = stateScanning
				cmds = append(cmds, spinner.Tick, m.startScanCmd())
			}

		// 模拟预演：支持 Ctrl+D (免输入法拦截)、d、D、以及输入法首字 "的"/"得"/"地"
		case "ctrl+d", "d", "D", "的", "得", "地":
			if m.state == stateDashboard && m.selectedCount() > 0 {
				m.state = stateCleaning
				cmds = append(cmds, spinner.Tick, m.startCleanCmd(true))
			}

		// 重新扫描：支持 Ctrl+R (免输入法拦截)、r、R、以及输入法首字 "人"/"日"
		case "ctrl+r", "r", "R", "人", "日":
			if m.state == stateDashboard || m.state == stateDone {
				m.state = stateScanning
				cmds = append(cmds, spinner.Tick, m.startScanCmd())
			}
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) moveCursorUp() {
	if m.cursor > 0 {
		m.cursor--
		for m.cursor > 0 && m.flatItems[m.cursor].IsHeader {
			m.cursor--
		}
	}
}

func (m *Model) moveCursorDown() {
	if m.cursor < len(m.flatItems)-1 {
		m.cursor++
		for m.cursor < len(m.flatItems)-1 && m.flatItems[m.cursor].IsHeader {
			m.cursor++
		}
	}
}

func (m *Model) skipHeadersDown() {
	for m.cursor < len(m.flatItems) && m.flatItems[m.cursor].IsHeader {
		m.cursor++
	}
}

func (m *Model) jumpToNextGroup() {
	foundNext := false
	for i := m.cursor + 1; i < len(m.flatItems); i++ {
		if m.flatItems[i].IsHeader {
			// 跳到该 header 后的第一个有效条目
			target := i + 1
			for target < len(m.flatItems) && m.flatItems[target].IsHeader {
				target++
			}
			if target < len(m.flatItems) {
				m.cursor = target
				foundNext = true
				break
			}
		}
	}
	if !foundNext {
		// 循环回顶部
		m.cursor = 0
		m.skipHeadersDown()
	}
}

func (m *Model) jumpToPrevGroup() {
	for i := m.cursor - 2; i >= 0; i-- {
		if m.flatItems[i].IsHeader {
			target := i + 1
			for target < len(m.flatItems) && m.flatItems[target].IsHeader {
				target++
			}
			if target < len(m.flatItems) {
				m.cursor = target
				return
			}
		}
	}
}

func (m *Model) selectedCount() int {
	count := 0
	for _, fi := range m.flatItems {
		if !fi.IsHeader && fi.IsChecked {
			count++
		}
	}
	return count
}

func (m *Model) selectedBytes() int64 {
	var total int64
	for _, fi := range m.flatItems {
		if !fi.IsHeader && fi.IsChecked && fi.Item != nil {
			total += fi.Item.ReclaimableSize()
		}
	}
	return total
}

func (m *Model) toggleSelectAllSafe() {
	allSafeChecked := true
	for _, fi := range m.flatItems {
		if !fi.IsHeader && fi.Item != nil && fi.Item.Risk == model.RiskSafe && !fi.Item.IsProtected {
			if !fi.IsChecked {
				allSafeChecked = false
				break
			}
		}
	}

	for i := range m.flatItems {
		fi := &m.flatItems[i]
		if !fi.IsHeader && fi.Item != nil && fi.Item.Risk == model.RiskSafe && !fi.Item.IsProtected {
			fi.IsChecked = !allSafeChecked
		}
	}
}

func buildFlatItems(r *model.ScanReport) []FlatItem {
	var list []FlatItem
	if r == nil {
		return list
	}

	for _, g := range r.Groups {
		list = append(list, FlatItem{
			IsHeader: true,
			Group:    g,
		})
		for _, item := range g.Items {
			defaultChecked := item.Risk == model.RiskSafe && !item.IsProtected
			list = append(list, FlatItem{
				IsHeader:  false,
				Group:     g,
				Item:      item,
				IsChecked: defaultChecked,
			})
		}
	}
	return list
}

// ======================= 界面视图渲染 (Lip Gloss) =======================

var (
	subtleColor    = lipgloss.AdaptiveColor{Light: "#999999", Dark: "#666666"}
	highlightColor = lipgloss.AdaptiveColor{Light: "#06B6D4", Dark: "#22D3EE"} // Cyan
	lemonColor     = lipgloss.AdaptiveColor{Light: "#EAB308", Dark: "#FACC15"} // Lemon Yellow
	safeColor      = lipgloss.AdaptiveColor{Light: "#16A34A", Dark: "#4ADE80"} // Green
	rebuildColor   = lipgloss.AdaptiveColor{Light: "#CA8A04", Dark: "#FDE047"} // Yellow
	cautionColor   = lipgloss.AdaptiveColor{Light: "#EA580C", Dark: "#FB923C"} // Orange

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#0284C7")).
			Padding(0, 2)

	headerBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(subtleColor).
			Padding(0, 1)

	groupHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#38BDF8")).
				MarginTop(1)

	cursorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(highlightColor)

	detailBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#0284C7")).
			Padding(0, 1)

	keyHelpStyle = lipgloss.NewStyle().
			Foreground(subtleColor)

	keyBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(highlightColor)

	scrollCueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FACC15")).
			Italic(true)
)

func (m Model) View() string {
	switch m.state {
	case stateScanning:
		return m.viewScanning()
	case stateDashboard:
		return m.viewDashboard()
	case stateCleaning:
		return m.viewCleaning()
	case stateDone:
		return m.viewDone()
	default:
		return ""
	}
}

func (m Model) viewScanning() string {
	var b strings.Builder
	b.WriteString("\n\n")
	b.WriteString(titleStyle.Render("🍋 DevLemon "+version.Version) + "\n\n")
	b.WriteString(fmt.Sprintf("  %s \033[1;36m%s\033[0m\n\n", m.spinner.View(), i18n.T("Deep scanning system and development environments...", "正在全方位深度扫描系统与开发环境...")))
	b.WriteString("  ⚡ " + i18n.T("Inspecting Docker BuildKit cache & dangling volumes", "并发排查 Docker BuildKit 缓存与孤立数据卷") + "\n")
	b.WriteString("  ⚡ " + i18n.T("Detecting iOS Simulators with active shield protection", "感知 iOS 模拟器运行状态（运行态避让保护已加锁）") + "\n")
	b.WriteString("  ⚡ " + i18n.T("Discovering projects and linked worktrees", "查找项目及关联工作树") + "\n")
	b.WriteString("  ⚡ " + i18n.T("16 concurrent workers sizing build & dependency directories", "16 线程并行统计 target/、.build、node_modules 体积") + "\n")
	b.WriteString("  ⚡ " + i18n.T("Analyzing package manager cache layers (Go, npm, uv, brew)", "分析 Go、npm、uv、Homebrew 等包管理器下载层") + "\n\n")
	b.WriteString(keyHelpStyle.Render("  " + i18n.T("Multithreaded scanning in progress, please wait...", "扫描正在毫秒级多线程推进中，请稍候...")))
	return b.String()
}

func (m Model) viewDashboard() string {
	var b strings.Builder

	// 1. 顶部标题与磁盘容量状态
	title := titleStyle.Render("🍋 DevLemon " + version.Version)

	diskInfo := ""
	if m.report != nil {
		diskInfo = fmt.Sprintf(i18n.T("Total Disk: %s  |  Used: %s  |  Free: %s [%d%%]", "磁盘总容量: %s  |  已用: %s  |  可用: %s [%d%%]"),
			model.FormatBytes(m.report.DiskTotal),
			model.FormatBytes(m.report.DiskUsed),
			model.FormatBytes(m.report.DiskFree),
			m.report.DiskCapacityPercent,
		)
	}

	selectedSummary := fmt.Sprintf(i18n.T("Selected: %d items / \033[1;33m%s\033[0m", "已选: %d 项 / \033[1;33m%s\033[0m"), m.selectedCount(), model.FormatBytes(m.selectedBytes()))

	// 当前光标位置与条目总数提示
	navInfo := fmt.Sprintf(i18n.T("Item: [%d / %d]  |  Press [Tab] to jump categories", "条目位置: [%d / %d]  |  按 [Tab] 在分类间极速跳转"), m.cursor+1, len(m.flatItems))

	headerContent := fmt.Sprintf("%s\n%s\n%s  |  \033[36m%s\033[0m", title, diskInfo, selectedSummary, navInfo)
	b.WriteString(headerBoxStyle.Render(headerContent))
	b.WriteString("\n")
	if m.statusMsg != "" {
		b.WriteString(m.statusMsg + "\n")
	}

	// 2. 列表区域与动态高度计算
	if len(m.flatItems) == 0 {
		b.WriteString("\n  " + i18n.T("🎉 Awesome! No reclaimable items found, your disk is sparkling clean!", "🎉 太棒了！未发现可清理的冗余项目，磁盘非常干净！") + "\n\n")
	} else {
		// 根据终端高度动态计算可视行数（保证大屏幕看到更多，小屏幕不截断）
		maxVisible := m.height - 15
		if maxVisible < 10 {
			maxVisible = 10
		}
		if maxVisible > 25 {
			maxVisible = 25
		}

		startIdx := 0
		if m.cursor > maxVisible/2 {
			startIdx = m.cursor - maxVisible/2
		}
		endIdx := startIdx + maxVisible
		if endIdx > len(m.flatItems) {
			endIdx = len(m.flatItems)
			startIdx = endIdx - maxVisible
			if startIdx < 0 {
				startIdx = 0
			}
		}

		// 向上滚动提示
		if startIdx > 0 {
			b.WriteString(scrollCueStyle.Render(fmt.Sprintf(i18n.T("    ▲ ... Scroll up to view %d more items ...", "    ▲ ... 向上滚动查看上方 %d 项 ..."), startIdx)))
			b.WriteString("\n")
		}

		// 动态自适应标题宽度（保证多层目录完整展示，大屏幕看更全）
		titleWidth := m.width - 32
		if titleWidth < 36 {
			titleWidth = 36
		}
		if titleWidth > 68 {
			titleWidth = 68
		}

		for i := startIdx; i < endIdx; i++ {
			fi := m.flatItems[i]
			if fi.IsHeader {
				b.WriteString(groupHeaderStyle.Render(fmt.Sprintf(" %s", fi.Group.Title)))
				b.WriteString("\n")
				continue
			}

			pointer := "  "
			if i == m.cursor {
				pointer = cursorStyle.Render("❯ ")
			}

			check := "[ ]"
			if fi.Item.IsProtected {
				check = "🔒 "
			} else if fi.IsChecked {
				check = "[\033[32m✓\033[0m]"
			}

			riskBadge := fmt.Sprintf("\033[32m[%s]\033[0m", i18n.T("Safe", "安全"))
			switch fi.Item.Risk {
			case model.RiskRebuildable:
				riskBadge = fmt.Sprintf("\033[33m[%s]\033[0m", i18n.T("Rebuild", "重构"))
			case model.RiskCaution:
				riskBadge = fmt.Sprintf("\033[31m[%s]\033[0m", i18n.T("Caution", "谨慎"))
			}
			if fi.Item.IsProtected {
				riskBadge = fmt.Sprintf("\033[36m[%s]\033[0m", i18n.T("Protected", "保护"))
			}

			titleStr := truncateMiddle(fi.Item.Title, titleWidth)
			line := fmt.Sprintf("%s%s %-*s %10s  %s", pointer, check, titleWidth, titleStr, fi.Item.SizeFormatted, riskBadge)
			if i == m.cursor {
				line = lipgloss.NewStyle().Bold(true).Render(line)
			}
			b.WriteString(line)
			b.WriteString("\n")
		}

		// 向下滚动提示
		if endIdx < len(m.flatItems) {
			remaining := len(m.flatItems) - endIdx
			b.WriteString(scrollCueStyle.Render(fmt.Sprintf(i18n.T("    ▼ ... Scroll down for more items (%d remaining, press Tab to jump) ...", "    ▼ ... 向下滚动查看更多项目 (还有 %d 项，按 Tab 直接跳转) ..."), remaining)))
			b.WriteString("\n")
		}

		// 3. 当前选中项的详细说明面板
		if m.cursor < len(m.flatItems) {
			curr := m.flatItems[m.cursor]
			if !curr.IsHeader && curr.Item != nil {
				var d strings.Builder
				d.WriteString(fmt.Sprintf("\033[1m%s\033[0m (%s)\n", curr.Item.Title, curr.Item.SizeFormatted))
				if curr.Item.IsSharedStorage {
					d.WriteString(fmt.Sprintf("%s: \033[36m%s\033[0m (%s: \033[1;32m%s\033[0m)\n",
						i18n.T("Storage", "存储模式"),
						i18n.T("pnpm Shared / APFS CoW Clone", "pnpm 共享存储 (APFS 克隆)"),
						i18n.T("Est. Reclaimable", "预计释放"),
						model.FormatBytes(curr.Item.ReclaimableSize()),
					))
				}
				d.WriteString(fmt.Sprintf("%s: %s\n", i18n.T("Description", "说明"), curr.Item.Description))
				if curr.Item.Path != "" {
					d.WriteString(fmt.Sprintf("%s: %s\n", i18n.T("Path", "路径"), curr.Item.Path))
				}
				if curr.Item.IsProtected {
					d.WriteString(fmt.Sprintf("\033[32m%s: %s\033[0m\n", i18n.T("Protected Reason", "保护理由"), curr.Item.ProtectReason))
				}
				b.WriteString(detailBoxStyle.Render(d.String()))
				b.WriteString("\n")
			}
		}
	}

	// 4. 底部快捷键指南
	helpBar := fmt.Sprintf(
		" %s %s | %s %s | %s %s | %s %s | %s %s | %s %s | %s %s",
		keyBadgeStyle.Render("[Space]"), i18n.T("Toggle", "切换"),
		keyBadgeStyle.Render("[Tab]"), i18n.T("Jump", "跳组"),
		keyBadgeStyle.Render("[Ctrl+A]"), i18n.T("All Safe", "全选"),
		keyBadgeStyle.Render("[Enter]"), i18n.T("Clean", "清理"),
		keyBadgeStyle.Render("[Ctrl+D]"), i18n.T("Dry Run", "预演"),
		keyBadgeStyle.Render("[Ctrl+R]"), i18n.T("Rescan", "重扫"),
		keyBadgeStyle.Render("[Esc/Q]"), i18n.T("Quit", "退出"),
	)
	b.WriteString(keyHelpStyle.Render(helpBar))
	b.WriteString("\n")

	return b.String()
}

func (m Model) viewCleaning() string {
	var b strings.Builder
	b.WriteString("\n\n")
	b.WriteString(titleStyle.Render(i18n.T("🍋 DevLemon - Cleaning in Progress", "🍋 DevLemon - 正在执行清理")) + "\n\n")
	b.WriteString(fmt.Sprintf("  %s \033[1;33m%s\033[0m\n\n", m.spinner.View(), i18n.T("Safely cleaning selected resources, please wait...", "正在安全清理已选资源，请稍候...")))
	b.WriteString("  • " + i18n.T("Reclaiming unneeded caches and project build artifacts", "释放无用缓存与项目构建产物") + "\n")
	b.WriteString("  • " + i18n.T("Triggering macOS APFS local snapshot thinning to free physical blocks", "联动请求 macOS APFS 本地快照薄化释放空间") + "\n\n")
	return b.String()
}

func (m Model) viewDone() string {
	var b strings.Builder
	b.WriteString("\n\n")

	if m.isDryRun {
		b.WriteString(titleStyle.Render(i18n.T("🔍 DevLemon - Dry Run Completed", "🔍 DevLemon - 模拟预演完成")) + "\n\n")
		b.WriteString(fmt.Sprintf("  • "+i18n.T("Items simulated: %d items", "预演跳过项数: %d 项")+"\n", m.cleanedCount))
		b.WriteString(fmt.Sprintf("  • "+i18n.T("Estimated space to reclaim: \033[1;32m%s\033[0m", "预计释放空间: \033[1;32m%s\033[0m")+"\n\n", model.FormatBytes(m.cleanedBytes)))
		b.WriteString("  " + i18n.T("(Dry run mode: no actual data deleted)", "(预演模式未删除任何实际数据)") + "\n\n")
	} else {
		b.WriteString(titleStyle.Render(i18n.T("🎉 DevLemon - Cleanup Complete!", "🎉 DevLemon - 清理圆满完成！")) + "\n\n")
		b.WriteString(m.summary)
		b.WriteString("  • " + i18n.T("APFS local snapshot purge request sent successfully.", "APFS 本地快照释放请求已成功触发。") + "\n\n")
	}

	b.WriteString(keyHelpStyle.Render("  " + i18n.T("[Enter] Rescan  |  [Esc / Q] Quit", "[Enter] 重新扫描  |  [Esc / Q] 退出程序") + "\n"))
	return b.String()
}

func truncate(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}

func truncateMiddle(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen < 10 {
		return string(runes[:maxLen])
	}
	headLen := (maxLen - 3) / 2
	tailLen := maxLen - 3 - headLen
	return string(runes[:headLen]) + "..." + string(runes[len(runes)-tailLen:])
}

// RunTUI 启动 Bubble Tea TUI 主程序
func RunTUI(cfg *config.Config) error {
	p := tea.NewProgram(NewModel(cfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
