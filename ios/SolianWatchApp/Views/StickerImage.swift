//
//  StickerImage.swift
//  Solian Watch App
//
//  Downsampled static & animated sticker rendering for watchOS.
//  Avoids synchronous disk I/O and replaces 60fps animation polling with
//  frame-rate-paced periodic TimelineView updates.
//

import SwiftUI
import Observation
import Kingfisher
import KingfisherWebP
import ImageIO
import WatchKit

struct DownsampledAnimatedProcessor: ImageProcessor {
    let maxPixelSize: CGFloat
    let identifier: String

    init(maxPixelSize: CGFloat) {
        self.maxPixelSize = max(32, min(maxPixelSize, 256))
        self.identifier = "com.solian.DownsampledAnimatedProcessor(\(Int(self.maxPixelSize)))"
    }

    func process(item: ImageProcessItem, options: KingfisherParsedOptionsInfo) -> KFCrossPlatformImage? {
        guard case .data(let data) = item else { return nil }
        return Self.decode(data: data, maxPixelSize: maxPixelSize)
    }

    private static func decode(data: Data, maxPixelSize: CGFloat) -> UIImage? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let frameCount = CGImageSourceGetCount(source)
        guard frameCount > 0 else { return nil }

        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceShouldCacheImmediately: true,
            kCGImageSourceThumbnailMaxPixelSize: maxPixelSize
        ]

        if frameCount > 1 {
            var frames: [UIImage] = []
            frames.reserveCapacity(frameCount)
            var totalDuration: TimeInterval = 0
            for index in 0..<frameCount {
                guard let cgImage = CGImageSourceCreateThumbnailAtIndex(source, index, options as CFDictionary) else {
                    return nil
                }
                frames.append(UIImage(cgImage: cgImage))
                totalDuration += frameDelay(source: source, index: index)
            }
            let duration = totalDuration > 0 ? totalDuration : Double(frames.count) / 10.0
            return UIImage.animatedImage(with: frames, duration: duration)
        }

        guard let cgImage = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else { return nil }
        return UIImage(cgImage: cgImage)
    }

    private static func frameDelay(source: CGImageSource, index: Int) -> TimeInterval {
        guard let properties = CGImageSourceCopyPropertiesAtIndex(source, index, nil) as? [CFString: Any],
              let gif = properties[kCGImagePropertyGIFDictionary] as? [CFString: Any] else {
            return 0.1
        }
        if let unclamped = gif[kCGImagePropertyGIFUnclampedDelayTime] as? Double, unclamped > 0 {
            return unclamped
        }
        if let delay = gif[kCGImagePropertyGIFDelayTime] as? Double, delay > 0 {
            return delay
        }
        return 0.1
    }
}

@MainActor
@Observable
final class StickerImageLoader {
    private(set) var frames: [UIImage] = []
    private(set) var duration: TimeInterval = 0
    private(set) var isLoading = false
    private(set) var errorMessage: String?

    @ObservationIgnored
    private var currentTask: DownloadTask?

    deinit {
        currentTask?.cancel()
    }

    func loadImage(from url: URL, token: String, targetDimension: CGFloat) async {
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

        let scale = WKInterfaceDevice.current().screenScale
        let processor = DownsampledAnimatedProcessor(
            maxPixelSize: ceil(targetDimension * scale)
        )

        let primaryResult = await retrieve(
            url: url,
            options: [
                .requestModifier(modifier),
                .processor(processor),
                .backgroundDecode,
                .cacheOriginalImage
            ]
        )

        if Task.isCancelled {
            isLoading = false
            return
        }

        switch primaryResult {
        case .success(let value):
            apply(value.image)
            isLoading = false
        case .failure(let error):
            if error.isTaskCancelled {
                isLoading = false
                return
            }
            let fallbackProcessor = WebPProcessor.default |> DownsamplingImageProcessor(
                size: CGSize(width: targetDimension, height: targetDimension)
            )
            let fallbackResult = await retrieve(
                url: url,
                options: [
                    .requestModifier(modifier),
                    .processor(fallbackProcessor),
                    .backgroundDecode,
                    .scaleFactor(scale)
                ]
            )
            if Task.isCancelled {
                isLoading = false
                return
            }
            switch fallbackResult {
            case .success(let value):
                apply(value.image)
            case .failure(let fallbackError):
                if !fallbackError.isTaskCancelled {
                    self.errorMessage = fallbackError.localizedDescription
                }
            }
            isLoading = false
        }
    }

    private func apply(_ image: UIImage) {
        if let imgs = image.images, imgs.count > 1 {
            self.frames = imgs
            self.duration = image.duration > 0 ? image.duration : Double(imgs.count) / 10.0
        } else {
            self.frames = [image]
            self.duration = 0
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
}

struct StickerImageView: View {
    let file: SnCloudFileReference?
    var dimension: CGFloat = 32
    var fallbackIcon: String = "face.smiling"

    @State private var loader = StickerImageLoader()

    var body: some View {
        Group {
            if loader.isLoading && loader.frames.isEmpty {
                placeholder
            } else if loader.frames.count > 1 {
                AnimatedFramesView(frames: loader.frames, duration: loader.duration)
                    .frame(width: dimension, height: dimension)
            } else if let frame = loader.frames.first {
                Image(uiImage: frame)
                    .resizable()
                    .scaledToFit()
                    .frame(width: dimension, height: dimension)
            } else {
                placeholder
            }
        }
        .task(id: "\(file?.id ?? "nil")-\(Int(dimension))") {
            guard let file,
                  let serverUrl = AppState.shared.serverUrl,
                  let token = AppState.shared.token,
                  let imageUrl = stickerFileURL(file, serverUrl: serverUrl) else { return }
            await loader.loadImage(from: imageUrl, token: token, targetDimension: dimension)
        }
    }

    private var placeholder: some View {
        RoundedRectangle(cornerRadius: 6, style: .continuous)
            .fill(.quaternary)
            .frame(width: dimension, height: dimension)
            .overlay(
                Image(systemName: fallbackIcon)
                    .font(.system(size: dimension * 0.36))
                    .foregroundStyle(.secondary)
            )
    }
}

/// Cycles animated sticker frames at the GIF's actual frame cadence rather than 60fps.
private struct AnimatedFramesView: View {
    let frames: [UIImage]
    let duration: TimeInterval

    private var frameDuration: TimeInterval {
        let count = max(frames.count, 1)
        let raw = duration / Double(count)
        return max(1.0 / 24.0, raw > 0 ? raw : 0.1)
    }

    var body: some View {
        TimelineView(.periodic(from: .now, by: frameDuration)) { timeline in
            let elapsed = timeline.date.timeIntervalSinceReferenceDate
            let count = max(frames.count, 1)
            let index = Int(elapsed / frameDuration) % count
            Image(uiImage: frames[max(0, min(index, frames.count - 1))])
                .resizable()
                .scaledToFit()
        }
    }
}

func stickerFileURL(_ file: SnCloudFileReference, serverUrl: String) -> URL? {
    if let urlString = file.url, !urlString.isEmpty {
        return URL(string: urlString)
    }
    return getAttachmentUrl(for: file.id, serverUrl: serverUrl)
}
