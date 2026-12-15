import SwiftUI
import AppKit

public struct MenuBarPopoverView: View {
    @ObservedObject var state = AppState.shared
    @ObservedObject var monitor = SystemMonitor.shared
    var onOpenMainWindow: () -> Void

    @State private var isSettingsHovered = false
    @State private var isPowerHovered = false
    @State private var showMemoryPanel = false

    public init(onOpenMainWindow: @escaping () -> Void) {
        self.onOpenMainWindow = onOpenMainWindow
    }

    public var body: some View {
        VStack(spacing: 14) {
            // MARK: - 1. 顶栏标题与快捷设置/退出按钮
            HStack(alignment: .center) {
                HStack(spacing: 6) {
                    HeroLemonIcon(size: 18)
                    Text("DevLemon")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(.primary)
                }

                Spacer()

                HStack(spacing: 6) {
                    Button {
                        SettingsWindowController.shared.show()
                    } label: {
                        Image(systemName: "gearshape")
                            .font(.system(size: 12.5))
                            .foregroundColor(isSettingsHovered ? .primary : .secondary)
                            .frame(width: 24, height: 24)
                            .background(
                                Circle()
                                    .fill(isSettingsHovered ? Color.white.opacity(0.12) : Color.clear)
                            )
                    }
                    .buttonStyle(.plain)
                    .onHover { isSettingsHovered = $0 }
                    .help("偏好设置")

                    Button {
                        NSApplication.shared.terminate(nil)
                    } label: {
                        Image(systemName: "power")
                            .font(.system(size: 11.5))
                            .foregroundColor(isPowerHovered ? .red : .secondary)
                            .frame(width: 24, height: 24)
                            .background(
                                Circle()
                                    .fill(isPowerHovered ? Color.red.opacity(0.16) : Color.clear)
                            )
                    }
                    .buttonStyle(.plain)
                    .onHover { isPowerHovered = $0 }
                    .help("退出 DevLemon")
                }
            }

            if let receipt = state.pendingReceipt {
                PendingReceiptNotice(receipt: receipt, dismiss: state.dismissPendingReceipt)
            }

            // MARK: - 2. 快速清理
            quickCleanCard

            // MARK: - 3. 三大硬件指标微卡片 (点击可联动系统活动监视器)
            HStack(spacing: 10) {
                CircularGaugeView(
                    title: "CPU",
                    percent: monitor.cpuUsage,
                    subtitle: monitor.cpuSubtitle,
                    tintColor: .blue,
                    onTap: {
                        openActivityMonitor()
                    }
                )
                .help("点击打开系统活动监视器")

                CircularGaugeView(
                    title: "内存",
                    percent: monitor.memoryUsage,
                    subtitle: monitor.memorySubtitle,
                    tintColor: .orange,
                    onTap: {
                        withAnimation(.easeInOut(duration: 0.2)) { showMemoryPanel.toggle() }
                    }
                )
                .help(showMemoryPanel ? "点击收起应用内存占用" : "点击查看各应用内存占用")

                CircularGaugeView(
                    title: "主盘",
                    percent: monitor.diskUsagePercent,
                    subtitle: monitor.diskSubtitle,
                    tintColor: .green,
                    onTap: {
                        onOpenMainWindow()
                    }
                )
                .help("点击进入深度清理")
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 2)

            // MARK: - 4. 应用内存占用面板（点击内存仪表展开）/ 实时网络波形图
            if showMemoryPanel {
                AppMemoryPanel {
                    withAnimation(.easeInOut(duration: 0.2)) { showMemoryPanel = false }
                }
                .transition(.opacity)
            } else {
                NetworkSpeedGraph()
            }

            // MARK: - 5. 底部主操作区 (深度清理 & 打开主面板)
            HStack(spacing: 10) {
                Button {
                    onOpenMainWindow()
                    state.startScan()
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "sparkles")
                        Text("深度清理")
                            .font(.system(size: 13, weight: .bold))
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
                    .background(
                        LinearGradient(
                            colors: [Color(red: 0.98, green: 0.88, blue: 0.25), Color(red: 0.90, green: 0.72, blue: 0.10)],
                            startPoint: .topLeading,
                            endPoint: .bottomTrailing
                        )
                    )
                    .foregroundColor(.black)
                    .cornerRadius(8)
                    .shadow(color: Color.yellow.opacity(0.3), radius: 4, y: 2)
                }
                .buttonStyle(.plain)

                Button {
                    onOpenMainWindow()
                } label: {
                    Text("打开主面板")
                        .font(.system(size: 13, weight: .medium))
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                        .background(Color.white.opacity(0.08))
                        .foregroundColor(.primary)
                        .cornerRadius(8)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(16)
        .frame(width: 320)
        .fixedSize(horizontal: false, vertical: true)
        // MenuBarExtra 窗口只在打开时按内容定高，展开内存面板后需手动同步窗口高度，否则内容上下被裁切
        .background(
            GeometryReader { geo in
                PopoverWindowHeightSync(height: geo.size.height)
            }
        )
        .background(
            WindowVisibilityTracker { isVisible in
                let shouldBeActive = isVisible || MainWindowController.shared.isWindowVisible
                if SystemMonitor.shared.isDetailViewActive != shouldBeActive {
                    SystemMonitor.shared.isDetailViewActive = shouldBeActive
                }
            }
        )
        .onAppear {
            SystemMonitor.shared.isDetailViewActive = true
            state.refreshSafeReclaimableSize()
        }
        .onDisappear {
            SystemMonitor.shared.isDetailViewActive = MainWindowController.shared.isWindowVisible
        }
    }

    // MARK: - 快速清理顶部卡片
    private var quickCleanCard: some View {
        HStack(spacing: 12) {
            // 左侧：科技柠檬微晶六边形
            HexagonLemonBadge(size: 42)

            // 中间：数值与状态描述
            VStack(alignment: .leading, spacing: 3) {
                switch state.quickCleanStatus {
                case .cleaning:
                    Text("清理中...")
                        .font(.system(size: 18, weight: .bold, design: .rounded))
                        .foregroundColor(.primary)
                    Text("正在安全释放缓存")
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)

                case .result(let result):
                    Label(result.outcome.title, systemImage: result.outcome.icon)
                        .font(.headline)
                        .foregroundColor(result.outcome.tint)
                    if result.success {
                        Text("可用空间净变化：\(result.changeText)").font(.caption)
                    } else if let message = result.errors?.first {
                        Text(message).font(.caption).lineLimit(2).help(message)
                    }
                    if let path = result.receiptPath, !path.isEmpty {
                        Button("查看收据") {
                            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
                        }.buttonStyle(.link).font(.caption)
                    }
                case .unavailable(let message):
                    Label("未收到清理结果", systemImage: "info.circle")
                        .font(.headline).foregroundColor(.orange)
                    Text(message).font(.caption).lineLimit(2).help(message)

                case .idle:
                    if state.safeReclaimableBytes > 0 {
                        Text(ByteFormatter.format(state.safeReclaimableBytes))
                            .font(.system(size: 22, weight: .bold, design: .rounded))
                            .foregroundColor(.primary)
                        Text("安全垃圾可清理")
                            .font(.system(size: 11))
                            .foregroundColor(.secondary)
                        runningSkippedHint
                    } else if state.hasCheckedSafeClean {
                        Text("0 B")
                            .font(.system(size: 22, weight: .bold, design: .rounded))
                            .foregroundColor(.primary)
                        Text("系统保持最佳状态")
                            .font(.system(size: 11))
                            .foregroundColor(.secondary)
                        runningSkippedHint
                    } else {
                        Text("检测中...")
                            .font(.system(size: 18, weight: .bold, design: .rounded))
                            .foregroundColor(.primary)
                        Text("正在快速排查缓存")
                            .font(.system(size: 11))
                            .foregroundColor(.secondary)
                    }
                }
            }

            Spacer()

            // 右侧：一键快速清理按钮
            quickCleanButton
        }
        .padding(12)
        .background(
            RoundedRectangle(cornerRadius: 10)
                .fill(Color.white.opacity(0.045))
                .overlay(
                    RoundedRectangle(cornerRadius: 10)
                        .stroke(Color.white.opacity(0.08), lineWidth: 1)
                )
        )
    }

    // MARK: - 快速清理按钮
    /// 运行中应用的缓存与待安装更新包不进入快速清理，提示用户其体积，避免与其他清理工具对比时产生困惑
    @ViewBuilder
    private var runningSkippedHint: some View {
        if state.runningSkippedBytes > 0 {
            Text("另 \(ByteFormatter.format(state.runningSkippedBytes)) 因应用运行中已跳过")
                .font(.system(size: 10))
                .foregroundColor(.secondary.opacity(0.75))
                .lineLimit(1)
                .help("正在运行的应用（浏览器、编辑器等）的缓存与待安装更新包不会被快速清理，退出应用后会自动计入；也可在深度清理中手动勾选")
        }
    }

    private var quickCleanButton: some View {
        SwiftUI.Group {
            switch state.quickCleanStatus {
            case .cleaning:
                ProgressView()
                    .scaleEffect(0.85)
                    .frame(width: 60, height: 28)
                    .background(Color.white.opacity(0.08))
                    .cornerRadius(6)

            case .result, .unavailable:
                Button {
                    state.dismissQuickResult()
                } label: {
                    Image(systemName: "xmark").frame(width: 24, height: 24)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关闭清理结果")
                .help("关闭清理结果并刷新缓存大小")

            case .idle:
                let canClean = state.safeReclaimableBytes > 0
                Button {
                    if canClean {
                        state.startQuickClean()
                    } else {
                        state.refreshSafeReclaimableSize()
                    }
                } label: {
                    Text(canClean ? "清理" : "很干净")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(canClean ? .white : .secondary)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 6)
                        .background(
                            canClean
                                ? LinearGradient(
                                    colors: [
                                        Color(red: 0.18, green: 0.82, blue: 0.48),
                                        Color(red: 0.12, green: 0.70, blue: 0.38)
                                    ],
                                    startPoint: .top,
                                    endPoint: .bottom
                                )
                                : LinearGradient(
                                    colors: [Color.white.opacity(0.08)],
                                    startPoint: .top,
                                    endPoint: .bottom
                                )
                        )
                        .cornerRadius(6)
                        .shadow(color: canClean ? Color.green.opacity(0.3) : Color.clear, radius: 4, y: 1.5)
                }
                .buttonStyle(.plain)
                .disabled(!canClean && state.hasCheckedSafeClean)
                .help(canClean ? "核对缓存清理计划" : "没有可清理的低风险缓存")
            }
        }
    }

    private func openActivityMonitor() {
        if let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.apple.ActivityMonitor") {
            NSWorkspace.shared.open(url)
        } else {
            let path = "/System/Applications/Utilities/Activity Monitor.app"
            NSWorkspace.shared.open(URL(fileURLWithPath: path))
        }
    }
}

// MARK: - 浮窗高度同步：保持顶边贴住菜单栏，向下伸缩
struct PopoverWindowHeightSync: NSViewRepresentable {
    var height: CGFloat

    func makeNSView(context: Context) -> NSView { NSView() }

    func updateNSView(_ nsView: NSView, context: Context) {
        let target = height
        DispatchQueue.main.async {
            guard let window = nsView.window, target > 0 else { return }
            let current = window.contentRect(forFrameRect: window.frame).height
            guard abs(current - target) > 0.5 else { return }
            var frame = window.frame
            let top = frame.maxY
            frame.size.height = window.frameRect(forContentRect: NSRect(x: 0, y: 0, width: frame.width, height: target)).height
            frame.origin.y = top - frame.size.height
            window.setFrame(frame, display: true, animate: false)
        }
    }
}

// MARK: - 窗口显隐状态精确感知组件
public struct WindowVisibilityTracker: NSViewRepresentable {
    public var onVisibilityChanged: (Bool) -> Void

    public init(onVisibilityChanged: @escaping (Bool) -> Void) {
        self.onVisibilityChanged = onVisibilityChanged
    }

    public func makeNSView(context: Context) -> NSView {
        let view = VisibilityObservingView()
        view.onVisibilityChanged = onVisibilityChanged
        return view
    }

    public func updateNSView(_ nsView: NSView, context: Context) {}

    private final class VisibilityObservingView: NSView {
        var onVisibilityChanged: ((Bool) -> Void)?
        private var lastReported: Bool?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            evaluateVisibility()

            guard let window = self.window else { return }
            NotificationCenter.default.removeObserver(self)

            NotificationCenter.default.addObserver(
                self,
                selector: #selector(onWindowChanged),
                name: NSWindow.didChangeOcclusionStateNotification,
                object: window
            )
            NotificationCenter.default.addObserver(
                self,
                selector: #selector(onWindowChanged),
                name: NSWindow.didBecomeKeyNotification,
                object: window
            )
            NotificationCenter.default.addObserver(
                self,
                selector: #selector(onWindowChanged),
                name: NSWindow.didResignKeyNotification,
                object: window
            )
        }

        @objc private func onWindowChanged() {
            evaluateVisibility()
        }

        private func evaluateVisibility() {
            guard let window = self.window else {
                report(false)
                return
            }
            let isVisible = window.isVisible && window.occlusionState.contains(.visible)
            report(isVisible)
        }

        private func report(_ val: Bool) {
            if lastReported != val {
                lastReported = val
                DispatchQueue.main.async { [weak self] in
                    self?.onVisibilityChanged?(val)
                }
            }
        }

        deinit {
            NotificationCenter.default.removeObserver(self)
        }
    }
}

