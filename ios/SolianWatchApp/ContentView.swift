//
//  ContentView.swift
//  Solian Watch App
//
//  Root watchOS navigation shell using NavigationSplitView, @Observable stores,
//  and native watchOS list row styling with live unread badges.
//

import SwiftUI
import Combine

struct ContentView: View {
    private let appState = AppState.shared
    private let summaryStore = ChatSummaryStore.shared
    private let settingsStore = SettingsStore.shared

    @State private var selection: Panel?
    @State private var liveCancellable: AnyCancellable?

    enum Panel: String, Hashable, CaseIterable {
        case explore
        case chat
        case agent
        case notifications
        case wallet
        case account
        case checkIn
        case countdown
        case settings

        var icon: String {
            switch self {
            case .explore: return "globe.americas.fill"
            case .chat: return "message.fill"
            case .agent: return "sparkles"
            case .notifications: return "bell.fill"
            case .wallet: return "banknote.fill"
            case .account: return "person.crop.circle.fill"
            case .checkIn: return "checkmark.seal.fill"
            case .countdown: return "hourglass"
            case .settings: return "gearshape.fill"
            }
        }

        var tint: Color {
            switch self {
            case .explore: return WatchTheme.PanelTint.explore
            case .chat: return WatchTheme.PanelTint.chat
            case .agent: return WatchTheme.PanelTint.agent
            case .notifications: return WatchTheme.PanelTint.notifications
            case .wallet: return WatchTheme.PanelTint.wallet
            case .account: return WatchTheme.PanelTint.account
            case .checkIn: return WatchTheme.PanelTint.checkIn
            case .countdown: return WatchTheme.PanelTint.countdown
            case .settings: return WatchTheme.PanelTint.settings
            }
        }

        var title: String {
            switch self {
            case .explore: return L10n.panelExplore
            case .chat: return L10n.panelChat
            case .agent: return L10n.panelAgent
            case .notifications: return L10n.panelNotifications
            case .wallet: return L10n.panelWallet
            case .account: return L10n.panelAccount
            case .checkIn: return L10n.panelCheckIn
            case .countdown: return L10n.panelCountdown
            case .settings: return L10n.panelSettings
            }
        }
    }

    init() {
        let stored = UserDefaults.standard.string(forKey: "lastPanel") ?? Panel.explore.rawValue
        _selection = State(initialValue: Panel(rawValue: stored) ?? .explore)
    }

    var body: some View {
        Group {
            if appState.requiresSignIn {
                NavigationStack {
                    SignInView()
                }
            } else {
                NavigationSplitView {
                    sidebar
                } detail: {
                    detail
                }
            }
        }
        .onAppear {
            PhoneHandoffService.shared.activateIfSupported()
            guard liveCancellable == nil else { return }
            summaryStore.loadCached()
            liveCancellable = summaryStore.observeLiveMessages()
        }
        .onDisappear {
            liveCancellable?.cancel()
            liveCancellable = nil
        }
        .onChange(of: selection) { _, newValue in
            if let newValue {
                Haptics.click()
                UserDefaults.standard.set(newValue.rawValue, forKey: "lastPanel")
            }
        }
        .environment(\.locale, settingsStore.currentLocale)
        .tint(settingsStore.resolvedAccentColor)
    }

    private var sidebar: some View {
        List(selection: $selection) {
            AppInfoHeaderView()
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets(top: 2, leading: 2, bottom: 6, trailing: 2))

            ForEach(Panel.allCases, id: \.self) { panel in
                sidebarRow(for: panel)
                    .tag(panel)
            }
        }
        .listStyle(.carousel)
        .watchContainerBackground(selection?.tint ?? WatchTheme.PanelTint.explore)
    }

    @ViewBuilder
    private func sidebarRow(for panel: Panel) -> some View {
        let unread = panel == .chat ? summaryStore.totalUnreadCount : 0
        HStack(spacing: 10) {
            ZStack {
                Circle()
                    .fill(panel.tint.gradient.opacity(0.28))
                    .frame(width: 28, height: 28)
                Image(systemName: panel.icon)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(panel.tint)
            }

            Text(panel.title)
                .font(.body)
                .lineLimit(1)

            Spacer(minLength: 4)

            if unread > 0 {
                Text(unread > 99 ? "99+" : "\(unread)")
                    .font(.system(size: 10, weight: .bold, design: .rounded))
                    .foregroundStyle(.white)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.red.gradient, in: Capsule())
            }
        }
        .padding(.vertical, 2)
    }

    @ViewBuilder
    private var detail: some View {
        switch selection {
        case .explore:
            ExploreView()
        case .chat:
            ChatView()
        case .agent:
            AgentChatView()
        case .notifications:
            NotificationView()
        case .wallet:
            WalletView()
        case .account:
            AccountView()
        case .checkIn:
            CheckInView()
        case .countdown:
            CountdownView()
        case .settings:
            SettingsView()
        case .none:
            Text(L10n.panelSelectPanel)
                .foregroundStyle(.secondary)
        }
    }
}
