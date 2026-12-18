//
//  WatchTheme.swift
//  Solian Watch App
//
//  Native watchOS 11 visual language: color-coded containerBackground gradients
//  per destination, optional user wallpaper blending, and consistent spacing/radii.
//

import SwiftUI

enum WatchTheme {
    enum PanelTint {
        static let explore = Color.indigo
        static let chat = Color.teal
        static let agent = Color.purple
        static let notifications = Color.orange
        static let wallet = Color.mint
        static let account = Color.blue
        static let checkIn = Color.yellow
        static let countdown = Color.pink
        static let settings = Color.gray
        static let signIn = Color.cyan
    }

    static let cardCornerRadius: CGFloat = 14
    static let compactCardCornerRadius: CGFloat = 11
    static let bubbleCornerRadius: CGFloat = 15

    /// Deterministic subtle gradient color for avatar initials fallback.
    static func avatarTint(for seed: String) -> Color {
        let palette: [Color] = [.blue, .teal, .indigo, .purple, .pink, .orange, .mint, .cyan]
        let hash = seed.unicodeScalars.reduce(0) { ($0 &* 31) &+ Int($1.value) }
        return palette[abs(hash) % palette.count]
    }
}

/// Applies a watchOS 10+ navigation container background with a deep radial/linear
/// gradient (and optional user background image from SettingsStore).
private struct WatchContainerBackgroundModifier: ViewModifier {
    let color: Color
    let showWallpaper: Bool

    func body(content: Content) -> some View {
        let settings = SettingsStore.shared
        let effectiveColor = settings.resolvedAccentColor ?? color

        content.containerBackground(for: .navigation) {
            ZStack {
                if showWallpaper, let wallpaper = settings.backgroundImage {
                    Image(uiImage: wallpaper)
                        .resizable()
                        .scaledToFill()
                        .opacity(0.28)
                        .overlay(
                            LinearGradient(
                                colors: [
                                    Color.black.opacity(0.45),
                                    Color.black.opacity(0.82)
                                ],
                                startPoint: .top,
                                endPoint: .bottom
                            )
                        )
                } else {
                    LinearGradient(
                        colors: [
                            effectiveColor.opacity(0.32),
                            effectiveColor.opacity(0.10),
                            Color.black
                        ],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                }
            }
        }
    }
}

extension View {
    /// Applies a native watchOS navigation container background gradient.
    func watchContainerBackground(_ color: Color, allowWallpaper: Bool = true) -> some View {
        modifier(WatchContainerBackgroundModifier(color: color, showWallpaper: allowWallpaper))
    }

    /// Subtle translucent card surface suited for watchOS OLED displays.
    func watchCardStyle(cornerRadius: CGFloat = WatchTheme.cardCornerRadius) -> some View {
        self
            .padding(10)
            .background(
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(.ultraThinMaterial.opacity(0.75))
            )
    }
}
