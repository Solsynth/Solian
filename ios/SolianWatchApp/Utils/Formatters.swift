//
//  Formatters.swift
//  Solian Watch App
//
//  Shared, cached formatters to avoid per-render allocations inside SwiftUI body.
//

import Foundation

enum WatchFormatters {
    static let relativeDateAbbreviated: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .abbreviated
        return f
    }()

    static let relativeDateShort: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .short
        return f
    }()

    static let shortTime: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .none
        f.timeStyle = .short
        return f
    }()

    static let shortDate: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .short
        f.timeStyle = .none
        return f
    }()

    static let mediumDateShortTime: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .medium
        f.timeStyle = .short
        return f
    }()

    static let byteCount: ByteCountFormatter = {
        let f = ByteCountFormatter()
        f.allowedUnits = [.useKB, .useMB, .useGB]
        f.countStyle = .file
        return f
    }()

    static let iso8601: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    static func relativeString(for date: Date, abbreviated: Bool = true) -> String {
        let formatter = abbreviated ? relativeDateAbbreviated : relativeDateShort
        return formatter.localizedString(for: date, relativeTo: Date())
    }

    static func fileSize(_ bytes: Int) -> String {
        byteCount.string(fromByteCount: Int64(bytes))
    }

    static func playbackTime(_ seconds: TimeInterval) -> String {
        guard seconds.isFinite, seconds >= 0 else { return "0:00" }
        let total = Int(seconds.rounded(.down))
        let mins = total / 60
        let secs = total % 60
        return String(format: "%d:%02d", mins, secs)
    }

    static func compactAmount(_ raw: String) -> String {
        guard let value = Double(raw) else { return raw }
        let absVal = abs(value)
        if absVal >= 1_000_000 {
            return String(format: "%.1fM", value / 1_000_000)
        }
        if absVal >= 10_000 {
            return String(format: "%.1fK", value / 1_000)
        }
        if value.truncatingRemainder(dividingBy: 1) == 0 {
            return String(format: "%.0f", value)
        }
        return String(format: "%.2f", value)
    }
}
