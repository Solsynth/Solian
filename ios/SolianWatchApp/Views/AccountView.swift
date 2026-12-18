//
//  AccountView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS Account screen using List/Section, .watchContainerBackground,
//  pull-to-refresh, WatchAvatarView, and AppState.shared.networkService.
//

import SwiftUI

struct AccountView: View {
    @State private var account: SnAccount?
    @State private var status: SnAccountStatus?
    @State private var isLoading = false
    @State private var errorMessage: String?
    @State private var showingStatusEditor = false
    @State private var showingClearStatusConfirm = false
    @State private var showingSignOutConfirm = false

    var body: some View {
        Group {
            if isLoading && account == nil {
                WatchLoadingView()
            } else if let errorMessage, account == nil {
                WatchErrorStateView(message: errorMessage) {
                    Task { await load(force: true) }
                }
            } else if let account {
                List {
                    profileHeaderSection(account)
                    statusSection
                    if let profile = account.profile {
                        levelSection(profile)
                        if !profile.bio.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                            Section {
                                Text(profile.bio)
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                    Section {
                        NavigationLink {
                            AccountQrView(account: account)
                        } label: {
                            Label(L10n.accountQr, systemImage: "qrcode")
                        }
                        NavigationLink {
                            AccountSessionsView()
                        } label: {
                            Label(L10n.accountSessions, systemImage: "iphone.and.arrow.forward")
                        }
                    }
                    if let created = account.createdAt {
                        Section {
                            HStack {
                                Text(L10n.accountJoinedAt)
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                                Spacer()
                                Text(WatchFormatters.shortDate.string(from: created))
                                    .font(.caption2)
                            }
                        }
                    }
                    Section {
                        Button(role: .destructive) {
                            Haptics.click()
                            showingSignOutConfirm = true
                        } label: {
                            Label(L10n.accountSignOut, systemImage: "rectangle.portrait.and.arrow.right")
                        }
                        .accessibilityLabel(L10n.accountSignOutAccessibility)
                    }
                }
                .listStyle(.carousel)
                .refreshable {
                    await load(force: true)
                }
            } else {
                WatchEmptyStateView(icon: "person.crop.circle.badge.exclamationmark", title: L10n.accountNoAccountData)
            }
        }
        .navigationTitle(L10n.accountTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.account)
        .sheet(isPresented: $showingStatusEditor) {
            StatusCreationView(currentStatus: status) { updated in
                self.status = updated
            }
        }
        .confirmationDialog(
            L10n.accountClearStatus,
            isPresented: $showingClearStatusConfirm,
            titleVisibility: .visible
        ) {
            Button(L10n.accountClearStatusButton, role: .destructive) {
                Task { await clearStatus() }
            }
            Button(L10n.accountCancel, role: .cancel) {}
        } message: {
            Text(L10n.accountClearStatusMessage)
        }
        .confirmationDialog(
            L10n.accountSignOut,
            isPresented: $showingSignOutConfirm,
            titleVisibility: .visible
        ) {
            Button(L10n.accountSignOut, role: .destructive) {
                Haptics.click()
                AppState.shared.signOutStandalone()
            }
            Button(L10n.accountCancel, role: .cancel) {}
        }
        .task {
            await load()
        }
    }

    private func profileHeaderSection(_ account: SnAccount) -> some View {
        Section {
            HStack(spacing: 10) {
                WatchAvatarView(
                    urlString: account.profile?.picture?.id,
                    name: account.nick.isEmpty ? account.name : account.nick,
                    size: 42
                )
                VStack(alignment: .leading, spacing: 2) {
                    Text(account.nick.isEmpty ? account.name : account.nick)
                        .font(.headline)
                        .lineLimit(1)
                    Text("@\(account.name)")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            .padding(.vertical, 2)
        }
    }

    private var statusSection: some View {
        Section(L10n.accountStatus) {
            if let status, !status.label.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 6) {
                        if let sym = status.symbol, !sym.isEmpty {
                            Text(sym)
                        }
                        Text(status.label)
                            .font(.caption.weight(.medium))
                            .lineLimit(2)
                    }
                    if let clearsAt = status.clearedAt {
                        Text("\(L10n.accountClearsAt) \(WatchFormatters.shortTime.string(from: clearsAt))")
                            .font(.system(size: 10))
                            .foregroundStyle(.secondary)
                    }
                    HStack(spacing: 8) {
                        Button {
                            Haptics.click()
                            showingStatusEditor = true
                        } label: {
                            Label(L10n.statusUpdateStatus, systemImage: "pencil")
                                .font(.caption2)
                                .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)

                        Button(role: .destructive) {
                            Haptics.click()
                            showingClearStatusConfirm = true
                        } label: {
                            Image(systemName: "trash")
                                .font(.caption2)
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)
                    }
                }
                .padding(.vertical, 2)
            } else {
                Button {
                    Haptics.click()
                    showingStatusEditor = true
                } label: {
                    Label(L10n.statusSetStatus, systemImage: "plus.circle")
                }
            }
        }
    }

    private func levelSection(_ profile: SnUserProfile) -> some View {
        Section {
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text("\(L10n.accountLevel) \(profile.level)")
                        .font(.system(.caption, design: .rounded).bold())
                    Spacer()
                    Text("\(profile.experience) \(L10n.accountExperience)")
                        .font(.system(size: 10, design: .rounded))
                        .foregroundStyle(.secondary)
                }
                ProgressView(value: min(1, max(0, profile.levelingProgress)))
                    .tint(.accentColor)
            }
            .padding(.vertical, 2)
        }
    }

    private func load(force: Bool = false) async {
        if isLoading && !force { return }
        guard let creds = await AppState.shared.waitForCredentials() else { return }
        if account == nil { isLoading = true }
        errorMessage = nil
        defer { isLoading = false }

        do {
            async let profileReq = AppState.shared.networkService.fetchUserProfile(
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            async let statusReq = AppState.shared.networkService.fetchAccountStatus(
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            self.account = try await profileReq
            self.status = try? await statusReq
        } catch {
            if account == nil {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func clearStatus() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        do {
            try await AppState.shared.networkService.clearStatus(token: token, serverUrl: serverUrl)
            status = nil
            Haptics.success()
        } catch {
            Haptics.failure()
        }
    }
}
