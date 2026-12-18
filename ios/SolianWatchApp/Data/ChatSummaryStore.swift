//
//  ChatSummaryStore.swift
//  Solian Watch App
//
//  Shared, @Observable per-room chat summary state. Uses batched SwiftData
//  writes so syncing room summaries causes a single disk flush.
//

import Combine
import Foundation
import Observation

@MainActor
@Observable
final class ChatSummaryStore {
    static let shared = ChatSummaryStore(appState: .shared, chatCache: .shared)

    private(set) var roomSummaries: [String: ChatSummary] = [:]
    private(set) var totalUnreadCount: Int = 0

    @ObservationIgnored
    private(set) var openRoomId: String?

    @ObservationIgnored
    private let appState: AppState

    @ObservationIgnored
    private let chatCache: ChatCache

    init(appState: AppState, chatCache: ChatCache) {
        self.appState = appState
        self.chatCache = chatCache
    }

    func loadCached() {
        var loaded: [String: ChatSummary] = [:]
        for (room, summary) in chatCache.loadRooms() {
            loaded[room.id] = summary
        }
        roomSummaries = loaded
        recalculateTotalUnread()
    }

    func apply(_ summaries: [String: SnChatSummary]) {
        var updated = roomSummaries
        var batchToCache: [String: ChatSummary] = [:]
        batchToCache.reserveCapacity(summaries.count)

        for (roomId, summary) in summaries {
            let value = ChatSummary(
                lastMessage: summary.lastMessage,
                unreadCount: summary.unreadCount
            )
            updated[roomId] = value
            batchToCache[roomId] = value
        }
        roomSummaries = updated
        recalculateTotalUnread()
        chatCache.updateRoomSummaries(batchToCache)
    }

    func markRead(_ roomId: String) {
        openRoomId = roomId
        guard let summary = roomSummaries[roomId], summary.unreadCount > 0 else { return }
        let cleared = ChatSummary(lastMessage: summary.lastMessage, unreadCount: 0)
        roomSummaries[roomId] = cleared
        recalculateTotalUnread()
        chatCache.updateRoomSummary(roomId: roomId, summary: cleared)
    }

    func clearOpenRoom(_ roomId: String) {
        if openRoomId == roomId {
            openRoomId = nil
        }
    }

    func updateLastMessage(roomId: String, message: SnChatMessage) {
        var summary = roomSummaries[roomId] ?? .empty
        summary.lastMessage = message
        roomSummaries[roomId] = summary
    }

    func summary(for roomId: String) -> ChatSummary? {
        roomSummaries[roomId]
    }

    func clear() {
        roomSummaries.removeAll()
        totalUnreadCount = 0
        openRoomId = nil
    }

    func observeLiveMessages() -> AnyCancellable {
        appState.networkService.packetStream
            .receive(on: DispatchQueue.main)
            .sink(receiveCompletion: { _ in }, receiveValue: { [weak self] packet in
                guard let self else { return }
                guard packet.type == "messages.new",
                      let data = packet.data,
                      let roomId = data["chat_room_id"] as? String else { return }
                if roomId == self.openRoomId { return }
                if let senderId = data["sender_id"] as? String,
                   senderId == self.appState.currentAccountId { return }

                var summary = self.roomSummaries[roomId] ?? .empty
                summary.unreadCount += 1
                self.roomSummaries[roomId] = summary
                self.recalculateTotalUnread()
                self.chatCache.updateRoomSummary(roomId: roomId, summary: summary)
            })
    }

    private func recalculateTotalUnread() {
        totalUnreadCount = roomSummaries.values.reduce(0) { $0 + $1.unreadCount }
    }
}
