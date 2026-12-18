//
//  AccountQrView.swift
//  Solian Watch App
//
//  Responsive Solarpass QR card using WatchQrCardView (guarantees white quiet
//  zone and fits 40mm–49mm Apple Watch screens without clipping).
//

import SwiftUI

struct AccountQrView: View {
    let account: SnAccount

    private var profileURLString: String {
        "https://solian.app/accounts/\(account.name)"
    }

    var body: some View {
        ScrollView {
            WatchQrCardView(
                payload: profileURLString,
                title: account.nick.isEmpty ? account.name : account.nick,
                subtitle: "@\(account.name)",
                avatarUrl: account.profile?.picture?.id,
                avatarName: account.nick.isEmpty ? account.name : account.nick,
                shareURL: URL(string: profileURLString),
                accessibilityLabel: L10n.accountQrTitle
            )
            .padding(.horizontal, 6)
            .padding(.vertical, 8)
        }
        .navigationTitle(L10n.accountQrTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.account)
    }
}
