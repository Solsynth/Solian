//
//  WatchAudioPlayerView.swift
//  Solian Watch App
//
//  Unified AVPlayer audio & voice-message player for watchOS.
//  Replaces duplicated AudioPlayerView + VoiceMessageView implementations.
//

import SwiftUI
import AVFoundation
import Combine

struct WatchAudioPlayerView: View {
    let url: URL
    var title: String? = nil
    var knownDuration: TimeInterval? = nil
    var seed: String = ""
    var isCompact: Bool = false
    var foregroundColor: Color = .primary
    var activeBarColor: Color = .accentColor

    @State private var player: AVPlayer?
    @State private var isPlaying = false
    @State private var isLoading = false
    @State private var currentTime: TimeInterval = 0
    @State private var duration: TimeInterval = 0
    @State private var timeObserver: Any?
    @State private var endObserver: NSObjectProtocol?
    @State private var cancellables = Set<AnyCancellable>()

    private var effectiveDuration: TimeInterval {
        if duration > 0 { return duration }
        return knownDuration ?? 0
    }

    private var progress: Double {
        guard effectiveDuration > 0 else { return 0 }
        return min(1, max(0, currentTime / effectiveDuration))
    }

    var body: some View {
        HStack(spacing: 8) {
            Button(action: togglePlayback) {
                ZStack {
                    Circle()
                        .fill(activeBarColor.opacity(0.22))
                        .frame(width: isCompact ? 28 : 34, height: isCompact ? 28 : 34)
                    if isLoading {
                        ProgressView()
                            .controlSize(.mini)
                    } else {
                        Image(systemName: isPlaying ? "pause.fill" : "play.fill")
                            .font(.system(size: isCompact ? 11 : 13, weight: .semibold))
                            .foregroundStyle(foregroundColor)
                    }
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(isPlaying ? L10n.voicePause : L10n.voicePlay)

            VStack(alignment: .leading, spacing: 3) {
                if let title, !title.isEmpty, !isCompact {
                    Text(title)
                        .font(.caption2.weight(.medium))
                        .foregroundStyle(foregroundColor)
                        .lineLimit(1)
                }

                VoiceWaveformView(
                    barCount: isCompact ? 16 : 22,
                    seed: seed.isEmpty ? url.absoluteString : seed,
                    progress: progress,
                    playedColor: activeBarColor,
                    idleColor: foregroundColor.opacity(0.28)
                )
                .frame(height: isCompact ? 16 : 20)

                HStack {
                    Text(WatchFormatters.playbackTime(currentTime))
                    Spacer(minLength: 4)
                    if effectiveDuration > 0 {
                        Text(WatchFormatters.playbackTime(effectiveDuration))
                    }
                }
                .font(.system(size: 9, design: .monospaced))
                .foregroundStyle(foregroundColor.opacity(0.75))
            }
        }
        .onDisappear {
            teardown()
        }
    }

    private func togglePlayback() {
        Haptics.click()
        if let player {
            if isPlaying {
                player.pause()
                isPlaying = false
            } else {
                if effectiveDuration > 0 && currentTime >= effectiveDuration - 0.15 {
                    player.seek(to: .zero)
                    currentTime = 0
                }
                configureAudioSession()
                player.play()
                isPlaying = true
            }
            return
        }

        isLoading = true
        configureAudioSession()

        let headers: [String: String] = {
            if let token = AppState.shared.token, !token.isEmpty {
                return ["Authorization": "Bearer \(token)"]
            }
            return [:]
        }()
        let asset = AVURLAsset(url: url, options: ["AVURLAssetHTTPHeaderFieldsKey": headers])
        let item = AVPlayerItem(asset: asset)
        let newPlayer = AVPlayer(playerItem: item)
        self.player = newPlayer

        item.publisher(for: \.status)
            .receive(on: DispatchQueue.main)
            .sink { status in
                switch status {
                case .readyToPlay:
                    let secs = item.duration.seconds
                    if secs.isFinite && secs > 0 {
                        self.duration = secs
                    }
                    self.isLoading = false
                case .failed:
                    self.isLoading = false
                    self.isPlaying = false
                default:
                    break
                }
            }
            .store(in: &cancellables)

        newPlayer.publisher(for: \.timeControlStatus)
            .receive(on: DispatchQueue.main)
            .sink { status in
                self.isPlaying = (status == .playing)
                if status == .playing {
                    self.isLoading = false
                }
            }
            .store(in: &cancellables)

        let interval = CMTime(seconds: 0.25, preferredTimescale: 600)
        timeObserver = newPlayer.addPeriodicTimeObserver(forInterval: interval, queue: .main) { time in
            let secs = time.seconds
            if secs.isFinite && secs >= 0 {
                self.currentTime = secs
            }
        }

        endObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemDidPlayToEndTime,
            object: item,
            queue: .main
        ) { _ in
            self.isPlaying = false
            self.currentTime = 0
            newPlayer.seek(to: .zero)
        }

        newPlayer.play()
    }

    private func configureAudioSession() {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .default)
        try? session.setActive(true)
    }

    private func teardown() {
        player?.pause()
        if let observer = timeObserver {
            player?.removeTimeObserver(observer)
            timeObserver = nil
        }
        if let endObserver {
            NotificationCenter.default.removeObserver(endObserver)
            self.endObserver = nil
        }
        cancellables.removeAll()
        player = nil
        isPlaying = false
        isLoading = false
    }
}
