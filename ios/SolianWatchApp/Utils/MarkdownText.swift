//
//  MarkdownText.swift
//  Solian Watch App
//
//  High-performance Markdown & HTML renderer with pre-compiled regexes,
//  bounded NSCache memoization, inline sticker support, and shared in-app web presenter.
//

import SwiftUI

// MARK: - Markdown Cache

final class MarkdownCache: @unchecked Sendable {
    static let shared = MarkdownCache()

    private final class Box<T>: NSObject {
        let value: T
        init(_ value: T) { self.value = value }
    }

    private let htmlCache: NSCache<NSString, NSString> = {
        let c = NSCache<NSString, NSString>()
        c.countLimit = 120
        return c
    }()

    private let attributedCache: NSCache<NSString, Box<AttributedString>> = {
        let c = NSCache<NSString, Box<AttributedString>>()
        c.countLimit = 200
        return c
    }()

    func cachedHTMLToMarkdown(_ html: String) -> String {
        let key = html as NSString
        if let hit = htmlCache.object(forKey: key) {
            return hit as String
        }
        let converted = MarkdownText.htmlToMarkdown(html)
        htmlCache.setObject(converted as NSString, forKey: key)
        return converted
    }

    func cachedAttributedMarkdown(_ markdown: String) -> AttributedString {
        let key = markdown as NSString
        if let hit = attributedCache.object(forKey: key) {
            return hit.value
        }
        let parsed = (try? AttributedString(
            markdown: markdown,
            options: AttributedString.MarkdownParsingOptions(interpretedSyntax: .inlineOnlyPreservingWhitespace)
        )) ?? (try? AttributedString(markdown: markdown)) ?? AttributedString(markdown)
        attributedCache.setObject(Box(parsed), forKey: key)
        return parsed
    }

    func clear() {
        htmlCache.removeAllObjects()
        attributedCache.removeAllObjects()
    }
}

// MARK: - MarkdownText View

struct MarkdownText: View {
    let content: String
    var lineLimit: Int? = nil
    var isHTML: Bool = false

    private let standaloneDimension: CGFloat = 92
    private let inlineDimension: CGFloat = 22

    private var source: String {
        isHTML ? MarkdownCache.shared.cachedHTMLToMarkdown(content) : content
    }

    var body: some View {
        renderedContent
            .environment(\.openURL, OpenURLAction { url in
                InAppWebPresenter.shared.present(url: url) ? .handled : .systemAction
            })
    }

    @ViewBuilder
    private var renderedContent: some View {
        let segments = parseStickerContent(source)
        if segments.count == 1, case .sticker(let identifier) = segments[0].kind {
            StickerRenderView(identifier: identifier, dimension: standaloneDimension)
        } else if segments.contains(where: { if case .sticker = $0.kind { return true }; return false }) {
            mixedContent(segments)
        } else {
            Text(MarkdownCache.shared.cachedAttributedMarkdown(source))
                .lineLimit(lineLimit)
        }
    }

    @ViewBuilder
    private func mixedContent(_ segments: [StickerContentSegment]) -> some View {
        FlowLayout(alignment: .leading, spacing: 3) {
            ForEach(segments) { segment in
                switch segment.kind {
                case .text(let text):
                    let attributed = MarkdownCache.shared.cachedAttributedMarkdown(text)
                    ForEach(Array(Self.markdownWords(attributed).enumerated()), id: \.offset) { _, word in
                        Text(word)
                            .lineLimit(1)
                            .fixedSize()
                    }
                case .sticker(let identifier):
                    StickerRenderView(identifier: identifier, dimension: inlineDimension)
                }
            }
        }
    }

    private static func markdownWords(_ attributed: AttributedString) -> [AttributedString] {
        var words: [AttributedString] = []
        var currentStart = attributed.startIndex
        var i = attributed.startIndex
        while i < attributed.endIndex {
            let next = attributed.index(afterCharacter: i)
            let ch = attributed.characters[i]
            if ch == " " || ch == "\n" || ch == "\t" {
                if currentStart < i {
                    words.append(AttributedString(attributed[currentStart..<i]))
                }
                i = next
                currentStart = i
                continue
            }
            i = next
        }
        if currentStart < attributed.endIndex {
            words.append(AttributedString(attributed[currentStart..<attributed.endIndex]))
        }
        return words
    }

    // MARK: - Pre-compiled HTML Regexes

    private static let anchorRegex = try? NSRegularExpression(
        pattern: #"<a\s+href="([^"]*)"[^>]*>([^<]*)</a>"#,
        options: [.caseInsensitive]
    )
    private static let stripTagsRegex = try? NSRegularExpression(pattern: #"<[^>]+>"#)
    private static let multiNewlineRegex = try? NSRegularExpression(pattern: #"\n{3,}"#)

    static func htmlToMarkdown(_ html: String) -> String {
        guard html.contains("<") || html.contains("&") else {
            return html.trimmingCharacters(in: .whitespacesAndNewlines)
        }

        var text = html
        let replacements: [(String, String)] = [
            ("<pre>", "```\n"), ("</pre>", "\n```"),
            ("<code>", "`"), ("</code>", "`"),
            ("</p>", "\n\n"), ("<p>", ""),
            ("<br>", "\n"), ("<br/>", "\n"), ("<br />", "\n"),
            ("\r\n", "\n"),
            ("<strong>", "**"), ("</strong>", "**"),
            ("<b>", "**"), ("</b>", "**"),
            ("<i>", "*"), ("</i>", "*"),
            ("<em>", "*"), ("</em>", "*"),
            ("<u>", ""), ("</u>", ""),
            ("<blockquote>", "> "), ("</blockquote>", "\n"),
            ("<li>", "- "), ("</li>", "\n"),
            ("<ul>", ""), ("</ul>", ""),
            ("<ol>", ""), ("</ol>", "")
        ]
        for (target, replacement) in replacements {
            if text.contains(target) {
                text = text.replacingOccurrences(of: target, with: replacement)
            }
        }

        for level in 1...6 {
            let open = "<h\(level)>"
            if text.contains(open) {
                text = text.replacingOccurrences(of: open, with: String(repeating: "#", count: level) + " ")
                text = text.replacingOccurrences(of: "</h\(level)>", with: "\n\n")
            }
        }

        if let anchorRegex {
            let range = NSRange(text.startIndex..., in: text)
            text = anchorRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "[$2]($1)")
        }
        if let stripTagsRegex {
            let range = NSRange(text.startIndex..., in: text)
            text = stripTagsRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "")
        }
        if let multiNewlineRegex {
            let range = NSRange(text.startIndex..., in: text)
            text = multiNewlineRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "\n\n")
        }

        let entities: [(String, String)] = [
            ("&amp;", "&"), ("&lt;", "<"), ("&gt;", ">"),
            ("&quot;", "\""), ("&#39;", "'"), ("&nbsp;", " ")
        ]
        for (entity, value) in entities where text.contains(entity) {
            text = text.replacingOccurrences(of: entity, with: value)
        }
        return text.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
