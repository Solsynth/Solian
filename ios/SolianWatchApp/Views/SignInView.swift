//
//  SignInView.swift
//  Solian Watch App
//
//  Standalone OAuth 2.0 device-authorization onboarding with native watchOS
//  containerBackground, iPhone automatic approval handoff, in-watch web sheet,
//  and responsive QR code fallback.
//

import SwiftUI

struct SignInView: View {
    @State private var phase: Phase = .welcome
    @State private var serverUrl = ""
    @State private var device: StandaloneAuthService.DeviceCode?
    @State private var statusText = ""
    @State private var isBusy = false
    @State private var errorText: String?
    @State private var showingApprovalQr = false
    @State private var pollTask: Task<Void, Never>?

    private let auth = StandaloneAuthService.shared
    private let webPresenter = InAppWebPresenter.shared
    private let defaultServerUrl = "https://api.solian.app"

    enum Phase {
        case welcome
        case starting
        case awaitingApproval
        case signingIn
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .center, spacing: 12) {
                    switch phase {
                    case .welcome:
                        welcomeView
                    case .starting, .signingIn:
                        WatchLoadingView(
                            message: phase == .signingIn ? L10n.signInSigningIn : L10n.signInStarting
                        )
                        .padding(.vertical, 24)
                    case .awaitingApproval:
                        approvalView
                    }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 6)
                .id(Self.phaseTopID)
            }
            .onChange(of: phase) { _, newPhase in
                proxy.scrollTo(Self.phaseTopID, anchor: .top)
                if newPhase != .awaitingApproval {
                    showingApprovalQr = false
                }
            }
            .onChange(of: webPresenter.isPresenting) { _, presenting in
                if !presenting, phase == .awaitingApproval, statusText == L10n.signInApproveInBrowser {
                    statusText = ""
                }
            }
        }
        .navigationTitle(phase == .awaitingApproval ? L10n.signInApprovePrompt : L10n.signInTitle)
        .navigationBarTitleDisplayMode(.inline)
        .watchContainerBackground(WatchTheme.PanelTint.signIn, allowWallpaper: false)
        .sheet(isPresented: $showingApprovalQr) {
            if let device {
                DeviceApprovalQrView(device: device)
            }
        }
        .onAppear {
            resolveServerUrl()
            PhoneHandoffService.shared.activateIfSupported()
        }
        .onDisappear {
            pollTask?.cancel()
            pollTask = nil
            webPresenter.cancel()
        }
    }

    private static let phaseTopID = "signin.phase.top"

    // MARK: - Welcome

    private var welcomeView: some View {
        VStack(spacing: 10) {
            Image("Logo")
                .resizable()
                .scaledToFit()
                .frame(width: 48, height: 48)
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                .shadow(color: WatchTheme.PanelTint.signIn.opacity(0.35), radius: 8)
                .padding(.top, 4)

            Text(L10n.signInWelcomeTitle)
                .font(.title3.bold())
                .multilineTextAlignment(.center)

            Text(L10n.signInWelcomeSubtitle)
                .font(.caption2)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)

            if !serverUrl.isEmpty {
                Text(serverUrl.replacingOccurrences(of: "https://", with: ""))
                    .font(.system(.caption2, design: .monospaced))
                    .foregroundStyle(.tertiary)
                    .lineLimit(1)
            }

            if let errorText {
                Text(errorText)
                    .font(.caption2)
                    .foregroundStyle(.red)
                    .multilineTextAlignment(.center)
            }

            Button {
                Haptics.click()
                Task { await beginFlow() }
            } label: {
                Text(L10n.signInGetStarted)
                    .font(.headline)
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .disabled(isBusy)
            .padding(.top, 2)
        }
    }

    // MARK: - Approval

    private var approvalView: some View {
        VStack(spacing: 10) {
            if let device {
                VStack(spacing: 4) {
                    Text(device.userCode)
                        .font(.system(.title3, design: .monospaced).bold())
                        .tracking(1.5)
                        .multilineTextAlignment(.center)
                        .accessibilityLabel(L10n.signInUserCode(device.userCode))

                    if !statusText.isEmpty {
                        Text(statusText)
                            .font(.caption2)
                            .foregroundStyle(.secondary)
                            .multilineTextAlignment(.center)
                    }
                }
                .frame(maxWidth: .infinity)
                .watchCardStyle()

                if let urlStr = device.verificationUriComplete ?? Optional(device.verificationUri),
                   let url = URL(string: urlStr) {
                    Button {
                        Haptics.click()
                        if webPresenter.present(url: url, ephemeral: false) {
                            statusText = L10n.signInApproveInBrowser
                        }
                    } label: {
                        Label(L10n.signInApproveHere, systemImage: "safari.fill")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                }

                Button {
                    Haptics.click()
                    showingApprovalQr = true
                } label: {
                    Label(L10n.signInQrRow, systemImage: "qrcode")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
            }

            Button(role: .cancel) {
                Haptics.click()
                cancelFlow()
            } label: {
                Text(L10n.signInCancel)
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderless)
            .foregroundStyle(.secondary)
        }
    }

    // MARK: - Flow Logic

    private func resolveServerUrl() {
        let shared = UserDefaults(suiteName: "group.solsynth.solian.next")
        let candidate = shared?.string(forKey: "flutter.app_server_url")?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if let candidate, !candidate.isEmpty {
            serverUrl = candidate
        } else {
            serverUrl = defaultServerUrl
        }
    }

    private func beginFlow() async {
        guard !isBusy else { return }
        isBusy = true
        errorText = nil
        statusText = ""
        phase = .starting

        let targetServer = serverUrl.isEmpty ? defaultServerUrl : serverUrl
        do {
            let code = try await auth.startDeviceFlow(serverUrl: targetServer)
            self.device = code
            self.phase = .awaitingApproval
            self.isBusy = false

            // Ask the paired iPhone to approve automatically if reachable.
            let verifyUri = code.verificationUriComplete ?? code.verificationUri
            Task {
                if let approved = await PhoneHandoffService.shared.requestDeviceApproval(
                    verificationUri: verifyUri,
                    userCode: code.userCode
                ) {
                    statusText = approved ? L10n.signInApprovedOnPhone : L10n.signInApproveOnPhone
                }
            }

            startPolling(code: code, serverUrl: targetServer)
        } catch {
            self.isBusy = false
            self.errorText = error.localizedDescription
            self.phase = .welcome
            Haptics.failure()
        }
    }

    private func startPolling(code: StandaloneAuthService.DeviceCode, serverUrl: String) {
        pollTask?.cancel()
        pollTask = Task {
            do {
                _ = try await auth.pollForToken(
                    deviceCode: code.deviceCode,
                    interval: code.interval,
                    serverUrl: serverUrl
                )
                guard !Task.isCancelled else { return }
                webPresenter.cancel()
                phase = .signingIn
                Haptics.success()
                await AppState.shared.finishStandaloneSignIn(auth: auth, serverUrl: serverUrl)
            } catch is CancellationError {
                return
            } catch {
                guard !Task.isCancelled else { return }
                errorText = L10n.signInTimedOut
                phase = .welcome
                Haptics.failure()
            }
        }
    }

    private func cancelFlow() {
        pollTask?.cancel()
        pollTask = nil
        webPresenter.cancel()
        device = nil
        statusText = ""
        errorText = nil
        phase = .welcome
    }
}
