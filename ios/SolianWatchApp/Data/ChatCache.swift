//
//  ChatCache.swift
//  Solian Watch App
//
//  SwiftData-backed cache for chat rooms, messages, and per-room summaries.
//  Uses batched writes to avoid N separate disk flushes on the main thread.
//

import Foundation
import SwiftData

/// What a room list row needs beyond the room itself.
struct ChatSummary: Equatable {
    var lastMessage: SnChatMessage?
    var unreadCount: Int

    static let empty = ChatSummary(lastMessage: nil, unreadCount: 0)

    static func == (lhs: ChatSummary, rhs: ChatSummary) -> Bool {
        lhs.unreadCount == rhs.unreadCount && lhs.lastMessage?.id == rhs.lastMessage?.id && lhs.lastMessage?.updatedAt == rhs.lastMessage?.updatedAt
    }
}

@MainActor
final class ChatCache {
    static var shared = ChatCache(modelContext: nil)

    private let modelContext: ModelContext?
    private let maxMessagesPerRoom = 50
    private let encoder = JSONEncoder()
    private let decoder = JSONDecoder()

    init(modelContext: ModelContext?) {
        self.modelContext = modelContext
    }

    var isAvailable: Bool { modelContext != nil }

    // MARK: - Rooms

    func loadRooms() -> [(room: SnChatRoom, summary: ChatSummary)] {
        guard let context = modelContext else { return [] }
        let descriptor = FetchDescriptor<CachedChatRoom>(
            sortBy: [SortDescriptor(\.updatedAt, order: .reverse)]
        )
        let rows = (try? context.fetch(descriptor)) ?? []
        return rows.compactMap { row in
            guard let room = decodeRoom(row.roomData) else { return nil }
            let last = row.lastMessageData.flatMap(decodeMessage)
            return (room, ChatSummary(lastMessage: last, unreadCount: row.unreadCount))
        }
    }

    func saveRooms(_ rooms: [SnChatRoom]) {
        guard let context = modelContext, !rooms.isEmpty else { return }
        let existingRows = (try? context.fetch(FetchDescriptor<CachedChatRoom>())) ?? []
        let byId = Dictionary(uniqueKeysWithValues: existingRows.map { ($0.id, $0) })
        for room in rooms {
            guard let data = try? encoder.encode(room) else { continue }
            if let row = byId[room.id] {
                row.roomData = data
                row.updatedAt = room.updatedAt
            } else {
                context.insert(CachedChatRoom(id: room.id, roomData: data, updatedAt: room.updatedAt))
            }
        }
        try? context.save()
    }

    func updateRoomSummary(roomId: String, summary: ChatSummary) {
        updateRoomSummaries([roomId: summary])
    }

    /// Batched summary update: performs ONE fetch + ONE save for all rooms.
    func updateRoomSummaries(_ summaries: [String: ChatSummary]) {
        guard let context = modelContext, !summaries.isEmpty else { return }
        let existingRows = (try? context.fetch(FetchDescriptor<CachedChatRoom>())) ?? []
        let byId = Dictionary(uniqueKeysWithValues: existingRows.map { ($0.id, $0) })

        for (roomId, summary) in summaries {
            let encodedLast = summary.lastMessage.flatMap { try? encoder.encode($0) }
            if let row = byId[roomId] {
                row.lastMessageData = encodedLast
                row.lastMessageAt = summary.lastMessage?.createdAt
                row.unreadCount = summary.unreadCount
            } else {
                let fresh = CachedChatRoom(
                    id: roomId,
                    roomData: Data(),
                    lastMessageData: encodedLast,
                    lastMessageAt: summary.lastMessage?.createdAt,
                    unreadCount: summary.unreadCount,
                    updatedAt: summary.lastMessage?.createdAt ?? Date()
                )
                context.insert(fresh)
            }
        }
        try? context.save()
    }

    // MARK: - Messages

    func loadMessages(roomId: String) -> [SnChatMessage] {
        guard let context = modelContext else { return [] }
        var descriptor = FetchDescriptor<CachedChatMessage>(
            predicate: #Predicate { $0.roomId == roomId },
            sortBy: [SortDescriptor(\.createdAt, order: .reverse)]
        )
        descriptor.fetchLimit = maxMessagesPerRoom
        let rows = (try? context.fetch(descriptor)) ?? []
        return rows.reversed().compactMap { decodeMessage($0.messageData) }
    }

    func saveMessages(roomId: String, _ messages: [SnChatMessage]) {
        guard let context = modelContext else { return }
        let persistable = messages
            .filter { !$0.id.hasPrefix("pending_") }
            .suffix(maxMessagesPerRoom)

        let existingRows = (try? context.fetch(FetchDescriptor<CachedChatMessage>(
            predicate: #Predicate { $0.roomId == roomId }
        ))) ?? []
        var byId: [String: CachedChatMessage] = [:]
        byId.reserveCapacity(existingRows.count)
        for row in existingRows {
            byId[row.id] = row
        }

        var seen = Set<String>()
        var allRows = existingRows
        for message in persistable {
            guard !seen.contains(message.id) else { continue }
            seen.insert(message.id)
            guard let data = try? encoder.encode(message) else { continue }
            if let existing = byId[message.id] {
                existing.messageData = data
                existing.createdAt = message.createdAt
            } else {
                let row = CachedChatMessage(id: message.id, roomId: roomId, messageData: data, createdAt: message.createdAt)
                context.insert(row)
                byId[message.id] = row
                allRows.append(row)
            }
        }

        if allRows.count > maxMessagesPerRoom {
            let sorted = allRows.sorted { $0.createdAt < $1.createdAt }
            for row in sorted.prefix(allRows.count - maxMessagesPerRoom) {
                context.delete(row)
            }
        }
        try? context.save()
    }

    func upsertMessage(roomId: String, _ message: SnChatMessage) {
        upsertMessage(roomId: roomId, message, summary: nil)
    }

    /// Inserts/updates a message and optionally updates the room summary in a
    /// single SwiftData transaction (one `context.save()`).
    func upsertMessage(roomId: String, _ message: SnChatMessage, summary: ChatSummary?) {
        guard let context = modelContext, !message.id.hasPrefix("pending_") else { return }
        guard let data = try? encoder.encode(message) else { return }

        let msgId = message.id
        var descriptor = FetchDescriptor<CachedChatMessage>(predicate: #Predicate { $0.id == msgId })
        descriptor.fetchLimit = 1
        if let existing = try? context.fetch(descriptor).first {
            existing.messageData = data
            existing.createdAt = message.createdAt
        } else {
            context.insert(CachedChatMessage(id: message.id, roomId: roomId, messageData: data, createdAt: message.createdAt))
            trimRoomMessagesIfNeeded(roomId: roomId, context: context)
        }

        if let summary {
            let encodedLast = summary.lastMessage.flatMap { try? encoder.encode($0) }
            var roomDesc = FetchDescriptor<CachedChatRoom>(predicate: #Predicate { $0.id == roomId })
            roomDesc.fetchLimit = 1
            if let row = try? context.fetch(roomDesc).first {
                row.lastMessageData = encodedLast
                row.lastMessageAt = summary.lastMessage?.createdAt
                row.unreadCount = summary.unreadCount
            }
        }
        try? context.save()
    }

    func deleteMessage(id: String) {
        guard let context = modelContext, !id.hasPrefix("pending_") else { return }
        var descriptor = FetchDescriptor<CachedChatMessage>(predicate: #Predicate { $0.id == id })
        descriptor.fetchLimit = 1
        if let existing = try? context.fetch(descriptor).first {
            context.delete(existing)
            try? context.save()
        }
    }

    private func trimRoomMessagesIfNeeded(roomId: String, context: ModelContext) {
        let descriptor = FetchDescriptor<CachedChatMessage>(
            predicate: #Predicate { $0.roomId == roomId },
            sortBy: [SortDescriptor(\.createdAt, order: .forward)]
        )
        guard let rows = try? context.fetch(descriptor), rows.count > maxMessagesPerRoom else { return }
        for row in rows.prefix(rows.count - maxMessagesPerRoom) {
            context.delete(row)
        }
    }

    // MARK: - Invalidation

    func clear() {
        guard let context = modelContext else { return }
        try? context.delete(model: CachedChatRoom.self)
        try? context.delete(model: CachedChatMessage.self)
        try? context.save()
    }

    // MARK: - Decoding helpers

    private func decodeRoom(_ data: Data) -> SnChatRoom? {
        guard !data.isEmpty else { return nil }
        return try? decoder.decode(SnChatRoom.self, from: data)
    }

    private func decodeMessage(_ data: Data) -> SnChatMessage? {
        try? decoder.decode(SnChatMessage.self, from: data)
    }
}
