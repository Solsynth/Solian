//
//  PhotoPickerView.swift
//  Solian Watch App
//
//  PhotosPicker sheet that cleanly handles cancellation (no stuck black screen)
//  and converts the selected photo to a temporary JPEG off the main thread.
//

import SwiftUI
import PhotosUI

struct PhotoPickerView: View {
    let onSend: (URL) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var isPresented = false
    @State private var hasPresentedOnce = false
    @State private var pickerItem: PhotosPickerItem?
    @State private var isSending = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            VStack(spacing: 10) {
                if isSending {
                    WatchLoadingView(message: L10n.photoPickerSending)
                } else if let errorMessage {
                    WatchErrorStateView(message: errorMessage) {
                        self.errorMessage = nil
                        isPresented = true
                    }
                } else {
                    Button {
                        Haptics.click()
                        isPresented = true
                    } label: {
                        Label(L10n.photoPickerChoosePhoto, systemImage: "photo.on.rectangle")
                    }
                    .buttonStyle(.borderedProminent)
                }
            }
            .navigationTitle(L10n.composerPhoto)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
            .photosPicker(isPresented: $isPresented, selection: $pickerItem, matching: .images)
            .onAppear {
                if !hasPresentedOnce {
                    hasPresentedOnce = true
                    isPresented = true
                }
            }
            .onChange(of: isPresented) { _, presented in
                if !presented && pickerItem == nil && !isSending && errorMessage == nil {
                    dismiss()
                }
            }
            .onChange(of: pickerItem) { _, newItem in
                guard let newItem else { return }
                Task { await prepareAndSend(newItem) }
            }
        }
    }

    private func prepareAndSend(_ item: PhotosPickerItem) async {
        isSending = true
        errorMessage = nil
        do {
            guard let data = try await item.loadTransferable(type: Data.self) else {
                throw URLError(.cannotDecodeContentData)
            }
            let tempURL = try await Task.detached(priority: .userInitiated) { () throws -> URL in
                let jpegData: Data
                if let uiImage = UIImage(data: data), let compressed = uiImage.jpegData(compressionQuality: 0.82) {
                    jpegData = compressed
                } else {
                    jpegData = data
                }
                let url = FileManager.default.temporaryDirectory
                    .appendingPathComponent("watch_photo_\(UUID().uuidString).jpg")
                try jpegData.write(to: url, options: .atomic)
                return url
            }.value

            Haptics.success()
            onSend(tempURL)
            dismiss()
        } catch {
            Haptics.failure()
            errorMessage = error.localizedDescription
            pickerItem = nil
            isSending = false
        }
    }
}
