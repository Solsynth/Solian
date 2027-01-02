// Shared app-group storage and credentials for the Solian iOS app, its widgets,
// watch app, Share extension, notification service and App Intents. Ported from
// Solian/ios/Solian/Services/{SharedConstants,DataExchange,GroupDefaultSync}.swift
// with the native app's app-group identifier and keys kept compatible.

import Foundation

enum SolianShared {
    /// Must match iuf-plugin.json and every extension entitlement.
    static let appGroupId = "group.solsynth.solian.next"
    static let urlScheme = "solian"
    enum API {
        // Keep Solian's API paths so App Intents and extensions behave the
        // same as the Flutter app's native side.
        static let currentAccount = "/stargate/accounts/me"
        static let notificationsCount = "/metoer/notifications/count"
        static let notificationsMarkRead = "/metoer/notifications/all/read"
        static let unreadChats = "/messager/chat/unread"
        static let messages = "/messager/chat/%@/messages"
        static let sendMessage = "/messager/chat/%@/messages"
        static let chatRooms = "/messager/chat"
        static let timeline = "/sphere/timeline"
        static let searchPosts = "/sphere/posts"
    }

    static let defaultServerUrl = "https://api.solian.app"

    // The keys keep the flutter.* names so widgets, watch cache and Siri
    // entities written for Solian keep reading the same values.
    static let serverUrlKey = "flutter.app_server_url"
    static let tokenKey = "flutter.dyn_user_tk"
    static let languageKey = "flutter.app_language"

    static let pendingShareTargetRoomIdKey = "dev.solsynth.solian.shareSuggestions.pendingRoomId"
    static let pendingDeepLinkUrlKey = "dev.solsynth.solian.deeplink.pendingUrl"
    static let pendingShareKey = "dev.solsynth.solian.pendingShare"
    static let notificationPayloadsKey = "dev.solsynth.solian.notificationPayloads"

    static var sharedDefaults: UserDefaults {
        UserDefaults(suiteName: appGroupId) ?? .standard
    }

    static func appGroupURL() -> URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroupId)
    }

    static func queuePendingDeepLink(_ raw: String) {
        sharedDefaults.set(raw, forKey: pendingDeepLinkUrlKey)
        sharedDefaults.synchronize()
    }

    static func consumePendingDeepLink() -> String? {
        let defaults = sharedDefaults
        defer {
            defaults.removeObject(forKey: pendingDeepLinkUrlKey)
            defaults.synchronize()
        }
        let value = defaults.string(forKey: pendingDeepLinkUrlKey) ?? ""
        return value.isEmpty ? nil : value
    }

    static func queuePendingShareTarget(roomId: String) {
        sharedDefaults.set(roomId, forKey: pendingShareTargetRoomIdKey)
        sharedDefaults.synchronize()
    }

    static func consumePendingShareTarget() -> String? {
        let defaults = sharedDefaults
        defer {
            defaults.removeObject(forKey: pendingShareTargetRoomIdKey)
            defaults.synchronize()
        }
        let value = defaults.string(forKey: pendingShareTargetRoomIdKey) ?? ""
        return value.isEmpty ? nil : value
    }

    static func setNotificationPayload(_ payload: String, for id: String) {
        guard !payload.isEmpty, !id.isEmpty else { return }
        let defaults = sharedDefaults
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

    static func consumeNotificationPayload(for id: String) -> String? {
        let defaults = sharedDefaults
        var map = defaults.dictionary(forKey: notificationPayloadsKey) as? [String: String] ?? [:]
        let value = map.removeValue(forKey: id)
        defaults.set(map, forKey: notificationPayloadsKey)
        defaults.synchronize()
        return value
    }
}

private let tokenRefreshSkew: TimeInterval = 30

private struct StoredTokenPair {
    let token: String
    let refreshToken: String?
    let expiresAt: Date?
    let refreshExpiresAt: Date?
}

extension UserDefaults {
    static let shared: UserDefaults = SolianShared.sharedDefaults

    func getServerUrl() -> String {
        let value = string(forKey: SolianShared.serverUrlKey)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return value.isEmpty ? SolianShared.defaultServerUrl : value
    }

    func getAuthToken() -> String? {
        guard let jsonString = string(forKey: SolianShared.tokenKey),
              let data = jsonString.data(using: .utf8),
              let jsonObject = try? JSONSerialization.jsonObject(with: data),
              let jsonDict = jsonObject as? [String: Any] else {
            return nil
        }
        if let token = jsonDict["token"] as? String, !token.isEmpty {
            return token
        }
        if let token = jsonObject as? String, !token.isEmpty {
            return token
        }
        return nil
    }

    func getValidFlutterToken(forKey key: String = "dyn_user_tk") async -> String? {
        guard var tokenPair = getStoredTokenPair(forKey: key) else {
            return nil
        }
        if shouldRefreshToken(tokenPair) {
            tokenPair = await refreshTokenPair(tokenPair, forKey: key) ?? tokenPair
        }
        return tokenPair.token
    }

    /// Saves the pair supplied by the Go app into the app group, keeping the
    /// token JSON shape Solian's extensions and watch app expect.
    func saveSharedSession(serverUrl: String, token: String, refreshToken: String?, language: String?) {
        let server = serverUrl.trimmingCharacters(in: .whitespacesAndNewlines)
        if !server.isEmpty {
            set(server, forKey: SolianShared.serverUrlKey)
        }
        if let language, !language.isEmpty {
            set(language, forKey: SolianShared.languageKey)
        }
        let trimmedToken = token.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmedToken.isEmpty {
            removeObject(forKey: SolianShared.tokenKey)
        } else {
            let refresh = refreshToken?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            var payload: [String: Any] = ["token": trimmedToken]
            if !refresh.isEmpty {
                payload["refresh_token"] = refresh
                if let exp = Self.decodeJwtExpiry(refresh) {
                    payload["refresh_expires_at"] = ISO8601DateFormatter().string(from: exp)
                }
            }
            if let exp = Self.decodeJwtExpiry(trimmedToken) {
                payload["expires_at"] = ISO8601DateFormatter().string(from: exp)
            }
            if let data = try? JSONSerialization.data(withJSONObject: payload),
               let jsonString = String(data: data, encoding: .utf8) {
                set(jsonString, forKey: SolianShared.tokenKey)
            }
        }
        synchronize()
    }

    private static func prefixedKey(_ key: String) -> String {
        key.hasPrefix("flutter.") ? key : "flutter.\(key)"
    }

    private func getStoredTokenPair(forKey key: String) -> StoredTokenPair? {
        let fullKey = Self.prefixedKey(key)
        guard let rawValue = string(forKey: fullKey), !rawValue.isEmpty else {
            return nil
        }
        guard let data = rawValue.data(using: .utf8),
              let jsonObject = try? JSONSerialization.jsonObject(with: data) else {
            return StoredTokenPair(token: rawValue, refreshToken: nil, expiresAt: Self.decodeJwtExpiry(rawValue), refreshExpiresAt: nil)
        }
        if let token = jsonObject as? String, !token.isEmpty {
            return StoredTokenPair(token: token, refreshToken: nil, expiresAt: Self.decodeJwtExpiry(token), refreshExpiresAt: nil)
        }
        guard let jsonDict = jsonObject as? [String: Any],
              let token = (jsonDict["token"] as? String) ?? (jsonDict["access_token"] as? String),
              !token.isEmpty else {
            return nil
        }
        let refreshToken = jsonDict["refresh_token"] as? String
        let now = Date()
        let expiresAt = Self.parseDate(jsonDict["expires_at"])
            ?? Self.parseDuration(jsonDict["expires_in"]).map { now.addingTimeInterval(TimeInterval($0)) }
            ?? Self.decodeJwtExpiry(token)
        let refreshExpiresAt = Self.parseDate(jsonDict["refresh_expires_at"])
            ?? Self.parseDuration(jsonDict["refresh_expires_in"]).map { now.addingTimeInterval(TimeInterval($0)) }
            ?? refreshToken.flatMap { Self.decodeJwtExpiry($0) }
        return StoredTokenPair(token: token, refreshToken: refreshToken, expiresAt: expiresAt, refreshExpiresAt: refreshExpiresAt)
    }

    private func shouldRefreshToken(_ tokenPair: StoredTokenPair) -> Bool {
        guard !Self.isNotExpired(tokenPair.expiresAt) else { return false }
        guard let refreshToken = tokenPair.refreshToken, !refreshToken.isEmpty else { return false }
        return Self.isNotExpired(tokenPair.refreshExpiresAt)
    }

    private func refreshTokenPair(_ current: StoredTokenPair, forKey key: String) async -> StoredTokenPair? {
        guard let refreshToken = current.refreshToken, !refreshToken.isEmpty else { return current }
        guard let url = URL(string: getServerUrl() + "/stargate/auth/token") else { return current }
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try? JSONSerialization.data(withJSONObject: [
            "grant_type": "refresh_token",
            "refresh_token": refreshToken
        ])
        do {
            let (data, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode),
                  let json = try JSONSerialization.jsonObject(with: data) as? [String: Any],
                  let nextToken = json["token"] as? String, !nextToken.isEmpty else {
                return current
            }
            let now = Date()
            let nextRefresh = (json["refresh_token"] as? String) ?? current.refreshToken
            let refreshed = StoredTokenPair(
                token: nextToken,
                refreshToken: nextRefresh,
                expiresAt: Self.parseDuration(json["expires_in"]).map { now.addingTimeInterval(TimeInterval($0)) } ?? Self.decodeJwtExpiry(nextToken),
                refreshExpiresAt: Self.parseDuration(json["refresh_expires_in"]).map { now.addingTimeInterval(TimeInterval($0)) } ?? nextRefresh.flatMap { Self.decodeJwtExpiry($0) }
            )
            saveTokenPair(refreshed, forKey: key)
            return refreshed
        } catch {
            return current
        }
    }

    private func saveTokenPair(_ tokenPair: StoredTokenPair, forKey key: String) {
        let fullKey = Self.prefixedKey(key)
        var payload: [String: Any] = ["token": tokenPair.token]
        if let refreshToken = tokenPair.refreshToken, !refreshToken.isEmpty {
            payload["refresh_token"] = refreshToken
        }
        if let expiresAt = tokenPair.expiresAt {
            payload["expires_at"] = ISO8601DateFormatter().string(from: expiresAt)
        }
        if let refreshExpiresAt = tokenPair.refreshExpiresAt {
            payload["refresh_expires_at"] = ISO8601DateFormatter().string(from: refreshExpiresAt)
        }
        if let data = try? JSONSerialization.data(withJSONObject: payload),
           let jsonString = String(data: data, encoding: .utf8) {
            set(jsonString, forKey: fullKey)
            synchronize()
        }
    }

    private static func parseDuration(_ value: Any?) -> Int? {
        if let intValue = value as? Int { return intValue }
        if let number = value as? NSNumber { return number.intValue }
        if let stringValue = value as? String { return Int(stringValue) }
        return nil
    }

    private static func parseDate(_ value: Any?) -> Date? {
        guard let stringValue = value as? String, !stringValue.isEmpty else { return nil }
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter.date(from: stringValue) ?? ISO8601DateFormatter().date(from: stringValue)
    }

    private static func isNotExpired(_ date: Date?) -> Bool {
        guard let date else { return false }
        return date.timeIntervalSinceNow > tokenRefreshSkew
    }

    fileprivate static func decodeJwtExpiry(_ token: String) -> Date? {
        let segments = token.split(separator: ".")
        guard segments.count > 1 else { return nil }
        var payload = String(segments[1])
            .replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/")
        let padding = payload.count % 4
        if padding > 0 {
            payload += String(repeating: "=", count: 4 - padding)
        }
        guard let data = Data(base64Encoded: payload),
              let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        if let exp = json["exp"] as? TimeInterval {
            return Date(timeIntervalSince1970: exp)
        }
        if let exp = json["exp"] as? Int {
            return Date(timeIntervalSince1970: TimeInterval(exp))
        }
        return nil
    }
}
