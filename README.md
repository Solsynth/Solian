# Solian (Solar Network)

<p align="center">
  <img src="assets/icons/icon.webp" width="120" alt="Solian Logo">
</p>

<p align="center">
  <b>A peaceful social network</b>
</p>

<p align="center">
  <a href="LICENSE.txt"><img src="https://img.shields.io/github/license/Solsynth/HyperNet.Surface" alt="License"></a>
  <a href="https://github.com/Solsynth/HyperNet.Surface/releases"><img src="https://img.shields.io/github/v/release/Solsynth/HyperNet.Surface?include_prereleases" alt="Latest Release"></a>
</p>

<p align="center">
  English · <a href="README_CN.md">简体中文</a>
</p>

---

Solian (also known as Solar Network) is a cross-platform social network designed to help you express yourself freely and connect with others in a calm, customizable space. We're not aiming to replace any major platform—just offering another peaceful community for you to be part of.

Available on iOS, macOS, Android, Windows, Linux, and Web, Solian brings together a modular home dashboard, real-time messaging, interest-based communities, and rich publishing tools in one unified app.

<p align="center">
  <img src="docs/images/home-dashboard.png" width="760" alt="Solian Home Dashboard">
</p>

---

## Table of Contents

- [Features](#features)
- [Getting Started](#getting-started)
- [Ecosystem](#ecosystem)
- [Tech Stack](#tech-stack)
- [Contributing](#contributing)
- [Licensing](#licensing)

---

## Features

### Customizable Dashboard & Daily Life

- **Modular Home Widgets**: Personalize your dashboard with a live clock and festival countdowns, weather forecasts, daily oracle, poetry, online friends, recent chats, notifications, and highlighted posts
- **Check-in, Calendar & Tasks**: Share locations and statuses, plan community events on a shared calendar, and keep track of personal tasks and special dates

### Publishing & Communities

- **Timeline & Rich Content**: Chronological feed supporting short posts, long-form articles, blogs, and post chaining (threads), authored in a Markdown-based rich text editor with extended syntax
- **Realms & Workspaces**: Join interest-based communities (Realms) and collaborate in shared Workspaces
- **Social & Progressions**: Manage friends, mute/block lists, custom stickers, profile boards, and Progression milestones
- **Fediverse (Beta)**: Experimental ActivityPub support for interacting with other federated instances

### Messaging & Privacy

- **Instant Messaging**: Real-time 1-on-1 and group chats with voice messages, emoji reactions, read receipts, and LiveKit/WebRTC calls
- **End-to-End Encryption**: MLS-encrypted messaging powered by OpenMLS
- **Relay Route**: Route traffic through nearby L4 relay nodes (**Settings → Connection → Relay Route**) with built-in TLS latency probing and **Auto (fastest)** selection, keeping TLS and end-to-end encryption intact

### Security, Files & Extensibility

- **Modern Authentication**: Passwordless sign-in with WebAuthn passkeys and OAuth integration
- **Drive, Wallet & Tickets**: Built-in file management, credits and wallet with billing and orders, and support tickets
- **Community Plugins**: Extend Solian with community-built plugins

---

## Getting Started

### For Users

1. **Download the App**
   - Visit the [Solar Network product page](https://solsynth.dev/products/solar-network) or [GitHub Releases](https://github.com/Solsynth/HyperNet.Surface/releases) to download the latest version for your platform.
   - **Rolling updates:** Solian uses rolling releases without API versioning, so keep the app up to date for the best experience.
2. **Create an Account**
   - Sign up on Solar Network, verify your email address, and start exploring!

Need help? Check out the [Documentation](https://kb.solsynth.dev) ([中文文档](https://kb.solsynth.dev/zh/solar-network)).

### Building from Source

#### Prerequisites

- [Flutter SDK](https://flutter.dev) (`3.47.9`, Dart SDK `>3.10.0`)
- **macOS**: Keep the Rust `stable` toolchain current (`rustup update stable`, >= 1.98) so Xcode archiving succeeds with `MACOSX_DEPLOYMENT_TARGET` 13.5
- **Linux**: Install system build and media dependencies:

```bash
sudo apt-get update -y
sudo apt-get install -y \
  ninja-build \
  libgtk-3-dev \
  libcurl4-openssl-dev \
  libsecret-1-dev \
  libmpv-dev \
  mpv \
  libayatana-appindicator3-dev \
  keybinder-3.0 \
  libnotify-dev \
  libgstreamer1.0-dev \
  libgstreamer-plugins-base1.0-dev \
  gstreamer-1.0
```

#### Run & Build

```bash
# Fetch the shared packages submodule (first checkout only)
git submodule update --init socommon

# Install dependencies
flutter pub get

# Generate routes, Riverpod providers, and models
dart run build_runner build

# Run in debug mode
flutter run

# Build release version
flutter build <platform>

# For web, use WebAssembly
flutter build web --wasm
```

See the [Flutter documentation](https://docs.flutter.dev) for more build options.

---

## Ecosystem

- **[Solsynth/LightHouse](https://github.com/Solsynth/LightHouse)** — The backend powering Solar Network
- **[Solsynth/GroovyBox](https://github.com/Solsynth/GroovyBox)** — Cross-platform music player with deep Solar Network integration
- **[Solsynth/SolWatt](https://github.com/Solsynth/SolWatt)** — The Solar Network workspace
- **[Solsynth/MaidKit](https://github.com/Solsynth/MaidKit)** — Developer toolkit (part of SolWatt)
- **Shared Packages**: Live in the [`socommon`](https://src.solsynth.dev/SoSYS/Socommon) repository (checked out as the `socommon` submodule), including [`solar_network_sdk`](./socommon/packages/solar_network_sdk) and [`solar_network_foundation`](./socommon/packages/solar_network_foundation)
- **Developer Resources**: [Documentation](https://kb.solsynth.dev) · [API Reference](https://api.solsynth.dev)

---

## Tech Stack

| Layer | Technology |
|-------|------------|
| **Framework** | Flutter + Material 3 |
| **State** | Riverpod + flutter_hooks |
| **Navigation** | auto_route |
| **Database** | Drift (SQLite) |
| **Encryption** | OpenMLS |
| **Realtime & Media** | WebSockets, LiveKit, WebRTC, media_kit |
| **Backend** | .NET + PostgreSQL ([LightHouse](https://github.com/Solsynth/LightHouse)) |
| **Protocols** | REST API, WebSockets, ActivityPub (Beta) |
| **Updates** | solsynth_express |
| **Fonts** | Nunito |

---

## Contributing

We welcome contributions! Please read our [Code of Conduct](./CODE_OF_CONDUCT.md) before participating.

- [Report bugs](https://github.com/Solsynth/HyperNet.Surface/issues)
- [Suggest features](https://github.com/Solsynth/HyperNet.Surface/discussions)

---

## Licensing

This project is licensed under the GNU Affero General Public License v3.0 (AGPL-3.0).

If you deploy an instance of LightHouse, fork the Island project, or redistribute modified versions of this software, you must comply with the AGPL-3.0 license terms, including:

- Including a copy of the original license
- Preserving existing copyright notices and attribution
- Clearly stating any modifications you made
- Providing corresponding source code to users interacting with the service over a network

Original authorship and copyright attribution to LittleSheep, Solsynth, and this repository's contributors must be retained where applicable.

Please note that the AGPL-3.0 license applies to the software source code only. Certain assets, logos, icons, branding materials, and trademarks may be licensed separately and are not automatically covered under the same terms.

Third-party deployments, forks, and derivative services must not impersonate or present themselves as the official Solar Network service operated by Solsynth. The names "Solar Network", "Solian", related logos, and associated branding may not be used to market, advertise, or identify third-party deployments without prior permission from Solsynth. References to the underlying LightHouse software or the Island project for descriptive or compatibility purposes are permitted.

If your fork is a third-party client of Solar Network, please also read and agree to the [Solar Network Developer Agreement](https://solsynth.dev/en/legal/solar-network-dev/).

See:

- [LICENSE.txt](./LICENSE.txt)
- [assets/icons/LICENSE.md](./assets/icons/LICENSE.md) (if applicable)

---

<p align="center">
  Made with ❤️ by the Solar Network Team
</p>
