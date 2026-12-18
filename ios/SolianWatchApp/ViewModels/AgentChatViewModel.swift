//
//  AgentChatViewModel.swift
//  Solian Watch App
//
//  @Observable Agent conversation ViewModel with throttled SSE streaming
//  (50ms batching) and async credential readiness.
//

import Foundation
import Observation

@MainActor
@Observable
final class AgentChatViewModel {
    private(set) var agents: [SnAgent] = []
    private(set) var conversations: [SnAgentConversation] = []
    private(set) var bubbles: [AgentBubble] = []
    private(set) var isLoading = false
    private(set) var isLoadingConversations = false
    private(set) var isBusy = false
    var draft = ""
    private(set) var errorMessage: String?
    private(set) var selectedAgentId: String?
    var pendingConversation: SnAgentConversation?
    var pendingNewChat = false

    @ObservationIgnored
    private let appState: AppState
    @ObservationIgnored
    private var activeConversationId: String?
    @ObservationIgnored
    private var hasLoaded = false
    @ObservationIgnored
    private var activeTask: Task<Void, Never>?

    init(appState: AppState = .shared) {
        self.appState = appState
    }

    // MARK: - Load

    func loadInitial() async {
        guard !hasLoaded, !isLoading else { return }
        guard let creds = await appState.waitForCredentials() else {
            if !appState.requiresSignIn {
                appState.requiresSignIn = true
            }
            return
        }

        isLoading = true
        errorMessage = nil
        defer { isLoading = false }

        do {
            let agents = try await appState.networkService.fetchAgentList(
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            self.agents = agents
            if selectedAgentId == nil, let first = agents.first {
                selectedAgentId = first.id
            }
            hasLoaded = true
            await loadConversations()
        } catch is CancellationError {
            return
        } catch let urlError as URLError where urlError.code == .cancelled {
            return
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func loadConversations() async {
        guard let token = appState.token, let serverUrl = appState.serverUrl else { return }
        isLoadingConversations = true
        defer { isLoadingConversations = false }

        do {
            conversations = try await appState.networkService.fetchAgentConversations(
                token: token,
                serverUrl: serverUrl
            )
        } catch is CancellationError {
            return
        } catch let urlError as URLError where urlError.code == .cancelled {
            return
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    // MARK: - Selection

    func selectAgent(_ agentId: String) {
        guard agentId != selectedAgentId, !isBusy else { return }
        selectedAgentId = agentId
        activeConversationId = nil
        bubbles = []
    }

    func openConversation(_ conversation: SnAgentConversation) async {
        guard !isBusy else { return }
        guard let creds = await appState.waitForCredentials() else { return }

        activeConversationId = conversation.id
        selectedAgentId = conversation.agentId
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }

        do {
            let messages = try await appState.networkService.fetchAgentMessages(
                conversationId: conversation.id,
                token: creds.token,
                serverUrl: creds.serverUrl
            )
            self.bubbles = messages.flatMap { bubblesFromMessage($0) }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func newConversation() {
        guard !isBusy else { return }
        activeConversationId = nil
        bubbles = []
    }

    func dismissError() {
        errorMessage = nil
    }

    func consumePending() async {
        if pendingNewChat {
            pendingNewChat = false
            newConversation()
        } else if let convo = pendingConversation {
            pendingConversation = nil
            await openConversation(convo)
        }
    }

    // MARK: - Send with Throttled Streaming

    func send() {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !isBusy else { return }
        guard let token = appState.token, let serverUrl = appState.serverUrl else { return }

        draft = ""
        bubbles.append(AgentBubble(.user, text))
        isBusy = true
        errorMessage = nil

        activeTask?.cancel()
        activeTask = Task { [weak self] in
            guard let self else { return }
            do {
                var convoId = self.activeConversationId
                if convoId == nil {
                    let agentId = self.selectedAgentId ?? "michan"
                    convoId = try await self.appState.networkService.createAgentConversation(
                        agentId: agentId,
                        token: token,
                        serverUrl: serverUrl
                    )
                    self.activeConversationId = convoId
                    await self.loadConversations()
                }
                guard let convoId, !Task.isCancelled else { return }

                self.bubbles.append(AgentBubble(.assistant, "", streaming: true))
                let assistantIndex = self.bubbles.count - 1

                // Buffer SSE text & reasoning deltas and flush at ~20Hz (50ms)
                let lock = NSLock()
                var pendingText = ""
                var pendingReasoning = ""
                var flushScheduled = false

                @Sendable func flushBuffers() {
                    let (chunk, reasoning): (String, String) = lock.withLock {
                        let t = pendingText
                        let r = pendingReasoning
                        pendingText = ""
                        pendingReasoning = ""
                        flushScheduled = false
                        return (t, r)
                    }
                    guard !chunk.isEmpty || !reasoning.isEmpty else { return }
                    Task { @MainActor [weak self] in
                        guard let self else { return }
                        if !reasoning.isEmpty {
                            if let last = self.bubbles.last, last.kind == .thinking, last.streaming {
                                self.bubbles[self.bubbles.count - 1].text += reasoning
                            } else {
                                self.bubbles.append(AgentBubble(.thinking, reasoning, streaming: true))
                            }
                        }
                        if !chunk.isEmpty, assistantIndex < self.bubbles.count {
                            self.bubbles[assistantIndex].text += chunk
                        }
                    }
                }

                @Sendable func scheduleFlush() {
                    let shouldSchedule: Bool = lock.withLock {
                        if flushScheduled { return false }
                        flushScheduled = true
                        return true
                    }
                    if shouldSchedule {
                        DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + 0.05) {
                            flushBuffers()
                        }
                    }
                }

                try await self.appState.networkService.runAgentConversation(
                    conversationId: convoId,
                    message: text,
                    token: token,
                    serverUrl: serverUrl,
                    onChunk: { delta in
                        lock.withLock { pendingText += delta }
                        scheduleFlush()
                    },
                    onReasoning: { delta in
                        lock.withLock { pendingReasoning += delta }
                        scheduleFlush()
                    },
                    onToolCall: { [weak self] id, name, args in
                        flushBuffers()
                        Task { @MainActor in
                            self?.bubbles.append(AgentBubble(.tool, name, toolCallId: id, args: args, toolRunning: true))
                        }
                    },
                    onToolResult: { [weak self] id, _, args, result in
                        flushBuffers()
                        Task { @MainActor in
                            guard let self else { return }
                            if let idx = self.bubbles.lastIndex(where: { $0.toolCallId == id }) {
                                self.bubbles[idx].toolRunning = false
                                self.bubbles[idx].toolResult = result
                                self.bubbles[idx].args = args
                                self.bubbles[idx].collapsed = true
                            }
                        }
                    },
                    onCompleted: { [weak self] content in
                        flushBuffers()
                        Task { @MainActor in
                            guard let self else { return }
                            if assistantIndex < self.bubbles.count {
                                self.bubbles[assistantIndex].text = content
                                self.bubbles[assistantIndex].streaming = false
                            } else {
                                self.bubbles.append(AgentBubble(.assistant, content))
                            }
                            for i in self.bubbles.indices where self.bubbles[i].kind == .thinking && self.bubbles[i].streaming {
                                self.bubbles[i].streaming = false
                                self.bubbles[i].collapsed = true
                            }
                            Haptics.success()
                        }
                    },
                    onError: { [weak self] error in
                        flushBuffers()
                        Task { @MainActor in
                            guard let self else { return }
                            self.errorMessage = error
                            if assistantIndex < self.bubbles.count, self.bubbles[assistantIndex].text.isEmpty {
                                self.bubbles.remove(at: assistantIndex)
                            }
                            Haptics.failure()
                        }
                    }
                )

                flushBuffers()
                if assistantIndex < self.bubbles.count {
                    self.bubbles[assistantIndex].streaming = false
                }
                for i in self.bubbles.indices where self.bubbles[i].kind == .thinking && self.bubbles[i].streaming {
                    self.bubbles[i].streaming = false
                    self.bubbles[i].collapsed = true
                }
            } catch {
                if !Task.isCancelled {
                    self.errorMessage = error.localizedDescription
                    if let last = self.bubbles.last, last.kind == .assistant, last.text.isEmpty {
                        self.bubbles.removeLast()
                    }
                    Haptics.failure()
                }
            }
            self.isBusy = false
        }
    }

    func abort() {
        activeTask?.cancel()
        activeTask = nil
        isBusy = false
        if let last = bubbles.last, last.kind == .assistant, last.streaming, last.text.isEmpty {
            bubbles.removeLast()
        } else if let last = bubbles.last, last.kind == .assistant, last.streaming {
            bubbles[bubbles.count - 1].streaming = false
        }
        for i in bubbles.indices where bubbles[i].kind == .thinking && bubbles[i].streaming {
            bubbles[i].streaming = false
            bubbles[i].collapsed = true
        }
    }

    // MARK: - Helpers

    private func bubblesFromMessage(_ message: SnAgentMessage) -> [AgentBubble] {
        switch message.role {
        case "assistant":
            var result: [AgentBubble] = []
            if let reasoning = message.reasoningContent, !reasoning.trimmingCharacters(in: .whitespaces).isEmpty {
                result.append(AgentBubble(.thinking, reasoning, collapsed: true))
            }
            for call in message.toolCalls {
                result.append(AgentBubble(
                    .tool,
                    call.name,
                    toolCallId: call.id,
                    args: parseArgs(call.arguments),
                    toolResult: "completed",
                    collapsed: true
                ))
            }
            if !message.content.trimmingCharacters(in: .whitespaces).isEmpty {
                result.append(AgentBubble(.assistant, message.content))
            }
            return result
        case "user":
            return [AgentBubble(.user, message.content)]
        default:
            return []
        }
    }

    private func parseArgs(_ json: String) -> [String: Any]? {
        guard let data = json.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        return obj
    }
}
