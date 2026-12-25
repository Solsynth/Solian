# AGENTS.md

Solian (Solar Network) is a cross-platform Flutter client for the Solar Network
backend. It targets iOS, macOS, Android, Windows, Linux, and Web from one
codebase. This file records the commands, architecture, and implicit rules that
are not obvious from a single file.

## Toolchain

- Flutter **3.50.4**, Dart SDK `>3.10.0` (pinned in `.mise.toml`).
- `socommon/` is a git submodule containing the shared Solsynth packages
  (`solar_network_sdk`, `solar_network_foundation`, `island_editor`,
  `island_ui_foundation`, `island_plugin_foundation`, `solsynth_express`,
  `island_desktop_presence`). It has its own repository; do not expect changes
  there to be committed with this one.
- `linux/third_party/quickjs_c_bridge` is a separate submodule used by the
  Linux plugin build.

## Commands

```bash
# First checkout only
git submodule update --init --recursive

flutter pub get

# Routes, Riverpod providers, freezed/json models, Drift code
dart run build_runner build

# CI's exact analysis gate (PR workflow)
flutter analyze lib

# Whole test suite
flutter test

# One area
flutter test test/chat

# Update golden images after intentional UI changes
flutter test --update-goldens

# Formatting (Dart formatter; there is no custom format config)
dart format lib test

flutter run
flutter build macos        # or windows / linux / android / ios
flutter build web --wasm
```

Release CI (`.github/workflows/build.yml`) builds Windows, Linux, Android, and
uploads to Solsynth Express. It passes `--dart-define=DISTRIBUTION_API_BASE_URL`
and `--dart-define=DISTRIBUTION_PRODUCT_ID`. The Windows job also produces the
Inno Setup installer and a Microsoft Store MSIX (`msix_config` in
`pubspec.yaml`, store mode, unsigned for Partner Center). Both take their
version from `pubspec.yaml`: `setup.iss` reads it at preprocess time, and the
MSIX step publishes `<major>.<minor>.<build>.0` — the Store forbids a non-zero
revision in the app manifest and rejects a package whose full name matches an
earlier submission, so the build number goes into the third component (tag
`4.2.1+329` -> `4.2.329.0`). That makes every build-number bump a unique Store
version without a manual patch bump; a manual run can override it with the
`msstore_version` input. A separate `publish-msstore` job uploads that
MSIX to Partner Center on tag pushes (or on a manual run with
`msstore: draft`/`publish`); all five `MSSTORE_*` values are repository secrets
and a missing one fails the job with a named error rather than skipping it.
The web deploy script uses
`flutter build web --base-href=/ --release` and Cloudflare Pages.

## Code generation

Generated files are committed and must be regenerated after adding or changing
annotated code:

- `lib/route.gr.dart` from `@RoutePage()` / `@AutoRouterConfig`.
- `*.g.dart` from `riverpod_generator`, `json_serializable`, and Drift.
- `*.freezed.dart` from `freezed`.

`build.yaml` sets `json_serializable` to `explicit_to_json: true` and
`field_rename: snake`, so JSON keys are snake_case. Do not hand-edit generated
files; edit the source and rerun build_runner.

## Layout

`lib/` is feature-first. Each feature normally has:

```
lib/<feature>/
  pods/       Riverpod providers and notifiers
  screens/    routed pages (`@RoutePage`)
  widgets/    feature UI
  models/     freezed/json models
  services/   feature-specific services
  data/       feature persistence when needed
```

Cross-cutting modules:

- `lib/core/` — app bootstrap, network, database facade, theme, lifecycle,
  platform-split services, shared windows, and widgets/content primitives.
- `lib/shared/` — reusable widgets, hooks, and services shared by features.
- `lib/data/` — `AppDatabase` facade and Drift implementation, message models,
  snapshot encoding. Widgets should not query Drift directly; go through
  `AppDatabase` methods via `ref.read(databaseProvider)`.
- `lib/e2ee/` — OpenMLS engine, client, group manager, identity, pending queue.
- `lib/plugins/` — host integration for the JavaScript plugin runtime. The
  foundation lives in `socommon/packages/island_plugin_foundation`; see
  `docs/PLUGIN_SYSTEM.md`.
- `docs/` — architecture notes for activity, plugins, App Store signing,
  memory benchmarks, and migration work.

Entry point is `lib/main.dart`. Navigation is `lib/route.dart` (`AppRouter`,
auto_route `RootStackRouter`).

## State and data flow

- Riverpod 3 + `flutter_hooks`; screens are mostly `HookConsumerWidget`.
- Providers are a mix of code-generated (`@riverpod` / `@Riverpod`) and manual
  `NotifierProvider` / `AsyncNotifierProvider`. Both styles are in active use.
- `main.dart` creates one `ProviderContainer` with overrides for
  `sharedPreferencesProvider`, `driveHostOverrides()`, and
  `authHostOverrides()`, then wraps the app in `UncontrolledProviderScope`.
  Secondary native windows share this same container and isolate.
- `sharedPreferencesProvider` throws `UnimplementedError` until overridden.
  Tests must provide it, e.g. `SharedPreferences.setMockInitialValues({})`
  followed by an override, or `sharedPreferencesProvider.overrideWithValue`.
- Prefer `ref.watch(provider.select(...))` for narrow rebuilds; many chat and
  list widgets rely on this.
- Local storage is a Drift-backed `AppDatabase` facade. Native persists through
  Drift; web keeps an in-memory implementation. Persistence is debounced, and
  the chat store keeps only the most recently accessed rooms in memory. Remote
  sync is the source of truth for non-secret data.
- `sharedPreferencesProvider` also stores user settings and sync cursors
  (`chat_messages_sync_cursor_ms`, `chat_rooms_sync_cursor_ms`, relay route,
  window geometry, etc.).
- Realtime data arrives on `websocketProvider` (SDK `SolarWebSocketService`).
  `ChatGlobalSyncNotifier` owns the global message listener and dedupes
  at-least-once redelivery against the local store. Cross-feature notifications
  go through `eventBus` in `lib/core/services/event_bus.dart`.

## UI conventions

- Import `package:material_ui/material_ui.dart`, **not**
  `package:flutter/material.dart`. `material_ui` is the app's Material layer.
  A few files bridge to legacy Material (see `lib/chat/widgets/call_window.dart`
  or `lib/main.dart`): use `legacy_material`, `MaterialUiCompatibilityBridge`,
  and the two localization delegates only when necessary.
- Icons are Material Symbols via `package:material_symbols_icons/...` and the
  `Symbols.*` constants.
- Use the design tokens in `lib/core/theme.dart` (`SolSpace`, `SolRadius`,
  `SolElevation`, `MediaChromeTokens`, etc.) rather than arbitrary spacing and
  radius values.
- Strings come from EasyLocalization: `assets/i18n/<locale>.json` with
  `en-US.json` as the fallback (there is no `en.json`). Use `.tr()`; add new
  keys to `en-US.json`. `.locmanrc` describes the translation file pattern.
- Some surfaces have parallel web/native implementations selected by
  conditional imports:
  `import 'x.native.dart' if (dart.library.js_interop) 'x.web.dart';` or a
  `_stub.dart` file. Keep `dart:io` out of files that compile for web.
- Platform checks are explicit (`kIsWeb`, `Platform.isMacOS`, ...). Many
  features are desktop-only or web-disabled; preserve those guards.
- Logging uses `package:logging` (`Logger.root.info/warning/severe`), not
  `print`.

## Navigation

- `lib/route.dart` defines `AppRouter` and the whole route tree; the generated
  `route.gr.dart` supplies `XxxRoute.page` and `XxxRoute(...)`.
- Add a page with `@RoutePage()` and run build_runner, then register it in
  `AppRouter.routes`.
- Standalone routes (settings, compose, detail pages) sit above the
  `TabsRoute` shell; tab routes are children of `TabsRoute`.
- `context.router` comes from auto_route. If code may run outside an
  `AutoRouter` (native content windows, tests), use
  `StackRouterScope.of(context)?.controller` and guard pushes.

## Multi-window desktop

- Native secondary windows use `multiview_desktop` (`mvd`). They are available
  only after `main.dart` calls `runMultiApp`; check
  `multiViewDesktopEnabled` for runtime availability and
  `isMultiViewDesktopSupported` for platform support.
- Always import `package:island/core/multiview/multiview.dart`, never
  `package:multiview_desktop/...` directly. The package links `dart:ffi`, so web
  builds resolve `lib/core/multiview/multiview_web.dart`, a no-op mirror of the
  API Solian uses. A new window API used from shared code must be mirrored there
  as well or `flutter build web` stops compiling.
- All windows share one Flutter engine, one isolate, and one provider
  container. Do not create a second `ProviderScope`.
- Open windows with `mvd.openWindow((context, id) => Widget, options: ...)`.
  Secondary content usually provides its own `EasyLocalization` + `MaterialApp`
  shell (see `lib/chat/widgets/call_window.dart`,
  `lib/shared/widgets/content/mini_player_window.dart`,
  `lib/chat/widgets/chat_window.dart`).
- Register window cleanup in `SolianWindowObserver`
  (`lib/core/desktop_window_observer.dart`) via `appWindowObservers`; add a
  `handleXxxWindowClosed(viewId)` next to the existing call/mini-player/chat
  handlers.
- Window-level code should degrade safely in widget tests where
  `multiViewDesktopEnabled` is false.
- Existing examples:
  - Chat: `createChatWindow(room)` in `lib/chat/widgets/chat_window.dart`
    focuses an existing window for the room or opens a new one using
    `ChatWindowRouter`. Double-clicking a `ChatRoomListTile` on desktop uses it.
  - Media: `openCloudFileLightboxWindow(...)` in
    `lib/core/widgets/content/cloud_file_lightbox_window.dart` opens the
    `CloudFileLightbox` gallery in its own window. The lightbox accepts
    `onClose` / `onOpenDetail` so window hosts can close the native window and
    route detail back to the main router.
- Chat focus is multi-window aware:
  - `currentSubscribedChatIdProvider` is the main list's single active
    highlight. Only the main window sets it.
  - `foregroundChatRoomIdsProvider` holds every visible chat screen across all
    windows and drives unread suppression. The main window's chat route tracking
    removes a room when it leaves the room route.
  - `focusedChatRoomIdsProvider` holds rooms in a focused native window and
    suppresses message SFX (`lib/chat/pods/chat_room.dart`).

## Networking and auth

- Use `apiClientProvider` (Dio) for REST or `solarNetworkClientProvider` for
  the typed SDK. Server URL is `serverUrlProvider`, default
  `https://api.solian.app`.
- Token refresh, expiry skew, relay routing, and IP override live in
  `lib/core/network.dart` and `lib/core/network/relay.dart`. Do not build a
  separate Dio client for app requests.
- WebSocket gateway URL is `$serverUrl/ws?namespace=dev.solsynth.solian`. Keep
  the namespace/product tenant (`kWebsocketNamespace`) intact so presence and
  pushes stay isolated from SolWatt.
- Auth bootstrap is in `lib/main.dart` and `authHostOverrides()`; shared
  browser sessions are adopted from a cookie before the app boots.
- Server compatibility is validated against `kRequiredServerCapabilities`
  (`lib/core/server_compatibility.dart`); new server features should degrade
  gracefully when a capability is missing.

## Testing

- Tests are feature-grouped under `test/`, mirroring `lib/`. There are 150+
  files.
- Widget tests usually build only the widget under test, override
  `sharedPreferencesProvider`, and pump a `MaterialApp` with a real `ThemeData`
  from `createAppTheme(...)`.
- Golden tests exist for message bubbles and the theme preview; update them
  intentionally with `--update-goldens`.
- CI runs `flutter analyze lib` on pull requests. A clean `flutter analyze lib`
  is the merge gate; analyzer warnings in pre-existing files are possible but
  do not add new ones.

## Gotchas

- `analysis_options.yaml` excludes `build/**`, `socommon/**`, and platform
  directories, and ignores `invalid_annotation_target` and
  `deprecated_member_use`.
- `flutter_hooks` `useEffect` callbacks run inside the build phase in this
  version. Provider writes from an effect must be deferred with
  `Future.microtask` or a post-frame callback; see `app_wrapper.dart` and
  `window_state.dart`.
- `currentSubscribedChatIdProvider` is not "all visible chats"; use
  `foregroundChatRoomIdsProvider` when a decision must account for multiple
  windows.
- Web has no local notifications, no Firebase Messaging, and no `dart:io`
  access. Check `kIsWeb` before platform APIs.
- Linux skips Firebase initialization; guard Firebase calls in shared code.
- A Windows MSIX/Store install updates through the Store (or App Installer for a
  sideload), so `isWindowsPackagedBuild` in `lib/core/config.dart` turns off the
  Solsynth Express updater there: no startup check, no settings toggle, no
  release-channel/latest-version fetch. The Inno Setup install keeps the
  updater. Both are cut from the same `flutter build windows` output, so the
  decision is made at runtime from the executable path, not at build time.
- E2EE (OpenMLS) operations are serialized. Do not start MLS setup from the
  global sync path for rooms the user has not opened; that is deliberate to
  avoid expensive native engine work on every message.
- The SDK's `messages.new` envelope also carries edits, deletes, reactions, and
  attachment/link syncs. Classify the payload (`isChatMessageMutationEnvelope`)
  before treating it as a new timeline row.
- Drift is a cache plus secrets store, not the authoritative record for remote
  data. Avoid schema migrations that assume the local DB is complete.
- `docs/` files describe specific subsystems and may lag the code; source is
  authoritative when they disagree.
