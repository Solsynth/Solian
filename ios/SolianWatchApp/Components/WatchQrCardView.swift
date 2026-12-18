//
//  WatchQrCardView.swift
//  Solian Watch App
//
//  Responsive QR code card for 40mm–49mm Apple Watch screens with guaranteed
//  white quiet zone, optional centered avatar, and ShareLink support.
//

import SwiftUI
import WatchKit

struct WatchQrCardView: View {
    let payload: String
    var title: String? = nil
    var subtitle: String? = nil
    var caption: String? = nil
    var avatarUrl: String? = nil
    var avatarName: String = ""
    var shareURL: URL? = nil
    var accessibilityLabel: String = "QR Code"

    @State private var qrImage: UIImage?

    /// Adapts cleanly to 40mm (162pt) through 49mm Ultra (205pt) screens.
    private var qrDimension: CGFloat {
        let screenWidth = WKInterfaceDevice.current().screenBounds.width
        return min(156, max(116, screenWidth - 44))
    }

    var body: some View {
        VStack(spacing: 8) {
            ZStack {
                if let qrImage {
                    Image(uiImage: qrImage)
                        .interpolation(.none)
                        .resizable()
                        .scaledToFit()
                        .frame(width: qrDimension, height: qrDimension)
                        .padding(8)
                        .background(Color.white, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                        .accessibilityLabel(accessibilityLabel)
                } else {
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .fill(.ultraThinMaterial)
                        .frame(width: qrDimension + 16, height: qrDimension + 16)
                        .overlay { ProgressView() }
                }

                if avatarUrl != nil || !avatarName.isEmpty, qrImage != nil {
                    WatchAvatarView(urlString: avatarUrl, name: avatarName, size: 28)
                        .padding(3)
                        .background(Color.white, in: Circle())
                        .shadow(color: .black.opacity(0.18), radius: 2)
                }
            }

            if let title, !title.isEmpty {
                Text(title)
                    .font(.headline)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }

            if let subtitle, !subtitle.isEmpty {
                Text(subtitle)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }

            if let caption, !caption.isEmpty {
                Text(caption)
                    .font(.system(.caption2, design: .monospaced))
                    .foregroundStyle(.tertiary)
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
            }

            if let shareURL {
                ShareLink(item: shareURL) {
                    Label(L10n.accountQrShare, systemImage: "square.and.arrow.up")
                }
                .buttonStyle(.bordered)
                .controlSize(.mini)
            }
        }
        .task(id: payload) {
            let dim = qrDimension * WKInterfaceDevice.current().screenScale
            let text = payload
            let rendered = await Task.detached(priority: .userInitiated) {
                makeQRImage(text: text, dimension: dim, ecl: .high)
            }.value
            self.qrImage = rendered
        }
    }
}
