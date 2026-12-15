import SwiftUI

struct PendingReceiptNotice: View {
    let receipt: PendingReceipt
    let dismiss: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "exclamationmark.triangle.fill").foregroundColor(.orange)
            Text("上次清理结果待核对").font(.callout.weight(.medium))
            Spacer(minLength: 0)
            Button("查看收据") {
                NSWorkspace.shared.activateFileViewerSelecting([receipt.file])
            }
            .buttonStyle(.link)
            .help("在访达中显示最近一份未完成的清理收据")
            Button(action: dismiss) {
                Image(systemName: "xmark").frame(width: 22, height: 22)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("暂时关闭提醒")
            .help("仅在本次运行中关闭此提醒")
        }
        .font(.caption)
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(Color.orange.opacity(0.12), in: RoundedRectangle(cornerRadius: 6))
    }
}
