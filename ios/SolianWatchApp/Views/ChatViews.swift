//
//  ChatViews.swift
//  Solian Watch App
//
//  Rebuilt native watchOS Chat experience:
//  - Filterable room list (no horizontal TabView hijacking back-swipe)
//  - Bottom-anchored LazyVStack timeline with date & unread dividers
//  - Native iMessage-style bubbles, edit/reply banners, and NavigationStack sheets
//

import SwiftUI

// MARK: - Chat Filter

enum ChatRoomFilter: Int, CaseIterable, Identifiable {
    case all = 0
    case direct = 1
    case group = 2

    var id: Int { rawValue }

    var title: String {
        switch self {
        case .all: return L10n.chatTabAll
        case .direct: return L10n.chatTabDirect
        case .group: return L10n.chatTabGroup
        }
    }

    var icon: String {
        switch self {
        case .all: return "tray.full.fill"
        case .direct: return "person.fill"
        case .group: return "person.3.fill"
        }
    }
}

// MARK: - ChatView (Room List)

struct ChatView: View {
    private let appState = AppState.shared
    private let summaryStore = ChatSummaryStore.shared

    @State private var chatRooms: [SnChatRoom] = []
    @State private var invites: [SnChatMember] = []
    @State private var filter: ChatRoomFilter = .all
    @State private var isLoading = false
    @State private var errorMessage: String?
    @State private var showingInvites = false
    @State private var showingFilterSheet = false

    private var filteredRooms: [SnChatRoom] {
        let base: [SnChatRoom]
        switch filter {
        case .all: base = chatRooms
        case .direct: base = chatRooms.filter { $0.type == 1 }
        case .group: base = chatRooms.filter { $0.type != 1 }
        }
        return base.sorted { lhs, rhs in
            let lDate = summaryStore.summary(for: lhs.id)?.lastMessage?.createdAt ?? lhs.updatedAt
            let rDate = summaryStore.summary(for: rhs.id)?.lastMessage?.createdAt ?? rhs.updatedAt
            if lDate != rDate { return lDate > rDate }
            if lhs.createdAt != rhs.createdAt { return lhs.createdAt > rhs.createdAt }
            return lhs.id < rhs.id
        }
    }

    var body: some View {
        Group {
            if isLoading && chatRooms.isEmpty {
                WatchLoadingView(message: L10n.chatLoading)
            } else if let errorMessage, chatRooms.isEmpty {
                WatchErrorStateView(message: errorMessage) {
                    Task { await fetchAll(force: true) }
                }
            } else if filteredRooms.isEmpty {
                WatchEmptyStateView(
                    icon: "bubble.left.and.bubble.right",
                    title: L10n.chatNoChats,
                    actionTitle: filter == .all ? nil : L10n.chatTabAll,
                    action: filter == .all ? nil : { filter = .all }
                )
            } else {
                List {
                    ForEach(filteredRooms) { room in
                        NavigationLink {
                            ChatRoomView(room: room)
                        } label: {
                            ChatRoomListItem(
                                room: room,
                                summary: summaryStore.summary(for: room.id)
                            )
                        }
                    }
                }
                .listStyle(.carousel)
                .refreshable {
                    await fetchAll(force: true)
                }
            }
        }
        .navigationTitle(filter == .all ? L10n.panelChat : filter.title)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.chat)
        .toolbar {
            ToolbarItem(placement: .bottomBar) {
                Button {
                    Haptics.click()
                    showingFilterSheet = true
                } label: {
                    Image(systemName: filter == .all ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill")
                }
                .accessibilityLabel(filter.title)
            }

            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Haptics.click()
                    showingInvites = true
                } label: {
                    ZStack(alignment: .topTrailing) {
                        Image(systemName: "envelope.fill")
                        if !invites.isEmpty {
                            Circle()
                                .fill(Color.red)
                                .frame(width: 7, height: 7)
                                .offset(x: 2, y: -2)
                        }
                    }
                }
                .accessibilityLabel(L10n.chatInvites)
            }
        }
        .sheet(isPresented: $showingFilterSheet) {
            NavigationStack {
                List(ChatRoomFilter.allCases) { option in
                    Button {
                        Haptics.click()
                        filter = option
                        showingFilterSheet = false
                    } label: {
                        HStack {
                            Label(option.title, systemImage: option.icon)
                            Spacer()
                            if filter == option {
                                Image(systemName: "checkmark")
                                    .foregroundStyle(.tint)
                            }
                        }
                    }
                }
                .navigationTitle(L10n.panelChat)
                .navigationBarTitleDisplayMode(.inline)
                .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
            }
        }
        .sheet(isPresented: $showingInvites) {
            ChatInvitesView(invites: $invites) {
                Task { await fetchAll(force: true) }
            }
        }
        .task {
            if chatRooms.isEmpty {
                let cached = ChatCache.shared.loadRooms()
                if !cached.isEmpty {
                    chatRooms = cached.map(\.room)
                }
            }
            await fetchAll(force: false)
        }
    }

    private func fetchAll(force: Bool) async {
        if isLoading && !force { return }
        guard let creds = await appState.waitForCredentials() else { return }

        if chatRooms.isEmpty { isLoading = true }
        errorMessage = nil
        defer { isLoading = false }

        do {
            async let roomsReq = appState.networkService.fetchChatRooms(
                token: creds.token,
                serverUrl: creds.serverUrl,
                offset: 0,
                take: 100
            )
            async let summaryReq = appState.networkService.fetchChatSummary(
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            async let invitesReq = appState.networkService.fetchChatInvites(
                token: creds.token,
                serverUrl: creds.serverUrl
            )

            let roomsResp = try await roomsReq
            self.chatRooms = roomsResp.rooms
            ChatCache.shared.saveRooms(roomsResp.rooms)

            do {
                let summaries = try await summaryReq
                summaryStore.apply(summaries)
            } catch {
                print("[ChatView] fetchChatSummary failed: \(error)")
            }
            if let invitesResp = try? await invitesReq {
                self.invites = invitesResp.invites
            }
        } catch {
            if chatRooms.isEmpty {
                errorMessage = error.localizedDescription
            }
        }
    }
}

// MARK: - Room Display Helpers

private extension SnChatRoom {
    func directPeerAccount(currentAccountId: String?) -> SnAccount? {
        guard type == 1 else { return account }
        if let members, !members.isEmpty {
            if let currentId = currentAccountId,
               let other = members.first(where: { $0.account?.id != currentId })?.account {
                return other
            }
            if let first = members.first?.account {
                return first
            }
        }
        return account
    }

    func resolvedTitle(currentAccountId: String?) -> String {
        if type == 1, let peer = directPeerAccount(currentAccountId: currentAccountId) {
            if !peer.nick.isEmpty { return peer.nick }
            if !peer.name.isEmpty { return peer.name }
        }
        if let name, !name.isEmpty { return name }
        if let account {
            if !account.nick.isEmpty { return account.nick }
            if !account.name.isEmpty { return account.name }
        }
        return type == 1 ? L10n.chatDirectMessage : L10n.chatGroupChat
    }

    func resolvedAvatarPictureId(currentAccountId: String?) -> String? {
        if type == 1, let peer = directPeerAccount(currentAccountId: currentAccountId) {
            return peer.profile?.picture?.id ?? picture?.id
        }
        return picture?.id ?? account?.profile?.picture?.id
    }
}

// MARK: - ChatRoomListItem

private struct ChatRoomListItem: View {
    let room: SnChatRoom
    let summary: ChatSummary?

    private var title: String {
        room.resolvedTitle(currentAccountId: AppState.shared.currentAccountId)
    }

    private var avatarURL: String? {
        room.resolvedAvatarPictureId(currentAccountId: AppState.shared.currentAccountId)
    }

    private var previewText: String? {
        guard let msg = summary?.lastMessage else { return nil }
        if msg.isDeletedRow { return L10n.chatRoomDeletedMessage }
        if msg.type == "voice" { return L10n.composerVoice }
        if let content = msg.content, !content.isEmpty {
            if isStandaloneStickerContent(content) { return L10n.composerStickers }
            return content
        }
        if !msg.attachments.isEmpty {
            return L10n.chatAttachment
        }
        return nil
    }

    private var displayDate: Date {
        summary?.lastMessage?.createdAt ?? room.updatedAt
    }

    var body: some View {
        HStack(spacing: 8) {
            WatchAvatarView(
                urlString: avatarURL,
                name: title,
                size: 32,
                iconFallback: room.type == 1 ? nil : "person.2.fill"
            )

            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 4) {
                    if room.isPinned {
                        Image(systemName: "pin.fill")
                            .font(.system(size: 8))
                            .foregroundStyle(.secondary)
                    }
                    Text(title)
                        .font(.caption.weight(.semibold))
                        .lineLimit(1)
                    Spacer(minLength: 2)
                    if SettingsStore.shared.showTimestamps {
                        Text(WatchFormatters.relativeString(for: displayDate))
                            .font(.system(size: 9))
                            .foregroundStyle(.secondary)
                    }
                }

                HStack(spacing: 4) {
                    if let preview = previewText {
                        Text(preview)
                            .font(.system(size: 11))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    } else if let desc = room.description, !desc.isEmpty {
                        Text(desc)
                            .font(.system(size: 11))
                            .foregroundStyle(.tertiary)
                            .lineLimit(1)
                    }

                    Spacer(minLength: 2)

                    if let unread = summary?.unreadCount, unread > 0 {
                        Text(unread > 99 ? "99+" : "\(unread)")
                            .font(.system(size: 9, weight: .bold, design: .rounded))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1)
                            .background(Color.accentColor, in: Capsule())
                    }
                }
            }
        }
        .padding(.vertical, 3)
    }
}

// MARK: - ChatRoomView

struct ChatRoomView: View {
    let room: SnChatRoom

    @State private var viewModel: ChatRoomViewModel
    @State private var localDraft = ""
    @State private var showingComposerActions = false
    @State private var showingStickerPicker = false
    @State private var showingVoiceRecorder = false
    @State private var showingPhotoPicker = false
    @State private var showingCloudLinker = false
    @State private var actionMessage: SnChatMessage?
    @State private var reactionMessage: SnChatMessage?
    @State private var deleteCandidate: SnChatMessage?

    init(room: SnChatRoom) {
        self.room = room
        _viewModel = State(initialValue: ChatRoomViewModel(
            room: room,
            appState: .shared,
            chatCache: .shared
        ))
    }

    private var roomTitle: String {
        room.resolvedTitle(currentAccountId: AppState.shared.currentAccountId)
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 8) {
                    if viewModel.hasMore {
                        Button {
                            Haptics.click()
                            Task { await viewModel.loadMore() }
                        } label: {
                            if viewModel.isLoadingMore {
                                ProgressView().controlSize(.mini)
                            } else {
                                Text(L10n.chatRoomLoadOlder)
                                    .font(.caption2)
                            }
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)
                        .disabled(viewModel.isLoadingMore)
                    }

                    if viewModel.isLoading && viewModel.messages.isEmpty {
                        WatchLoadingView(message: L10n.chatLoading)
                            .padding(.vertical, 24)
                    } else if let error = viewModel.errorMessage, viewModel.messages.isEmpty {
                        WatchErrorStateView(message: error) {
                            Task { await viewModel.loadInitial() }
                        }
                    } else if viewModel.messages.isEmpty {
                        WatchEmptyStateView(icon: "bubble.left", title: L10n.chatRoomNoMessages)
                    } else {
                        ForEach(viewModel.timelinePieces) { piece in
                            switch piece {
                            case .watermark:
                                watermarkDivider
                            case .dateDivider(_, let date):
                                dateDivider(date)
                            case .group(let groupMessages, let showsHeader):
                                MessageGroupView(
                                    messages: groupMessages,
                                    showsHeader: showsHeader,
                                    isOwn: viewModel.isOwnMessage(groupMessages[0]),
                                    viewModel: viewModel,
                                    onLongPress: { msg in
                                        Haptics.click()
                                        actionMessage = msg
                                    },
                                    onTapQuote: { targetId in
                                        Haptics.click()
                                        viewModel.requestScrollToMessage(targetId)
                                    }
                                )
                            }
                        }
                    }

                    composeBar
                        .id("chat-compose-bottom")
                        .padding(.top, 4)
                }
                .padding(.horizontal, 4)
                .padding(.bottom, 8)
            }
            .defaultScrollAnchor(.bottom)
            .onScrollGeometryChange(for: Bool.self) { geo in
                let maxOffset = max(0, geo.contentSize.height - geo.containerSize.height)
                return geo.contentOffset.y >= maxOffset - 40
            } action: { _, isAtBottom in
                viewModel.setAtLatest(isAtBottom)
            }
            .onChange(of: viewModel.messages.last?.id) { _, lastId in
                guard viewModel.lastScrollTarget == .bottom, lastId != nil else { return }
                withAnimation(.easeOut(duration: 0.2)) {
                    proxy.scrollTo("chat-compose-bottom", anchor: .bottom)
                }
            }
            .onChange(of: viewModel.scrollToMessageId) { _, targetId in
                guard let targetId else { return }
                withAnimation(.easeInOut(duration: 0.25)) {
                    proxy.scrollTo(targetId, anchor: .center)
                }
                viewModel.clearScrollToMessage()
            }
        }
        .navigationTitle(roomTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.chat)
        .task {
            ChatSummaryStore.shared.markRead(room.id)
            await viewModel.loadInitial()
        }
        .onDisappear {
            ChatSummaryStore.shared.clearOpenRoom(room.id)
            viewModel.stop()
        }
        .sheet(isPresented: $showingComposerActions) {
            ChatComposerActionsView(
                onPickStickers: {
                    Task {
                        if let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl {
                            await StickerStore.shared.loadOwnedPacks(token: token, serverUrl: serverUrl)
                        }
                    }
                    showingStickerPicker = true
                },
                onPickVoice: { showingVoiceRecorder = true },
                onPickPhoto: { showingPhotoPicker = true },
                onPickLinkedCloud: { showingCloudLinker = true }
            )
        }
        .sheet(isPresented: $showingStickerPicker) {
            StickerPickerView(store: StickerStore.shared) { pack, sticker in
                Task { await viewModel.sendSticker(pack, sticker) }
            }
        }
        .sheet(isPresented: $showingVoiceRecorder) {
            VoiceRecorderView { url, durationMs in
                Task { await viewModel.sendVoice(fileURL: url, durationMs: durationMs) }
            }
        }
        .sheet(isPresented: $showingPhotoPicker) {
            PhotoPickerView { url in
                Task { await viewModel.sendImage(fileURL: url, contentType: "image/jpeg") }
            }
        }
        .sheet(isPresented: $showingCloudLinker) {
            CloudImageLinkerView { file in
                Task { await viewModel.sendLinkedImage(cloudFile: file) }
            }
        }
        .sheet(item: $actionMessage) { msg in
            MessageActionMenuView(
                message: msg,
                isOwn: viewModel.isOwnMessage(msg),
                isFailed: viewModel.messageStatus[msg.id] == .failed,
                onReply: { viewModel.startReply(msg) },
                onReact: { reactionMessage = msg },
                onEdit: {
                    viewModel.editingMessage = msg
                    localDraft = msg.content ?? ""
                },
                onPin: { Task { await viewModel.pinMessage(msg) } },
                onDelete: { deleteCandidate = msg }
            )
        }
        .sheet(item: $reactionMessage) { msg in
            ChatReactionSheetView(message: msg) { symbol, attitude in
                Task { await viewModel.reactToMessage(msg, symbol: symbol, attitude: attitude) }
            }
        }
        .alert(L10n.chatRoomDeleteConfirm, isPresented: Binding(
            get: { deleteCandidate != nil },
            set: { if !$0 { deleteCandidate = nil } }
        )) {
            Button(L10n.chatRoomDelete, role: .destructive) {
                if let candidate = deleteCandidate {
                    Haptics.click()
                    Task { await viewModel.deleteMessage(candidate) }
                }
                deleteCandidate = nil
            }
            Button(L10n.signInCancel, role: .cancel) {
                deleteCandidate = nil
            }
        }
    }

    // MARK: - Dividers

    private var watermarkDivider: some View {
        HStack(spacing: 6) {
            Rectangle().fill(Color.accentColor.opacity(0.4)).frame(height: 1)
            Text(L10n.chatRoomRead)
                .font(.system(size: 9, weight: .semibold))
                .foregroundStyle(.tint)
            Rectangle().fill(Color.accentColor.opacity(0.4)).frame(height: 1)
        }
        .padding(.vertical, 2)
    }

    private func dateDivider(_ date: Date) -> some View {
        Text(WatchFormatters.shortDate.string(from: date))
            .font(.system(size: 10, weight: .medium))
            .foregroundStyle(.secondary)
            .padding(.horizontal, 8)
            .padding(.vertical, 2)
            .background(.ultraThinMaterial, in: Capsule())
            .padding(.vertical, 2)
    }

    // MARK: - Compose Bar

    private var composeBar: some View {
        VStack(spacing: 6) {
            if let editing = viewModel.editingMessage {
                contextBanner(
                    icon: "pencil",
                    label: editing.content ?? L10n.chatRoomEdit,
                    tint: .orange
                ) {
                    viewModel.editingMessage = nil
                    localDraft = ""
                }
            } else if let replying = viewModel.replyingTo {
                contextBanner(
                    icon: "arrowshape.turn.up.left.fill",
                    label: "\(replying.sender.displayName): \(replying.content ?? "")",
                    tint: .accentColor
                ) {
                    viewModel.replyingTo = nil
                }
            }

            HStack(spacing: 6) {
                Button {
                    Haptics.click()
                    showingComposerActions = true
                } label: {
                    Image(systemName: "plus")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(.primary)
                        .frame(width: 34, height: 34)
                        .background(.ultraThinMaterial, in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(L10n.chatRoomMoreComposeOptions)

                TextField(L10n.chatRoomMessages, text: $localDraft)
                    .font(.caption)
                    .textFieldStyle(.plain)
                    .submitLabel(.send)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 7)
                    .frame(maxWidth: .infinity, minHeight: 34, alignment: .leading)
                    .background(.ultraThinMaterial, in: Capsule())
                    .onChange(of: localDraft) { _, newValue in
                        viewModel.typingChanged(to: newValue)
                    }
                    .onSubmit {
                        submitDraft()
                    }

                let trimmed = localDraft.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmed.isEmpty {
                    Button {
                        submitDraft()
                    } label: {
                        Image(systemName: viewModel.editingMessage != nil ? "checkmark" : "arrow.up")
                            .font(.system(size: 14, weight: .bold))
                            .foregroundStyle(.white)
                            .frame(width: 34, height: 34)
                            .background(Color.accentColor, in: Circle())
                    }
                    .buttonStyle(.plain)
                    .disabled(viewModel.isSending)
                    .accessibilityLabel(L10n.chatRoomSendMessage)
                }
            }
        }
    }

    private func contextBanner(icon: String, label: String, tint: Color, onCancel: @escaping () -> Void) -> some View {
        HStack(spacing: 6) {
            Image(systemName: icon)
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(tint)
            Text(label)
                .font(.system(size: 10))
                .foregroundStyle(.secondary)
                .lineLimit(1)
            Spacer(minLength: 2)
            Button {
                Haptics.click()
                onCancel()
            } label: {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 13))
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private func submitDraft() {
        let trimmed = localDraft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        Haptics.click()

        if let editing = viewModel.editingMessage {
            localDraft = ""
            viewModel.editingMessage = nil
            Task { await viewModel.editMessage(editing, newContent: trimmed) }
        } else {
            viewModel.draft = trimmed
            localDraft = ""
            Task { await viewModel.send() }
        }
    }
}

// MARK: - MessageGroupView & MessageBubbleView

private struct MessageGroupView: View {
    let messages: [SnChatMessage]
    let showsHeader: Bool
    let isOwn: Bool
    let viewModel: ChatRoomViewModel
    let onLongPress: (SnChatMessage) -> Void
    let onTapQuote: (String) -> Void

    var body: some View {
        VStack(alignment: isOwn ? .trailing : .leading, spacing: 3) {
            if showsHeader, let first = messages.first, !isOwn {
                HStack(spacing: 5) {
                    WatchAvatarView(
                        urlString: first.sender.account?.profile?.picture?.id,
                        name: first.sender.displayName,
                        size: 16
                    )
                    Text(first.sender.displayName)
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
                .padding(.leading, 4)
            }

            ForEach(messages) { message in
                MessageBubbleView(
                    message: message,
                    isOwn: isOwn,
                    status: viewModel.messageStatus[message.id],
                    isEdited: viewModel.isEdited(message),
                    quotedMessage: message.repliedMessageId.flatMap { viewModel.referencedMessages[$0] },
                    onResolveQuote: { id in
                        Task { await viewModel.resolveReferencedMessage(id) }
                    },
                    onTapQuote: onTapQuote,
                    onReact: { symbol, attitude in
                        Haptics.click()
                        Task { await viewModel.reactToMessage(message, symbol: symbol, attitude: attitude) }
                    },
                    onLongPress: { onLongPress(message) }
                )
                .id(message.id)
            }
        }
        .frame(maxWidth: .infinity, alignment: isOwn ? .trailing : .leading)
    }
}

private struct MessageBubbleView: View {
    let message: SnChatMessage
    let isOwn: Bool
    let status: ChatRoomViewModel.MessageSendStatus?
    let isEdited: Bool
    let quotedMessage: SnChatMessage?
    let onResolveQuote: (String) -> Void
    let onTapQuote: (String) -> Void
    let onReact: (String, Int) -> Void
    let onLongPress: () -> Void

    private var isStandaloneSticker: Bool {
        guard !message.isDeletedRow,
              message.type != "voice",
              message.attachments.isEmpty,
              let content = message.content else { return false }
        return isStandaloneStickerContent(content)
    }

    var body: some View {
        VStack(alignment: isOwn ? .trailing : .leading, spacing: 3) {
            bubbleBody
                .opacity(status == .pending ? 0.65 : 1.0)
                .onLongPressGesture(minimumDuration: 0.4) {
                    onLongPress()
                }

            if !message.reactions.isEmpty {
                MessageReactionChipsView(
                    reactions: message.reactions,
                    onToggle: onReact
                )
            }

            if SettingsStore.shared.showTimestamps || isEdited || status != nil {
                HStack(spacing: 4) {
                    if status == .pending {
                        ProgressView().controlSize(.mini)
                    } else if status == .failed {
                        Image(systemName: "exclamationmark.circle.fill")
                            .foregroundStyle(.red)
                    }
                    if isEdited {
                        Text(L10n.chatRoomEdited)
                    }
                    if SettingsStore.shared.showTimestamps {
                        Text(WatchFormatters.shortTime.string(from: message.createdAt))
                    }
                }
                .font(.system(size: 9))
                .foregroundStyle(.tertiary)
                .padding(.horizontal, 4)
            }
        }
        .frame(maxWidth: .infinity, alignment: isOwn ? .trailing : .leading)
    }

    @ViewBuilder
    private var bubbleBody: some View {
        if message.isDeletedRow {
            Text(L10n.chatRoomDeletedMessage)
                .font(.caption2.italic())
                .foregroundStyle(.secondary)
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: WatchTheme.bubbleCornerRadius, style: .continuous))
        } else if isStandaloneSticker, let content = message.content {
            ChatStickerContent(content: content, isOwn: isOwn)
        } else {
            VStack(alignment: .leading, spacing: 5) {
                if let replyId = message.repliedMessageId {
                    QuoteReferenceView(
                        messageId: replyId,
                        quoted: quotedMessage,
                        isOwn: isOwn,
                        onResolve: { onResolveQuote(replyId) },
                        onTap: { onTapQuote(replyId) }
                    )
                }

                if message.type == "voice" {
                    VoiceMessageView(message: message, isOwn: isOwn)
                } else if let content = message.content, !content.isEmpty {
                    ChatStickerContent(content: content, isOwn: isOwn)
                }

                if !message.attachments.isEmpty {
                    let preview = Array(message.attachments.prefix(2))
                    ForEach(preview) { file in
                        AttachmentView(attachment: file, isCompact: true)
                    }
                    if message.attachments.count > 2 {
                        Text("+\(message.attachments.count - 2)")
                            .font(.caption2)
                            .foregroundStyle(isOwn ? Color.white.opacity(0.8) : .secondary)
                    }
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 7)
            .background(
                Group {
                    if isOwn {
                        RoundedRectangle(cornerRadius: WatchTheme.bubbleCornerRadius, style: .continuous)
                            .fill(Color.accentColor.gradient)
                    } else {
                        RoundedRectangle(cornerRadius: WatchTheme.bubbleCornerRadius, style: .continuous)
                            .fill(.ultraThinMaterial)
                    }
                }
            )
        }
    }
}

// MARK: - QuoteReferenceView

private struct QuoteReferenceView: View {
    let messageId: String
    let quoted: SnChatMessage?
    let isOwn: Bool
    let onResolve: () -> Void
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 4) {
                Capsule()
                    .fill(isOwn ? Color.white.opacity(0.7) : Color.accentColor)
                    .frame(width: 2)
                VStack(alignment: .leading, spacing: 1) {
                    if let quoted {
                        Text(quoted.sender.displayName)
                            .font(.system(size: 9, weight: .semibold))
                            .lineLimit(1)
                        Text(quoted.content ?? L10n.chatAttachment)
                            .font(.system(size: 10))
                            .lineLimit(1)
                    } else {
                        Text(L10n.chatLoading)
                            .font(.system(size: 10))
                    }
                }
                .foregroundStyle(isOwn ? Color.white.opacity(0.85) : .secondary)
            }
            .padding(.vertical, 2)
        }
        .buttonStyle(.plain)
        .task(id: messageId) {
            if quoted == nil { onResolve() }
        }
    }
}

// MARK: - MessageReactionChipsView

private struct MessageReactionChipsView: View {
    let reactions: [SnChatReaction]
    let onToggle: (String, Int) -> Void

    private struct AggregatedReaction: Identifiable {
        let id: String
        let symbol: String
        let attitude: Int
        let count: Int
    }

    private var grouped: [AggregatedReaction] {
        var counts: [String: (attitude: Int, count: Int)] = [:]
        for r in reactions {
            let prev = counts[r.symbol]
            counts[r.symbol] = (r.attitude, (prev?.count ?? 0) + 1)
        }
        return counts
            .map { AggregatedReaction(id: $0.key, symbol: $0.key, attitude: $0.value.attitude, count: $0.value.count) }
            .sorted { $0.count > $1.count || ($0.count == $1.count && $0.symbol < $1.symbol) }
    }

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 4) {
                ForEach(grouped) { item in
                    Button {
                        onToggle(item.symbol, item.attitude)
                    } label: {
                        HStack(spacing: 3) {
                            ReactionGlyphView(symbol: item.symbol, size: 13)
                            if item.count > 1 {
                                Text("\(item.count)")
                                    .font(.system(size: 9, weight: .semibold, design: .rounded))
                            }
                        }
                        .padding(.horizontal, 6)
                        .padding(.vertical, 3)
                        .background(.ultraThinMaterial, in: Capsule())
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }
}

// MARK: - MessageActionMenuView & ChatReactionSheetView

private struct MessageActionMenuView: View {
    let message: SnChatMessage
    let isOwn: Bool
    let isFailed: Bool
    let onReply: () -> Void
    let onReact: () -> Void
    let onEdit: () -> Void
    let onPin: () -> Void
    let onDelete: () -> Void

    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                Button {
                    dismiss()
                    onReply()
                } label: {
                    Label(L10n.chatRoomReply, systemImage: "arrowshape.turn.up.left")
                }

                Button {
                    dismiss()
                    onReact()
                } label: {
                    Label(L10n.chatRoomReact, systemImage: "face.smiling")
                }

                if isOwn, message.type != "voice" {
                    Button {
                        dismiss()
                        onEdit()
                    } label: {
                        Label(L10n.chatRoomEdit, systemImage: "pencil")
                    }
                }

                Button {
                    dismiss()
                    onPin()
                } label: {
                    Label(L10n.chatRoomPin, systemImage: "pin")
                }

                if isOwn {
                    Button(role: .destructive) {
                        dismiss()
                        onDelete()
                    } label: {
                        Label(L10n.chatRoomDelete, systemImage: "trash")
                    }
                }
            }
            .navigationTitle(L10n.chatRoomActions)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
        }
    }
}

private struct ChatReactionSheetView: View {
    let message: SnChatMessage
    let onReact: (String, Int) -> Void

    private var currentReactions: [String: Int] {
        var counts: [String: Int] = [:]
        for r in message.reactions {
            counts[r.symbol, default: 0] += 1
        }
        return counts
    }

    private var madeByMe: [String: Bool] {
        var map: [String: Bool] = [:]
        for r in message.reactions where r.senderId == AppState.shared.currentAccountId {
            map[r.symbol] = true
        }
        return map
    }

    var body: some View {
        NavigationStack {
            ReactionPickerView(
                reactionsCount: currentReactions,
                reactionsMade: madeByMe,
                onReact: { symbol, attitude in
                    Haptics.click()
                    onReact(symbol, attitude)
                    return true
                }
            )
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
        }
    }
}

// MARK: - ChatInvitesView

struct ChatInvitesView: View {
    @Binding var invites: [SnChatMember]
    let onAccepted: () -> Void

    @State private var busyId: String?

    var body: some View {
        NavigationStack {
            Group {
                if invites.isEmpty {
                    WatchEmptyStateView(icon: "envelope.open", title: L10n.chatNoInvites)
                } else {
                    List {
                        ForEach(invites) { invite in
                            VStack(alignment: .leading, spacing: 6) {
                                Text(invite.chatRoom?.name ?? L10n.chatUnknownChat)
                                    .font(.headline)
                                    .lineLimit(1)

                                HStack(spacing: 8) {
                                    Button {
                                        Task { await respond(invite, accept: true) }
                                    } label: {
                                        Image(systemName: "checkmark")
                                            .frame(maxWidth: .infinity)
                                    }
                                    .buttonStyle(.borderedProminent)
                                    .tint(.green)
                                    .controlSize(.mini)

                                    Button(role: .destructive) {
                                        Task { await respond(invite, accept: false) }
                                    } label: {
                                        Image(systemName: "xmark")
                                            .frame(maxWidth: .infinity)
                                    }
                                    .buttonStyle(.bordered)
                                    .controlSize(.mini)
                                }
                                .disabled(busyId == invite.id)
                            }
                            .padding(.vertical, 4)
                        }
                    }
                }
            }
            .navigationTitle(L10n.chatInvites)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.chat, allowWallpaper: false)
        }
    }

    private func respond(_ invite: SnChatMember, accept: Bool) async {
        guard let roomId = invite.chatRoomId ?? invite.chatRoom?.id,
              let token = AppState.shared.token,
              let serverUrl = AppState.shared.serverUrl else { return }
        Haptics.click()
        busyId = invite.id
        defer { busyId = nil }
        do {
            if accept {
                try await AppState.shared.networkService.acceptChatInvite(
                    chatRoomId: roomId,
                    token: token,
                    serverUrl: serverUrl
                )
                Haptics.success()
                onAccepted()
            } else {
                try await AppState.shared.networkService.declineChatInvite(
                    chatRoomId: roomId,
                    token: token,
                    serverUrl: serverUrl
                )
            }
            invites.removeAll { $0.id == invite.id }
        } catch {
            Haptics.failure()
        }
    }
}
