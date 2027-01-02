//
//  AppState.swift
//  Solian Watch App
//
//  App-wide observable session & connection state using @Observable.
//  Owns the single shared NetworkService instance to avoid URLSession leaks
//  and ensure universal 401 session-expiry handling.
//

import SwiftUI
import Observation

@MainActor
@Observable
final class AppState {
    static let shared = AppState()

    var token: String? = nil {
        didSet { resumeCredentialWaitersIfReady() }
    }
    var serverUrl: String? = nil {
        didSet { resumeCredentialWaitersIfReady() }
    }
    var isReady = false
    var errorMessage: String? = nil
    var requiresSignIn = false {
        didSet {
            if requiresSignIn {
                cancelCredentialWaiters()
            }
        }
    }
    /// Current user's account id, resolved from profile once signed in.
    var currentAccountId: String?

    @ObservationIgnored
    let networkService = NetworkService()

    @ObservationIgnored
    let standaloneAuth = StandaloneAuthService.shared

    @ObservationIgnored
    private var hasAttemptedConnection = false

    @ObservationIgnored
    private var activationTask: Task<Void, Never>?

    @ObservationIgnored
    private var credentialWaiters: [UUID: CheckedContinuation<(token: String, serverUrl: String)?, Never>] = [:]

    private init() {
        standaloneAuth.onAccessTokenChanged = { [weak self] token in
            self?.token = token
        }
        networkService.onSessionExpired = { [weak self] in
            Task { @MainActor in self?.handleExpiredSession() }
        }
        if standaloneAuth.hasStoredSession, let url = standaloneAuth.serverUrl {
            serverUrl = url
            requiresSignIn = false
            startStandaloneActivation(serverUrl: url)
        } else {
            requiresSignIn = true
        }
    }

    private func startStandaloneActivation(serverUrl: String) {
        guard activationTask == nil else { return }
        activationTask = Task { [weak self] in
            defer { self?.activationTask = nil }
            await self?.activateStandaloneSession(serverUrl: serverUrl)
        }
    }

    // MARK: - Async Credential Readiness (replaces 250ms polling loops)

    /// Returns `(token, serverUrl)` immediately if available, otherwise suspends
    /// cleanly until credentials arrive, sign-in is required, or the task is cancelled.
    func waitForCredentials() async -> (token: String, serverUrl: String)? {
        if let token, let serverUrl, !token.isEmpty, !serverUrl.isEmpty {
            return (token, serverUrl)
        }
        if requiresSignIn { return nil }

        // If a previous launch activation failed transiently, kick off a fresh attempt.
        if activationTask == nil, standaloneAuth.hasStoredSession, let url = standaloneAuth.serverUrl {
            startStandaloneActivation(serverUrl: url)
        }

        let id = UUID()
        return await withTaskCancellationHandler {
            await withCheckedContinuation { continuation in
                if let token, let serverUrl, !token.isEmpty, !serverUrl.isEmpty {
                    continuation.resume(returning: (token, serverUrl))
                    return
                }
                if requiresSignIn {
                    continuation.resume(returning: nil)
                    return
                }
                credentialWaiters[id] = continuation
            }
        } onCancel: {
            Task { @MainActor [weak self] in
                self?.credentialWaiters.removeValue(forKey: id)?.resume(returning: nil)
            }
        }
    }

    private func resumeCredentialWaitersIfReady() {
        guard let token, let serverUrl, !token.isEmpty, !serverUrl.isEmpty else { return }
        let waiters = credentialWaiters
        credentialWaiters.removeAll()
        for (_, cont) in waiters {
            cont.resume(returning: (token, serverUrl))
        }
    }

    private func cancelCredentialWaiters() {
        let waiters = credentialWaiters
        credentialWaiters.removeAll()
        for (_, cont) in waiters {
            cont.resume(returning: nil)
        }
    }

    // MARK: - Standalone Session

    func finishStandaloneSignIn(auth: StandaloneAuthService, serverUrl: String) async {
        self.errorMessage = nil
        do {
            let access = try await auth.validAccessToken(serverUrl: serverUrl)
            self.serverUrl = serverUrl
            self.token = access
            self.isReady = true
            self.requiresSignIn = false
            self.connectOnce(token: access, serverUrl: serverUrl)
            // Fetch profile in an AppState-owned task so SignInView disappearing
            // (and cancelling its pollTask) never aborts sign-in completion.
            Task { @MainActor [weak self] in
                guard let self else { return }
                if let profile = try? await self.networkService.fetchUserProfile(token: access, serverUrl: serverUrl) {
                    auth.setProfile(name: profile.name, nick: profile.nick)
                    self.currentAccountId = profile.id
                }
            }
        } catch {
            self.errorMessage = error.localizedDescription
        }
    }

    private func activateStandaloneSession(serverUrl: String) async {
        do {
            let access = try await standaloneAuth.validAccessToken(serverUrl: serverUrl)
            self.token = access
            self.isReady = true
            self.requiresSignIn = false
            self.errorMessage = nil
            self.connectOnce(token: access, serverUrl: serverUrl)
            if let profile = try? await networkService.fetchUserProfile(token: access, serverUrl: serverUrl) {
                standaloneAuth.setProfile(name: profile.name, nick: profile.nick)
                self.currentAccountId = profile.id
            }
        } catch is CancellationError {
            return
        } catch let urlError as URLError where urlError.code == .cancelled {
            return
        } catch let error as StandaloneAuthError where error.isTerminalSession {
            standaloneAuth.signOut()
            token = nil
            self.serverUrl = nil
            requiresSignIn = true
            errorMessage = error.localizedDescription
        } catch {
            isReady = false
            errorMessage = error.localizedDescription
            cancelCredentialWaiters()
        }
    }

    private func handleExpiredSession() {
        guard !requiresSignIn else { return }
        print("[AppState] Stored session is no longer refreshable; requiring sign-in.")
        standaloneAuth.signOut()
        token = nil
        serverUrl = nil
        isReady = false
        hasAttemptedConnection = false
        networkService.disconnectWebSocket()
        requiresSignIn = true
    }

    func signOutStandalone() {
        revokeSessionOnServer()
        purgeLocalData()
        standaloneAuth.signOut()
        token = nil
        serverUrl = nil
        currentAccountId = nil
        isReady = false
        hasAttemptedConnection = false
        networkService.disconnectWebSocket()
        requiresSignIn = true
    }

    private func revokeSessionOnServer() {
        guard let token, let serverUrl else { return }
        let service = networkService
        Task {
            try? await service.revokeCurrentSession(token: token, serverUrl: serverUrl)
        }
    }

    func purgeLocalData() {
        ChatCache.shared.clear()
        ChatSummaryStore.shared.clear()
        StickerStore.shared.clear()
        ImageLoader.clearCache()
        MarkdownCache.shared.clear()
    }

    // MARK: - Connection

    private func connectOnce(token: String, serverUrl: String) {
        if !hasAttemptedConnection {
            hasAttemptedConnection = true
            networkService.connectWebSocket(token: token, serverUrl: serverUrl)
        }
    }
}
