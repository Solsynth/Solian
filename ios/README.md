# iOS native side

This directory ports Solian's Flutter iOS native code to the IUF-based Go app.
The app-side bridge lives in `internal/iosnative/ios` (`SolianIOSPlugin`), and
the app extensions/watch app are built here as prebuilt bundles consumed by
`iuf.json` (`ios.extensions` and `ios.watchApp`).

## What is ported

| Solian (`ios/`) | SolianNext |
| --- | --- |
| `Services/SharedConstants.swift`, `DataExchange.swift`, `GroupDefaultSync.swift` | `internal/iosnative/ios/SolianShared.swift` (app group `group.solsynth.solian.next`, token store with refresh, widget/App Intent reload) |
| `AppDelegate.swift` deep links, watch connectivity, share suggestions, widget sync, cache | `SolianIOSPlugin.swift` + `SolianWatchConnectivity.swift`; share suggestions use `plugins/sharetarget`; Go routing in `internal/app/ui/deep_links.go` |
| `LocalCommunicationNotification.swift`, `NotifyDelegate.swift` | `SolianIOSPlugin.showCommunicationNotification` and inline `reply_action` reply handler; IUF host forwards `UNNotificationResponse` to plugins |
| `AppIconChannel.swift` | `SolianIOSPlugin.getIconState` / `setAlternateIcon` via `internal/iosnative` |
| `Services/AppIntentHandlers.swift`, `AppIntentConfiguration.swift`, `NetworkService.swift` | `SolianIOSPlugin` sources (`SolianAppIntents.swift`, `AppIntentHandlers.swift`, `NetworkService.swift`), localized by `assets/ios/lproj` |
| `SolianWidgetExtension/` (Friends, Agenda, Check-in, Post shuffle, Unread chats, Notification, Call Live Activity) | `ios/SolianWidgetExtension/` |
| `SolianNotificationService/` | `ios/SolianNotificationService/` (ImageIO instead of Kingfisher, app-group action URI storage) |
| `SolianShareExtension/` | IUF `plugins/sharetarget` (`ShareExtension.appex`, built automatically via `iuf.json`'s `IUFShareAppGroup` and `solian` URL scheme) |
| `SolianBroadcastExtension/` | `ios/SolianBroadcastExtension/` |
| `SolianWatchApp/` (SwiftData cache, Explore/Chat/Check-in/Countdown/Account/Settings, standalone device auth, WatchConnectivity) | `ios/SolianWatchApp/` (ImageIO/URLSession image loading replaces Kingfisher/KingfisherWebP) |
| Sounds (`Sfx*.caf`, `SfxCall.wav`) and `Localizable.strings` | `assets/ios/sounds`, `assets/ios/lproj` (`resources` in `iuf.json`) |

The push token registration and APNs subscription upload are wired in
`internal/app/ui/push_support.go` + `internal/network/notification_prefs.go`
(`PUT /metoer/notifications/subscription`, provider `0` APNs). The push plugin
adds the APNs capability to the app.

## Building

The extension bundles and watch app are compiled directly against the iOS SDK
with `swiftc`/`actool`; iuf then embeds and signs them using
`ios.extensions` / `ios.watchApp` in `iuf.json`.

```bash
# Build simulator-extensions + SolianWatch.app into build/ios
./ios/build.sh simulator

# Build for a device (requires Apple watch/iOS SDKs; signing uses profiles)
./ios/build.sh device

# Then run or package with iuf
iuf dev --platform ios
iuf build --platform ios
```

The app group is `group.solsynth.solian.next`. Device provisioning profiles for
the app, each extension (`dev.solsynth.solian.next.widget`,
`.notification-service`, `.share`, `.broadcast`) and the watch app
(`dev.solsynth.solian.next.watchkitapp`) need the App Groups capability; the
watch app also needs Push Notifications for remote notifications. The app group
keys keep Solian's existing names (`flutter.app_server_url`,
`flutter.dyn_user_tk`) so widgets, watch cache and App Intents read the
credentials synced by `App.SyncIOSConfig()`.
