//
//  StatusCreationView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS Status editor using List + navigation-link Pickers
//  (eliminating nested .wheel Digital Crown conflict), working auto-clear
//  presets, and .toolbar Cancel/Save controls.
//

import SwiftUI

struct StatusCreationView: View {
    let currentStatus: SnAccountStatus?
    let onSaved: (SnAccountStatus?) -> Void

    @Environment(\.dismiss) private var dismiss

    @State private var label: String
    @State private var symbol: String
    @State private var attitude: Int
    @State private var statusType: Int
    @State private var clearPreset: ClearPreset = .none
    @State private var isSaving = false
    @State private var errorMessage: String?

    private enum ClearPreset: Int, CaseIterable, Identifiable {
        case none = 0
        case oneHour = 1
        case fourHours = 4
        case twentyFourHours = 24

        var id: Int { rawValue }

        var title: String {
            switch self {
            case .none: return L10n.statusNoAutoClear
            case .oneHour: return "1h"
            case .fourHours: return "4h"
            case .twentyFourHours: return "24h"
            }
        }

        var targetDate: Date? {
            guard rawValue > 0 else { return nil }
            return Date().addingTimeInterval(TimeInterval(rawValue * 3600))
        }
    }

    init(currentStatus: SnAccountStatus?, onSaved: @escaping (SnAccountStatus?) -> Void) {
        self.currentStatus = currentStatus
        self.onSaved = onSaved
        _label = State(initialValue: currentStatus?.label ?? "")
        _symbol = State(initialValue: currentStatus?.symbol ?? "")
        _attitude = State(initialValue: currentStatus?.attitude ?? 0)
        _statusType = State(initialValue: currentStatus?.type ?? 0)
    }

    var body: some View {
        NavigationStack {
            List {
                Section(L10n.statusTitle) {
                    TextField(L10n.statusLabel, text: $label)
                    TextField(L10n.statusSymbol, text: $symbol)
                }

                Section {
                    Picker(L10n.statusMood, selection: $attitude) {
                        Text(L10n.statusAttitudePositive).tag(1)
                        Text(L10n.statusAttitudeNeutral).tag(0)
                        Text(L10n.statusAttitudeNegative).tag(-1)
                    }

                    Picker(L10n.statusVisibility, selection: $statusType) {
                        Text(L10n.statusTypeOnline).tag(0)
                        Text(L10n.statusTypeBusy).tag(1)
                        Text(L10n.statusTypeDoNotDisturb).tag(2)
                        Text(L10n.statusTypeInvisible).tag(3)
                    }

                    Picker(L10n.statusAutoClearTime, selection: $clearPreset) {
                        ForEach(ClearPreset.allCases) { preset in
                            Text(preset.title).tag(preset)
                        }
                    }
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .font(.caption2)
                            .foregroundStyle(.red)
                    }
                }

                if currentStatus != nil {
                    Section {
                        Button(role: .destructive) {
                            Task { await deleteStatus() }
                        } label: {
                            Label(L10n.statusDelete, systemImage: "trash")
                        }
                        .disabled(isSaving)
                    }
                }
            }
            .navigationTitle(currentStatus == nil ? L10n.statusSetStatus : L10n.statusUpdateStatus)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.account, allowWallpaper: false)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button {
                        Haptics.click()
                        dismiss()
                    } label: {
                        Image(systemName: "xmark")
                    }
                    .accessibilityLabel(L10n.statusCancel)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button {
                        Task { await save() }
                    } label: {
                        if isSaving {
                            ProgressView().controlSize(.mini)
                        } else {
                            Image(systemName: "checkmark")
                        }
                    }
                    .disabled(isSaving || label.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    .accessibilityLabel(L10n.statusSave)
                }
            }
        }
    }

    private func save() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else {
            errorMessage = L10n.statusAuthenticationError
            return
        }
        Haptics.click()
        isSaving = true
        errorMessage = nil
        defer { isSaving = false }

        do {
            let trimmedSymbol = symbol.trimmingCharacters(in: .whitespacesAndNewlines)
            let updated = try await AppState.shared.networkService.createOrUpdateStatus(
                attitude: attitude,
                statusType: statusType,
                clearedAt: clearPreset.targetDate,
                label: label.trimmingCharacters(in: .whitespacesAndNewlines),
                symbol: trimmedSymbol.isEmpty ? nil : trimmedSymbol,
                token: token,
                serverUrl: serverUrl
            )
            Haptics.success()
            onSaved(updated)
            dismiss()
        } catch {
            Haptics.failure()
            errorMessage = error.localizedDescription
        }
    }

    private func deleteStatus() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        Haptics.click()
        isSaving = true
        defer { isSaving = false }
        do {
            try await AppState.shared.networkService.clearStatus(token: token, serverUrl: serverUrl)
            Haptics.success()
            onSaved(nil)
            dismiss()
        } catch {
            Haptics.failure()
            errorMessage = error.localizedDescription
        }
    }
}
