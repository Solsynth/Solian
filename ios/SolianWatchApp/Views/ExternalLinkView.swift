//
//  ExternalLinkView.swift
//  Solian Watch App
//
//  Unified external link card: opens in-app via InAppWebPresenter.shared or
//  hands off to the paired iPhone via WatchPhoneHandoffButton.
//

import SwiftUI

struct ExternalLinkView: View {
    let urlString: String

    private var parsedURL: URL? {
        URL(string: urlString)
    }

    private var displayHost: String {
        parsedURL?.host ?? urlString
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: "link")
                    .font(.caption2)
                    .foregroundStyle(.tint)
                Text(displayHost)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            HStack(spacing: 6) {
                if let url = parsedURL {
                    Button {
                        Haptics.click()
                        InAppWebPresenter.shared.present(url: url)
                    } label: {
                        Label(L10n.linkOpenHere, systemImage: "safari")
                            .font(.caption2)
                            .lineLimit(1)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.mini)
                }

                WatchPhoneHandoffButton(urlString: urlString)
                    .buttonStyle(.bordered)
                    .controlSize(.mini)
            }
        }
        .watchCardStyle(cornerRadius: WatchTheme.compactCardCornerRadius)
    }
}
