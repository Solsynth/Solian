//
//  WalletView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS Wallet panel with .watchContainerBackground,
//  pull-to-refresh, horizontal pocket cards, LazyVStack transactions, and
//  shared AppState.shared.networkService.
//

import SwiftUI

struct WalletView: View {
    @State private var wallet: SnWatchWallet?
    @State private var transactions: [SnWatchTransaction] = []
    @State private var isLoading = false
    @State private var errorMessage: String?
    @State private var showQrSheet = false

    var body: some View {
        Group {
            if isLoading && wallet == nil {
                WatchLoadingView()
            } else if let errorMessage, wallet == nil {
                WatchErrorStateView(message: errorMessage) {
                    Task { await load(force: true) }
                }
            } else if let wallet {
                ScrollView {
                    VStack(alignment: .leading, spacing: 12) {
                        headerCard(wallet)
                        pocketsRail(wallet.pockets)
                        transactionsSection(wallet: wallet)
                    }
                    .padding(.horizontal, 6)
                    .padding(.vertical, 4)
                }
                .refreshable {
                    await load(force: true)
                }
            } else {
                WatchEmptyStateView(icon: "banknote", title: L10n.walletEmpty)
            }
        }
        .navigationTitle(L10n.walletTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.wallet)
        .toolbar {
            if wallet != nil {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        Haptics.click()
                        showQrSheet = true
                    } label: {
                        Image(systemName: "qrcode")
                    }
                    .accessibilityLabel(L10n.walletQrTitle)
                }
            }
        }
        .sheet(isPresented: $showQrSheet) {
            if let wallet {
                WalletQrView(wallet: wallet)
            }
        }
        .task {
            await load()
        }
    }

    private func headerCard(_ wallet: SnWatchWallet) -> some View {
        HStack(spacing: 8) {
            Image(systemName: "wallet.bifold.fill")
                .font(.title3)
                .foregroundStyle(.mint)
            VStack(alignment: .leading, spacing: 2) {
                Text(wallet.name)
                    .font(.headline)
                    .lineLimit(1)
                if wallet.isPrimary {
                    Text(L10n.walletPrimary)
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(.mint)
                }
            }
            Spacer(minLength: 0)
        }
        .watchCardStyle()
    }

    @ViewBuilder
    private func pocketsRail(_ pockets: [SnWatchWalletPocket]) -> some View {
        if !pockets.isEmpty {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(pockets) { pocket in
                        PocketCard(pocket: pocket)
                    }
                }
                .padding(.horizontal, 2)
            }
        }
    }

    @ViewBuilder
    private func transactionsSection(wallet: SnWatchWallet) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(L10n.walletRecentTransactions)
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 2)

            if transactions.isEmpty {
                Text("—")
                    .font(.caption2)
                    .foregroundStyle(.tertiary)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
            } else {
                LazyVStack(spacing: 6) {
                    ForEach(transactions) { tx in
                        TransactionRow(transaction: tx, walletId: wallet.id)
                    }
                }
            }
        }
    }

    private func load(force: Bool = false) async {
        if isLoading && !force { return }
        guard let creds = await AppState.shared.waitForCredentials() else { return }

        if wallet == nil { isLoading = true }
        errorMessage = nil
        defer { isLoading = false }

        do {
            async let walletReq = AppState.shared.networkService.fetchWallet(
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            async let txReq = AppState.shared.networkService.fetchTransactions(
                offset: 0,
                take: 20,
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            self.wallet = try await walletReq
            if let txs = try? await txReq {
                self.transactions = txs
            }
        } catch {
            if wallet == nil {
                errorMessage = error.localizedDescription
            }
        }
    }
}

private struct PocketCard: View {
    let pocket: SnWatchWalletPocket

    private var currencyMeta: (name: String, icon: String, color: Color) {
        switch pocket.currency.lowercased() {
        case "golds", "gold": return (L10n.walletCurrencyGolds, "dollarsign.circle.fill", .yellow)
        case "bits", "bit": return (L10n.walletCurrencyBits, "bitcoinsign.circle.fill", .cyan)
        case "crystals", "crystal": return (L10n.walletCurrencyCrystals, "diamond.fill", .purple)
        case "flames", "flame": return (L10n.walletCurrencyFlames, "flame.fill", .orange)
        default: return (pocket.currency.capitalized, "circle.fill", .mint)
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 4) {
                Image(systemName: currencyMeta.icon)
                    .font(.caption2)
                    .foregroundStyle(currencyMeta.color)
                Text(currencyMeta.name)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            Text(WatchFormatters.compactAmount(String(pocket.amount)))
                .font(.system(.title3, design: .rounded).bold())
                .monospacedDigit()
                .lineLimit(1)

            if pocket.heldAmount > 0 {
                let avail = max(0, pocket.amount - pocket.heldAmount)
                Text(String(format: L10n.walletAvailable, WatchFormatters.compactAmount(String(avail))))
                    .font(.system(size: 9))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
        }
        .frame(minWidth: 104, alignment: .leading)
        .watchCardStyle(cornerRadius: WatchTheme.compactCardCornerRadius)
    }
}

private struct TransactionRow: View {
    let transaction: SnWatchTransaction
    let walletId: String

    private var isIncoming: Bool {
        transaction.payeeWalletId == walletId
    }

    private var counterparty: String {
        if isIncoming {
            return transaction.payerWallet?.name ?? L10n.walletUnknown
        } else {
            return transaction.payeeWallet?.name ?? L10n.walletUnknown
        }
    }

    private var statusLabel: String? {
        if transaction.isFrozen == true { return L10n.walletStatusFrozen }
        switch transaction.status {
        case 0: return L10n.walletStatusPending
        case 2: return L10n.walletStatusRefunded
        case 3: return L10n.walletStatusCancelled
        default: return nil
        }
    }

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: isIncoming ? "arrow.down.left.circle.fill" : "arrow.up.right.circle.fill")
                .font(.body)
                .foregroundStyle(isIncoming ? .green : .orange)

            VStack(alignment: .leading, spacing: 1) {
                Text(counterparty)
                    .font(.caption2.weight(.semibold))
                    .lineLimit(1)
                HStack(spacing: 4) {
                    Text(WatchFormatters.relativeString(for: transaction.createdAt))
                    if let status = statusLabel {
                        Text("· \(status)")
                    }
                }
                .font(.system(size: 9))
                .foregroundStyle(.secondary)
                .lineLimit(1)
            }

            Spacer(minLength: 2)

            Text("\(isIncoming ? "+" : "-")\(WatchFormatters.compactAmount(String(transaction.amount)))")
                .font(.system(.caption2, design: .rounded).bold())
                .foregroundStyle(isIncoming ? .green : .primary)
                .monospacedDigit()
        }
        .watchCardStyle(cornerRadius: WatchTheme.compactCardCornerRadius)
    }
}
