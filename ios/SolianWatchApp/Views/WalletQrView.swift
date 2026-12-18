//
//  WalletQrView.swift
//  Solian Watch App
//
//  Responsive Wallet transfer QR sheet using WatchQrCardView.
//

import SwiftUI

struct WalletQrView: View {
    let wallet: SnWatchWallet

    private var transferURI: String? {
        guard let publicId = wallet.publicId, !publicId.isEmpty else { return nil }
        return "solian://wallet/transfer?publicId=\(publicId)"
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                if let uri = transferURI, let publicId = wallet.publicId {
                    WatchQrCardView(
                        payload: uri,
                        title: wallet.name,
                        subtitle: L10n.walletQrPublicIdLabel,
                        caption: publicId,
                        shareURL: URL(string: uri),
                        accessibilityLabel: L10n.walletQrTitle
                    )
                    .padding(.horizontal, 6)
                    .padding(.vertical, 8)
                } else {
                    WatchEmptyStateView(
                        icon: "qrcode",
                        title: L10n.walletQrPublicIdNotEnabled,
                        message: L10n.walletQrPublicIdNotEnabledHint
                    )
                }
            }
            .navigationTitle(L10n.walletQrTitle)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.wallet, allowWallpaper: false)
        }
    }
}
