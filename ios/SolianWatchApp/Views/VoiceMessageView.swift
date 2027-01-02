//
//  VoiceMessageView.swift
//  Solian Watch App
//
//  In-bubble voice message player delegating to the unified WatchAudioPlayerView.
//

import SwiftUI

struct VoiceMessageView: View {
    let message: SnChatMessage
    let isOwn: Bool
    var serverUrl: String? = nil

    private var voiceURL: URL? {
        if let raw = message.meta["voice_url"]?.value as? String, !raw.isEmpty {
            if raw.hasPrefix("http://") || raw.hasPrefix("https://") {
                return URL(string: raw)
            }
            if let base = serverUrl ?? AppState.shared.serverUrl {
                return getAttachmentUrl(for: raw, serverUrl: base)
            }
        }
        if let first = message.attachments.first,
           let base = serverUrl ?? AppState.shared.serverUrl {
            return getAttachmentUrl(for: first.id, serverUrl: base)
        }
        return nil
    }

    private var durationSeconds: TimeInterval? {
        if let ms = message.meta["duration_ms"]?.value as? Int, ms > 0 {
            return Double(ms) / 1000.0
        }
        if let ms = message.meta["duration_ms"]?.value as? Double, ms > 0 {
            return ms / 1000.0
        }
        return nil
    }

    var body: some View {
        if let url = voiceURL {
            WatchAudioPlayerView(
                url: url,
                knownDuration: durationSeconds,
                seed: message.id,
                isCompact: true,
                foregroundColor: isOwn ? .white : .primary,
                activeBarColor: isOwn ? .white : .accentColor
            )
            .frame(minWidth: 112)
        } else {
            Label(L10n.voiceAudioUnavailable, systemImage: "waveform.slash")
                .font(.caption2)
                .foregroundStyle(isOwn ? Color.white.opacity(0.8) : .secondary)
        }
    }
}
