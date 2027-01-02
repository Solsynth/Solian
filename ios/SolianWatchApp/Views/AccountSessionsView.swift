//
//  AccountSessionsView.swift
//  Solian Watch App
//
//  Native watchOS List-based Active Sessions manager with pull-to-refresh
//  and shared AppState.shared.networkService.
//

import SwiftUI

struct AccountSessionsView: View {
    @State private var sessions: [SnAuthSession] = []
    @State private var isLoading = false
    @State private var errorMessage: String?
    @State private var revokeTarget: SnAuthSession?
    @State private var showRevokeOthersConfirm = false

    private var sortedSessions: [SnAuthSession] {
        sessions.sorted { lhs, rhs in
            if lhs.isCurrent != rhs.isCurrent { return lhs.isCurrent }
            let lDate = lhs.lastGrantedAt ?? lhs.createdAt ?? .distantPast
            let rDate = rhs.lastGrantedAt ?? rhs.createdAt ?? .distantPast
            return lDate > rDate
        }
    }

    private var hasOtherSessions: Bool {
        sessions.contains { !$0.isCurrent }
    }

    var body: some View {
        Group {
            if isLoading && sessions.isEmpty {
                WatchLoadingView()
            } else if let errorMessage, sessions.isEmpty {
                WatchErrorStateView(message: errorMessage, retryTitle: L10n.accountSessionsRetry) {
                    Task { await load(force: true) }
                }
            } else if sessions.isEmpty {
                WatchEmptyStateView(icon: "iphone", title: L10n.accountSessionsEmpty)
            } else {
                List {
                    Section {
                        ForEach(sortedSessions) { session in
                            Button {
                                guard !session.isCurrent else { return }
                                Haptics.click()
                                revokeTarget = session
                            } label: {
                                sessionRow(session)
                            }
                            .disabled(session.isCurrent)
                        }
                    } footer: {
                        Text(L10n.accountSessionsDescription)
                            .font(.system(size: 10))
                    }

                    if hasOtherSessions {
                        Section {
                            Button(role: .destructive) {
                                Haptics.click()
                                showRevokeOthersConfirm = true
                            } label: {
                                Label(L10n.accountSessionsSignOutOthers, systemImage: "xmark.shield")
                            }
                        }
                    }
                }
                .listStyle(.carousel)
                .refreshable {
                    await load(force: true)
                }
            }
        }
        .navigationTitle(L10n.accountSessionsTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.account)
        .confirmationDialog(
            L10n.accountSessionsRevokeTitle,
            isPresented: Binding(
                get: { revokeTarget != nil },
                set: { if !$0 { revokeTarget = nil } }
            ),
            titleVisibility: .visible
        ) {
            Button(L10n.accountSessionsSignOut, role: .destructive) {
                if let target = revokeTarget {
                    Task { await revoke(target) }
                }
                revokeTarget = nil
            }
            Button(L10n.accountCancel, role: .cancel) {
                revokeTarget = nil
            }
        }
        .confirmationDialog(
            L10n.accountSessionsSignOutOthers,
            isPresented: $showRevokeOthersConfirm,
            titleVisibility: .visible
        ) {
            Button(L10n.accountSessionsSignOutOthers, role: .destructive) {
                Task { await revokeOthers() }
            }
            Button(L10n.accountCancel, role: .cancel) {}
        } message: {
            Text(L10n.accountSessionsSignOutOthersMessage)
        }
        .task {
            await load()
        }
    }

    private func sessionRow(_ session: SnAuthSession) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 5) {
                Image(systemName: deviceIcon(for: session))
                    .font(.caption)
                    .foregroundStyle(session.isCurrent ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
                Text(session.label?.isEmpty == false ? session.label! : L10n.accountSessionsUnknownDevice)
                    .font(.caption.weight(.semibold))
                    .lineLimit(1)
                if session.trusted {
                    Image(systemName: "checkmark.seal.fill")
                        .font(.system(size: 10))
                        .foregroundStyle(.green)
                        .accessibilityLabel(L10n.accountSessionsTrusted)
                }
            }

            HStack(spacing: 5) {
                if session.isCurrent {
                    Text(L10n.accountSessionsCurrent)
                        .font(.system(size: 9, weight: .bold))
                        .foregroundStyle(.white)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .background(Color.accentColor, in: Capsule())
                }
                if let date = session.lastGrantedAt ?? session.createdAt {
                    Text(WatchFormatters.relativeString(for: date))
                        .font(.system(size: 10))
                        .foregroundStyle(.secondary)
                }
            }

            if let detail = locationDetail(for: session) {
                Text(detail)
                    .font(.system(size: 9))
                    .foregroundStyle(.tertiary)
                    .lineLimit(1)
            }
        }
        .padding(.vertical, 2)
    }

    private func deviceIcon(for session: SnAuthSession) -> String {
        let ua = (session.userAgent ?? "").lowercased()
        let label = (session.label ?? "").lowercased()
        if ua.contains("watch") || label.contains("watch") { return "applewatch" }
        if ua.contains("iphone") || ua.contains("ios") { return "iphone" }
        if ua.contains("ipad") { return "ipad" }
        if ua.contains("mac") || ua.contains("darwin") { return "laptopcomputer" }
        if ua.contains("android") { return "smartphone" }
        return "desktopcomputer"
    }

    private func locationDetail(for session: SnAuthSession) -> String? {
        var parts: [String] = []
        if let city = session.location?.city, !city.isEmpty { parts.append(city) }
        if let country = session.location?.country, !country.isEmpty { parts.append(country) }
        if let ip = session.ipAddress, !ip.isEmpty { parts.append(ip) }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private func load(force: Bool = false) async {
        if isLoading && !force { return }
        guard let creds = await AppState.shared.waitForCredentials() else { return }
        if sessions.isEmpty { isLoading = true }
        errorMessage = nil
        defer { isLoading = false }

        do {
            sessions = try await AppState.shared.networkService.fetchSessions(
                token: creds.token,
                serverUrl: creds.serverUrl,
                offset: 0,
                take: 50
            )
        } catch {
            if sessions.isEmpty {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func revoke(_ session: SnAuthSession) async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        do {
            try await AppState.shared.networkService.revokeSession(
                id: session.id,
                token: token,
                serverUrl: serverUrl
            )
            sessions.removeAll { $0.id == session.id }
            Haptics.success()
        } catch {
            Haptics.failure()
        }
    }

    private func revokeOthers() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        do {
            try await AppState.shared.networkService.revokeOtherSessions(
                token: token,
                serverUrl: serverUrl
            )
            sessions.removeAll { !$0.isCurrent }
            Haptics.success()
        } catch {
            Haptics.failure()
        }
    }
}
