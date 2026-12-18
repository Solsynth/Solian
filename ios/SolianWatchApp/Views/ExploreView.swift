//
//  ExploreView.swift
//  Solian Watch App
//
//  Full-screen watchOS vertical post carousel for Explore.
//  Explore tools (Search, Shuffle, Publishers, Categories/Tags) live in a
//  native top-leading toolbar sheet so the feed opens straight into full posts.
//

import SwiftUI

struct ExploreView: View {
    private let appState = AppState.shared
    @State private var isComposing = false
    @State private var showToolsMenu = false
    @State private var showPublishers = false
    @State private var showCategoriesTags = false
    @State private var showShuffle = false
    @State private var showSearch = false

    var body: some View {
        Group {
            if appState.isReady {
                PostQueryListView(title: L10n.activityExplore)
                    .toolbar {
                        ToolbarItem(placement: .topBarLeading) {
                            Button {
                                Haptics.click()
                                showToolsMenu = true
                            } label: {
                                Image(systemName: "line.3.horizontal.decrease.circle")
                            }
                            .accessibilityLabel(L10n.activityExplore)
                        }
                        ToolbarItem(placement: .topBarTrailing) {
                            Button {
                                Haptics.click()
                                isComposing = true
                            } label: {
                                Image(systemName: "square.and.pencil")
                            }
                            .accessibilityLabel(L10n.exploreCompose)
                        }
                    }
                    .navigationDestination(isPresented: $showPublishers) {
                        PublisherManagementView()
                    }
                    .navigationDestination(isPresented: $showCategoriesTags) {
                        CategoriesTagsView()
                    }
                    .navigationDestination(isPresented: $showShuffle) {
                        PostQueryListView(title: L10n.exploreShuffle, shuffle: true)
                    }
                    .navigationDestination(isPresented: $showSearch) {
                        SearchPostView()
                    }
            } else {
                WatchLoadingView(message: L10n.exploreLoading)
                    .navigationTitle(L10n.activityExplore)
                    .navigationBarTitleDisplayMode(.inline)
                    .watchContainerBackground(WatchTheme.PanelTint.explore)
            }
        }
        .sheet(isPresented: $showToolsMenu) {
            NavigationStack {
                List {
                    Button {
                        Haptics.click()
                        showToolsMenu = false
                        showSearch = true
                    } label: {
                        Label(L10n.exploreSearch, systemImage: "magnifyingglass")
                    }

                    Button {
                        Haptics.click()
                        showToolsMenu = false
                        showShuffle = true
                    } label: {
                        Label(L10n.exploreShuffle, systemImage: "shuffle")
                    }

                    Button {
                        Haptics.click()
                        showToolsMenu = false
                        showPublishers = true
                    } label: {
                        Label(L10n.explorePublishers, systemImage: "person.crop.square")
                    }

                    Button {
                        Haptics.click()
                        showToolsMenu = false
                        showCategoriesTags = true
                    } label: {
                        Label(L10n.exploreBrowseCategories, systemImage: "square.grid.2x2")
                    }
                }
                .listStyle(.carousel)
                .navigationTitle(L10n.activityExplore)
                .navigationBarTitleDisplayMode(.inline)
                .watchContainerBackground(WatchTheme.PanelTint.explore, allowWallpaper: false)
            }
        }
        .sheet(isPresented: $isComposing) {
            ComposePostView(replyingTo: nil)
        }
    }
}
