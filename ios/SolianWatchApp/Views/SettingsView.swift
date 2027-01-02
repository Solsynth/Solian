//
//  SettingsView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS List/Section Settings screen with cached wallpaper
//  preview, adaptive 4-column AccentColorPicker (40mm safe), and live haptics.
//

import SwiftUI
import PhotosUI

struct SettingsView: View {
    @Bindable private var settings = SettingsStore.shared
    @State private var selectedPhotoItem: PhotosPickerItem?
    @State private var showingPurgeConfirmation = false
    @State private var showingSignOutConfirmation = false
    @State private var purgeCompleted = false

    private let languages: [(code: String, label: String)] = [
        ("system", L10n.settingsLanguageSystem),
        ("en", "English"),
        ("zh-Hans", "简体中文"),
        ("zh-Hant", "繁體中文"),
    ]

    var body: some View {
        List {
            // MARK: - Appearance
            Section(L10n.settingsBackgroundImage) {
                if let bg = settings.backgroundImage {
                    Image(uiImage: bg)
                        .resizable()
                        .scaledToFill()
                        .frame(height: 64)
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                        .listRowInsets(EdgeInsets(top: 4, leading: 4, bottom: 4, trailing: 4))
                }

                PhotosPicker(selection: $selectedPhotoItem, matching: .images) {
                    Label(L10n.settingsBackgroundChoose, systemImage: "photo")
                }

                if settings.hasBackgroundImage {
                    Button(role: .destructive) {
                        Haptics.click()
                        settings.clearBackgroundImage()
                    } label: {
                        Label(L10n.settingsBackgroundClear, systemImage: "trash")
                    }
                }
            }

            // MARK: - Accent Color
            Section(L10n.settingsAccentColor) {
                LazyVGrid(
                    columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 4),
                    spacing: 10
                ) {
                    ForEach(SettingsStore.accentColorOptions) { option in
                        let isSelected = settings.accentColorName == option.id
                        Button {
                            Haptics.click()
                            settings.accentColorName = option.id
                        } label: {
                            ZStack {
                                Circle()
                                    .fill(option.color.gradient)
                                    .frame(width: 28, height: 28)
                                if option.id == "system" {
                                    Image(systemName: "applewatch")
                                        .font(.system(size: 11, weight: .bold))
                                        .foregroundStyle(.white)
                                } else if isSelected {
                                    Image(systemName: "checkmark")
                                        .font(.system(size: 11, weight: .bold))
                                        .foregroundStyle(.white)
                                }
                            }
                            .overlay(
                                Circle()
                                    .strokeBorder(.white, lineWidth: isSelected ? 2 : 0)
                                    .frame(width: 32, height: 32)
                            )
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(option.label)
                    }
                }
                .padding(.vertical, 4)
            }

            // MARK: - Client Preferences
            Section(L10n.settingsClient) {
                Toggle(L10n.settingsHapticFeedback, isOn: $settings.hapticFeedback)
                Toggle(L10n.settingsShowTimestamps, isOn: $settings.showTimestamps)
                Toggle(L10n.settingsAutoRefresh, isOn: $settings.autoRefresh)

                Picker(L10n.settingsLanguage, selection: $settings.languageCode) {
                    ForEach(languages, id: \.code) { lang in
                        Text(lang.label).tag(lang.code)
                    }
                }
            }

            // MARK: - About
            Section(L10n.settingsAbout) {
                HStack(spacing: 8) {
                    Image("Logo")
                        .resizable()
                        .scaledToFit()
                        .frame(width: 28, height: 28)
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    VStack(alignment: .leading, spacing: 1) {
                        Text("Solian").font(.headline)
                        Text(L10n.settingsWatchApp)
                            .font(.system(size: 10))
                            .foregroundStyle(.secondary)
                    }
                }

                infoRow(L10n.settingsVersion, "\(settings.appVersion) (\(settings.buildNumber))")
                if let host = AppState.shared.serverUrl.flatMap({ URL(string: $0)?.host ?? $0 }) {
                    infoRow(L10n.settingsServer, host)
                }
                infoRow(L10n.settingsBundleId, settings.bundleId)
            }

            // MARK: - Data & Account
            Section(L10n.settingsLocalData) {
                Button(role: .destructive) {
                    Haptics.click()
                    showingPurgeConfirmation = true
                } label: {
                    Label(L10n.settingsClearLocalData, systemImage: "trash")
                }

                if purgeCompleted {
                    Text(L10n.settingsClearLocalDataDone)
                        .font(.caption2)
                        .foregroundStyle(.green)
                }

                Button(role: .destructive) {
                    Haptics.click()
                    showingSignOutConfirmation = true
                } label: {
                    Label(L10n.accountSignOut, systemImage: "rectangle.portrait.and.arrow.right")
                }
            }
        }
        .listStyle(.carousel)
        .navigationTitle(L10n.panelSettings)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.settings)
        .onChange(of: selectedPhotoItem) { _, newItem in
            guard let newItem else { return }
            Task {
                if let data = try? await newItem.loadTransferable(type: Data.self),
                   let uiImage = UIImage(data: data) {
                    settings.setBackgroundImage(uiImage)
                    Haptics.success()
                }
                selectedPhotoItem = nil
            }
        }
        .confirmationDialog(
            L10n.settingsClearLocalData,
            isPresented: $showingPurgeConfirmation,
            titleVisibility: .visible
        ) {
            Button(L10n.settingsClearLocalDataButton, role: .destructive) {
                AppState.shared.purgeLocalData()
                Haptics.success()
                purgeCompleted = true
            }
            Button(L10n.accountCancel, role: .cancel) {}
        } message: {
            Text(L10n.settingsClearLocalDataMessage)
        }
        .confirmationDialog(
            L10n.accountSignOut,
            isPresented: $showingSignOutConfirmation,
            titleVisibility: .visible
        ) {
            Button(L10n.accountSignOut, role: .destructive) {
                Haptics.click()
                AppState.shared.signOutStandalone()
            }
            Button(L10n.accountCancel, role: .cancel) {}
        }
    }

    private func infoRow(_ label: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(label)
                .font(.system(size: 10))
                .foregroundStyle(.secondary)
            Text(value)
                .font(.caption2)
                .lineLimit(1)
        }
    }
}
