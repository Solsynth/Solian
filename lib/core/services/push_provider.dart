import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:island/core/config.dart';
import 'package:shared_preferences/shared_preferences.dart';

enum PushNotificationProvider {
  fcm,
  apple,
  appk;

  int get remoteType => switch (this) {
    PushNotificationProvider.fcm => 1,
    PushNotificationProvider.apple => 0,
    PushNotificationProvider.appk => 4,
  };

  String get storageValue => name;

  static PushNotificationProvider? fromStorage(String? value) {
    for (final provider in PushNotificationProvider.values) {
      if (provider.storageValue == value) return provider;
    }
    return null;
  }
}

/// How the device receives push notifications when the app is not actively
/// connected over WebSocket.
enum PushDeliveryMode {
  /// Standard platform push (Firebase Cloud Messaging on Android/Windows/Web,
  /// APNs on iOS/macOS).
  firebase,

  /// Deregisters Firebase Cloud Messaging and runs a mixed SSE streaming +
  /// periodic polling background service using the user's main access token.
  backgroundStream;

  String get storageValue => name;

  static PushDeliveryMode fromStorage(String? value) {
    for (final mode in PushDeliveryMode.values) {
      if (mode.storageValue == value) return mode;
    }
    return PushDeliveryMode.firebase;
  }
}

/// Whether this platform supports switching away from Firebase Push to the
/// mixed SSE + polling background service.
///
/// iOS uses APNs and suspends background network daemons, so this toggle is
/// offered on Android (native foreground service) and desktop platforms.
bool get supportsBackgroundPushService =>
    !kIsWeb &&
    (Platform.isAndroid ||
        Platform.isLinux ||
        Platform.isWindows ||
        Platform.isMacOS);

PushDeliveryMode readPushDeliveryMode(SharedPreferences prefs) {
  if (!supportsBackgroundPushService) return PushDeliveryMode.firebase;
  return PushDeliveryMode.fromStorage(prefs.getString(kAppPushDeliveryMode));
}

class PushDeliveryModeNotifier extends Notifier<PushDeliveryMode> {
  @override
  PushDeliveryMode build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return readPushDeliveryMode(prefs);
  }

  Future<void> setMode(PushDeliveryMode mode) async {
    final prefs = ref.read(sharedPreferencesProvider);
    await prefs.setString(kAppPushDeliveryMode, mode.storageValue);
    state = mode;
  }
}

final pushDeliveryModeProvider =
    NotifierProvider<PushDeliveryModeNotifier, PushDeliveryMode>(
      PushDeliveryModeNotifier.new,
    );

String _pushProviderStorageKey() {
  if (kIsWeb) return kAppPushProvider;
  if (Platform.isAndroid) return '${kAppPushProvider}_android';
  if (Platform.isLinux) return '${kAppPushProvider}_linux';
  if (Platform.isWindows) return '${kAppPushProvider}_windows';
  if (Platform.isIOS) return '${kAppPushProvider}_ios';
  if (Platform.isMacOS) return '${kAppPushProvider}_macos';
  return kAppPushProvider;
}

Future<PushNotificationProvider> resolvePushProvider(
  BuildContext context,
  SharedPreferences prefs,
) async {
  if (kIsWeb) return PushNotificationProvider.fcm;
  if (Platform.isIOS || Platform.isMacOS) {
    return PushNotificationProvider.apple;
  }
  if (Platform.isWindows) {
    return PushNotificationProvider.fcm;
  }

  final stored = PushNotificationProvider.fromStorage(
    prefs.getString(_pushProviderStorageKey()),
  );
  if (stored != null) return stored;

  await prefs.setString(
    _pushProviderStorageKey(),
    PushNotificationProvider.fcm.storageValue,
  );
  return PushNotificationProvider.fcm;
}
