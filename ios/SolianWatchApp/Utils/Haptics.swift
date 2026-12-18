//
//  Haptics.swift
//  Solian Watch App
//
//  Centralized haptic feedback helper that respects SettingsStore.hapticFeedback.
//

import WatchKit

@MainActor
enum Haptics {
    static func play(_ type: WKHapticType) {
        guard SettingsStore.shared.hapticFeedback else { return }
        WKInterfaceDevice.current().play(type)
    }

    static func click() { play(.click) }
    static func success() { play(.success) }
    static func failure() { play(.failure) }
    static func directionUp() { play(.directionUp) }
    static func directionDown() { play(.directionDown) }
    static func start() { play(.start) }
    static func stop() { play(.stop) }
    static func notification() { play(.notification) }
}
