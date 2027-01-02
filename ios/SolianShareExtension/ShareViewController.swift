//
//  ShareViewController.swift
//  SolianShareExtension
//
//  Ported from Solian/ios/SolianShareExtension/ShareViewController.swift.
//  The Flutter app relied on the flutter_sharing_intent plugin's
//  FSIShareViewController to hand files to Dart; the native app copies the
//  shared payload into the app group and opens solian://share for Go to pick
//  up in compose/chat.
//

import UIKit
import UniformTypeIdentifiers
import Intents

final class ShareViewController: UIViewController {
    private let appGroupDefault = "group.solsynth.solian.next"
    private let pendingShareKey = "dev.solsynth.solian.pendingShare"
    private let pendingShareTargetKey = "dev.solsynth.solian.shareSuggestions.pendingRoomId"

    private let statusLabel = UILabel()
    private let spinner = UIActivityIndicatorView(style: .medium)

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        statusLabel.text = "Opening Solian…"
        statusLabel.font = .preferredFont(forTextStyle: .body)
        statusLabel.textAlignment = .center
        statusLabel.translatesAutoresizingMaskIntoConstraints = false
        spinner.translatesAutoresizingMaskIntoConstraints = false
        spinner.startAnimating()
        view.addSubview(spinner)
        view.addSubview(statusLabel)
        NSLayoutConstraint.activate([
            spinner.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            spinner.centerYAnchor.constraint(equalTo: view.centerYAnchor, constant: -20),
            statusLabel.topAnchor.constraint(equalTo: spinner.bottomAnchor, constant: 12),
            statusLabel.leadingAnchor.constraint(greaterThanOrEqualTo: view.leadingAnchor, constant: 24),
            statusLabel.trailingAnchor.constraint(lessThanOrEqualTo: view.trailingAnchor, constant: -24)
        ])
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        persistSuggestedConversationTarget()
        collectAndOpen()
    }

    private func persistSuggestedConversationTarget() {
        guard let sendMessageIntent = extensionContext?.intent as? INSendMessageIntent,
              let roomId = sendMessageIntent.conversationIdentifier,
              !roomId.isEmpty else {
            return
        }
        let shared = UserDefaults(suiteName: appGroupDefault)
        shared?.set(roomId, forKey: pendingShareTargetKey)
        shared?.synchronize()
    }

    private func collectAndOpen() {
        guard let items = extensionContext?.inputItems as? [NSExtensionItem], !items.isEmpty else {
            finishAndOpen()
            return
        }
        let group = DispatchGroup()
        let lock = NSLock()
        var texts: [String] = []
        var urls: [String] = []
        var files: [[String: String]] = []

        let baseDir = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroupDefault)?
            .appendingPathComponent("Caches", isDirectory: true)
            .appendingPathComponent("Shares", isDirectory: true)
            .appendingPathComponent(UUID().uuidString, isDirectory: true)
        if let baseDir {
            try? FileManager.default.createDirectory(at: baseDir, withIntermediateDirectories: true)
        }

        func appendText(_ value: String) {
            let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { return }
            lock.lock()
            if !texts.contains(trimmed) { texts.append(trimmed) }
            lock.unlock()
        }

        for item in items {
            if let text = item.attributedContentText?.string {
                appendText(text)
            }
            for provider in item.attachments ?? [] {
                if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier) {
                    group.enter()
                    provider.loadItem(forTypeIdentifier: UTType.url.identifier, options: nil) { item, _ in
                        defer { group.leave() }
                        if let url = item as? URL {
                            lock.lock(); urls.append(url.absoluteString); lock.unlock()
                        } else if let str = item as? String {
                            lock.lock(); urls.append(str); lock.unlock()
                        }
                    }
                    continue
                }
                if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier) {
                    group.enter()
                    provider.loadItem(forTypeIdentifier: UTType.plainText.identifier, options: nil) { item, _ in
                        defer { group.leave() }
                        if let str = item as? String {
                            appendText(str)
                        } else if let str = item as? NSString {
                            appendText(str as String)
                        }
                    }
                    continue
                }
                let type: UTType? = provider.hasItemConformingToTypeIdentifier(UTType.movie.identifier)
                    ? .movie
                    : (provider.hasItemConformingToTypeIdentifier(UTType.image.identifier)
                        ? .image
                        : (provider.hasItemConformingToTypeIdentifier(UTType.data.identifier) ? .data : nil))
                guard let type, let baseDir else { continue }
                group.enter()
                provider.loadFileRepresentation(forTypeIdentifier: type.identifier) { url, _ in
                    defer { group.leave() }
                    guard let url else { return }
                    let name = url.lastPathComponent.isEmpty ? "shared-\(UUID().uuidString)" : url.lastPathComponent
                    let dest = baseDir.appendingPathComponent(name)
                    do {
                        if FileManager.default.fileExists(atPath: dest.path) {
                            try FileManager.default.removeItem(at: dest)
                        }
                        try FileManager.default.copyItem(at: url, to: dest)
                    } catch {
                        return
                    }
                    let mime = type.preferredMIMEType ?? "application/octet-stream"
                    let kind: String
                    if type.conforms(to: .image) { kind = "image" }
                    else if type.conforms(to: .movie) || type.conforms(to: .video) { kind = "movie" }
                    else { kind = "file" }
                    lock.lock()
                    files.append([
                        "path": dest.path,
                        "name": name,
                        "mime": mime,
                        "type": kind
                    ])
                    lock.unlock()
                }
            }
        }

        group.notify(queue: .main) { [weak self] in
            guard let self else { return }
            var payload: [String: Any] = [:]
            if !texts.isEmpty { payload["text"] = texts.joined(separator: "\n") }
            if !urls.isEmpty { payload["urls"] = urls }
            if !files.isEmpty { payload["files"] = files }
            if let data = try? JSONSerialization.data(withJSONObject: payload),
               let json = String(data: data, encoding: .utf8) {
                let shared = UserDefaults(suiteName: self.appGroupDefault)
                shared?.set(json, forKey: self.pendingShareKey)
                shared?.synchronize()
            }
            self.finishAndOpen()
        }
    }

    private func finishAndOpen() {
        let complete = {
            DispatchQueue.main.async {
                self.statusLabel.text = "Opening Solian…"
                self.extensionContext?.completeRequest(returningItems: nil, completionHandler: nil)
            }
        }
        if let url = URL(string: "solian://share") {
            extensionContext?.open(url) { _ in
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.4, execute: complete)
            }
        } else {
            complete()
        }
    }
}
