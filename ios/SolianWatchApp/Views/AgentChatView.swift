//
//  AgentChatView.swift
//  Solian Watch App
//
//  Rebuilt native watchOS AI Agent UI with .watchContainerBackground,
//  working stop/abort button while streaming, and @Observable bindings.
//

import SwiftUI

struct AgentChatView: View {
    @State private var viewModel = AgentChatViewModel()
    @State private var showingAgentPicker = false
    @State private var navigatingToThread = false

    var body: some View {
        conversationList
            .navigationDestination(isPresented: $navigatingToThread) {
                AgentChatThreadView(viewModel: viewModel)
            }
    }

    private var conversationList: some View {
        List {
            Button {
                Haptics.click()
                viewModel.pendingNewChat = true
                navigatingToThread = true
            } label: {
                Label(L10n.agentNewChat, systemImage: "plus.circle.fill")
                    .foregroundStyle(.tint)
            }

            if (viewModel.isLoading || viewModel.isLoadingConversations) && viewModel.conversations.isEmpty {
                HStack {
                    Spacer()
                    ProgressView()
                    Spacer()
                }
                .listRowBackground(Color.clear)
            }

            ForEach(viewModel.conversations) { conversation in
                Button {
                    Haptics.click()
                    viewModel.pendingConversation = conversation
                    navigatingToThread = true
                } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(conversation.displayName)
                            .lineLimit(1)
                            .font(.body)
                        if let date = conversation.lastMessageAt {
                            Text(WatchFormatters.relativeString(for: date))
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
        }
        .listStyle(.carousel)
        .refreshable {
            await viewModel.loadConversations()
        }
        .navigationTitle(L10n.agentTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.agent)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Haptics.click()
                    showingAgentPicker = true
                } label: {
                    Image(systemName: "sparkles")
                }
                .accessibilityLabel(L10n.agentSelectAgent)
            }
        }
        .sheet(isPresented: $showingAgentPicker) {
            agentPickerSheet
        }
        .alert(L10n.agentError, isPresented: Binding(
            get: { viewModel.errorMessage != nil },
            set: { if !$0 { viewModel.dismissError() } }
        )) {
            Button("OK") { viewModel.dismissError() }
        } message: {
            Text(viewModel.errorMessage ?? "")
        }
        .task { await viewModel.loadInitial() }
    }

    private var agentPickerSheet: some View {
        NavigationStack {
            List(viewModel.agents) { agent in
                Button {
                    Haptics.click()
                    viewModel.selectAgent(agent.id)
                    showingAgentPicker = false
                } label: {
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(agent.displayName)
                                .font(.body)
                            if let desc = agent.description, !desc.isEmpty {
                                Text(desc)
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                                    .lineLimit(2)
                            }
                        }
                        Spacer(minLength: 4)
                        if agent.id == viewModel.selectedAgentId {
                            Image(systemName: "checkmark")
                                .foregroundStyle(.tint)
                        }
                    }
                }
            }
            .navigationTitle(L10n.agentSelectAgent)
            .navigationBarTitleDisplayMode(.inline)
            .watchContainerBackground(WatchTheme.PanelTint.agent, allowWallpaper: false)
        }
    }
}

// MARK: - Thread View

private struct AgentChatThreadView: View {
    @Bindable var viewModel: AgentChatViewModel

    private var currentAgentName: String {
        viewModel.agents.first(where: { $0.id == viewModel.selectedAgentId })?.displayName ?? L10n.agentTitle
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 8) {
                    if viewModel.isLoading && viewModel.bubbles.isEmpty {
                        WatchLoadingView()
                            .padding(.vertical, 24)
                    } else if viewModel.bubbles.isEmpty {
                        WatchEmptyStateView(
                            icon: "sparkles",
                            title: currentAgentName,
                            message: L10n.agentMessagePlaceholder
                        )
                    } else {
                        ForEach(viewModel.bubbles) { bubble in
                            AgentBubbleRow(bubble: bubble)
                                .id(bubble.id)
                        }
                    }

                    composeBar
                        .id("agent-compose-bar")
                        .padding(.top, 4)
                }
                .padding(.horizontal, 4)
                .padding(.bottom, 8)
            }
            .defaultScrollAnchor(.bottom)
            .onChange(of: viewModel.bubbles.count) { _, _ in
                withAnimation(.easeOut(duration: 0.2)) {
                    proxy.scrollTo("agent-compose-bar", anchor: .bottom)
                }
            }
        }
        .navigationTitle(currentAgentName)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.agent)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Haptics.click()
                    if viewModel.isBusy {
                        viewModel.abort()
                    } else {
                        viewModel.newConversation()
                    }
                } label: {
                    Image(systemName: viewModel.isBusy ? "stop.fill" : "square.and.pencil")
                }
            }
        }
        .task {
            await viewModel.consumePending()
        }
    }

    private var canSend: Bool {
        !viewModel.draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var composeBar: some View {
        HStack(spacing: 6) {
            TextField(L10n.agentMessagePlaceholder, text: $viewModel.draft)
                .font(.caption)
                .submitLabel(.send)
                .onSubmit {
                    if canSend && !viewModel.isBusy {
                        Haptics.click()
                        viewModel.send()
                    }
                }

            if viewModel.isBusy {
                Button {
                    Haptics.stop()
                    viewModel.abort()
                } label: {
                    Image(systemName: "stop.fill")
                        .font(.system(size: 12, weight: .bold))
                        .frame(width: 30, height: 30)
                }
                .buttonStyle(.borderedProminent)
                .tint(.red)
                .clipShape(Circle())
                .accessibilityLabel(L10n.signInCancel)
            } else if canSend {
                Button {
                    Haptics.click()
                    viewModel.send()
                } label: {
                    Image(systemName: "arrow.up")
                        .font(.system(size: 13, weight: .bold))
                        .frame(width: 30, height: 30)
                }
                .buttonStyle(.borderedProminent)
                .clipShape(Circle())
            }
        }
    }
}

// MARK: - Bubble Row

private struct AgentBubbleRow: View {
    let bubble: AgentBubble
    @State private var expanded: Bool

    init(bubble: AgentBubble) {
        self.bubble = bubble
        _expanded = State(initialValue: !bubble.collapsed)
    }

    var body: some View {
        switch bubble.kind {
        case .user:
            HStack {
                Spacer(minLength: 24)
                Text(bubble.text)
                    .font(.system(size: 14))
                    .foregroundStyle(.white)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 7)
                    .background(Color.accentColor.gradient, in: RoundedRectangle(cornerRadius: WatchTheme.bubbleCornerRadius, style: .continuous))
            }

        case .assistant:
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    if bubble.text.isEmpty && bubble.streaming {
                        ProgressView().controlSize(.mini)
                    } else {
                        MarkdownText(content: bubble.text)
                            .font(.system(size: 14))
                        if bubble.streaming {
                            ProgressView().controlSize(.mini)
                        }
                    }
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
                .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: WatchTheme.bubbleCornerRadius, style: .continuous))
                Spacer(minLength: 16)
            }

        case .thinking:
            VStack(alignment: .leading, spacing: 4) {
                Button {
                    Haptics.click()
                    withAnimation(.easeInOut(duration: 0.2)) { expanded.toggle() }
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "brain")
                            .font(.system(size: 10))
                            .foregroundStyle(.purple)
                        Text(bubble.streaming ? L10n.agentThinking : L10n.agentThinkingDone)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(.secondary)
                        Spacer()
                        Image(systemName: (expanded || bubble.streaming) ? "chevron.up" : "chevron.down")
                            .font(.system(size: 9))
                            .foregroundStyle(.tertiary)
                    }
                }
                .buttonStyle(.plain)

                if expanded || bubble.streaming {
                    Text(bubble.text)
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                }
            }
            .padding(8)
            .background(.ultraThinMaterial.opacity(0.6), in: RoundedRectangle(cornerRadius: 10, style: .continuous))

        case .tool:
            VStack(alignment: .leading, spacing: 4) {
                Button {
                    Haptics.click()
                    withAnimation(.easeInOut(duration: 0.2)) { expanded.toggle() }
                } label: {
                    HStack(spacing: 5) {
                        if bubble.toolRunning {
                            ProgressView().controlSize(.mini)
                        } else {
                            Image(systemName: "checkmark.circle.fill")
                                .font(.system(size: 11))
                                .foregroundStyle(.green)
                        }
                        Text(bubble.text)
                            .font(.system(size: 11, weight: .medium))
                            .lineLimit(1)
                        Spacer()
                        if bubble.toolResult != nil {
                            Image(systemName: expanded ? "chevron.up" : "chevron.down")
                                .font(.system(size: 9))
                                .foregroundStyle(.tertiary)
                        }
                    }
                }
                .buttonStyle(.plain)

                if expanded, let result = bubble.toolResult, !result.isEmpty {
                    Text(result)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(6)
                }
            }
            .padding(8)
            .background(.ultraThinMaterial.opacity(0.6), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
    }
}
