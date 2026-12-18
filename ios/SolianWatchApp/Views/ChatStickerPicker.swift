//
//  ChatStickerPicker.swift
//  Solian Watch App
//
//  Native watchOS sticker picker wrapped in NavigationStack with downsampled
//  stickers and haptic feedback.
//

import SwiftUI

struct StickerPickerView: View {
    let store: StickerStore
    let onPick: (SnStickerPack, SnSticker) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var selectedIndex = 0

    private var packs: [SnStickerPack] { store.packs }

    var body: some View {
        NavigationStack {
            Group {
                if store.isLoadingPacks && packs.isEmpty {
                    WatchLoadingView()
                } else if !packs.isEmpty {
                    if packs.count == 1 {
                        packPage(packs[0])
                    } else {
                        TabView(selection: $selectedIndex) {
                            ForEach(Array(packs.enumerated()), id: \.element.id) { index, pack in
                                packPage(pack)
                                    .tag(index)
                            }
                        }
                        .tabViewStyle(.page)
                    }
                } else if store.loadError != nil {
                    WatchEmptyStateView(icon: "exclamationmark.triangle", title: L10n.stickersUnavailable)
                } else {
                    WatchEmptyStateView(icon: "face.smiling", title: L10n.stickersNoPacks)
                }
            }
            .navigationTitle(L10n.stickersTitle)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
        }
    }

    @ViewBuilder
    private func packPage(_ pack: SnStickerPack) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                packHeader(pack)

                if pack.stickers.isEmpty {
                    Text(L10n.stickersNoStickersInPack)
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity)
                        .padding(.top, 12)
                } else {
                    LazyVGrid(
                        columns: [GridItem(.adaptive(minimum: 48), spacing: 8)],
                        spacing: 8
                    ) {
                        ForEach(pack.stickers) { sticker in
                            Button {
                                Haptics.click()
                                onPick(pack, sticker)
                                dismiss()
                            } label: {
                                StickerImageView(file: sticker.image, dimension: 48)
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(sticker.name ?? sticker.slug)
                        }
                    }
                }
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 6)
        }
    }

    private func packHeader(_ pack: SnStickerPack) -> some View {
        HStack(spacing: 8) {
            if let icon = pack.icon ?? pack.stickers.first?.image {
                StickerImageView(file: icon, dimension: 26)
                    .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            }
            VStack(alignment: .leading, spacing: 1) {
                Text(pack.name)
                    .font(.caption.weight(.semibold))
                    .lineLimit(1)
                if let description = pack.description, !description.isEmpty {
                    Text(description)
                        .font(.system(size: 10))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                } else {
                    Text(String(format: L10n.stickersStickerCount, pack.stickers.count))
                        .font(.system(size: 10))
                        .foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 0)
        }
    }
}
