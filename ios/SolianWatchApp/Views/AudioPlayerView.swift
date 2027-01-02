//
//  AudioPlayerView.swift
//  Solian Watch App
//
//  Thin wrapper delegating to the unified WatchAudioPlayerView.
//

import SwiftUI

struct AudioPlayerView: View {
    let audioUrl: URL
    let filename: String
    var isCompact: Bool = false

    var body: some View {
        WatchAudioPlayerView(
            url: audioUrl,
            title: isCompact ? nil : filename,
            seed: audioUrl.absoluteString,
            isCompact: isCompact,
            foregroundColor: .primary,
            activeBarColor: .accentColor
        )
        .padding(.horizontal, isCompact ? 8 : 10)
        .padding(.vertical, isCompact ? 6 : 8)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(.ultraThinMaterial)
        )
    }
}
