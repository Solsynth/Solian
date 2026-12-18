//
//  ChatStickerContent.swift
//  Solian Watch App
//
//  Cached sticker placeholder parser & renderer with index-unique segment IDs
//  and shared InAppWebPresenter.
//

import SwiftUI

let kStickerPlaceholderRegex = try! NSRegularExpression(
    pattern: #":([-\w]*\+[-\w]*):"#
)

func isStandaloneStickerContent(_ content: String) -> Bool {
    guard content.contains("+"), content.contains(":") else { return false }
    let ns = content as NSString
    let matches = kStickerPlaceholderRegex.matches(in: content, range: NSRange(location: 0, length: ns.length))
    guard matches.count == 1 else { return false }
    let match = matches[0]
    let before = ns.substring(to: match.range.location)
    let after = ns.substring(from: match.range.location + match.range.length)
    return before.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        && after.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
}

struct StickerContentSegment: Identifiable, Equatable {
    enum Kind: Equatable {
        case text(String)
        case sticker(identifier: String)
    }

    let id: String
    let kind: Kind
}

private final class StickerSegmentCache: @unchecked Sendable {
    static let shared = StickerSegmentCache()

    private final class Box: NSObject {
        let segments: [StickerContentSegment]
        init(_ segments: [StickerContentSegment]) { self.segments = segments }
    }

    private let cache: NSCache<NSString, Box> = {
        let c = NSCache<NSString, Box>()
        c.countLimit = 250
        return c
    }()

    func segments(for content: String) -> [StickerContentSegment] {
        guard !content.isEmpty else { return [] }
        // Fast path: no sticker syntax at all
        if !content.contains("+") || !content.contains(":") {
            return [StickerContentSegment(id: "0-t", kind: .text(content))]
        }
        let key = content as NSString
        if let hit = cache.object(forKey: key) {
            return hit.segments
        }

        let ns = content as NSString
        let matches = kStickerPlaceholderRegex.matches(in: content, range: NSRange(location: 0, length: ns.length))
        guard !matches.isEmpty else {
            let single = [StickerContentSegment(id: "0-t", kind: .text(content))]
            cache.setObject(Box(single), forKey: key)
            return single
        }

        var segments: [StickerContentSegment] = []
        var cursor = 0
        var idx = 0
        for match in matches {
            if match.range.location > cursor {
                let text = ns.substring(with: NSRange(location: cursor, length: match.range.location - cursor))
                if !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    segments.append(StickerContentSegment(id: "\(idx)-t", kind: .text(text)))
                    idx += 1
                }
            }
            let identifier = ns.substring(with: match.range(at: 1))
            segments.append(StickerContentSegment(id: "\(idx)-s-\(identifier)", kind: .sticker(identifier: identifier)))
            idx += 1
            cursor = match.range.location + match.range.length
        }
        if cursor < ns.length {
            let text = ns.substring(from: cursor)
            if !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                segments.append(StickerContentSegment(id: "\(idx)-t", kind: .text(text)))
            }
        }

        cache.setObject(Box(segments), forKey: key)
        return segments
    }
}

func parseStickerContent(_ content: String) -> [StickerContentSegment] {
    StickerSegmentCache.shared.segments(for: content)
}

struct ChatStickerContent: View {
    let content: String
    var isOwn: Bool = false

    private var textColor: Color { isOwn ? .white : .primary }
    private let standaloneDimension: CGFloat = 104
    private let inlineDimension: CGFloat = 24

    var body: some View {
        let segments = parseStickerContent(content)
        if segments.count == 1, case .sticker(let identifier) = segments[0].kind {
            StickerRenderView(identifier: identifier, dimension: standaloneDimension)
        } else if segments.contains(where: { if case .sticker = $0.kind { return true }; return false }) {
            mixedContent(segments)
        } else {
            MessageText(text: content, color: textColor)
        }
    }

    @ViewBuilder
    private func mixedContent(_ segments: [StickerContentSegment]) -> some View {
        FlowLayout(alignment: .leading, spacing: 3) {
            ForEach(segments) { segment in
                switch segment.kind {
                case .text(let text):
                    ForEach(Array(text.split(separator: " ").enumerated()), id: \.offset) { _, word in
                        MessageText(text: String(word), color: textColor)
                    }
                case .sticker(let identifier):
                    StickerRenderView(identifier: identifier, dimension: inlineDimension)
                }
            }
        }
    }
}

private struct MessageText: View {
    let text: String
    let color: Color

    var body: some View {
        if let url = Self.detectLink(in: text) {
            Button {
                Haptics.click()
                InAppWebPresenter.shared.present(url: url)
            } label: {
                Text(text)
                    .font(.system(size: 14))
                    .foregroundStyle(color)
                    .underline()
            }
            .buttonStyle(.plain)
            .accessibilityAddTraits(.isLink)
            .accessibilityLabel("\(text): \(L10n.linkOpenHere)")
        } else {
            Text(text)
                .font(.system(size: 14))
                .foregroundStyle(color)
        }
    }

    private static func detectLink(in text: String) -> URL? {
        guard text.hasPrefix("http://") || text.hasPrefix("https://"),
              let url = URL(string: text),
              url.host != nil else { return nil }
        return url
    }
}

struct StickerRenderView: View {
    let identifier: String
    var dimension: CGFloat

    @State private var sticker: SnSticker?

    var body: some View {
        Group {
            if let sticker {
                StickerImageView(file: sticker.image, dimension: dimension)
            } else {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(.quaternary)
                    .frame(width: dimension, height: dimension)
                    .overlay(ProgressView().controlSize(.mini))
            }
        }
        .task(id: identifier) {
            guard let token = AppState.shared.token,
                  let serverUrl = AppState.shared.serverUrl else { return }
            sticker = await StickerStore.shared.resolve(
                identifier: identifier,
                token: token,
                serverUrl: serverUrl
            )
        }
    }
}
