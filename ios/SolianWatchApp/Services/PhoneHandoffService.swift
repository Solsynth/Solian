//
//  PhoneHandoffService.swift
//  Solian Watch App
//
//  Unified WatchConnectivity bridge to the paired iPhone for opening URLs /
//  deep links and approving OAuth device-flow sign-in requests.
//

import Foundation
import WatchConnectivity

enum PhoneHandoffResult: Equatable {
    case sent
    case unreachable
    case failed
}

@MainActor
final class PhoneHandoffService: NSObject {
    static let shared = PhoneHandoffService()

    private override init() {
        super.init()
        activateIfSupported()
    }

    func activateIfSupported() {
        guard WCSession.isSupported() else { return }
        let session = WCSession.default
        if session.delegate == nil {
            session.delegate = self
        }
        if session.activationState == .notActivated {
            session.activate()
        }
    }

    var isPhoneReachable: Bool {
        guard WCSession.isSupported() else { return false }
        let session = WCSession.default
        return session.activationState == .activated && session.isReachable
    }

    /// Asks the paired iPhone to open a URL or Solian `action_uri`.
    func openOnPhone(url: String) async -> PhoneHandoffResult {
        activateIfSupported()
        guard WCSession.isSupported() else { return .unreachable }
        let session = WCSession.default
        guard session.activationState == .activated, session.isReachable else {
            return .unreachable
        }

        return await withCheckedContinuation { continuation in
            session.sendMessage(
                ["request": "openUrl", "url": url],
                replyHandler: { reply in
                    let opened = (reply["opened"] as? Bool) ?? false
                    continuation.resume(returning: opened ? .sent : .failed)
                },
                errorHandler: { _ in
                    continuation.resume(returning: .unreachable)
                }
            )
        }
    }

    /// Asks the paired iPhone to approve a device-flow sign-in request.
    func requestDeviceApproval(verificationUri: String, userCode: String) async -> Bool? {
        activateIfSupported()
        guard WCSession.isSupported() else { return nil }
        let session = WCSession.default
        guard session.activationState == .activated, session.isReachable else {
            return nil
        }

        return await withCheckedContinuation { continuation in
            session.sendMessage(
                [
                    "request": "deviceAuth",
                    "verification_uri": verificationUri,
                    "user_code": userCode
                ],
                replyHandler: { reply in
                    let approved = (reply["approved"] as? Bool) ?? false
                    continuation.resume(returning: approved)
                },
                errorHandler: { _ in
                    continuation.resume(returning: nil)
                }
            )
        }
    }
}

extension PhoneHandoffService: WCSessionDelegate {
    nonisolated func session(
        _ session: WCSession,
        activationDidCompleteWith activationState: WCSessionActivationState,
        error: Error?
    ) {}
}
