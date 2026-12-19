//
//  TimelinePostCard.swift
//  Solian Watch App
//
//  Full-screen watchOS vertical-carousel post experience.
//  Each post is a directly scrollable vertical page (no nested TabView so
//  watchOS .verticalPage swipe & Digital Crown paging works natively), with
//  push navigation to Replies and Details & Actions.
//

import SwiftUI

struct TimelinePostPagerItem: View {
    let post: SnPost
    var index: Int = 0
    var totalCount: Int = 0
    var onDeleted: ((String) -> Void)? = nil
    var onUpdated: (() -> Void)? = nil

    @State private var showReplies = false
    @State private var showInfoActions = false
    @State private var refreshedPost: SnPost?
    @State private var isEngaging = false

    // Lazy replies state (only fetched when subPage == 1)
    @State private var replies: [SnPost] = []
    @State private var repliesTotal = 0
    @State private var hasLoadedReplies = false
    @State private var isLoadingReplies = false
    @State private var isLoadingMoreReplies = false

    // Ownership & sheets
    @State private var isOwn = false
    @State private var hasCheckedOwnership = false
    @State private var showReactionSheet = false
    @State private var composeSheetMode: ComposeSheetMode?
    @State private var showDeleteConfirm = false
    @State private var actionError: String?

    private let repliesPageSize = 10

    private enum ComposeSheetMode: Identifiable {
        case reply, forward, edit
        var id: String {
            switch self {
            case .reply: return "reply"
            case .forward: return "forward"
            case .edit: return "edit"
            }
        }
    }

    private var currentPost: SnPost { refreshedPost ?? post }

    private var isBookmarked: Bool {
        refreshedPost?.isBookmarked ?? post.isBookmarked ?? false
    }

    private var replyCount: Int {
        max(currentPost.repliesCount ?? 0, repliesTotal, replies.count)
    }

    var body: some View {
        postPage
            .navigationDestination(isPresented: $showReplies) {
                repliesPage
                    .navigationTitle(L10n.postReplies)
                    .navigationBarTitleDisplayMode(.inline)
                    .watchContainerBackground(WatchTheme.PanelTint.explore)
                    .task {
                        if !hasLoadedReplies {
                            await loadReplies(force: false)
                        }
                    }
            }
            .navigationDestination(isPresented: $showInfoActions) {
                infoActionsPage
                    .navigationTitle(L10n.postActions)
                    .navigationBarTitleDisplayMode(.inline)
                    .watchContainerBackground(WatchTheme.PanelTint.explore)
                    .task {
                        if !hasCheckedOwnership {
                            await resolveOwnership()
                        }
                    }
            }
            .sheet(isPresented: $showReactionSheet) {
            ReactionSheetView(post: currentPost)
        }
        .sheet(item: $composeSheetMode) { mode in
            switch mode {
            case .reply:
                ComposePostView(replyingTo: currentPost) {
                    Task {
                        await loadFreshPost()
                        await loadReplies(force: true)
                    }
                }
            case .forward:
                ComposePostView(forwardingTo: currentPost) {
                    onUpdated?()
                }
            case .edit:
                ComposePostView(editing: currentPost) {
                    onUpdated?()
                    Task { await loadFreshPost() }
                }
            }
        }
        .alert(L10n.postDeleteConfirm, isPresented: $showDeleteConfirm) {
            Button(L10n.postDelete, role: .destructive) {
                Task { await deletePost() }
            }
            Button(L10n.accountCancel, role: .cancel) {}
        }
        .alert(L10n.postActionFailed, isPresented: Binding(
            get: { actionError != nil },
            set: { if !$0 { actionError = nil } }
        )) {
            Button(L10n.postActionOk) { actionError = nil }
        } message: {
            Text(actionError ?? "")
        }
    }

    // MARK: - Page 0: Full Post

    private var postPage: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .center, spacing: 4) {
                    PostAuthorHeader(post: currentPost, isCompact: true)
                    if let pin = currentPost.pinMode, pin > 0 {
                        Image(systemName: "pin.fill")
                            .font(.system(size: 9))
                            .foregroundStyle(.orange)
                    }
                }

                if let title = currentPost.title, !title.isEmpty {
                    Text(title)
                        .font(.headline)
                        .fixedSize(horizontal: false, vertical: true)
                }

                if let desc = currentPost.description, !desc.isEmpty {
                    Text(desc)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }

                if let bodyText = currentPost.content, !bodyText.isEmpty {
                    MarkdownText(content: bodyText, isHTML: currentPost.contentType == 1)
                        .font(.system(size: 14))
                        .fixedSize(horizontal: false, vertical: true)
                }

                if let replyRef = currentPost.repliedPost {
                    ReferencedPostReferenceView(reference: replyRef, isReply: true)
                } else if let forwardRef = currentPost.forwardedPost {
                    ReferencedPostReferenceView(reference: forwardRef, isReply: false)
                }

                if let attachments = currentPost.attachments, !attachments.isEmpty {
                    PostAttachmentsCarousel(attachments: attachments)
                }

                if let reactions = currentPost.reactionsCount, !reactions.isEmpty {
                    compactReactionsStrip(reactions)
                }

                quickActionBar
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 8)
            .padding(.top, 4)
            .padding(.bottom, 36)
        }
    }

    private func compactReactionsStrip(_ reactions: [String: Int]) -> some View {
        let top = reactions.sorted { $0.value > $1.value }.prefix(4)
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 4) {
                ForEach(Array(top), id: \.key) { symbol, count in
                    let isMine = currentPost.reactionsMade?[symbol] == true
                    Button {
                        Haptics.click()
                        showReactionSheet = true
                    } label: {
                        HStack(spacing: 3) {
                            ReactionGlyphView(symbol: symbol, size: 13)
                            Text("\(count)")
                                .font(.system(size: 10, weight: .semibold, design: .rounded))
                        }
                        .padding(.horizontal, 6)
                        .padding(.vertical, 3)
                        .background(
                            Capsule().fill(isMine ? Color.accentColor.opacity(0.28) : Color.white.opacity(0.10))
                        )
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var quickActionBar: some View {
        VStack(spacing: 6) {
            HStack(spacing: 5) {
                // Push Replies thread
                Button {
                    Haptics.click()
                    showReplies = true
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "bubble.left.and.bubble.right.fill")
                            .font(.system(size: 11))
                        Text(replyCount > 0 ? "\(replyCount)" : L10n.postReplies)
                            .font(.system(size: 11, weight: .semibold, design: .rounded))
                            .lineLimit(1)
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 6)
                    .background(.ultraThinMaterial, in: Capsule())
                }
                .buttonStyle(.plain)

                Spacer(minLength: 2)

                Button {
                    Haptics.click()
                    showReactionSheet = true
                } label: {
                    Image(systemName: "face.smiling")
                        .font(.system(size: 12))
                        .frame(width: 28, height: 28)
                        .background(.ultraThinMaterial, in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(L10n.postReact)

                Button {
                    Task { await toggleBookmark() }
                } label: {
                    Image(systemName: isBookmarked ? "bookmark.fill" : "bookmark")
                        .font(.system(size: 12))
                        .foregroundStyle(isBookmarked ? .orange : .primary)
                        .frame(width: 28, height: 28)
                        .background(.ultraThinMaterial, in: Circle())
                }
                .buttonStyle(.plain)
                .disabled(isEngaging)
                .accessibilityLabel(isBookmarked ? L10n.postRemoveBookmark : L10n.postBookmark)

                Button {
                    Haptics.click()
                    showInfoActions = true
                } label: {
                    Image(systemName: "ellipsis")
                        .font(.system(size: 12, weight: .semibold))
                        .frame(width: 28, height: 28)
                        .background(.ultraThinMaterial, in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(L10n.postActions)
            }

            if totalCount > 1 {
                HStack {
                    Text("\(index + 1) / \(totalCount)")
                        .font(.system(size: 9, weight: .medium, design: .rounded))
                        .foregroundStyle(.tertiary)
                    Spacer()
                }
                .padding(.horizontal, 2)
            }
        }
        .padding(.top, 2)
    }

    // MARK: - Page 1: Replies Thread

    private var repliesPage: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 8) {
                HStack {
                    Label(
                        replyCount > 0 ? "\(L10n.postReplies) (\(replyCount))" : L10n.postReplies,
                        systemImage: "bubble.left.and.bubble.right.fill"
                    )
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    Spacer()
                    Button {
                        Haptics.click()
                        composeSheetMode = .reply
                    } label: {
                        Image(systemName: "arrowshape.turn.up.left.fill")
                            .font(.caption2)
                            .padding(6)
                            .background(Color.accentColor.opacity(0.22), in: Circle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(L10n.postReply)
                }

                if isLoadingReplies && replies.isEmpty {
                    WatchLoadingView(message: L10n.postLoading)
                        .padding(.vertical, 20)
                } else if replies.isEmpty {
                    WatchEmptyStateView(
                        icon: "bubble.left",
                        title: L10n.postReplies,
                        message: replyCount > 0 ? L10n.postRepliesLoadFromApp : nil,
                        actionTitle: L10n.postReply
                    ) {
                        composeSheetMode = .reply
                    }
                } else {
                    ForEach(replies) { reply in
                        ReplyRowView(
                            post: reply,
                            onDeleted: { deletedId in
                                replies.removeAll { $0.id == deletedId }
                                repliesTotal = max(0, repliesTotal - 1)
                            },
                            onUpdated: {
                                Task { await loadReplies(force: true) }
                            }
                        )
                    }

                    if replies.count < repliesTotal {
                        Button {
                            Haptics.click()
                            Task { await loadMoreReplies() }
                        } label: {
                            if isLoadingMoreReplies {
                                ProgressView().controlSize(.mini)
                            } else {
                                Text(L10n.postLoadMoreReplies)
                                    .font(.caption2)
                            }
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)
                        .frame(maxWidth: .infinity)
                        .disabled(isLoadingMoreReplies)
                    }
                }
            }
            .padding(.horizontal, 6)
            .padding(.top, 4)
            .padding(.bottom, 18)
        }
    }

    // MARK: - Page 2: Details & Actions

    private var infoActionsPage: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                // Quick stats card
                HStack(spacing: 10) {
                    if let upvotes = currentPost.upvotes {
                        statBadge(icon: "arrow.up", value: "\(upvotes)")
                    }
                    statBadge(icon: "bubble.left", value: "\(replyCount)")
                    if let views = currentPost.viewsTotal ?? currentPost.viewsUnique {
                        statBadge(icon: "eye", value: "\(views)")
                    }
                }
                .frame(maxWidth: .infinity)
                .watchCardStyle(cornerRadius: WatchTheme.compactCardCornerRadius)

                // Embed link if present
                if let uri = currentPost.embedView?.uri, !uri.isEmpty {
                    ExternalLinkView(urlString: uri)
                }

                // Categories & Tags
                if let categories = currentPost.categories, !categories.isEmpty {
                    FlowLayout(alignment: .leading, spacing: 5) {
                        ForEach(categories) { category in
                            NavigationLink {
                                PostQueryListView(title: category.displayName, categorySlugs: [category.slug])
                            } label: {
                                Text(category.displayName)
                                    .font(.caption2)
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 3)
                                    .background(Capsule().fill(Color.accentColor.opacity(0.22)))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                if let tags = currentPost.tags, !tags.isEmpty {
                    FlowLayout(alignment: .leading, spacing: 5) {
                        ForEach(tags) { tag in
                            NavigationLink {
                                PostQueryListView(title: "#\(tag.displayName)", tagSlugs: [tag.slug])
                            } label: {
                                Text("#\(tag.displayName)")
                                    .font(.caption2)
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 3)
                                    .background(Capsule().fill(Color.accentColor.opacity(0.18)))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                // Full action buttons
                VStack(spacing: 6) {
                    Button {
                        Haptics.click()
                        showReactionSheet = true
                    } label: {
                        Label(L10n.postReact, systemImage: "face.smiling")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.bordered)

                    Button {
                        Haptics.click()
                        composeSheetMode = .reply
                    } label: {
                        Label(L10n.postReply, systemImage: "arrowshape.turn.up.left")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.bordered)

                    Button {
                        Haptics.click()
                        composeSheetMode = .forward
                    } label: {
                        Label(L10n.postForward, systemImage: "arrowshape.turn.up.right")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.bordered)

                    Button {
                        Task { await boostPost() }
                    } label: {
                        Label(L10n.postBoost, systemImage: "repeat")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.bordered)
                    .disabled(isEngaging)

                    Button {
                        Task { await toggleBookmark() }
                    } label: {
                        Label(
                            isBookmarked ? L10n.postRemoveBookmark : L10n.postBookmark,
                            systemImage: isBookmarked ? "bookmark.fill" : "bookmark"
                        )
                        .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.bordered)
                    .disabled(isEngaging)

                    if isOwn {
                        Button {
                            Haptics.click()
                            composeSheetMode = .edit
                        } label: {
                            Label(L10n.postEdit, systemImage: "pencil")
                                .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)

                        Button(role: .destructive) {
                            Haptics.click()
                            showDeleteConfirm = true
                        } label: {
                            Label(L10n.postDelete, systemImage: "trash")
                                .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)
                    }
                }
            }
            .padding(.horizontal, 6)
            .padding(.top, 4)
            .padding(.bottom, 18)
        }
    }

    private func statBadge(icon: String, value: String) -> some View {
        HStack(spacing: 3) {
            Image(systemName: icon)
                .font(.system(size: 10))
                .foregroundStyle(.secondary)
            Text(value)
                .font(.system(size: 11, weight: .semibold, design: .rounded))
                .monospacedDigit()
        }
    }

    // MARK: - Networking

    private func loadFreshPost() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        if let fresh = try? await AppState.shared.networkService.fetchPost(
            postId: post.id,
            token: token,
            serverUrl: serverUrl
        ) {
            refreshedPost = fresh
        }
    }

    private func loadReplies(force: Bool) async {
        if isLoadingReplies && !force { return }
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        isLoadingReplies = true
        defer { isLoadingReplies = false }
        do {
            let resp = try await AppState.shared.networkService.fetchPostReplies(
                postId: currentPost.id,
                offset: 0,
                take: repliesPageSize,
                token: token,
                serverUrl: serverUrl
            )
            replies = resp.posts
            repliesTotal = resp.total
            hasLoadedReplies = true
        } catch {
            print("[TimelinePostPagerItem] fetchPostReplies failed: \(error)")
        }
    }

    private func loadMoreReplies() async {
        guard !isLoadingMoreReplies, replies.count < repliesTotal else { return }
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        isLoadingMoreReplies = true
        defer { isLoadingMoreReplies = false }
        do {
            let resp = try await AppState.shared.networkService.fetchPostReplies(
                postId: currentPost.id,
                offset: replies.count,
                take: repliesPageSize,
                token: token,
                serverUrl: serverUrl
            )
            let existing = Set(replies.map(\.id))
            replies.append(contentsOf: resp.posts.filter { !existing.contains($0.id) })
            repliesTotal = resp.total
        } catch {
            print("[TimelinePostPagerItem] loadMoreReplies failed: \(error)")
        }
    }

    private func boostPost() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        Haptics.click()
        isEngaging = true
        defer { isEngaging = false }
        do {
            try await AppState.shared.networkService.boostPost(
                postId: currentPost.id,
                token: token,
                serverUrl: serverUrl
            )
            Haptics.success()
            await loadFreshPost()
        } catch {
            Haptics.failure()
            actionError = error.localizedDescription
        }
    }

    private func toggleBookmark() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        Haptics.click()
        isEngaging = true
        defer { isEngaging = false }
        do {
            if isBookmarked {
                try await AppState.shared.networkService.unbookmarkPost(
                    postId: currentPost.id,
                    token: token,
                    serverUrl: serverUrl
                )
            } else {
                try await AppState.shared.networkService.bookmarkPost(
                    postId: currentPost.id,
                    token: token,
                    serverUrl: serverUrl
                )
            }
            Haptics.success()
            await loadFreshPost()
        } catch {
            Haptics.failure()
            actionError = error.localizedDescription
        }
    }

    private func resolveOwnership() async {
        hasCheckedOwnership = true
        guard let publisher = currentPost.publisher else { return }
        if let accountId = publisher.accountId, accountId == AppState.shared.currentAccountId {
            isOwn = true
            return
        }
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        let managed = (try? await AppState.shared.networkService.fetchManagedPublishers(
            token: token,
            serverUrl: serverUrl
        )) ?? []
        isOwn = managed.contains { $0.id == publisher.id }
    }

    private func deletePost() async {
        guard let token = AppState.shared.token, let serverUrl = AppState.shared.serverUrl else { return }
        Haptics.click()
        do {
            try await AppState.shared.networkService.deletePost(
                postId: currentPost.id,
                token: token,
                serverUrl: serverUrl
            )
            Haptics.success()
            onDeleted?(currentPost.id)
        } catch {
            Haptics.failure()
            actionError = error.localizedDescription
        }
    }
}

// MARK: - Attachments Carousel

/// Renders a post's attachments cleanly on the watch: single attachment fills
/// the card width; multiple attachments render as a compact horizontal gallery
/// with a `1 / N` counter badge.
private struct PostAttachmentsCarousel: View {
    let attachments: [SnCloudFile]

    var body: some View {
        if attachments.count == 1, let first = attachments.first {
            AttachmentView(attachment: first, isCompact: false)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(spacing: 6) {
                        ForEach(Array(attachments.enumerated()), id: \.element.id) { idx, file in
                            ZStack(alignment: .topTrailing) {
                                AttachmentView(attachment: file, isCompact: true)
                                    .frame(width: 132)

                                Text("\(idx + 1)/\(attachments.count)")
                                    .font(.system(size: 9, weight: .bold, design: .rounded))
                                    .foregroundStyle(.white)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 2)
                                    .background(Color.black.opacity(0.6), in: Capsule())
                                    .padding(4)
                            }
                        }
                    }
                }
            }
        }
    }
}
