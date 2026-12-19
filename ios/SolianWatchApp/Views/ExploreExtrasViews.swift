//
//  ExploreExtrasViews.swift
//  Solian Watch App
//
//  Created by LittleSheep on 2025/10/29.
//
//  Second-tier Explore screens that mirror the main app's explore surface:
//  publisher follow/unfollow + publisher feeds, category/tag browse with
//  follow toggles and feeds, and server-filtered / shuffled post lists.
//

import SwiftUI
import WatchKit

// MARK: - Publisher subscriptions (follow/unfollow)

struct PublisherManagementView: View {
    private let appState = AppState.shared
    @State private var subscriptions: [SnPublisherSubscriptionRow] = []
    @State private var isLoading = false
    @State private var errorMessage: String?

    private var networkService: NetworkService { appState.networkService }

    var body: some View {
        Group {
            if isLoading && subscriptions.isEmpty {
                ProgressView(L10n.exploreLoadingPublishers)
            } else if let errorMessage = errorMessage, subscriptions.isEmpty {
                VStack(spacing: 6) {
                    Text(L10n.exploreCouldntLoadPublishers).font(.headline)
                    Text(errorMessage)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }
                .padding()
            } else if subscriptions.isEmpty {
                VStack(spacing: 6) {
                    Image(systemName: "star")
                        .font(.title2)
                        .foregroundStyle(.secondary)
                    Text(L10n.exploreNotFollowingAnyPublishers)
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }
                .padding()
            } else {
                List {
                    ForEach(subscriptions, id: \.subscription.publisherId) { row in
                        let publisher = row.subscription.publisher
                        NavigationLink(
                            destination: PostQueryListView(
                                title: publisher.nick ?? publisher.name,
                                publisherNames: [publisher.name]
                            )
                        ) {
                            HStack(spacing: 8) {
                                PublisherAvatarView(publisher: publisher, size: 30)
                                VStack(alignment: .leading, spacing: 1) {
                                    Text(publisher.nick ?? publisher.name)
                                        .font(.caption)
                                        .bold()
                                        .lineLimit(1)
                                    if let latest = row.latestContentAt {
                                        Text(latest, style: .relative)
                                            .font(.caption2)
                                            .foregroundStyle(.secondary)
                                    }
                                }
                                Spacer(minLength: 0)
                                if row.hasNewContent {
                                    Circle()
                                        .fill(Color.accentColor)
                                        .frame(width: 8, height: 8)
                                }
                            }
                        }
                        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
                            Button(role: .destructive) {
                                unfollow(row)
                            } label: {
                                Label(L10n.exploreUnfollow, systemImage: "person.crop.square.badge.minus")
                            }
                        }
                    }
                }
                .listStyle(.carousel)
            }
        }
        .navigationTitle(L10n.explorePublishersTitle)
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        guard let token = appState.token, let serverUrl = appState.serverUrl else { return }
        isLoading = true
        defer { isLoading = false }
        do {
            subscriptions = try await networkService.fetchPublisherSubscriptions(
                token: token, serverUrl: serverUrl
            )
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func unfollow(_ row: SnPublisherSubscriptionRow) {
        guard let token = appState.token, let serverUrl = appState.serverUrl else { return }
        let name = row.subscription.publisher.name
        Task {
            do {
                try await networkService.unsubscribePublisher(
                    name: name, token: token, serverUrl: serverUrl
                )
                WKInterfaceDevice.current().play(.success)
                await MainActor.run {
                    subscriptions.removeAll { $0.subscription.publisher.name == name }
                }
            } catch {
                WKInterfaceDevice.current().play(.failure)
                print("[watchOS] unfollow failed: \(error)")
            }
        }
    }
}

/// Remote publisher avatar delegating to the unified downsampled WatchAvatarView.
struct PublisherAvatarView: View {
    let publisher: SnPublisher
    var size: CGFloat = 30

    var body: some View {
        WatchAvatarView(
            urlString: publisher.picture?.id,
            name: publisher.nick ?? publisher.name,
            size: size
        )
    }
}

// MARK: - Category / tag browse with follow toggles

/// One followable category or tag row with its current subscription state.
struct FollowableRow: Identifiable {
    let id: String
    let slug: String
    let name: String
    let usage: Int?
    let isTag: Bool
    var isSubscribed: Bool
}

struct CategoriesTagsView: View {
    private let appState = AppState.shared
    @State private var categories: [FollowableRow] = []
    @State private var tags: [FollowableRow] = []
    @State private var subscribedCategories = Set<String>()
    @State private var subscribedTags = Set<String>()
    @State private var isLoading = false
    @State private var errorMessage: String?
    @State private var picker: PickerKind = .categories
    @State private var toggling = Set<String>()

    private var networkService: NetworkService { appState.networkService }

    private enum PickerKind: String, CaseIterable, Identifiable {
        case categories = "categories"
        case tags = "tags"
        var id: String { rawValue }
    }

    var body: some View {
        VStack(spacing: 0) {
            // watchOS has no segmented picker; a capsule toggle is the
            // platform-native equivalent.
            HStack(spacing: 6) {
                ForEach(PickerKind.allCases) { kind in
                    Button {
                        picker = kind
                    } label: {
                        Text(kind == .categories ? L10n.exploreCategories : L10n.exploreTags)
                            .font(.caption2)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 4)
                            .background(
                                Capsule().fill(
                                    picker == kind
                                        ? Color.accentColor.opacity(0.3)
                                        : Color.gray.opacity(0.15)
                                )
                            )
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 6)

            List {
                if isLoading && rows.isEmpty {
                    HStack {
                        Spacer()
                        ProgressView()
                        Spacer()
                    }
                } else if let errorMessage = errorMessage, rows.isEmpty {
                    VStack(spacing: 6) {
                        Text(L10n.exploreCouldntLoadCategories).font(.headline)
                        Text(errorMessage)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .multilineTextAlignment(.center)
                    }
                    .padding()
                } else if rows.isEmpty {
                    Text(L10n.exploreNothingHereYet)
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity)
                        .padding()
                } else {
                    ForEach(rows) { row in
                        FollowableRowView(
                            row: row,
                            isToggling: toggling.contains(row.slug),
                            onToggle: { toggle(row) }
                        )
                    }
                }
            }
        }
        .navigationTitle(L10n.exploreCategoriesAndTags)
        .task { await loadAll() }
        .refreshable { await loadAll() }
    }

    private var rows: [FollowableRow] {
        switch picker {
        case .categories: return categories
        case .tags: return tags
        }
    }

    private func loadAll() async {
        guard let token = appState.token, let serverUrl = appState.serverUrl else { return }
        isLoading = true
        defer { isLoading = false }
        do {
            async let catsTask = networkService.fetchCategories(
                token: token, serverUrl: serverUrl, take: 100
            )
            async let tagsTask = networkService.fetchTags(
                token: token, serverUrl: serverUrl, take: 100
            )
            async let subsTask = networkService.fetchCategorySubscriptions(
                token: token, serverUrl: serverUrl
            )
            let (fetchedCats, fetchedTags, subs) = try await (catsTask, tagsTask, subsTask)

            var catSet = Set<String>()
            var tagSet = Set<String>()
            for sub in subs {
                if let category = sub.category { catSet.insert(category.slug) }
                if let tag = sub.tag { tagSet.insert(tag.slug) }
            }
            subscribedCategories = catSet
            subscribedTags = tagSet
            categories = fetchedCats.map {
                FollowableRow(
                    id: $0.id, slug: $0.slug, name: $0.displayName,
                    usage: $0.usage, isTag: false, isSubscribed: catSet.contains($0.slug)
                )
            }
            tags = fetchedTags.map {
                FollowableRow(
                    id: $0.id, slug: $0.slug, name: $0.displayName,
                    usage: nil, isTag: true, isSubscribed: tagSet.contains($0.slug)
                )
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func toggle(_ row: FollowableRow) {
        guard let token = appState.token, let serverUrl = appState.serverUrl else { return }
        let slug = row.slug
        let subscribing = !row.isSubscribed
        toggling.insert(slug)
        Task {
            do {
                if subscribing {
                    try await networkService.subscribeCategory(
                        slug: slug, token: token, serverUrl: serverUrl
                    )
                } else {
                    try await networkService.unsubscribeCategory(
                        slug: slug, token: token, serverUrl: serverUrl
                    )
                }
                await MainActor.run {
                    if row.isTag {
                        if subscribing { subscribedTags.insert(slug) } else { subscribedTags.remove(slug) }
                        if let idx = tags.firstIndex(where: { $0.slug == slug }) {
                            tags[idx].isSubscribed = subscribing
                        }
                    } else {
                        if subscribing { subscribedCategories.insert(slug) } else { subscribedCategories.remove(slug) }
                        if let idx = categories.firstIndex(where: { $0.slug == slug }) {
                            categories[idx].isSubscribed = subscribing
                        }
                    }
                    WKInterfaceDevice.current().play(.success)
                }
            } catch {
                WKInterfaceDevice.current().play(.failure)
                print("[watchOS] toggle subscription failed: \(error)")
            }
            toggling.remove(slug)
        }
    }
}

struct FollowableRowView: View {
    let row: FollowableRow
    let isToggling: Bool
    let onToggle: () -> Void

    var body: some View {
        NavigationLink(
            destination: PostQueryListView(
                title: row.name,
                categorySlugs: row.isTag ? [] : [row.slug],
                tagSlugs: row.isTag ? [row.slug] : []
            )
        ) {
            HStack(spacing: 8) {
                Image(systemName: row.isTag
                      ? (row.isSubscribed ? "tag.fill" : "tag")
                      : (row.isSubscribed ? "square.grid.2x2.fill" : "square.grid.2x2"))
                    .font(.body)
                    .foregroundStyle(row.isSubscribed ? Color.accentColor : Color.secondary)
                Text(row.name)
                    .font(.body)
                    .lineLimit(1)
                Spacer(minLength: 0)
                if let usage = row.usage, usage > 0 {
                    Text("\(usage)")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
                Image(systemName: row.isSubscribed ? "checkmark.circle.fill" : "plus.circle")
                    .font(.body)
                    .foregroundStyle(row.isSubscribed ? Color.green : Color.secondary)
            }
            .padding(.vertical, 4)
        }
        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
            Button {
                onToggle()
            } label: {
                Label(row.isSubscribed ? L10n.exploreUnfollow : L10n.exploreFollow,
                      systemImage: row.isSubscribed ? "xmark.circle" : "plus.circle")
            }
            .tint(row.isSubscribed ? .red : .accentColor)
        }
        .accessibilityLabel(row.isTag ? "Tag \(row.name)" : "Category \(row.name)")
        .accessibilityValue(row.isSubscribed ? "Following" : "Not following")
    }
}

// MARK: - Filtered post list

/// Fetch-only list of posts for a server-filtered query: publisher feed,
/// category feed, tag feed, combined subscription feed, or shuffle. Reuses
/// PostRowView rows, re-fetches when the query changes, and paginates with
/// a "Load More" row. Also backs the Explore feed (no filters), where the
/// explore options row is passed in as the scrollable `header`.
struct PostQueryListView<Header: View>: View {
    let title: String
    var publisherNames: [String] = []
    var categorySlugs: [String] = []
    var tagSlugs: [String] = []
    var shuffle = false
    var query: String? = nil
    let header: Header

    private let appState = AppState.shared
    @State private var posts: [SnPost] = []
    @State private var currentIndex: Int = 0
    @State private var total = 0
    @State private var isLoading = false
    @State private var isLoadingMore = false
    @State private var errorMessage: String?

    private var networkService: NetworkService { appState.networkService }
    private let pageSize = 20

    init(
        title: String,
        publisherNames: [String] = [],
        categorySlugs: [String] = [],
        tagSlugs: [String] = [],
        shuffle: Bool = false,
        query: String? = nil,
        @ViewBuilder header: () -> Header
    ) {
        self.title = title
        self.publisherNames = publisherNames
        self.categorySlugs = categorySlugs
        self.tagSlugs = tagSlugs
        self.shuffle = shuffle
        self.query = query
        self.header = header()
    }

    var body: some View {
        Group {
            if isLoading && posts.isEmpty {
                WatchLoadingView(message: L10n.exploreLoading)
            } else if let errorMessage, posts.isEmpty {
                WatchErrorStateView(message: errorMessage) {
                    Task { await load() }
                }
            } else if posts.isEmpty {
                WatchEmptyStateView(
                    icon: "doc.text",
                    title: L10n.exploreNoPostsYet,
                    actionTitle: L10n.chatRetry
                ) {
                    Task { await load() }
                }
            } else {
                TabView(selection: $currentIndex) {
                    ForEach(Array(posts.enumerated()), id: \.element.id) { idx, post in
                        TimelinePostPagerItem(
                            post: post,
                            index: idx,
                            totalCount: max(total, posts.count),
                            onDeleted: { id in
                                posts.removeAll { $0.id == id }
                                total = max(0, total - 1)
                                if currentIndex >= posts.count {
                                    currentIndex = max(0, posts.count - 1)
                                }
                            },
                            onUpdated: { Task { await load() } }
                        )
                        .tag(idx)
                    }

                    // Trailing card for Load More / Refresh
                    endOfFeedCard
                        .tag(posts.count)
                }
                .tabViewStyle(.verticalPage)
                .onChange(of: currentIndex) { _, newIndex in
                    if hasMore && !isLoadingMore && newIndex >= max(0, posts.count - 3) {
                        Task { await loadMore() }
                    }
                }
            }
        }
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.explore)
        .task(id: queryKey) {
            currentIndex = 0
            await load()
        }
    }

    private var endOfFeedCard: some View {
        VStack(spacing: 10) {
            if isLoadingMore {
                ProgressView()
            } else if hasMore {
                Image(systemName: "arrow.down.circle")
                    .font(.title2)
                    .foregroundStyle(.secondary)
                Button {
                    Haptics.click()
                    Task { await loadMore() }
                } label: {
                    Text(L10n.notificationsLoadMore)
                }
                .buttonStyle(.borderedProminent)
            } else {
                Image(systemName: "checkmark.circle.fill")
                    .font(.title2)
                    .foregroundStyle(.tint)
                Button {
                    Haptics.click()
                    Task {
                        currentIndex = 0
                        await load()
                    }
                } label: {
                    Label(L10n.chatRetry, systemImage: "arrow.clockwise")
                }
                .buttonStyle(.bordered)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding()
    }

    private var queryKey: String {
        [publisherNames.joined(separator: ","),
         categorySlugs.joined(separator: ","),
         tagSlugs.joined(separator: ","),
         shuffle ? "s" : "",
         query ?? ""].joined(separator: "|")
    }

    private var hasMore: Bool {
        posts.count < total
    }

    private func load() async {
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        guard let creds = await appState.waitForCredentials() else {
            if let authError = appState.errorMessage {
                errorMessage = authError
            }
            return
        }
        do {
            let response = try await networkService.fetchPosts(
                take: pageSize,
                offset: 0,
                publishers: publisherNames,
                pubName: publisherNames.count == 1 ? publisherNames[0] : nil,
                categories: categorySlugs,
                tags: tagSlugs,
                shuffle: shuffle,
                queryTerm: query,
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            posts = response.posts
            total = response.total
        } catch is CancellationError {
            return
        } catch let urlError as URLError where urlError.code == .cancelled {
            return
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func loadMore() async {
        guard !isLoadingMore, hasMore else { return }
        guard let creds = await appState.waitForCredentials() else { return }
        isLoadingMore = true
        defer { isLoadingMore = false }
        do {
            let response = try await networkService.fetchPosts(
                take: pageSize,
                offset: posts.count,
                publishers: publisherNames,
                pubName: publisherNames.count == 1 ? publisherNames[0] : nil,
                categories: categorySlugs,
                tags: tagSlugs,
                shuffle: shuffle,
                queryTerm: query,
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            posts.append(contentsOf: response.posts)
            total = response.total
        } catch {
            print("[watchOS] load more posts failed: \(error)")
        }
    }
}

extension PostQueryListView where Header == EmptyView {
    init(
        title: String,
        publisherNames: [String] = [],
        categorySlugs: [String] = [],
        tagSlugs: [String] = [],
        shuffle: Bool = false,
        query: String? = nil
    ) {
        self.init(
            title: title,
            publisherNames: publisherNames,
            categorySlugs: categorySlugs,
            tagSlugs: tagSlugs,
            shuffle: shuffle,
            query: query,
            header: { EmptyView() }
        )
    }
}

// MARK: - Post search

/// Text-field–driven post search screen with real 350ms debouncing.
struct SearchPostView: View {
    @State private var searchText = ""
    @State private var debouncedQuery: String? = nil
    @FocusState private var isTextFieldFocused: Bool

    var body: some View {
        VStack(spacing: 0) {
            TextField(L10n.searchPlaceholder, text: $searchText)
                .padding(.bottom, 6)
                .focused($isTextFieldFocused)
                .onSubmit {
                    let trimmed = searchText.trimmingCharacters(in: .whitespacesAndNewlines)
                    debouncedQuery = trimmed.isEmpty ? nil : trimmed
                }

            if let query = debouncedQuery, !query.isEmpty {
                PostQueryListView(
                    title: L10n.searchPosts,
                    query: query
                )
            } else {
                WatchEmptyStateView(
                    icon: "magnifyingglass",
                    title: L10n.searchPosts,
                    message: L10n.searchHint
                )
            }
        }
        .navigationTitle(L10n.searchPosts)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.explore)
        .task(id: searchText) {
            let trimmed = searchText.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty {
                debouncedQuery = nil
                return
            }
            try? await Task.sleep(for: .milliseconds(350))
            guard !Task.isCancelled else { return }
            debouncedQuery = trimmed
        }
        .onAppear { isTextFieldFocused = true }
    }
}
