//
//  DeviceApprovalQrView.swift
//  Solian Watch App
//
//  Responsive QR sheet for OAuth device-flow approval using WatchQrCardView.
//

import SwiftUI

struct DeviceApprovalQrView: View {
    let device: StandaloneAuthService.DeviceCode

    private var payload: String {
        device.verificationUriComplete ?? device.verificationUri
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                WatchQrCardView(
                    payload: payload,
                    title: device.userCode,
                    subtitle: L10n.signInQrHint,
                    accessibilityLabel: L10n.signInQrAccessibility
                )
                .padding(.horizontal, 6)
                .padding(.vertical, 8)
            }
            .navigationTitle(L10n.signInQrRow)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.signIn, allowWallpaper: false)
        }
    }
}
