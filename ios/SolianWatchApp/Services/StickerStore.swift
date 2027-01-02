//
//  StickerStore.swift
//  Solian Watch App
//
//  Shared @Observable sticker store using AppState.shared.networkService and
//  in-flight lookup coalescing to prevent duplicate sticker API requests.
//

import Foundation
import Observation

@MainActor
@Observable
final class StickerStore {
    static let shared = StickerStore()

    private(set) var packs: [SnStickerPack] = []
    private(set) var isLoadingPacks = false
    private(set) var loadError: String?
    private(set) var hasLoadedPacks = false

    private(set) var lookupCache: [String: SnSticker] = [:]

    @ObservationIgnored
    private var inflightLookups: [String: Task<SnSticker?, Never>] = [:]

    private init() {}

    func loadOwnedPacks(token: String, serverUrl: String, force: Bool = false) async {
        guard !isLoadingPacks else { return }
        if !force, hasLoadedPacks { return }

        isLoadingPacks = true
        loadError = nil
        defer { isLoadingPacks = false }

        do {
            packs = try await AppState.shared.networkService.fetchMyStickerPacks(
                token: token,
                serverUrl: serverUrl
            )
            hasLoadedPacks = true
        } catch {
            loadError = error.localizedDescription
        }
    }

    func resolve(identifier: String, token: String, serverUrl: String) async -> SnSticker? {
        if let cached = lookupCache[identifier] {
            return cached
        }
        if let existing = inflightLookups[identifier] {
            return await existing.value
        }

        let task = Task<SnSticker?, Never> {
            let sticker = try? await AppState.shared.networkService.fetchStickerLookup(
                identifier: identifier,
                token: token,
                serverUrl: serverUrl
            )
            if let sticker {
                self.lookupCache[identifier] = sticker
            }
            self.inflightLookups.removeValue(forKey: identifier)
            return sticker
        }
        inflightLookups[identifier] = task
        return await task.value
    }

    func clear() {
        packs = []
        lookupCache.removeAll()
        for (_, task) in inflightLookups {
            task.cancel()
        }
        inflightLookups.removeAll()
        hasLoadedPacks = false
        isLoadingPacks = false
        loadError = nil
    }
}
