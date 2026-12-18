//
//  ChatComposerActions.swift
//  Solian Watch App
//
//  Native watchOS List-based attachment picker sheet (no black background
//  override or Spacer(32) hack).
//

import SwiftUI

struct ChatComposerActionsView: View {
    let onPickStickers: () -> Void
    let onPickVoice: () -> Void
    let onPickPhoto: () -> Void
    let onPickLinkedCloud: () -> Void

    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                actionRow(icon: "face.smiling", tint: .blue, label: L10n.composerStickers) {
                    onPickStickers()
                }
                actionRow(icon: "mic.fill", tint: .pink, label: L10n.composerVoice) {
                    onPickVoice()
                }
                actionRow(icon: "photo.fill", tint: .green, label: L10n.composerPhoto) {
                    onPickPhoto()
                }
                actionRow(icon: "link", tint: .purple, label: L10n.composerLinkCloud) {
                    onPickLinkedCloud()
                }
            }
            .listStyle(.carousel)
            .navigationTitle(L10n.panelChat)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
        }
    }

    private func actionRow(icon: String, tint: Color, label: String, action: @escaping () -> Void) -> some View {
        Button {
            Haptics.click()
            dismiss()
            action()
        } label: {
            HStack(spacing: 10) {
                ZStack {
                    Circle()
                        .fill(tint.gradient)
                        .frame(width: 32, height: 32)
                    Image(systemName: icon)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(.white)
                }
                Text(label)
                    .font(.body)
                    .lineLimit(1)
            }
            .padding(.vertical, 2)
        }
    }
}
