//
//  AppInfoHeaderView.swift
//  Solian Watch App
//
//  Compact sidebar header with app identity and live WebSocket status dot.
//

import Combine
import SwiftUI

struct AppInfoHeaderView: View {
    @State private var connectionState: WebSocketState = .disconnected
    @State private var cancellable: AnyCancellable?

    var body: some View {
        HStack(spacing: 8) {
            Image("Logo")
                .resizable()
                .scaledToFit()
                .frame(width: 26, height: 26)
                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))

            VStack(alignment: .leading, spacing: 1) {
                Text("Solian")
                    .font(.headline)
                    .lineLimit(1)
                Text(statusLabel)
                    .font(.system(size: 10))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            Spacer(minLength: 4)

            Circle()
                .fill(statusColor.gradient)
                .frame(width: 8, height: 8)
                .shadow(color: statusColor.opacity(0.6), radius: 3)
                .accessibilityLabel("Connection: \(statusLabel)")
        }
        .padding(.vertical, 2)
        .onAppear {
            cancellable = AppState.shared.networkService.stateStream
                .receive(on: DispatchQueue.main)
                .sink { state in
                    connectionState = state
                }
        }
        .onDisappear {
            cancellable?.cancel()
            cancellable = nil
        }
    }

    private var statusLabel: String {
        switch connectionState {
        case .connected: return L10n.connectionConnected
        case .connecting: return L10n.connectionConnecting
        case .disconnected: return L10n.connectionDisconnected
        case .serverDown: return L10n.connectionServerDown
        case .duplicateDevice: return L10n.connectionDuplicateDevice
        case .error(let msg): return String(format: L10n.connectionError, msg)
        }
    }

    private var statusColor: Color {
        switch connectionState {
        case .connected: return .green
        case .connecting: return .orange
        case .disconnected, .serverDown, .duplicateDevice, .error:
            return .red
        }
    }
}
