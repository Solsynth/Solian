//
//  StandaloneAuthService.swift
//  Solian Watch App
//
//  Created by LittleSheep on 2025/10/29.
//
//  Lets the watch sign in on its own (no iPhone required) using the OAuth
//  2.0 device authorization flow against Stargate:
//
//    POST {server}/stargate/auth/open/device/code
//      form: client_id, scope, device_id, device_name
//      -> { device_code, user_code, verification_uri, expires_in, interval }
//    POST {server}/stargate/auth/open/token           (poll)
//      grant_type=urn:ietf:params:oauth:grant-type:device_code
//      -> 200 { access_token, refresh_token, expires_in, … } on approval
//      -> 400 { error: authorization_pending | slow_down | expired_token |
//                       access_denied } while pending / terminal
//    POST {server}/stargate/auth/open/token           (refresh)
//      grant_type=refresh_token -> { access_token, refresh_token, … }
//
// The token pair is kept in the Keychain and shared with the main app's
// serverUrl/refresh conventions so pairing remains an optional extra.
//

import Foundation
import Security
import Combine
import WatchKit

enum StandaloneAuthError: LocalizedError {
    case invalidServerUrl
    case invalidDeviceResponse
    case missingRefreshToken
    case keychainError(OSStatus)
    case polling(DevicePollError)

    enum DevicePollError: String {
        case authorizationPending
        case slowDown
        case accessDenied
        case expiredToken
        case invalidGrant
        case other
    }

    /// True when the stored session can never work again: the refresh token is
    /// gone, or the server rejected it (revoked or expired). Distinct from a
    /// transient failure — offline, keychain unavailable — which must leave the
    /// session intact for the next attempt.
    var isTerminalSession: Bool {
        switch self {
        case .missingRefreshToken, .polling(.invalidGrant): return true
        default: return false
        }
    }

    var errorDescription: String? {
        switch self {
        case .invalidServerUrl: return "The server URL is invalid."
        case .invalidDeviceResponse: return "The server returned an unexpected device code response."
        case .missingRefreshToken: return "No refresh token is stored. Please sign in again."
        case .keychainError(let status): return "Could not save the session securely (\(status))."
        case .polling(let reason):
            switch reason {
            case .accessDenied: return "Sign-in was declined."
            case .expiredToken: return "The sign-in code expired. Please try again."
            case .authorizationPending: return "Waiting for approval…"
            case .slowDown: return "Slow down."
            case .invalidGrant: return "The sign-in request is no longer valid."
            case .other: return "Sign-in could not be completed."
            }
        }
    }
}

/// Runs at most one token refresh at a time, handing every concurrent caller
/// the same result.
///
/// The server may rotate the refresh token, so two refreshes racing would leave
/// one caller holding a credential the other just invalidated — and the
/// `invalid_grant` that follows is indistinguishable from a revoked session,
/// which would wrongly sign the user out.
@MainActor
final class RefreshCoalescer {
    private var inFlight: Task<String, Error>?

    /// Runs `refresh`, or joins the one already in flight.
    func run(_ refresh: @escaping () async throws -> String) async throws -> String {
        if let inFlight = inFlight {
            return try await inFlight.value
        }
        let task = Task { try await refresh() }
        inFlight = task
        defer { inFlight = nil }
        return try await task.value
    }
}

@MainActor
final class StandaloneAuthService: ObservableObject, SessionCredentials {
    /// Shared instance so app state, sign-in view and reconnect logic all
    /// operate on the same session cache.
    static let shared = StandaloneAuthService()

    @Published private(set) var isSignedIn = false
    @Published private(set) var accountName: String?
    @Published private(set) var accountNick: String?

    /// The OIDC client this app authenticates as. Registered server-side with
    /// slug `solian`, `isPublicClient = true` (no secret needed — the device
    /// code itself is the credential) and `allowedScopes` covering `*` (server
    /// does exact-match validation, so `*` is requested verbatim).
    /// Overridable via the `SOLIAN_WATCH_CLIENT_ID` Info.plist key.
    static let clientId: String = {
        Bundle.main.object(forInfoDictionaryKey: "SOLIAN_WATCH_CLIENT_ID") as? String
            ?? "solian"
    }()

    private nonisolated static let serverKey = "solian.watch.serverUrl"
    private static let sessionKey = "solian.watch.standaloneSession"
    private static let accountNameKey = "solian.watch.accountName"
    private static let accountNickKey = "solian.watch.accountNick"
    /// `nonisolated` so the session markers above can be read off the main
    /// actor. Computed rather than stored: `UserDefaults` isn't `Sendable`, and
    /// a stored `nonisolated let` of a non-`Sendable` type is a Swift 6 error.
    private nonisolated static var defaults: UserDefaults { .standard }

    private var accessToken: String?
    private var accessExpiry: Date?
    /// Serialises refreshes; see `RefreshCoalescer`.
    private let refreshCoalescer = RefreshCoalescer()

    /// Fired whenever the access token changes (sign-in, lazy refresh, forced
    /// refresh, sign-out) so the owner can keep its own copy in sync. Image
    /// loads (`ImageLoader`, `StickerImage`) take their bearer from
    /// `AppState`, and would otherwise keep replaying a token that expired
    /// mid-session.
    var onAccessTokenChanged: ((String?) -> Void)?
    private let session = URLSession(configuration: .ephemeral)
    private let decoder = JSONDecoder()

    init() {
        loadStoredSession()
    }

    // MARK: - Session state

    /// True when a standalone session is on record. The server URL is the
    /// marker: it is written with the refresh token on sign-in and removed on
    /// sign-out, and unlike the token (Keychain) it is readable before the
    /// device is first unlocked.
    ///
    /// `nonisolated` — it is a plain `UserDefaults` read with no actor state,
    /// and the transport layer needs it while deciding whether a request can
    /// be re-authorized.
    nonisolated var hasStoredSession: Bool {
        Self.defaults.string(forKey: Self.serverKey) != nil
    }

    nonisolated var serverUrl: String? {
        Self.defaults.string(forKey: Self.serverKey)
    }

    /// The stored refresh token — the session credential, kept in the Keychain
    /// and never in UserDefaults. `nil` when no session exists; a Keychain read
    /// that fails for another reason (e.g. the device is still locked) throws
    /// `StandaloneAuthError.keychainError` so callers can retry rather than
    /// treat the session as gone.
    private func storedRefreshToken() throws -> String? {
        try readKeychain(account: Self.sessionKey)
    }

    /// A usable bearer token, refreshing (and persisting) if near expiry.
    ///
    /// - Parameter forceRefresh: refresh even when the cached token still looks
    ///   live. Used to recover from a 401 the server issued anyway — the
    ///   session was revoked between our expiry check and the request.
    func validAccessToken(serverUrl: String, forceRefresh: Bool = false) async throws -> String {
        if !forceRefresh, let accessToken = accessToken, let expiry = accessExpiry,
           expiry.timeIntervalSinceNow > 60 {
            return accessToken
        }
        return try await refreshCoalescer.run {
            guard let refresh = try self.storedRefreshToken() else {
                throw StandaloneAuthError.missingRefreshToken
            }
            let pair = try await self.refreshTokens(refresh: refresh, serverUrl: serverUrl)
            try self.store(pair: pair, serverUrl: serverUrl)
            return pair.accessToken
        }
    }

    // MARK: - Sign-in (device flow)

    struct DeviceCode {
        let deviceCode: String
        let userCode: String
        let verificationUri: String
        /// The verification page with the user code prefilled. Optional: the
        /// spec only mandates `verification_uri`, but Stargate also returns it
        /// and it lets the watch approve without typing the code.
        let verificationUriComplete: String?
        let expiresIn: Int
        let interval: Int
    }

    /// The device identity declared on the device authorization request. Both
    /// values are untrusted client input, so they only label the granted
    /// session's device — authorization still comes from the user approving the
    /// `user_code`. Stargate namespaces the id per client, so a declared id can
    /// never attach this session to another client's device row.
    private struct DeviceIdentity {
        let id: String
        let name: String
    }

    /// No `platform` is declared: watchOS is not one of Stargate's
    /// `ClientPlatform` values, and `oauth-session-devices.md` treats an
    /// unlisted platform as unidentified. Declaring the closest value (iOS)
    /// would assert a platform the device is not.
    private static func currentDeviceIdentity() -> DeviceIdentity {
        let device = WKInterfaceDevice.current()
        return DeviceIdentity(
            id: deviceIdentifier(vendor: device.identifierForVendor),
            name: device.name.isEmpty ? device.localizedModel : device.name
        )
    }

    /// `identifierForVendor` is stable per app vendor but can be nil before the
    /// watch is first unlocked. Fall back to an id generated once and persisted
    /// in `UserDefaults` so the session still binds to a single device row.
    private static func deviceIdentifier(vendor: UUID?) -> String {
        if let vendor { return vendor.uuidString }
        let key = "solian.watch.deviceId"
        if let stored = defaults.string(forKey: key) { return stored }
        let generated = UUID().uuidString
        defaults.set(generated, forKey: key)
        return generated
    }

    /// POST /stargate/auth/open/device/code
    ///
    /// Declares this watch as the device on the request so the granted session
    /// is labelled with it and revocable as one device. Without the declaration
    /// Stargate falls back to the request's user agent and IP; this app's UA
    /// matches no platform, so the session would show up unnamed. The token
    /// request deliberately carries none of this: `device_code` already binds
    /// the original request, and RFC 8628 fixes the token request to
    /// `grant_type`, `device_code` and `client_id`.
    func startDeviceFlow(serverUrl: String, scope: String = "*") async throws -> DeviceCode {
        guard let baseURL = URL(string: serverUrl) else {
            throw StandaloneAuthError.invalidServerUrl
        }
        let url = baseURL.appendingPathComponent("/stargate/auth/open/device/code")
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        request.setValue("SolianWatch/1.0 (standalone)", forHTTPHeaderField: "User-Agent")
        let device = Self.currentDeviceIdentity()
        var body = URLComponents()
        body.queryItems = [
            URLQueryItem(name: "client_id", value: Self.clientId),
            URLQueryItem(name: "scope", value: scope),
            URLQueryItem(name: "device_id", value: device.id),
            URLQueryItem(name: "device_name", value: device.name),
        ]
        request.httpBody = body.query?.data(using: .utf8)

        let (data, response) = try await session.data(for: request)
        if let http = response as? HTTPURLResponse, http.statusCode != 200 {
            throw StandaloneAuthError.invalidDeviceResponse
        }
        guard let json = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              let deviceCode = json["device_code"] as? String,
              let userCode = json["user_code"] as? String,
              let verificationUri = json["verification_uri"] as? String else {
            throw StandaloneAuthError.invalidDeviceResponse
        }
        return DeviceCode(
            deviceCode: deviceCode,
            userCode: userCode,
            verificationUri: verificationUri,
            verificationUriComplete: json["verification_uri_complete"] as? String,
            expiresIn: (json["expires_in"] as? Int) ?? 600,
            interval: (json["interval"] as? Int) ?? 5
        )
    }

    /// Polls the token endpoint until the user approves on another device.
    func pollForToken(deviceCode: String, interval: Int, serverUrl: String) async throws -> TokenPair {
        let deadline = Date().addingTimeInterval(TimeInterval(10 * 60))
        var currentInterval = max(interval, 1)
        while Date() < deadline {
            try await Task.sleep(nanoseconds: UInt64(currentInterval) * 1_000_000_000)
            do {
                let pair = try await exchangeDeviceCode(deviceCode: deviceCode, serverUrl: serverUrl)
                try store(pair: pair, serverUrl: serverUrl)
                return pair
            } catch StandaloneAuthError.polling(let reason) {
                switch reason {
                case .authorizationPending:
                    continue
                case .slowDown:
                    currentInterval += 5
                    continue
                case .accessDenied, .expiredToken, .invalidGrant, .other:
                    throw StandaloneAuthError.polling(reason)
                }
            }
        }
        throw StandaloneAuthError.polling(.expiredToken)
    }

    /// POST /stargate/auth/open/token — device_code grant.
    func exchangeDeviceCode(deviceCode: String, serverUrl: String) async throws -> TokenPair {
        let body: [String: String] = [
            "grant_type": "urn:ietf:params:oauth:grant-type:device_code",
            "client_id": Self.clientId,
            "device_code": deviceCode,
        ]
        return try await postToken(body: body, serverUrl: serverUrl)
    }

    /// POST /stargate/auth/open/token — refresh grant.
    func refreshTokens(refresh: String, serverUrl: String) async throws -> TokenPair {
        let body: [String: String] = [
            "grant_type": "refresh_token",
            "client_id": Self.clientId,
            "refresh_token": refresh,
        ]
        return try await postToken(body: body, serverUrl: serverUrl)
    }

    // MARK: - Token plumbing

    struct TokenPair {
        let accessToken: String
        let refreshToken: String?
        let expiresIn: Int
    }

    private func postToken(body: [String: String], serverUrl: String) async throws -> TokenPair {
        guard let baseURL = URL(string: serverUrl) else {
            throw StandaloneAuthError.invalidServerUrl
        }
        let url = baseURL.appendingPathComponent("/stargate/auth/open/token")
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        request.setValue("SolianWatch/1.0 (standalone)", forHTTPHeaderField: "User-Agent")
        var components = URLComponents()
        components.queryItems = body.map { URLQueryItem(name: $0.key, value: $0.value) }
        request.httpBody = components.query?.data(using: .utf8)

        let (data, response) = try await session.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw URLError(.badServerResponse)
        }
        if http.statusCode == 400, let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let error = json["error"] as? String {
            throw StandaloneAuthError.polling(pollError(error))
        }
        guard (200...299).contains(http.statusCode),
              let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let access = json["access_token"] as? String else {
            throw StandaloneAuthError.polling(.other)
        }
        return TokenPair(
            accessToken: access,
            refreshToken: json["refresh_token"] as? String,
            expiresIn: (json["expires_in"] as? Int) ?? 300
        )
    }

    private func pollError(_ raw: String) -> StandaloneAuthError.DevicePollError {
        switch raw.lowercased() {
        case "authorization_pending": return .authorizationPending
        case "slow_down": return .slowDown
        case "access_denied": return .accessDenied
        case "expired_token": return .expiredToken
        case "invalid_grant": return .invalidGrant
        default: return .other
        }
    }

    // MARK: - Persistence

    private func store(pair: TokenPair, serverUrl: String) throws {
        accessToken = pair.accessToken
        accessExpiry = Date().addingTimeInterval(TimeInterval(pair.expiresIn))
        // Write the credential before the marker: `serverKey` is what makes
        // `hasStoredSession` true, so it must never be set without a token.
        if let refresh = pair.refreshToken {
            try writeKeychain(refresh, account: Self.sessionKey)
        }
        Self.defaults.set(serverUrl, forKey: Self.serverKey)
        onAccessTokenChanged?(pair.accessToken)
    }

    private func loadStoredSession() {
        guard serverUrl != nil else { return }
        isSignedIn = true
        accountName = Self.defaults.string(forKey: Self.accountNameKey)
        accountNick = Self.defaults.string(forKey: Self.accountNickKey)
        // The access token is memory-only and refreshed lazily on first use.
    }

    func setProfile(name: String?, nick: String?) {
        accountName = name
        accountNick = nick
        Self.defaults.set(name, forKey: Self.accountNameKey)
        Self.defaults.set(nick, forKey: Self.accountNickKey)
    }

    func signOut() {
        isSignedIn = false
        accountName = nil
        accountNick = nil
        accessToken = nil
        accessExpiry = nil
        Self.defaults.removeObject(forKey: Self.serverKey)
        Self.defaults.removeObject(forKey: Self.accountNameKey)
        Self.defaults.removeObject(forKey: Self.accountNickKey)
        try? deleteKeychain(account: Self.sessionKey)
        onAccessTokenChanged?(nil)
    }

    private func writeKeychain(_ value: String, account: String) throws {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "dev.solsynth.solian.next.watchkitapp",
            kSecAttrAccount as String: account,
            kSecValueData as String: Data(value.utf8),
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
        ]
        SecItemDelete(query as CFDictionary)
        let status = SecItemAdd(query as CFDictionary, nil)
        guard status == errSecSuccess else {
            throw StandaloneAuthError.keychainError(status)
        }
    }

    private func readKeychain(account: String) throws -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "dev.solsynth.solian.next.watchkitapp",
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var result: AnyObject?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound { return nil }
        guard status == errSecSuccess, let data = result as? Data else {
            throw StandaloneAuthError.keychainError(status)
        }
        return String(data: data, encoding: .utf8)
    }

    private func deleteKeychain(account: String) throws {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "dev.solsynth.solian.next.watchkitapp",
            kSecAttrAccount as String: account,
        ]
        let status = SecItemDelete(query as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw StandaloneAuthError.keychainError(status)
        }
    }
}
