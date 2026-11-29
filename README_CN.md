# Solian (Solar Network)

<p align="center">
  <img src="assets/icons/icon.webp" width="120" alt="Solian Logo">
</p>

<p align="center">
  <b>一个宁静的社交网络</b>
</p>

<p align="center">
  <a href="LICENSE.txt"><img src="https://img.shields.io/github/license/Solsynth/HyperNet.Surface" alt="License"></a>
  <a href="https://github.com/Solsynth/HyperNet.Surface/releases"><img src="https://img.shields.io/github/v/release/Solsynth/HyperNet.Surface?include_prereleases" alt="Latest Release"></a>
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文
</p>

---

Solian（又名 Solar Network）是一个跨平台社交网络，旨在为你提供自由表达与交流的宁静空间。我们并不打算取代任何主流平台，只是希望为你带来另一个和谐、可定制的社区选择。

Solian 支持 iOS、macOS、Android、Windows、Linux 与 Web，将可定制的主页仪表盘、实时通讯、兴趣社区与富文本创作体验融为一体。

<p align="center">
  <img src="docs/images/home-dashboard.png" width="760" alt="Solian 主页仪表盘">
</p>

---

## 目录

- [功能特性](#功能特性)
- [开始使用](#开始使用)
- [生态系统](#生态系统)
- [技术栈](#技术栈)
- [参与贡献](#参与贡献)
- [许可协议](#许可协议)

---

## 功能特性

### 可定制仪表盘与日常生活

- **模块化主页小组件**：自由定制你的仪表盘，包含实时时钟与节日倒计时、天气预报、今日签影、每日诗词、在线好友、最近聊天、最新通知以及精选动态
- **签到、日历与待办**：分享位置与当前状态，在活动日历中与社区共同规划日程，管理个人任务与重要纪念日

### 内容创作与社区

- **时间线与多元内容**：按时间顺序浏览动态，支持短帖、长文、博客与帖子链（线程），内置基于 Markdown 扩展语法的富文本编辑器
- **领域与工作区**：加入基于共同兴趣的社区（领域 / Realms），并在共享工作区中协作
- **社交与进度记录**：管理好友、屏蔽与静音列表、自定义贴纸、个人主页面板以及成就与进度（Progressions）
- **联邦宇宙（测试版）**：实验性支持 ActivityPub，与其他联邦实例互动

### 即时通讯与隐私保护

- **实时聊天**：支持单聊与群聊，包含语音消息、表情回应、已读回执以及 LiveKit / WebRTC 音视频通话
- **端到端加密**：基于 OpenMLS 实现的 MLS 端到端加密消息
- **中继路由（Relay Route）**：可在 **设置 → 连接 → 中继路由** 中选择就近的 L4 中继节点，支持内置 TLS 延迟探测与 **自动选择（最快）**，在提升连接质量的同时保持 TLS 与端到端加密完整不变

### 安全、文件与扩展性

- **现代认证方式**：支持 WebAuthn 通行密钥（Passkeys）免密登录与 OAuth 第三方认证
- **云盘、钱包与工单**：内置文件管理、积分钱包（兑换、订单与账单）以及客服工单追踪
- **社区插件**：通过社区编写的插件扩展应用功能

---

## 开始使用

### 普通用户

1. **下载应用**
   - 前往 [Solar Network 产品页](https://solsynth.dev/products/solar-network) 或 [GitHub Releases](https://github.com/Solsynth/HyperNet.Surface/releases) 下载适合你平台的最新版本。
   - **滚动更新：** Solian 采用滚动发布模式且不做 API 版本控制，请保持应用更新以获得最佳体验。
2. **创建账号**
   - 在 Solar Network 上注册账号，验证邮箱地址后即可开始探索！

需要帮助？请查阅 [中文文档](https://kb.solsynth.dev/zh/solar-network)（[English Docs](https://kb.solsynth.dev)）。

### 从源码构建

#### 前置要求

- 已安装 [Flutter SDK](https://flutter.dev)（`3.47.9`，Dart SDK `>3.10.0`）
- **macOS**：保持 Rust `stable` 工具链为最新（`rustup update stable`，>= 1.98），以确保 Xcode 归档在 `MACOSX_DEPLOYMENT_TARGET` 13.5 下正常编译
- **Linux**：安装系统构建与多媒体依赖：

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

#### 运行与构建

```bash
# 拉取共享软件包子模块（仅首次检出需要）
git submodule update --init socommon

# 安装依赖
flutter pub get

# 生成路由、Riverpod 状态与数据模型代码
dart run build_runner build

# 以调试模式运行
flutter run

# 构建发布版本
flutter build <platform>

# 构建 Web 版本（推荐使用 WebAssembly）
flutter build web --wasm
```

更多构建选项请查看 [Flutter 官方文档](https://docs.flutter.dev)。

---

## 生态系统

- **[Solsynth/LightHouse](https://github.com/Solsynth/LightHouse)** — 驱动 Solar Network 的后端服务
- **[Solsynth/GroovyBox](https://github.com/Solsynth/GroovyBox)** — 与 Solar Network 深度集成的跨平台音乐播放器
- **[Solsynth/SolWatt](https://github.com/Solsynth/SolWatt)** — Solar Network 工作区
- **[Solsynth/MaidKit](https://github.com/Solsynth/MaidKit)** — 开发者工具套件（SolWatt 的组成部分）
- **共享软件包**：位于 [`socommon`](https://src.solsynth.dev/SoSYS/Socommon) 仓库（作为 `socommon` 子模块检出），包含 [`solar_network_sdk`](./socommon/packages/solar_network_sdk) 与 [`solar_network_foundation`](./socommon/packages/solar_network_foundation)
- **开发者资源**：[开发文档](https://kb.solsynth.dev) · [API 文档](https://api.solsynth.dev)

---

## 技术栈

| 层级 | 技术 |
|------|------|
| **框架** | Flutter + Material 3 |
| **状态管理** | Riverpod + flutter_hooks |
| **路由** | auto_route |
| **数据库** | Drift (SQLite) |
| **加密** | OpenMLS |
| **实时通信与媒体** | WebSockets, LiveKit, WebRTC, media_kit |
| **后端** | .NET + PostgreSQL（[LightHouse](https://github.com/Solsynth/LightHouse)） |
| **协议** | REST API, WebSockets, ActivityPub (测试版) |
| **更新** | solsynth_express |
| **字体** | Nunito |

---

## 参与贡献

我们欢迎各种形式的贡献！参与前请阅读我们的[行为准则](./CODE_OF_CONDUCT.md)。

- [报告 Bug](https://github.com/Solsynth/HyperNet.Surface/issues)
- [建议新功能](https://github.com/Solsynth/HyperNet.Surface/discussions)

---

## 许可协议

本项目采用 GNU Affero 通用公共许可证 v3.0（AGPL-3.0）授权。

如果您部署 LightHouse 实例、分支 Island 项目，或重新分发本软件的修改版本，则必须遵守 AGPL-3.0 许可条款，包括：

- 包含原始许可协议的副本
- 保留现有的版权声明和署名
- 明确说明您所做的任何修改
- 向通过网络与服务交互的用户提供相应的源代码

在适用情况下，必须保留归属于 LittleSheep、Solsynth 以及本仓库贡献者的原始作者身份和版权归属。

请注意，AGPL-3.0 许可仅适用于软件源代码。某些资产、徽标、图标、品牌材料和商标可能单独授权，并不自动受相同条款约束。

第三方部署、分支及衍生服务不得冒充或自称是 Solsynth 运营的官方 Solar Network 服务。未经 Solsynth 事先许可，不得将“Solar Network”、“Solian”名称、相关徽标及相关品牌标识用于推广、宣传或标识第三方部署。出于描述或兼容性目的，允许提及底层的 LightHouse 软件或 Island 项目。

同时，如果你的分支项目的目的是第三方 Solar Network 客户端，请阅读并同意 [Solar Network 开发者协议](https://solsynth.dev/zh/legal/solar-network-dev/)。

参见：

- [LICENSE.txt](./LICENSE.txt)
- [assets/icons/LICENSE.md](./assets/icons/LICENSE.md)（如适用）

---

<p align="center">
  由 Solar Network Team 用 ❤️ 打造
</p>
