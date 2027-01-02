//
//  VideoPlayerView.swift
//  Solian Watch App
//
//  AVKit VideoPlayer with @State-owned AVPlayer (never recreated in body)
//  and proper bearer auth header + teardown on disappear.
//

import SwiftUI
import AVFoundation
import AVKit

struct VideoPlayerView: View {
    let videoUrl: URL

    @State private var player: AVPlayer?

    var body: some View {
        Group {
            if let player {
                VideoPlayer(player: player)
                    .ignoresSafeArea()
            } else {
                WatchLoadingView()
            }
        }
        .onAppear {
            guard player == nil else { return }
            let headers: [String: String] = {
                if let token = AppState.shared.token, !token.isEmpty {
                    return ["Authorization": "Bearer \(token)"]
                }
                return [:]
            }()
            let asset = AVURLAsset(url: videoUrl, options: ["AVURLAssetHTTPHeaderFieldsKey": headers])
            let newPlayer = AVPlayer(playerItem: AVPlayerItem(asset: asset))
            self.player = newPlayer
            newPlayer.play()
        }
        .onDisappear {
            player?.pause()
            player = nil
        }
    }
}
