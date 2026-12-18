//
//  WatchStateViews.swift
//  Solian Watch App
//
//  Shared watchOS loading, empty, error, and iPhone handoff components.
//

import SwiftUI

struct WatchLoadingView: View {
    var message: String? = nil

    var body: some View {
        VStack(spacing: 8) {
            ProgressView()
                .controlSize(.regular)
            if let message, !message.isEmpty {
                Text(message)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding()
    }
}

struct WatchEmptyStateView: View {
    let icon: String
    let title: String
    var message: String? = nil
    var actionTitle: String? = nil
    var action: (() -> Void)? = nil

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: icon)
                .font(.title2)
                .foregroundStyle(.secondary)
            Text(title)
                .font(.headline)
                .multilineTextAlignment(.center)
            if let message, !message.isEmpty {
                Text(message)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
            }
            if let actionTitle, let action {
                Button(actionTitle) {
                    Haptics.click()
                    action()
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .padding(.top, 4)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 16)
        .padding(.horizontal, 8)
    }
}

struct WatchErrorStateView: View {
    let message: String
    var retryTitle: String = L10n.chatRetry
    let onRetry: () -> Void

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.title3)
                .foregroundStyle(.orange)
            Text(message)
                .font(.caption2)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .lineLimit(4)
            Button(retryTitle) {
                Haptics.click()
                onRetry()
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 16)
        .padding(.horizontal, 8)
    }
}

/// Unified "Open on iPhone" button using PhoneHandoffService.
struct WatchPhoneHandoffButton: View {
    let urlString: String
    var label: String = L10n.linkOpenOnPhone

    @State private var state: HandoffState = .idle

    private enum HandoffState {
        case idle, sending, sent, unreachable
    }

    var body: some View {
        Button {
            Task { await send() }
        } label: {
            HStack(spacing: 6) {
                switch state {
                case .idle:
                    Image(systemName: "iphone.and.arrow.forward")
                    Text(label)
                case .sending:
                    ProgressView()
                        .controlSize(.mini)
                    Text(label)
                case .sent:
                    Image(systemName: "checkmark.circle.fill")
                        .foregroundStyle(.green)
                    Text(L10n.linkOpenedOnPhone)
                case .unreachable:
                    Image(systemName: "iphone.slash")
                        .foregroundStyle(.orange)
                    Text(L10n.linkPhoneUnreachable)
                }
            }
            .font(.caption2)
            .lineLimit(1)
        }
        .disabled(state == .sending)
    }

    private func send() async {
        Haptics.click()
        state = .sending
        let result = await PhoneHandoffService.shared.openOnPhone(url: urlString)
        switch result {
        case .sent:
            Haptics.success()
            state = .sent
        case .unreachable, .failed:
            Haptics.failure()
            state = .unreachable
        }
        try? await Task.sleep(for: .seconds(2.5))
        state = .idle
    }
}
