//
//  NotificationView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS Notifications panel with @Observable ViewModel,
//  .watchContainerBackground, pull-to-refresh, and unified iPhone handoff.
//

import SwiftUI
import Observation

@MainActor
@Observable
final class NotificationViewModel {
    private(set) var notifications: [SnNotification] = []
    private(set) var total = 0
    private(set) var isLoading = false
    private(set) var isLoadingMore = false
    private(set) var errorMessage: String?

    @ObservationIgnored
    private let pageSize = 20

    var hasMore: Bool { notifications.count < total }

    func load(force: Bool = false) async {
        if isLoading && !force { return }
        guard let creds = await AppState.shared.waitForCredentials() else { return }

        isLoading = true
        errorMessage = nil
        defer { isLoading = false }

        do {
            let resp = try await AppState.shared.networkService.fetchNotifications(
                offset: 0,
                take: pageSize,
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            notifications = resp.notifications
            total = resp.total
        } catch {
            if notifications.isEmpty {
                errorMessage = error.localizedDescription
            }
        }
    }

    func loadMore() async {
        guard hasMore, !isLoadingMore else { return }
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }

        isLoadingMore = true
        defer { isLoadingMore = false }

        do {
            let resp = try await AppState.shared.networkService.fetchNotifications(
                offset: notifications.count,
                take: pageSize,
                token: token,
                serverUrl: serverUrl
            )
            let existing = Set(notifications.map(\.id))
            let fresh = resp.notifications.filter { !existing.contains($0.id) }
            notifications.append(contentsOf: fresh)
            total = resp.total
        } catch {
            print("[NotificationViewModel] loadMore failed: \(error)")
        }
    }
}

struct NotificationView: View {
    @State private var viewModel = NotificationViewModel()

    var body: some View {
        Group {
            if viewModel.isLoading && viewModel.notifications.isEmpty {
                WatchLoadingView()
            } else if let error = viewModel.errorMessage, viewModel.notifications.isEmpty {
                WatchErrorStateView(message: error, retryTitle: L10n.notificationsRetry) {
                    Task { await viewModel.load(force: true) }
                }
            } else if viewModel.notifications.isEmpty {
                WatchEmptyStateView(icon: "bell.slash", title: L10n.notificationsEmpty)
            } else {
                List {
                    ForEach(viewModel.notifications) { item in
                        NavigationLink {
                            NotificationDetailView(notification: item)
                        } label: {
                            notificationRow(item)
                        }
                    }

                    if viewModel.hasMore {
                        Button {
                            Haptics.click()
                            Task { await viewModel.loadMore() }
                        } label: {
                            if viewModel.isLoadingMore {
                                ProgressView().controlSize(.mini)
                            } else {
                                Text(L10n.notificationsLoadMore)
                            }
                        }
                        .frame(maxWidth: .infinity)
                        .disabled(viewModel.isLoadingMore)
                    }
                }
                .listStyle(.carousel)
                .refreshable {
                    await viewModel.load(force: true)
                }
            }
        }
        .navigationTitle(L10n.notificationsTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.notifications)
        .task {
            await viewModel.load()
        }
    }

    private func notificationRow(_ item: SnNotification) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 5) {
                if item.viewedAt == nil {
                    Circle()
                        .fill(Color.orange)
                        .frame(width: 6, height: 6)
                }
                Text(item.title)
                    .font(.caption.weight(.semibold))
                    .lineLimit(1)
                Spacer(minLength: 2)
                if SettingsStore.shared.showTimestamps {
                    Text(WatchFormatters.relativeString(for: item.createdAt))
                        .font(.system(size: 9))
                        .foregroundStyle(.secondary)
                }
            }

            if !item.subtitle.isEmpty {
                Text(item.subtitle)
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            if !item.content.isEmpty {
                Text(item.content)
                    .font(.system(size: 11))
                    .foregroundStyle(.tertiary)
                    .lineLimit(2)
            }
        }
        .padding(.vertical, 2)
    }
}

private struct NotificationDetailView: View {
    let notification: SnNotification

    private var actionUri: String? {
        if let raw = notification.meta["action_uri"]?.value as? String, !raw.isEmpty {
            return raw
        }
        return nil
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 6) {
                    if notification.viewedAt == nil {
                        Text(L10n.notificationsUnread)
                            .font(.system(size: 9, weight: .bold))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.orange.gradient, in: Capsule())
                    }
                    Text(WatchFormatters.mediumDateShortTime.string(from: notification.createdAt))
                        .font(.system(size: 10))
                        .foregroundStyle(.secondary)
                }

                Text(notification.title)
                    .font(.headline)

                if !notification.subtitle.isEmpty {
                    Text(notification.subtitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }

                if !notification.content.isEmpty {
                    MarkdownText(content: notification.content)
                        .font(.body)
                }

                if let uri = actionUri {
                    WatchPhoneHandoffButton(urlString: uri)
                        .buttonStyle(.borderedProminent)
                        .frame(maxWidth: .infinity)
                        .padding(.top, 4)
                }
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 6)
        }
        .navigationTitle(L10n.notificationsDetailTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.notifications)
    }
}
