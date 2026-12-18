//
//  CloudImageLinkerView.swift
//  Solian Watch App
//
//  Native watchOS sheet for picking an existing Drive image, with downsampled
//  grid thumbnails to stay within watchOS memory limits.
//

import SwiftUI

struct CloudImageLinkerView: View {
    let onSend: (SnCloudFile) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var files: [SnCloudFile] = []
    @State private var isLoading = false
    @State private var errorMessage: String?

    private var imageFiles: [SnCloudFile] {
        files.filter { ($0.mimeType ?? "").lowercased().hasPrefix("image/") }
    }

    var body: some View {
        NavigationStack {
            Group {
                if isLoading && imageFiles.isEmpty {
                    WatchLoadingView()
                } else if let errorMessage, imageFiles.isEmpty {
                    WatchErrorStateView(message: errorMessage) {
                        Task { await load() }
                    }
                } else if imageFiles.isEmpty {
                    WatchEmptyStateView(icon: "photo.stack", title: L10n.cloudImageNoImages)
                } else {
                    ScrollView {
                        LazyVGrid(
                            columns: [GridItem(.flexible(), spacing: 6), GridItem(.flexible(), spacing: 6)],
                            spacing: 6
                        ) {
                            ForEach(imageFiles) { file in
                                Button {
                                    Haptics.click()
                                    onSend(file)
                                    dismiss()
                                } label: {
                                    CloudImageThumb(file: file)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(6)
                    }
                }
            }
            .navigationTitle(L10n.cloudImageTitle)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
            .task {
                await load()
            }
        }
    }

    private func load() async {
        guard !isLoading else { return }
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }

        do {
            files = try await AppState.shared.networkService.fetchMyCloudFiles(
                token: token,
                serverUrl: serverUrl,
                offset: 0,
                take: 50
            )
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}

private struct CloudImageThumb: View {
    let file: SnCloudFile
    @State private var loader = ImageLoader()

    var body: some View {
        ZStack {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(.ultraThinMaterial)
            if let image = loader.image {
                image
                    .resizable()
                    .scaledToFill()
            } else if loader.isLoading {
                ProgressView().controlSize(.mini)
            } else {
                Image(systemName: "photo")
                    .foregroundStyle(.secondary)
            }
        }
        .frame(height: 68)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .task(id: file.id) {
            guard let serverUrl = AppState.shared.serverUrl,
                  let url = getAttachmentUrl(for: file.id, serverUrl: serverUrl) else { return }
            let token = AppState.shared.token ?? ""
            await loader.loadImage(from: url, token: token, targetSize: CGSize(width: 84, height: 84))
        }
    }
}
