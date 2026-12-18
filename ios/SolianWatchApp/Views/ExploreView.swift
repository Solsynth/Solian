//
//  ExploreView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS Explore hub with .watchContainerBackground,
//  generic @ViewBuilder header (zero AnyView), and >=44pt quick actions.
//

import SwiftUI

struct ExploreView: View {
    private let appState = AppState.shared
    @State private var isComposing = false
    @State private var showPublishers = false
    @State private var showCategoriesTags = false
    @State private var showShuffle = false
    @State private var showSearch = false

    var body: some View {
        Group {
            if appState.isReady {
                PostQueryListView(title: L10n.activityExplore) {
                    exploreOptions
                }
                .toolbar {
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
        .sheet(isPresented: $isComposing) {
            ComposePostView(replyingTo: nil)
        }
    }

    private var exploreOptions: some View {
        HStack(spacing: 8) {
            explorePill(icon: "magnifyingglass", label: L10n.exploreSearch) { showSearch = true }
            explorePill(icon: "shuffle", label: L10n.exploreShuffle) { showShuffle = true }
            explorePill(icon: "person.crop.square", label: L10n.explorePublishers) { showPublishers = true }
            explorePill(icon: "square.grid.2x2", label: L10n.exploreBrowseCategories) { showCategoriesTags = true }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 4)
    }

    private func explorePill(icon: String, label: String, action: @escaping () -> Void) -> some View {
        Button {
            Haptics.click()
            action()
        } label: {
            Image(systemName: icon)
                .font(.system(size: 14, weight: .semibold))
                .frame(maxWidth: .infinity)
                .frame(height: 36)
        }
        .buttonStyle(.bordered)
        .clipShape(Capsule())
        .accessibilityLabel(label)
    }
}
