//
//  ImageLoader.swift
//  Solian Watch App
//
//  High-performance Kingfisher image loader with @Observable, true Swift
//  Concurrency task cancellation, single-pass WebP + downsampling, and safe
//  watchOS memory caps.
//

import SwiftUI
import Observation
import Kingfisher
import KingfisherWebP
#if os(watchOS)
import WatchKit
#endif

@MainActor
@Observable
final class ImageLoader {
    var image: Image?
    var uiImage: UIImage?
    var errorMessage: String?
    var isLoading = false

    @ObservationIgnored
    private var currentTask: DownloadTask?

    init() {}

    deinit {
        currentTask?.cancel()
    }

    func loadImage(
        from initialUrl: URL,
        token: String,
        targetSize: CGSize? = nil,
        allowFullResolution: Bool = false
    ) async {
        currentTask?.cancel()
        isLoading = true
        errorMessage = nil

        let modifier = AnyModifier { request in
            var r = request
            if !token.isEmpty {
                r.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
            r.setValue("SolianWatch/2.0", forHTTPHeaderField: "User-Agent")
            return r
        }

        #if os(watchOS)
        let scale = WKInterfaceDevice.current().screenScale
        #else
        let scale: CGFloat = 2.0
        #endif

        let effectiveSize: CGSize? = allowFullResolution
            ? targetSize
            : (targetSize ?? CGSize(width: 220, height: 220))

        var options: KingfisherOptionsInfo = [
            .requestModifier(modifier),
            .backgroundDecode,
            .scaleFactor(scale)
        ]

        if let size = effectiveSize {
            let pixelSize = CGSize(width: size.width * scale, height: size.height * scale)
            let processor = WebPProcessor.default |> ResizingImageProcessor(referenceSize: pixelSize, mode: .aspectFit)
            options.append(.processor(processor))
        } else {
            options.append(.processor(WebPProcessor.default))
            options.append(.cacheOriginalImage)
        }

        let primaryResult = await retrieve(url: initialUrl, options: options)
        if Task.isCancelled {
            isLoading = false
            return
        }

        switch primaryResult {
        case .success(let value):
            self.uiImage = value.image
            self.image = Image(uiImage: value.image)
            self.isLoading = false
        case .failure(let error):
            if error.isTaskCancelled {
                self.isLoading = false
                return
            }
            // Fallback for formats WebPProcessor / ResizingImageProcessor can't decode directly
            var fallbackOptions: KingfisherOptionsInfo = [
                .requestModifier(modifier),
                .processor(DefaultImageProcessor.default),
                .backgroundDecode,
                .scaleFactor(scale)
            ]
            if effectiveSize == nil {
                fallbackOptions.append(.cacheOriginalImage)
            }

            let fallbackResult = await retrieve(url: initialUrl, options: fallbackOptions)
            if Task.isCancelled {
                self.isLoading = false
                return
            }
            switch fallbackResult {
            case .success(let value):
                self.uiImage = value.image
                self.image = Image(uiImage: value.image)
            case .failure(let fallbackError):
                if !fallbackError.isTaskCancelled {
                    self.errorMessage = fallbackError.localizedDescription
                    print("[ImageLoader] Failed to load \(initialUrl.absoluteString): \(fallbackError.localizedDescription)")
                }
            }
            self.isLoading = false
        }
    }

    private func retrieve(
        url: URL,
        options: KingfisherOptionsInfo
    ) async -> Result<RetrieveImageResult, KingfisherError> {
        await withTaskCancellationHandler {
            await withCheckedContinuation { continuation in
                self.currentTask = KingfisherManager.shared.retrieveImage(
                    with: url,
                    options: options
                ) { result in
                    continuation.resume(returning: result)
                }
            }
        } onCancel: {
            Task { @MainActor [weak self] in
                self?.currentTask?.cancel()
            }
        }
    }

    func cancel() {
        currentTask?.cancel()
        currentTask = nil
    }

    static func clearCache() {
        let cache = KingfisherManager.shared.cache
        cache.clearMemoryCache()
        cache.clearDiskCache()
    }
}
