//
//  InAppWebView.swift
//  Solian Watch App
//
//  Presents a web page on watchOS using `ASWebAuthenticationSession`.
//  Shared singleton avoids per-bubble allocations in MarkdownText / ChatStickerContent.
//

import SwiftUI
import Observation
import AuthenticationServices

@MainActor
@Observable
final class InAppWebPresenter: NSObject {
    static let shared = InAppWebPresenter()

    private(set) var isPresenting = false

    @ObservationIgnored
    private var session: ASWebAuthenticationSession?

    @ObservationIgnored
    private var generation = 0

    @discardableResult
    func present(url: URL, ephemeral: Bool = true) -> Bool {
        let http = url.scheme == "http" || url.scheme == "https"
        guard http else { return false }

        cancel()
        generation += 1
        let gen = generation
        let session = ASWebAuthenticationSession(
            url: url,
            callbackURLScheme: "solian",
            completionHandler: { [weak self] _, error in
                Task { @MainActor in
                    guard let self, self.generation == gen else { return }
                    self.isPresenting = false
                    self.session = nil
                    if let error {
                        print("[watchOS] Web session ended: \(error.localizedDescription)")
                    }
                }
            }
        )
        session.prefersEphemeralWebBrowserSession = ephemeral
        self.session = session
        let ok = session.start()
        isPresenting = ok
        return ok
    }

    func cancel() {
        guard let session else { return }
        self.session = nil
        isPresenting = false
        generation += 1
        session.cancel()
    }
}
