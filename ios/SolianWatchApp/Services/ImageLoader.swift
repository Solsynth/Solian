//
//  ImageLoader.swift
//  Solian Watch App
//
//  URLSession + ImageIO image loader with @Observable, task cancellation,
//  WebP decoding and watchOS memory caps. Ported from Solian's Kingfisher
//  based loader so the watch app builds without third-party packages.
//

import SwiftUI
import Observation
import ImageIO
#if os(watchOS)
import WatchKit
#endif

private final class WatchImageCache: @unchecked Sendable {
    static let shared = WatchImageCache()
    private let cache = NSCache<NSString, UIImage>()

    private init() {
        cache.totalCostLimit = 12 * 1024 * 1024
        cache.countLimit = 40
    }

    func image(for key: String) -> UIImage? { cache.object(forKey: key as NSString) }
    func store(_ image: UIImage, for key: String) {
        let cost = max(1, Int(image.size.width * image.size.height * image.scale * image.scale * 4))
        cache.setObject(image, forKey: key as NSString, cost: cost)
    }
    func clear() { cache.removeAllObjects() }
}

enum WatchImageDecoder {
    static func decode(data: Data, maxPixelSize: CGFloat?) -> UIImage? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceShouldCacheImmediately: true,
            kCGImageSourceThumbnailMaxPixelSize: maxPixelSize ?? 512
        ]
        if let cgImage = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) {
            return UIImage(cgImage: cgImage)
        }
        return UIImage(data: data)
    }

    static func fetch(url: URL, token: String) async throws -> Data {
        var request = URLRequest(url: url)
        request.timeoutInterval = 15
        if !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        request.setValue("SolianWatch/2.0", forHTTPHeaderField: "User-Agent")
        let (data, response) = try await URLSession.shared.data(for: request)
        if let http = response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            throw URLError(.badServerResponse)
        }
        return data
    }
}

@MainActor
@Observable
final class ImageLoader {
    var image: Image?
    var uiImage: UIImage?
    var errorMessage: String?
    var isLoading = false

    @ObservationIgnored
    private var currentTask: Task<Void, Never>?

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

        #if os(watchOS)
        let scale = WKInterfaceDevice.current().screenScale
        #else
        let scale: CGFloat = 2.0
        #endif
        let effectiveSize: CGSize? = allowFullResolution
            ? targetSize
            : (targetSize ?? CGSize(width: 220, height: 220))
        let maxPixel = effectiveSize.map { max($0.width, $0.height) * scale }

        let cacheKey = "\(initialUrl.absoluteString)#\(Int(maxPixel ?? 0))"
        if let cached = WatchImageCache.shared.image(for: cacheKey) {
            self.uiImage = cached
            self.image = Image(uiImage: cached)
            self.isLoading = false
            return
        }

        let task = Task { [weak self] in
            do {
                let data = try await WatchImageDecoder.fetch(url: initialUrl, token: token)
                guard !Task.isCancelled else { return }
                guard let decoded = WatchImageDecoder.decode(data: data, maxPixelSize: maxPixel) else {
                    throw URLError(.cannotDecodeContentData)
                }
                WatchImageCache.shared.store(decoded, for: cacheKey)
                await MainActor.run {
                    guard let self, !Task.isCancelled else { return }
                    self.uiImage = decoded
                    self.image = Image(uiImage: decoded)
                    self.isLoading = false
                }
            } catch {
                await MainActor.run {
                    guard let self, !Task.isCancelled else { return }
                    if !(error is CancellationError) {
                        self.errorMessage = error.localizedDescription
                    }
                    self.isLoading = false
                }
            }
        }
        currentTask = task
        await task.value
    }

    func cancel() {
        currentTask?.cancel()
        currentTask = nil
    }

    static func clearCache() {
        WatchImageCache.shared.clear()
    }
}
