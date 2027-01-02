//
//  AttachmentView.swift
//  Solian Watch App
//
//  Responsive, downsampled attachment renderer for posts and chat bubbles.
//  Fixes compact video navigation (routes to VideoPlayerView instead of
//  ImageViewer), removes AnyView, and uses cached WatchFormatters.fileSize.
//

import SwiftUI

struct AttachmentView: View {
    let attachment: SnCloudFile
    var isCompact: Bool = false

    @State private var imageLoader = ImageLoader()

    private var fileURL: URL? {
        guard let serverUrl = AppState.shared.serverUrl else { return nil }
        return getAttachmentUrl(for: attachment.id, serverUrl: serverUrl)
    }

    private var mimeType: String {
        (attachment.mimeType ?? "").lowercased()
    }

    private var previewHeight: CGFloat {
        isCompact ? 96 : 132
    }

    var body: some View {
        Group {
            if mimeType.hasPrefix("image/") {
                imageAttachment
            } else if mimeType.hasPrefix("video/") {
                videoAttachment
            } else if mimeType.hasPrefix("audio/") {
                audioAttachment
            } else {
                fileAttachment
            }
        }
    }

    // MARK: - Image

    @ViewBuilder
    private var imageAttachment: some View {
        if let url = fileURL {
            NavigationLink {
                ImageViewer(imageUrl: url)
            } label: {
                ZStack {
                    if let image = imageLoader.image {
                        Color.clear
                            .frame(maxWidth: .infinity)
                            .frame(height: previewHeight)
                            .overlay {
                                image
                                    .resizable()
                                    .scaledToFill()
                            }
                            .clipped()
                    } else if imageLoader.isLoading {
                        placeholderBox(icon: "photo", loading: true)
                    } else {
                        placeholderBox(icon: "photo.badge.exclamationmark", loading: false)
                    }
                }
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            .buttonStyle(.plain)
            .task(id: url) {
                let token = AppState.shared.token ?? ""
                await imageLoader.loadImage(
                    from: url,
                    token: token,
                    targetSize: CGSize(width: 180, height: previewHeight)
                )
            }
        } else {
            fileAttachment
        }
    }

    // MARK: - Video

    @ViewBuilder
    private var videoAttachment: some View {
        if let url = fileURL {
            NavigationLink {
                VideoPlayerView(videoUrl: url)
            } label: {
                ZStack {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(.ultraThinMaterial)
                        .frame(maxWidth: .infinity)
                        .frame(height: isCompact ? 76 : 104)

                    VStack(spacing: 4) {
                        Image(systemName: "play.circle.fill")
                            .font(.system(size: isCompact ? 26 : 32))
                            .foregroundStyle(.white)
                        if !attachment.name.isEmpty {
                            Text(attachment.name)
                                .font(.system(size: 10))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                                .padding(.horizontal, 8)
                        }
                    }
                }
            }
            .buttonStyle(.plain)
        } else {
            fileAttachment
        }
    }

    // MARK: - Audio

    @ViewBuilder
    private var audioAttachment: some View {
        if let url = fileURL {
            AudioPlayerView(
                audioUrl: url,
                filename: attachment.name.isEmpty ? L10n.attachmentFile : attachment.name,
                isCompact: isCompact
            )
        } else {
            fileAttachment
        }
    }

    // MARK: - Generic File

    private var fileAttachment: some View {
        HStack(spacing: 8) {
            Image(systemName: "doc.fill")
                .font(.caption)
                .foregroundStyle(.tint)
            VStack(alignment: .leading, spacing: 1) {
                Text(attachment.name.isEmpty ? L10n.attachmentFile : attachment.name)
                    .font(.caption2.weight(.medium))
                    .lineLimit(1)
                if attachment.size > 0 {
                    Text(WatchFormatters.fileSize(attachment.size))
                        .font(.system(size: 9))
                        .foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private func placeholderBox(icon: String, loading: Bool) -> some View {
        RoundedRectangle(cornerRadius: 10, style: .continuous)
            .fill(.ultraThinMaterial)
            .frame(maxWidth: .infinity)
            .frame(height: previewHeight)
            .overlay {
                if loading {
                    ProgressView().controlSize(.mini)
                } else {
                    Image(systemName: icon)
                        .font(.title3)
                        .foregroundStyle(.secondary)
                }
            }
    }
}
