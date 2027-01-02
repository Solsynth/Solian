// Phone side of Solian's WatchConnectivity bridge, ported from
// Solian/ios/Solian/AppDelegate.swift (WatchConnectivityService). It shares
// the signed-in session with the watch, opens Solian links handed over by the
// watch and approves watch OAuth device codes with the phone session.

import Foundation
import UIKit
import WatchConnectivity

final class SolianWatchConnectivityService: NSObject, WCSessionDelegate {
    private let session: WCSession = .default

    func start() {
        session.delegate = self
        session.activate()
    }

    func sendContext() {
        guard session.activationState == .activated else { return }
        Task {
            let token = await UserDefaults.shared.getValidFlutterToken()
            let server = UserDefaults.shared.getServerUrl()
            var data: [String: Any] = ["serverUrl": server]
            if let token, !token.isEmpty {
                data["token"] = token
            }
            do {
                try session.updateApplicationContext(data)
            } catch {
                // Best effort: the watch also asks for data on demand.
            }
        }
    }

    func session(_ session: WCSession, activationDidCompleteWith activationState: WCSessionActivationState, error: Error?) {
        if error == nil, activationState == .activated {
            sendContext()
        }
    }

    func sessionDidBecomeInactive(_ session: WCSession) {}

    func sessionDidDeactivate(_ session: WCSession) {
        session.activate()
    }

    func session(_ session: WCSession, didReceiveMessage message: [String: Any], replyHandler: @escaping ([String: Any]) -> Void) {
        if let request = message["request"] as? String, request == "data" {
            Task {
                let token = await UserDefaults.shared.getValidFlutterToken()
                let server = UserDefaults.shared.getServerUrl()
                var data: [String: Any] = ["serverUrl": server]
                if let token, !token.isEmpty {
                    data["token"] = token
                }
                replyHandler(data)
            }
            return
        }

        if let request = message["request"] as? String, request == "openUrl",
           let urlString = message["url"] as? String {
            let resolved = Self.resolveWatchActionUri(urlString)
            if let resolved, Self.isSolianURL(resolved) {
                let raw = resolved.absoluteString
                if UIApplication.shared.applicationState == .active {
                    PluginHost.emit("solian", "deepLink", ["url": raw])
                } else {
                    SolianShared.queuePendingDeepLink(raw)
                }
                replyHandler(["opened": true])
                return
            }
            if let url = URL(string: urlString) {
                DispatchQueue.main.async {
                    UIApplication.shared.open(url, options: [:], completionHandler: nil)
                }
                replyHandler(["opened": true])
                return
            }
            replyHandler(["opened": false])
            return
        }

        if let request = message["request"] as? String, request == "deviceAuth",
           let verificationUri = message["verification_uri"] as? String,
           let userCode = message["user_code"] as? String {
            Task {
                let server = UserDefaults.shared.getServerUrl()
                let approved = (try? await Self.approveDeviceCode(
                    serverUrl: server,
                    userCode: userCode,
                    verificationUri: verificationUri
                )) ?? false
                replyHandler(["approved": approved])
            }
            return
        }

        replyHandler([:])
    }

    static func isSolianURL(_ url: URL) -> Bool {
        if url.scheme?.lowercased() == SolianShared.urlScheme { return true }
        let scheme = url.scheme?.lowercased() ?? ""
        return (scheme == "http" || scheme == "https") && url.host?.lowercased() == "solian.app"
    }

    static func resolveWatchActionUri(_ rawValue: String) -> URL? {
        let value = rawValue.trimmingCharacters(in: .whitespacesAndNewlines)
        if value.isEmpty { return nil }
        if value.hasPrefix("/") {
            return URL(string: "https://solian.app\(value)")
        }
        if value.lowercased().hasPrefix("solian://") {
            let authority = String(value.dropFirst("solian://".count))
            return URL(string: "https://solian.app/\(authority)")
        }
        if value.lowercased().hasPrefix("https://") || value.lowercased().hasPrefix("http://") {
            return URL(string: value)
        }
        return nil
    }

    static func approveDeviceCode(serverUrl: String, userCode: String, verificationUri: String) async throws -> Bool {
        let token = await UserDefaults.shared.getValidFlutterToken()
        if let token, !token.isEmpty,
           let encodedCode = userCode.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed),
           let url = URL(string: serverUrl)?.appendingPathComponent("/stargate/auth/open/device/code/\(encodedCode)/approve") {
            var request = URLRequest(url: url)
            request.httpMethod = "POST"
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            request.setValue("application/json", forHTTPHeaderField: "Accept")
            if let (_, response) = try? await URLSession.shared.data(for: request),
               let http = response as? HTTPURLResponse,
               (200...299).contains(http.statusCode) {
                return true
            }
        }
        await MainActor.run {
            if let url = URL(string: verificationUri) {
                UIApplication.shared.open(url, options: [:], completionHandler: nil)
            }
        }
        return false
    }
}
