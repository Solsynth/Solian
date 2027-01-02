// SolianIOSPlugin is the app-side native bridge for the features Solian's
// Flutter iOS app implemented in AppDelegate/AppIconChannel/NotifyDelegate/
// LocalCommunicationNotification/WatchConnectivityService. It runs inside the
// IUF host and is reached from Go with iuf.Native("solian").

import UIKit
import UserNotifications
import Intents
import WidgetKit
import AppIntents
import UniformTypeIdentifiers
import WatchConnectivity

final class SolianIOSPlugin: IUFPlugin {
    private static let replyCategoryID = "CHAT_MESSAGE"
    private static let replyActionID = "reply_action"
    private var watch: SolianWatchConnectivityService?

    init() {
        registerNotificationCategory()
        if WCSession.isSupported() {
            let service = SolianWatchConnectivityService()
            watch = service
            service.start()
        }
    }

    private func registerNotificationCategory() {
        let reply = UNTextInputNotificationAction(
            identifier: Self.replyActionID,
            title: "Reply",
            options: [],
            textInputButtonTitle: "Send",
            textInputPlaceholder: "Message"
        )
        let category = UNNotificationCategory(
            identifier: Self.replyCategoryID,
            actions: [reply],
            intentIdentifiers: [],
            options: []
        )
        UNUserNotificationCenter.current().setNotificationCategories([category])
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "syncConfig":
            let server = args["serverUrl"] as? String ?? SolianShared.defaultServerUrl
            let token = args["token"] as? String ?? ""
            let refresh = args["refreshToken"] as? String
            let language = args["language"] as? String
            UserDefaults.shared.saveSharedSession(serverUrl: server, token: token, refreshToken: refresh, language: language)
            reloadSurfaces()
            watch?.sendContext()
            reply(.success(nil))

        case "reloadWidgets":
            reloadSurfaces()
            reply(.success(nil))

        case "consumePendingDeepLink":
            reply(.success(["url": SolianShared.consumePendingDeepLink() ?? ""]))

        case "consumeNotificationPayload":
            let id = args["id"] as? String ?? ""
            reply(.success(["payload": SolianShared.consumeNotificationPayload(for: id) ?? ""]))

        case "showCommunicationNotification":
            showCommunicationNotification(args: args, reply: reply)

        case "getIconState":
            DispatchQueue.main.async {
                let app = UIApplication.shared
                reply(.success([
                    "supported": app.supportsAlternateIcons,
                    "current": app.alternateIconName ?? ""
                ]))
            }

        case "setAlternateIcon":
            guard let rawName = args["name"] as? String else {
                DispatchQueue.main.async {
                    self.setAlternateIcon(nil, reply: reply)
                }
                return
            }
            let name = rawName.trimmingCharacters(in: .whitespacesAndNewlines)
            DispatchQueue.main.async {
                self.setAlternateIcon(name.isEmpty ? nil : name, reply: reply)
            }

        case "openURL":
            guard let value = args["url"] as? String, let url = URL(string: value) else {
                reply(.failure(PluginFailure("InvalidURL", "invalid url")))
                return
            }
            DispatchQueue.main.async {
                UIApplication.shared.open(url, options: [:]) { ok in
                    reply(.success(["opened": ok]))
                }
            }

        case "approveWatchDeviceCode":
            let serverUrl = args["serverUrl"] as? String ?? UserDefaults.shared.getServerUrl()
            let userCode = args["userCode"] as? String ?? ""
            let verificationUri = args["verificationUri"] as? String ?? ""
            Task {
                let approved = (try? await SolianWatchConnectivityService.approveDeviceCode(
                    serverUrl: serverUrl,
                    userCode: userCode,
                    verificationUri: verificationUri
                )) ?? false
                reply(.success(["approved": approved]))
            }

        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    func applicationEvent(_ event: ApplicationEvent) {
        switch event {
        case .notificationResponse(let response):
            handleNotificationResponse(response)
        default:
            break
        }
    }

    private func reloadSurfaces() {
        if #available(iOS 16.0, *) {
            SolianAppShortcuts.updateAppShortcutParameters()
        }
        DispatchQueue.main.async {
            WidgetCenter.shared.reloadAllTimelines()
        }
    }

    private func setAlternateIcon(_ name: String?, reply: @escaping PluginReply) {
        let app = UIApplication.shared
        guard app.supportsAlternateIcons else {
            reply(.success(nil))
            return
        }
        app.setAlternateIconName(name) { error in
            if let error {
                reply(.failure(PluginFailure("SET_ALTERNATE_ICON_FAILED", error.localizedDescription)))
            } else {
                reply(.success(nil))
            }
        }
    }

    // MARK: - Notifications

    private func showCommunicationNotification(args: [String: Any], reply: @escaping PluginReply) {
        guard let identifier = args["id"] as? String,
              !identifier.isEmpty,
              let title = args["title"] as? String,
              let body = args["body"] as? String,
              let topic = args["topic"] as? String,
              let threadId = args["threadId"] as? String else {
            reply(.failure(PluginFailure("INVALID_ARGUMENTS", "Missing communication notification fields")))
            return
        }
        let meta = args["meta"] as? [String: Any] ?? [:]
        let payload = args["payload"] as? String

        let content = UNMutableNotificationContent()
        content.title = title
        content.body = body
        content.sound = SolianShared.notificationSound(named: topic.hasPrefix("messages.") ? "SfxMessage.caf" : "SfxNotification.caf")
        content.threadIdentifier = threadId
        content.categoryIdentifier = Self.replyCategoryID
        content.userInfo = [
            "type": topic,
            "meta": meta,
            "NotificationId": identifier,
            "presentAlert": true,
            "presentSound": true,
            "presentBadge": true,
            "presentBanner": true,
            "presentList": true
        ]
        if let payload, !payload.isEmpty {
            content.userInfo["action_uri"] = payload
            content.userInfo["payload"] = payload
            SolianShared.setNotificationPayload(payload, for: identifier)
        }

        let senderName = (meta["sender_name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).nilIfEmpty
            ?? title
        let senderId = (meta["sender_id"] as? String) ?? (meta["account_id"] as? String)
        let sender = INPerson(
            personHandle: INPersonHandle(value: senderId ?? "@\(senderName)", type: .unknown),
            nameComponents: PersonNameComponents(nickname: senderName),
            displayName: senderName,
            image: loadINImage(path: args["senderImagePath"] as? String),
            contactIdentifier: nil,
            customIdentifier: senderId
        )
        let conversationId = (meta["room_id"] as? String) ?? (meta["chat_room_id"] as? String) ?? threadId
        let speakable = (meta["room_name"] as? String).flatMap { $0.isEmpty ? nil : INSpeakableString(spokenPhrase: $0) }
        let intent = INSendMessageIntent(
            recipients: nil,
            outgoingMessageType: .outgoingMessageText,
            content: body,
            speakableGroupName: speakable,
            conversationIdentifier: conversationId,
            serviceName: Bundle.main.object(forInfoDictionaryKey: "CFBundleDisplayName") as? String,
            sender: sender,
            attachments: nil
        )

        var enriched: UNMutableNotificationContent = content
        if let updated = try? content.updating(from: intent),
           let mutable = updated.mutableCopy() as? UNMutableNotificationContent {
            mutable.sound = content.sound
            mutable.threadIdentifier = content.threadIdentifier
            mutable.categoryIdentifier = content.categoryIdentifier
            mutable.userInfo = content.userInfo
            enriched = mutable
        }
        enriched.relevanceScore = 0.8

        let paths = args["attachmentPaths"] as? [String] ?? []
        let attachments = paths.enumerated().compactMap { index, path -> UNNotificationAttachment? in
            guard !path.isEmpty else { return nil }
            return try? UNNotificationAttachment(
                identifier: "attachment-\(index)",
                url: URL(fileURLWithPath: path),
                options: [UNNotificationAttachmentOptionsTypeHintKey: UTType.image.identifier]
            )
        }
        if !attachments.isEmpty {
            enriched.attachments = attachments
        }

        let interaction = INInteraction(intent: intent, response: nil)
        interaction.direction = .incoming
        interaction.donate(completion: nil)

        let request = UNNotificationRequest(identifier: identifier, content: enriched, trigger: nil)
        UNUserNotificationCenter.current().add(request) { error in
            if let error {
                reply(.failure(PluginFailure("notification_error", error.localizedDescription)))
            } else {
                reply(.success(true))
            }
        }
    }

    private func handleNotificationResponse(_ response: UNNotificationResponse) {
        guard response.actionIdentifier == Self.replyActionID,
              let textResponse = response as? UNTextInputNotificationResponse else {
            return
        }
        let content = response.notification.request.content
        guard (content.userInfo["type"] as? String) == "messages.new",
              let meta = content.userInfo["meta"] as? [AnyHashable: Any],
              let roomId = meta["room_id"] as? String ?? meta["chat_room_id"] as? String,
              !roomId.isEmpty else {
            return
        }
        let messageId = meta["message_id"] as? String ?? meta["replied_message_id"] as? String
        let userText = textResponse.userText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !userText.isEmpty else { return }

        let app = UIApplication.shared
        var taskId: UIBackgroundTaskIdentifier = .invalid
        taskId = app.beginBackgroundTask(withName: "SolianReply") {
            if taskId != .invalid {
                app.endBackgroundTask(taskId)
                taskId = .invalid
            }
        }
        Task {
            defer {
                DispatchQueue.main.async {
                    if taskId != .invalid {
                        app.endBackgroundTask(taskId)
                        taskId = .invalid
                    }
                }
            }
            guard let token = await UserDefaults.shared.getValidFlutterToken() else { return }
            let server = UserDefaults.shared.getServerUrl()
            guard let url = URL(string: "\(server)/messager/chat/\(roomId)/messages") else { return }
            var request = URLRequest(url: url)
            request.httpMethod = "POST"
            request.setValue("application/json", forHTTPHeaderField: "Accept")
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            var body: [String: Any] = ["content": userText]
            if let messageId, !messageId.isEmpty {
                body["replied_message_id"] = messageId
            }
            request.httpBody = try? JSONSerialization.data(withJSONObject: body)
            _ = try? await URLSession.shared.data(for: request)
        }
    }

    private func loadINImage(path: String?) -> INImage? {
        guard let path, let data = try? Data(contentsOf: URL(fileURLWithPath: path)) else { return nil }
        return INImage(imageData: data)
    }
}

private extension String {
    var nilIfEmpty: String? {
        let trimmed = trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}

extension SolianShared {
    /// Custom notification sounds live at the app bundle's root (shipped with
    /// `resources` in iuf.json); fall back to the system sound when absent.
    static func notificationSound(named filename: String) -> UNNotificationSound {
        let parts = filename.split(separator: ".", maxSplits: 1).map(String.init)
        if parts.count == 2, Bundle.main.url(forResource: parts[0], withExtension: parts[1]) != nil {
            return UNNotificationSound(named: UNNotificationSoundName(filename))
        }
        return .default
    }
}
