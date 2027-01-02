// PushKit VoIP + CallKit bridge ported from Solian's
// ios/Solian/AppDelegate.swift (PushKit/CallKit sections). Incoming VoIP
// pushes are reported to CallKit, accepted calls are handed to Go, and ended
// calls close the active call.

import Foundation
import PushKit
import CallKit
import AVFoundation

final class SolianCallKit: NSObject, PKPushRegistryDelegate, CXProviderDelegate {
    private let provider: CXProvider
    private var registry: PKPushRegistry?
    private var calls: [String: [String: Any]] = [:]
    private let voipTokenKey = "dev.solsynth.solian.callkit.voipToken"
    private let pendingAcceptedKey = "dev.solsynth.solian.callkit.pendingAcceptedCall"

    override init() {
        let config = CXProviderConfiguration(localizedName: "Solian")
        config.supportsVideo = true
        config.maximumCallGroups = 1
        config.maximumCallsPerCallGroup = 1
        config.supportedHandleTypes = [.generic]
        config.includesCallsInRecents = true
        if Bundle.main.url(forResource: "SfxCall", withExtension: "wav") != nil {
            config.ringtoneSound = "SfxCall.wav"
        }
        provider = CXProvider(configuration: config)
        super.init()
        provider.setDelegate(self, queue: .main)
    }

    func start() {
        guard registry == nil else { return }
        let r = PKPushRegistry(queue: .main)
        r.delegate = self
        r.desiredPushTypes = [.voIP]
        registry = r
    }

    var currentVoIPToken: String {
        UserDefaults.standard.string(forKey: voipTokenKey) ?? ""
    }

    func consumePendingAcceptedCall() -> [String: Any]? {
        let defaults = UserDefaults.standard
        defer {
            defaults.removeObject(forKey: pendingAcceptedKey)
            defaults.synchronize()
        }
        return defaults.dictionary(forKey: pendingAcceptedKey)
    }

    private func storePendingAcceptedCall(_ payload: [String: Any]) {
        UserDefaults.standard.set(payload, forKey: pendingAcceptedKey)
        UserDefaults.standard.synchronize()
    }

    private func configureAudioSession() {
        do {
            let session = AVAudioSession.sharedInstance()
            try session.setCategory(.playAndRecord, mode: .voiceChat, options: [.allowBluetooth, .defaultToSpeaker])
        } catch {
            // Best effort; CallKit may still activate the session.
        }
    }

    // MARK: - PKPushRegistryDelegate

    func pushRegistry(_ registry: PKPushRegistry, didUpdate pushCredentials: PKPushCredentials, for type: PKPushType) {
        guard type == .voIP else { return }
        let token = pushCredentials.token.map { String(format: "%02x", $0) }.joined()
        UserDefaults.standard.set(token, forKey: voipTokenKey)
        UserDefaults.standard.synchronize()
        PluginHost.emit("solian", "voipToken", ["token": token])
    }

    func pushRegistry(_ registry: PKPushRegistry, didInvalidatePushTokenFor type: PKPushType) {
        guard type == .voIP else { return }
        UserDefaults.standard.removeObject(forKey: voipTokenKey)
        UserDefaults.standard.synchronize()
        PluginHost.emit("solian", "voipToken", ["token": ""])
    }

    func pushRegistry(_ registry: PKPushRegistry, didReceiveIncomingPushWith payload: PKPushPayload, for type: PKPushType, completion: @escaping () -> Void) {
        guard type == .voIP else {
            completion()
            return
        }
        let dict = payload.dictionaryPayload
        let id = (dict["uuid"] as? String) ?? UUID().uuidString.lowercased()
        let callerName = ((dict["caller_name"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let roomId = (dict["room_id"] as? String) ?? ""
        let handle: String = {
            if let roomType = dict["room_type"] as? Int, roomType != 1,
               let scope = (dict["room_scope"] as? String ?? dict["scope"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !scope.isEmpty,
               let slug = (dict["room_slug"] as? String ?? dict["slug"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !slug.isEmpty {
                return "\(scope)/\(slug)"
            }
            let callerId = (dict["caller_id"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !callerId.isEmpty { return callerId }
            return roomId
        }()
        let hasVideo = (dict["has_video"] as? Bool) ?? false
        var extra: [String: Any] = [:]
        for key in ["caller_id", "room_slug", "room_scope", "pfp", "room_type"] {
            if let value = dict[key] { extra[key] = value }
        }
        if !roomId.isEmpty { extra["room_id"] = roomId }
        var callPayload: [String: Any] = [
            "id": id,
            "room_id": roomId,
            "nameCaller": callerName,
            "caller_name": callerName,
            "handle": handle,
            "type": hasVideo ? 1 : 0,
            "extra": extra
        ]
        if let pfp = dict["pfp"] { callPayload["pfp"] = pfp }
        calls[id.lowercased()] = callPayload

        let update = CXCallUpdate()
        update.localizedCallerName = callerName.isEmpty ? "Voice Call" : callerName
        update.remoteHandle = CXHandle(type: .generic, value: handle.isEmpty ? id : handle)
        update.hasVideo = hasVideo
        update.supportsHolding = true
        update.supportsDTMF = false
        update.supportsGrouping = false
        update.supportsUngrouping = false
        configureAudioSession()
        provider.reportNewIncomingCall(with: UUID(uuidString: id) ?? UUID(), update: update) { _ in
            DispatchQueue.main.async { completion() }
        }
    }

    // MARK: - CXProviderDelegate

    private func payload(for callUUID: UUID) -> [String: Any]? {
        calls[callUUID.uuidString.lowercased()]
    }

    func provider(_ provider: CXProvider, perform action: CXAnswerCallAction) {
        let payload = payload(for: action.callUUID)
        if let payload {
            storePendingAcceptedCall(payload)
            PluginHost.emit("solian", "callAccepted", payload)
        }
        configureAudioSession()
        action.fulfill()
    }

    func provider(_ provider: CXProvider, perform action: CXEndCallAction) {
        let payload = payload(for: action.callUUID)
        let roomId = payload?["room_id"] as? String
        calls.removeValue(forKey: action.callUUID.uuidString.lowercased())
        PluginHost.emit("solian", "callEnded", ["room_id": roomId ?? "", "id": action.callUUID.uuidString.lowercased()])
        action.fulfill()
    }

    func provider(_ provider: CXProvider, perform action: CXSetHeldCallAction) {
        action.fulfill()
    }

    func provider(_ provider: CXProvider, perform action: CXSetMutedCallAction) {
        action.fulfill()
    }

    func provider(_ provider: CXProvider, perform action: CXStartCallAction) {
        action.fulfill()
    }

    func provider(_ provider: CXProvider, didActivate audioSession: AVAudioSession) {
        configureAudioSession()
        PluginHost.emit("solian", "audioSessionActive", ["active": true])
    }

    func provider(_ provider: CXProvider, didDeactivate audioSession: AVAudioSession) {
        PluginHost.emit("solian", "audioSessionActive", ["active": false])
    }

    func providerDidReset(_ provider: CXProvider) {
        calls.removeAll()
    }
}
