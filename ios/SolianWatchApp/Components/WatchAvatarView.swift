//
//  WatchAvatarView.swift
//  Solian Watch App
//
//  Unified downsampled circular avatar view for chat rooms, messages, posts,
//  publishers, and account profile. Replaces 4 duplicated avatar loaders.
//

import SwiftUI

struct WatchAvatarView: View {
    let urlString: String?
    let name: String
    var size: CGFloat = 28
    var iconFallback: String? = nil

    @State private var loader = ImageLoader()

    private var initial: String {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let first = trimmed.first else { return "?" }
        return String(first).uppercased()
    }

    private var resolvedURL: URL? {
        guard let raw = urlString, !raw.isEmpty else { return nil }
        if raw.hasPrefix("http://") || raw.hasPrefix("https://") {
            return URL(string: raw)
        }
        guard let serverUrl = AppState.shared.serverUrl else { return nil }
        return getAttachmentUrl(for: raw, serverUrl: serverUrl)
    }

    var body: some View {
        ZStack {
            if let image = loader.image {
                image
                    .resizable()
                    .scaledToFill()
            } else {
                Circle()
                    .fill(WatchTheme.avatarTint(for: name).gradient.opacity(0.85))
                if let iconFallback {
                    Image(systemName: iconFallback)
                        .font(.system(size: size * 0.44, weight: .semibold))
                        .foregroundStyle(.white)
                } else {
                    Text(initial)
                        .font(.system(size: size * 0.44, weight: .semibold, design: .rounded))
                        .foregroundStyle(.white)
                }
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .task(id: "\(urlString ?? "")-\(Int(size))") {
            guard let url = resolvedURL else { return }
            let token = AppState.shared.token ?? ""
            let target = CGSize(width: size * 1.5, height: size * 1.5)
            await loader.loadImage(from: url, token: token, targetSize: target)
        }
    }
}
