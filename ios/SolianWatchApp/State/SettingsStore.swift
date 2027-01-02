//
//  SettingsStore.swift
//  Solian Watch App
//
//  Persists client-side settings for the watch app using @Observable for
//  granular SwiftUI view invalidation and file-backed background image storage.
//

import SwiftUI
import Observation

@MainActor
@Observable
final class SettingsStore {
    static let shared = SettingsStore()

    // MARK: - Keys

    private enum Key {
        static let hapticFeedback = "settings.hapticFeedback"
        static let showTimestamps = "settings.showTimestamps"
        static let autoRefresh = "settings.autoRefresh"
        static let languageCode = "settings.languageCode"
        static let accentColorName = "settings.accentColor"
        static let legacyBackgroundImage = "settings.backgroundImage"
    }

    struct AccentColorOption: Identifiable, Sendable {
        let id: String
        let label: String
        let color: Color
    }

    static let accentColorOptions: [AccentColorOption] = [
        AccentColorOption(id: "system",  label: "System",  color: .blue),
        AccentColorOption(id: "red",     label: "Red",     color: .red),
        AccentColorOption(id: "orange",  label: "Orange",  color: .orange),
        AccentColorOption(id: "yellow",  label: "Yellow",  color: .yellow),
        AccentColorOption(id: "green",   label: "Green",   color: .green),
        AccentColorOption(id: "teal",    label: "Teal",    color: .teal),
        AccentColorOption(id: "blue",    label: "Blue",    color: .blue),
        AccentColorOption(id: "indigo",  label: "Indigo",  color: .indigo),
        AccentColorOption(id: "purple",  label: "Purple",  color: .purple),
        AccentColorOption(id: "pink",    label: "Pink",    color: .pink),
    ]

    @ObservationIgnored
    private let defaults = UserDefaults.standard

    // MARK: - Observed settings

    var hapticFeedback: Bool {
        didSet { defaults.set(hapticFeedback, forKey: Key.hapticFeedback) }
    }

    var showTimestamps: Bool {
        didSet { defaults.set(showTimestamps, forKey: Key.showTimestamps) }
    }

    var autoRefresh: Bool {
        didSet { defaults.set(autoRefresh, forKey: Key.autoRefresh) }
    }

    var languageCode: String {
        didSet {
            defaults.set(languageCode, forKey: Key.languageCode)
            let resolved = languageCode == "system" ? nil : languageCode
            OverrideBundle.setLanguage(resolved)
        }
    }

    var accentColorName: String {
        didSet { defaults.set(accentColorName, forKey: Key.accentColorName) }
    }

    /// Cached decoded background image so SwiftUI views never re-decode JPEG on render.
    private(set) var backgroundImage: UIImage?

    var hasBackgroundImage: Bool { backgroundImage != nil }

    // MARK: - Derived helpers

    var resolvedAccentColor: Color? {
        guard accentColorName != "system" else { return nil }
        return Self.accentColorOptions.first(where: { $0.id == accentColorName })?.color
    }

    func tintColor(opacity: Double) -> Color {
        (resolvedAccentColor ?? .gray).opacity(opacity)
    }

    var currentLocale: Locale {
        if languageCode == "system" || languageCode.isEmpty {
            return .current
        }
        return Locale(identifier: languageCode)
    }

    // MARK: - Background image persistence (Application Support)

    private nonisolated static var backgroundImageURL: URL? {
        guard let dir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            return nil
        }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir.appendingPathComponent("watch_background.jpg")
    }

    /// Scales and saves the user's background image off the main thread.
    func setBackgroundImage(_ image: UIImage) {
        Task.detached(priority: .userInitiated) {
            let scaled = Self.scaleImage(image, maxDimension: 360)
            let data = scaled.jpegData(compressionQuality: 0.72)
            let decoded = data.flatMap { UIImage(data: $0) }
            if let data, let url = Self.backgroundImageURL {
                try? data.write(to: url, options: .atomic)
            }
            await MainActor.run {
                self.backgroundImage = decoded
            }
        }
    }

    func clearBackgroundImage() {
        backgroundImage = nil
        if let url = Self.backgroundImageURL {
            try? FileManager.default.removeItem(at: url)
        }
        defaults.removeObject(forKey: Key.legacyBackgroundImage)
    }

    // MARK: - Init

    private init() {
        self.hapticFeedback = defaults.object(forKey: Key.hapticFeedback) as? Bool ?? true
        self.showTimestamps = defaults.object(forKey: Key.showTimestamps) as? Bool ?? true
        self.autoRefresh = defaults.object(forKey: Key.autoRefresh) as? Bool ?? true
        self.languageCode = defaults.string(forKey: Key.languageCode) ?? "system"
        self.accentColorName = defaults.string(forKey: Key.accentColorName) ?? "system"

        // Load from Application Support, or migrate legacy UserDefaults blob once.
        if let url = Self.backgroundImageURL, let data = try? Data(contentsOf: url) {
            self.backgroundImage = UIImage(data: data)
        } else if let legacyData = defaults.data(forKey: Key.legacyBackgroundImage) {
            self.backgroundImage = UIImage(data: legacyData)
            if let url = Self.backgroundImageURL {
                try? legacyData.write(to: url, options: .atomic)
                defaults.removeObject(forKey: Key.legacyBackgroundImage)
            }
        }
    }

    // MARK: - About helpers

    var appVersion: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "?"
    }

    var buildNumber: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "?"
    }

    var bundleId: String {
        Bundle.main.bundleIdentifier ?? "unknown"
    }

    // MARK: - Image scaling

    private nonisolated static func scaleImage(_ image: UIImage, maxDimension: CGFloat) -> UIImage {
        guard let cgImage = image.cgImage, image.size.width > 0, image.size.height > 0 else {
            return image
        }
        let aspect = image.size.width / image.size.height
        let targetWidth = min(image.size.width, maxDimension)
        let targetHeight = max(1, targetWidth / aspect)
        let size = CGSize(width: targetWidth, height: targetHeight)
        guard let ctx = CGContext(
            data: nil,
            width: Int(targetWidth),
            height: Int(targetHeight),
            bitsPerComponent: 8,
            bytesPerRow: 0,
            space: CGColorSpaceCreateDeviceRGB(),
            bitmapInfo: CGImageAlphaInfo.premultipliedFirst.rawValue
        ) else { return image }
        ctx.interpolationQuality = .high
        ctx.draw(cgImage, in: CGRect(origin: .zero, size: size))
        guard let output = ctx.makeImage() else { return image }
        return UIImage(cgImage: output)
    }
}
