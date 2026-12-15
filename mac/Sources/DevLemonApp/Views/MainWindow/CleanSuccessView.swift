import SwiftUI

public struct CleanSuccessView: View {
    @ObservedObject var state = AppState.shared
    @State private var checkmarkScale: CGFloat = 0.5
    @State private var opacity: Double = 0.0
    @State private var isDoneHovered: Bool = false

    public init() {}

    public var body: some View {
        VStack(spacing: 18) {
            Spacer()
            if let result = state.lastCleanResult {
                Image(systemName: result.success ? "checkmark.circle" : "info.circle")
                    .font(.system(size: 54, weight: .medium))
                    .foregroundColor(result.success ? .green : .orange)
                    .scaleEffect(checkmarkScale)

                VStack(spacing: 8) {
                    Text(result.success ? "清理完成" : result.changeText)
                        .font(.system(size: 24, weight: .bold, design: .rounded))
                    Text("已完成 \(result.cleanedCount) 项，完成项预计回收 \(ByteFormatter.format(result.completedEstimate ?? 0))")
                        .foregroundColor(.secondary)
                    if let message = result.errors?.first {
                        Text(message).foregroundColor(.orange).lineLimit(2).help(message)
                    }
                }
                .opacity(opacity)

                if let volumes = result.volumes, !volumes.isEmpty {
                    ScrollView {
                        VStack(spacing: 8) {
                            ForEach(volumes, id: \.device) { volume in
                                HStack(spacing: 12) {
                                    Text("卷 \(String(volume.device))")
                                    Text(volume.before.map(ByteFormatter.format) ?? "未知")
                                    Image(systemName: "arrow.right")
                                    Text(volume.after.map(ByteFormatter.format) ?? "未知")
                                    Text(volume.changeText).bold()
                                }.monospacedDigit()
                            }
                        }.frame(maxWidth: .infinity)
                    }.frame(height: min(94, CGFloat(volumes.count) * 28))
                    Text("卷可用空间净变化包含其他进程的读写，不等同于清理释放量。")
                        .font(.caption).foregroundColor(.secondary)
                }
                if let path = result.receiptPath, !path.isEmpty {
                    Button {
                        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
                    } label: {
                        Label("在访达中查看收据和恢复建议", systemImage: "doc.text")
                    }
                }
            }
            Spacer()

            // 完成按钮
            Button {
                state.resetToIdle()
            } label: {
                Text("完成")
                    .font(.system(size: 14, weight: .semibold))
                    .frame(width: 160)
                    .padding(.vertical, 9)
                    .background(
                        RoundedRectangle(cornerRadius: 8)
                            .fill(isDoneHovered ? Color.white.opacity(0.16) : Color.white.opacity(0.09))
                            .overlay(
                                RoundedRectangle(cornerRadius: 8)
                                    .stroke(Color.white.opacity(isDoneHovered ? 0.22 : 0.12), lineWidth: 1)
                            )
                    )
                    .foregroundColor(.primary)
            }
            .buttonStyle(.plain)
            .onHover { isDoneHovered = $0 }
            .padding(.bottom, 24)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onAppear {
            withAnimation(.spring(response: 0.5, dampingFraction: 0.6)) {
                checkmarkScale = 1.0
            }
            withAnimation(.easeIn(duration: 0.4).delay(0.2)) {
                opacity = 1.0
            }
        }
    }
}
