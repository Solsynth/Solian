//
//  ImageViewer.swift
//  Solian Watch App
//
//  Native watchOS fullscreen image viewer with Digital Crown zoom,
//  double-tap zoom, clamped pan, and modern .toolbar controls.
//

import SwiftUI

struct ImageViewer: View {
    let imageUrl: URL

    @Environment(\.dismiss) private var dismiss
    @State private var imageLoader = ImageLoader()

    @State private var scale: CGFloat = 1.0
    @State private var crownScale: Double = 1.0
    @State private var offset: CGSize = .zero
    @State private var lastOffset: CGSize = .zero
    @State private var showChrome = true

    private let minScale: CGFloat = 0.75
    private let maxScale: CGFloat = 4.0

    var body: some View {
        GeometryReader { geo in
            ZStack {
                Color.black.ignoresSafeArea()

                if let image = imageLoader.image {
                    image
                        .resizable()
                        .scaledToFit()
                        .scaleEffect(scale)
                        .offset(offset)
                        .frame(width: geo.size.width, height: geo.size.height)
                        .contentShape(Rectangle())
                        .onTapGesture(count: 2) {
                            Haptics.click()
                            withAnimation(.spring(response: 0.28, dampingFraction: 0.8)) {
                                if scale > 1.25 {
                                    resetTransform()
                                } else {
                                    scale = 2.5
                                    crownScale = 2.5
                                }
                            }
                        }
                        .onTapGesture {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                showChrome.toggle()
                            }
                        }
                        .gesture(
                            DragGesture(minimumDistance: 8)
                                .onChanged { value in
                                    let maxX = (geo.size.width * (scale - 1)) / 2
                                    let maxY = (geo.size.height * (scale - 1)) / 2
                                    let nextX = max(-maxX, min(maxX, lastOffset.width + value.translation.width))
                                    let nextY = max(-maxY, min(maxY, lastOffset.height + value.translation.height))
                                    offset = CGSize(width: nextX, height: nextY)
                                }
                                .onEnded { _ in
                                    lastOffset = offset
                                },
                            including: scale > 1.01 ? .all : .subviews
                        )
                } else if imageLoader.isLoading {
                    WatchLoadingView(message: L10n.imageViewerLoading)
                } else {
                    WatchErrorStateView(
                        message: imageLoader.errorMessage ?? L10n.imageViewerFailedToLoad,
                        retryTitle: L10n.imageViewerTryAgain
                    ) {
                        Task { await load() }
                    }
                }
            }
            .focusable()
            .digitalCrownRotation(
                $crownScale,
                from: Double(minScale),
                through: Double(maxScale),
                by: 0.08,
                sensitivity: .medium,
                isContinuous: false,
                isHapticFeedbackEnabled: SettingsStore.shared.hapticFeedback
            )
            .onChange(of: crownScale) { _, newValue in
                scale = CGFloat(newValue)
                if scale <= 1.01 {
                    offset = .zero
                    lastOffset = .zero
                }
            }
        }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Haptics.click()
                    dismiss()
                } label: {
                    Image(systemName: "xmark")
                }
                .accessibilityLabel(L10n.accountCancel)
            }
            if showChrome {
                ToolbarItem(placement: .bottomBar) {
                    if abs(scale - 1.0) > 0.05 {
                        Button {
                            Haptics.click()
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.85)) {
                                resetTransform()
                            }
                        } label: {
                            Text(String(format: "%.1fx", scale))
                                .font(.system(.caption2, design: .rounded).monospacedDigit())
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)
                    }
                }
            }
        }
        .task(id: imageUrl) {
            await load()
        }
    }

    private func resetTransform() {
        scale = 1.0
        crownScale = 1.0
        offset = .zero
        lastOffset = .zero
    }

    private func load() async {
        let token = AppState.shared.token ?? ""
        await imageLoader.loadImage(
            from: imageUrl,
            token: token,
            targetSize: nil,
            allowFullResolution: true
        )
    }
}
