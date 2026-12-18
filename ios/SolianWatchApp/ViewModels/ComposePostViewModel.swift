//
//  ComposePostViewModel.swift
//  Solian Watch App
//
//  @Observable post composer ViewModel using the shared AppState.shared.networkService.
//

import Foundation
import Observation

@MainActor
@Observable
final class ComposePostViewModel {
    var content = ""
    var visibility = 0
    var isPosting = false
    var errorMessage: String?
    var didPost = false
    private(set) var attachments: [SnCloudFile] = []
    var isUploading = false
    var uploadMessage: String?

    var replyToPostId: String? = nil
    var forwardPostId: String? = nil
    var editingPostId: String? = nil

    private(set) var publishers: [SnPublisher] = []
    var currentPublisher: SnPublisher?

    var mode: ComposeMode {
        if editingPostId != nil { return .edit }
        if forwardPostId != nil { return .forward }
        if replyToPostId != nil { return .reply }
        return .newPost
    }

    var canSend: Bool {
        !content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty
    }

    func addCloudAttachment(_ file: SnCloudFile) {
        guard !attachments.contains(where: { $0.id == file.id }) else { return }
        attachments.append(file)
        uploadMessage = file.name.isEmpty ? nil : file.name
    }

    func uploadAndAdd(_ fileURL: URL, contentType: String, token: String, serverUrl: String) async {
        guard !isUploading else { return }
        isUploading = true
        uploadMessage = nil
        defer { isUploading = false }

        do {
            let cloudFile = try await AppState.shared.networkService.uploadCloudFile(
                fileURL: fileURL,
                contentType: contentType,
                usage: "post",
                token: token,
                serverUrl: serverUrl
            )
            addCloudAttachment(cloudFile)
            Haptics.success()
        } catch {
            errorMessage = error.localizedDescription
            Haptics.failure()
        }
    }

    func removeAttachment(_ id: String) {
        attachments.removeAll { $0.id == id }
    }

    func seedAttachments(_ files: [SnCloudFile]) {
        attachments = files
    }

    func loadPublishers(token: String, serverUrl: String) async {
        guard publishers.isEmpty else { return }
        do {
            let list = try await AppState.shared.networkService.fetchManagedPublishers(
                token: token,
                serverUrl: serverUrl
            )
            publishers = list
            if currentPublisher == nil {
                currentPublisher = list.first { $0.type == 0 } ?? list.first
            }
        } catch {
            print("[watchOS] load publishers failed: \(error)")
        }
    }

    func save(token: String, serverUrl: String) async {
        guard !isPosting else { return }
        guard !content.isEmpty || !attachments.isEmpty else { return }
        isPosting = true
        errorMessage = nil

        do {
            if let editingPostId {
                try await AppState.shared.networkService.updatePost(
                    postId: editingPostId,
                    content: content,
                    visibility: visibility,
                    attachments: attachments.map(\.id),
                    pubName: currentPublisher?.name,
                    token: token,
                    serverUrl: serverUrl
                )
            } else {
                try await AppState.shared.networkService.createPost(
                    content: content,
                    visibility: visibility,
                    attachments: attachments.map(\.id),
                    replyTo: replyToPostId,
                    forwardTo: forwardPostId,
                    pubName: currentPublisher?.name,
                    token: token,
                    serverUrl: serverUrl
                )
            }
            Haptics.success()
            didPost = true
        } catch {
            errorMessage = error.localizedDescription
            Haptics.failure()
        }

        isPosting = false
    }
}

enum ComposeMode {
    case newPost
    case reply
    case forward
    case edit
}
