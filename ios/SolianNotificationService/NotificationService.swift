/*
 * NotificationService.swift
 * SolianNotificationService
 *
 * Ported from Solian/ios/SolianNotificationService/NotificationService.swift.
 * The Flutter app used Kingfisher for WebP decoding; this port uses ImageIO
 * and URLSession so the extension has no third-party dependencies.
 */

@preconcurrency import UserNotifications
import Intents
import ImageIO
import UniformTypeIdentifiers
import UIKit

private let appGroupId = "group.solsynth.solian.next"
private let notificationPayloadsKey = "dev.solsynth.solian.notificationPayloads"

private func sharedDefaults() -> UserDefaults {
    UserDefaults(suiteName: appGroupId) ?? .standard
}

private func getAttachmentUrl(for identifier: String) -> String {
    if identifier.hasPrefix("http") { return identifier }
    let server = sharedDefaults().string(forKey: "flutter.app_server_url") ?? "https://api.solian.app"
    return "\(server)/drive/files/\(identifier)"
}

private func storeNotificationPayload(_ payload: String, for id: String) {
    guard !payload.isEmpty, !id.isEmpty else { return }
    let defaults = sharedDefaults()
    var map = defaults.dictionary(forKey: notificationPayloadsKey) as? [String: String] ?? [:]
    map[id] = payload
    if map.count > 64 {
        for key in map.keys.prefix(map.count - 64) {
            map.removeValue(forKey: key)
        }
    }
    defaults.set(map, forKey: notificationPayloadsKey)
    defaults.synchronize()
}

enum ParseNotificationPayloadError: Error {
    case missingMetadata(String)
}

class NotificationService: UNNotificationServiceExtension {
    private var contentHandler: ((UNNotificationContent) -> Void)?
    private var bestAttemptContent: UNMutableNotificationContent?
    private let finishLock = NSLock()
    private var finished = false

    override func didReceive(_ request: UNNotificationRequest, withContentHandler contentHandler: @escaping (UNNotificationContent) -> Void) {
        self.contentHandler = contentHandler
        guard let bestAttemptContent = request.content.mutableCopy() as? UNMutableNotificationContent else {
            contentHandler(request.content)
            return
        }
        self.bestAttemptContent = bestAttemptContent
        stampLocalNotificationKeys(on: bestAttemptContent, requestIdentifier: request.identifier)
        processNotification(request: request, content: bestAttemptContent)
    }

    override func serviceExtensionTimeWillExpire() {
        if let content = bestAttemptContent {
            finish(content)
        }
    }

    private func finish(_ content: UNNotificationContent) {
        finishLock.lock()
        if finished {
            finishLock.unlock()
            return
        }
        finished = true
        let handler = contentHandler
        finishLock.unlock()
        handler?(content)
    }

    /// Store the action URI so the native host can open it when the user taps
    /// the notification later. Also keeps the flutter_local_notifications key
    /// shape for compatibility with payloads produced by older builds.
    private func stampLocalNotificationKeys(on content: UNMutableNotificationContent, requestIdentifier: String) {
        let actionUri =
            (content.userInfo["meta"] as? [AnyHashable: Any])?["action_uri"] as? String
            ?? content.userInfo["action_uri"] as? String
        if let actionUri, !actionUri.isEmpty {
            storeNotificationPayload(actionUri, for: requestIdentifier)
            if let notificationID = content.userInfo["NotificationId"] as? String {
                storeNotificationPayload(actionUri, for: notificationID)
            }
        }
        if content.userInfo["payload"] != nil { return }
        guard let actionUri, !actionUri.isEmpty else { return }
        var userInfo = content.userInfo
        userInfo["NotificationId"] = userInfo["NotificationId"] ?? "0"
        userInfo["presentAlert"] = true
        userInfo["presentSound"] = true
        userInfo["presentBadge"] = true
        userInfo["presentBanner"] = true
        userInfo["presentList"] = true
        userInfo["payload"] = actionUri
        content.userInfo = userInfo
    }

    private func processNotification(request: UNNotificationRequest, content: UNMutableNotificationContent) {
        applyGrouping(to: content)
        let topic = content.userInfo["type"] as? String ?? ""
        if topic == "messages.new" {
            content.sound = SolianNotificationSounds.sound(named: "SfxMessage.caf")
            handleMessagingNotification(content: content)
        } else {
            content.sound = SolianNotificationSounds.sound(named: "SfxNotification.caf")
            handleDefaultNotification(content: content)
        }
    }

    private func applyGrouping(to content: UNMutableNotificationContent) {
        let meta = content.userInfo["meta"] as? [AnyHashable: Any]
        if let roomId = roomId(from: content) {
            content.threadIdentifier = "room_\(roomId)"
        } else if let userId = stringValue(meta?["user_id"]) ?? stringValue(content.userInfo["user_id"]) {
            content.threadIdentifier = "user_\(userId)"
        } else if let topic = stringValue(meta?["topic"]) {
            content.threadIdentifier = "topic_\(topic)"
        } else if let type = stringValue(content.userInfo["type"]) {
            content.threadIdentifier = "type_\(type)"
        }
    }

    private func roomId(from content: UNNotificationContent) -> String? {
        let meta = content.userInfo["meta"] as? [AnyHashable: Any]
        return stringValue(meta?["room_id"])
            ?? stringValue(meta?["chat_room_id"])
            ?? stringValue(content.userInfo["room_id"])
            ?? stringValue(content.userInfo["chat_room_id"])
    }

    private func stringValue(_ value: Any?) -> String? {
        guard let value, !(value is NSNull) else { return nil }
        if let str = value as? String {
            let trimmed = str.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.isEmpty ? nil : trimmed
        }
        if let num = value as? NSNumber {
            return num.stringValue
        }
        let desc = String(describing: value).trimmingCharacters(in: .whitespacesAndNewlines)
        return desc.isEmpty ? nil : desc
    }

    private func handleMessagingNotification(content: UNMutableNotificationContent) {
        guard let meta = content.userInfo["meta"] as? [AnyHashable: Any] else {
            content.categoryIdentifier = "CHAT_MESSAGE"
            finish(content)
            return
        }
        let metaCopy = meta as? [String: Any] ?? [:]
        let senderName = stringValue(metaCopy["sender_name"]) ?? ""
        let pfpIdentifier = meta["pfp"] as? String
        let pfpUrl = pfpIdentifier.map { getAttachmentUrl(for: $0) }

        let complete: (Data?) -> Void = { imageData in
            let sender = INPerson(
                personHandle: INPersonHandle(value: "@\(senderName)", type: .unknown),
                nameComponents: PersonNameComponents(nickname: senderName),
                displayName: content.title,
                image: imageData.map { INImage(imageData: $0) },
                contactIdentifier: nil,
                customIdentifier: nil
            )
            let conversationId = self.roomId(from: content) ?? content.threadIdentifier
            let speakable = self.stringValue(metaCopy["room_name"]).map(INSpeakableString.init(spokenPhrase:))
            let intent = INSendMessageIntent(
                recipients: nil,
                outgoingMessageType: .outgoingMessageText,
                content: content.body,
                speakableGroupName: speakable,
                conversationIdentifier: conversationId,
                serviceName: nil,
                sender: sender,
                attachments: nil
            )
            let interaction = INInteraction(intent: intent, response: nil)
            interaction.direction = .incoming
            interaction.donate(completion: nil)

            if let updated = try? content.updating(from: intent),
               let mutable = updated.mutableCopy() as? UNMutableNotificationContent {
                mutable.sound = content.sound
                mutable.threadIdentifier = content.threadIdentifier
                mutable.categoryIdentifier = "CHAT_MESSAGE"
                mutable.userInfo = content.userInfo
                self.attachNotificationMediaIfNeeded(to: mutable, meta: meta, includeProfilePicture: false)
            } else {
                content.categoryIdentifier = "CHAT_MESSAGE"
                self.attachNotificationMediaIfNeeded(to: content, meta: meta, includeProfilePicture: false)
            }
        }

        if let pfpUrl, let url = URL(string: pfpUrl) {
            downloadImageData(from: url, maxSide: 512) { data in
                complete(data)
            }
        } else {
            complete(nil)
        }
    }

    private func handleDefaultNotification(content: UNMutableNotificationContent) {
        guard let meta = content.userInfo["meta"] as? [AnyHashable: Any] else {
            finish(content)
            return
        }
        attachNotificationMediaIfNeeded(to: content, meta: meta, includeProfilePicture: true)
    }

    private func attachNotificationMediaIfNeeded(to content: UNMutableNotificationContent, meta: [AnyHashable: Any], includeProfilePicture: Bool) {
        var identifiers: [String] = []
        if let images = meta["images"] as? [String], !images.isEmpty {
            identifiers = images
        } else if let image = meta["image"] as? String, !image.isEmpty {
            identifiers = [image]
        } else if includeProfilePicture, let pfp = meta["pfp"] as? String, !pfp.isEmpty {
            identifiers = [pfp]
        }
        guard !identifiers.isEmpty else {
            finish(content)
            return
        }

        let urls = identifiers.map { getAttachmentUrl(for: $0) }.compactMap { URL(string: $0) }
        guard !urls.isEmpty else {
            finish(content)
            return
        }
        let group = DispatchGroup()
        let queue = DispatchQueue(label: "dev.solsynth.solian.next.nse")
        var attachments: [UNNotificationAttachment] = []
        for url in urls {
            group.enter()
            downloadImageData(from: url, maxSide: 512) { png in
                defer { group.leave() }
                guard let png else { return }
                let target = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).png")
                do {
                    try png.write(to: target)
                    if let attachment = try? UNNotificationAttachment(
                        identifier: url.absoluteString,
                        url: target,
                        options: [
                            UNNotificationAttachmentOptionsTypeHintKey: UTType.png.identifier,
                            UNNotificationAttachmentOptionsThumbnailHiddenKey: 0
                        ]
                    ) {
                        queue.sync { attachments.append(attachment) }
                    }
                } catch {
                    // Ignore a media attachment that could not be stored.
                }
            }
        }
        group.notify(queue: .main) {
            content.attachments = attachments
            self.finish(content)
        }
    }
}

/// Downloads an image (WebP included, through ImageIO) and returns a
/// downsampled PNG suitable for UNNotificationAttachment or INImage.
private func downloadImageData(from url: URL, maxSide: CGFloat, completion: @escaping (Data?) -> Void) {
    var request = URLRequest(url: url)
    request.timeoutInterval = 10
    URLSession.shared.dataTask(with: request) { data, _, _ in
        guard let data else {
            completion(nil)
            return
        }
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else {
            completion(nil)
            return
        }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceThumbnailMaxPixelSize: maxSide,
            kCGImageSourceCreateThumbnailWithTransform: true
        ]
        if let thumbnail = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) {
            completion(UIImage(cgImage: thumbnail).pngData())
        } else if let image = UIImage(data: data) {
            completion(image.pngData())
        } else {
            completion(nil)
        }
    }.resume()
}

private enum SolianNotificationSounds {
    static func sound(named filename: String) -> UNNotificationSound {
        let parts = filename.split(separator: ".", maxSplits: 1).map(String.init)
        if parts.count == 2, Bundle.main.url(forResource: parts[0], withExtension: parts[1]) != nil {
            return UNNotificationSound(named: UNNotificationSoundName(filename))
        }
        return .default
    }
}
