import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/notification.dart';
import 'package:island/core/services/notify.dart';
import 'package:island/core/services/push_provider.dart';
import 'package:island/core/utils/bounded_id_set.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:logging/logging.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

const _backgroundPushChannel = MethodChannel(
  'dev.solsynth.solian/background_push',
);

/// A single decoded Server-Sent Event frame.
@immutable
class SseEvent {
  final String event;
  final String data;

  const SseEvent({required this.event, required this.data});
}

/// Incremental parser for `text/event-stream` lines.
///
/// Handles CRLF/LF line endings, multi-line `data:` fields, named `event:`
/// lines, and ignores `: keepalive` comments.
class SseEventParser {
  String? _eventName;
  final List<String> _dataLines = <String>[];

  /// Feeds one line (without trailing newline) and returns a completed
  /// [SseEvent] when an empty delimiter line closes a frame.
  SseEvent? addLine(String rawLine) {
    final line = rawLine.endsWith('\r')
        ? rawLine.substring(0, rawLine.length - 1)
        : rawLine;
    if (line.isEmpty) {
      if (_dataLines.isEmpty) {
        _eventName = null;
        return null;
      }
      final event = SseEvent(
        event: _eventName ?? 'message',
        data: _dataLines.join('\n'),
      );
      _eventName = null;
      _dataLines.clear();
      return event;
    }
    if (line.startsWith(':')) {
      // Comment / keepalive heartbeat.
      return null;
    }
    final colonIndex = line.indexOf(':');
    final field = colonIndex == -1 ? line : line.substring(0, colonIndex);
    var value = colonIndex == -1 ? '' : line.substring(colonIndex + 1);
    if (value.startsWith(' ')) {
      value = value.substring(1);
    }
    if (field == 'event') {
      _eventName = value;
    } else if (field == 'data') {
      _dataLines.add(value);
    }
    return null;
  }

  void reset() {
    _eventName = null;
    _dataLines.clear();
  }
}

/// Native Android bridge for the foreground SSE + polling notification service.
class AndroidBackgroundPushBridge {
  static bool get isSupported => !kIsWeb && Platform.isAndroid;

  static Future<bool> start({
    required String serverUrl,
    String appId = kNotificationTenantAppId,
    int pollIntervalSeconds = 900,
  }) async {
    if (!isSupported) return false;
    try {
      return await _backgroundPushChannel.invokeMethod<bool>('start', {
            'serverUrl': serverUrl,
            'appId': appId,
            'pollIntervalSeconds': pollIntervalSeconds,
          }) ??
          false;
    } on PlatformException catch (err) {
      Logger.root.warning('[BackgroundPush] Android start failed: $err');
      return false;
    } on MissingPluginException {
      return false;
    }
  }

  static Future<bool> stop() async {
    if (!isSupported) return false;
    try {
      return await _backgroundPushChannel.invokeMethod<bool>('stop') ?? false;
    } on PlatformException catch (err) {
      Logger.root.warning('[BackgroundPush] Android stop failed: $err');
      return false;
    } on MissingPluginException {
      return false;
    }
  }

  static Future<void> setForeground(bool inForeground) async {
    if (!isSupported) return;
    try {
      await _backgroundPushChannel.invokeMethod<void>('setForeground', {
        'inForeground': inForeground,
      });
    } catch (_) {
      // Best-effort; ignore in tests or before native activity attaches.
    }
  }

  static Future<bool> isRunning() async {
    if (!isSupported) return false;
    try {
      return await _backgroundPushChannel.invokeMethod<bool>('isRunning') ??
          false;
    } catch (_) {
      return false;
    }
  }
}

/// Mixed SSE streaming + periodic polling notification client for non-Android
/// platforms (Linux/Windows/macOS) or when running in-process.
///
/// - Connects to `GET /metoer/notifications/stream?app=...&since=...` using
///   the user's main Bearer access token.
/// - Runs a catch-up poll to `GET /metoer/notifications/poll` on disconnect
///   and periodically (every [connectedPollInterval] while SSE is healthy, or
///   every [disconnectedPollInterval] while SSE is reconnecting).
class MixedNotificationStreamClient {
  MixedNotificationStreamClient({
    required this.dio,
    required this.prefs,
    required this.onNotification,
    this.appId = kNotificationTenantAppId,
    this.connectedPollInterval = const Duration(minutes: 15),
    this.disconnectedPollInterval = const Duration(seconds: 60),
  });

  final Dio dio;
  final SharedPreferences prefs;
  final FutureOr<void> Function(SnNotification notification) onNotification;
  final String appId;
  final Duration connectedPollInterval;
  final Duration disconnectedPollInterval;

  final BoundedIdSet _seenIds = BoundedIdSet(512);
  bool _running = false;
  bool _streamConnected = false;
  CancelToken? _streamCancelToken;
  Timer? _pollTimer;
  int _backoffIndex = 0;

  static const List<Duration> _reconnectBackoff = <Duration>[
    Duration(seconds: 2),
    Duration(seconds: 5),
    Duration(seconds: 15),
    Duration(seconds: 30),
    Duration(seconds: 60),
  ];

  bool get isRunning => _running;
  bool get isStreamConnected => _streamConnected;

  DateTime? get lastSeenAt {
    final raw = prefs.getString(kBackgroundPushLastSeenAt);
    if (raw == null || raw.isEmpty) return null;
    return DateTime.tryParse(raw)?.toUtc();
  }

  Future<void> _advanceLastSeenAt(DateTime timestamp) async {
    final utc = timestamp.toUtc();
    final current = lastSeenAt;
    if (current == null || utc.isAfter(current)) {
      await prefs.setString(kBackgroundPushLastSeenAt, utc.toIso8601String());
    }
  }

  void start() {
    if (_running) return;
    _running = true;
    _backoffIndex = 0;
    Logger.root.info('[BackgroundPush] Starting Dart mixed SSE + poll service');
    _schedulePollTimer();
    unawaited(_runStreamLoop());
  }

  Future<void> stop() async {
    if (!_running) return;
    _running = false;
    _streamConnected = false;
    _pollTimer?.cancel();
    _pollTimer = null;
    _streamCancelToken?.cancel('stopped');
    _streamCancelToken = null;
    Logger.root.info('[BackgroundPush] Stopped Dart mixed SSE + poll service');
  }

  void _schedulePollTimer() {
    _pollTimer?.cancel();
    if (!_running) return;
    final interval = _streamConnected
        ? connectedPollInterval
        : disconnectedPollInterval;
    _pollTimer = Timer.periodic(interval, (_) {
      unawaited(pollOnce());
    });
  }

  /// Runs a single catch-up poll against `GET /metoer/notifications/poll`.
  Future<void> pollOnce() async {
    if (!_running) return;
    try {
      final since = lastSeenAt;
      final resp = await dio.get<dynamic>(
        '/metoer/notifications/poll',
        queryParameters: <String, dynamic>{
          'app': appId,
          'take': 20,
          if (since != null) 'since': since.toIso8601String(),
        },
      );
      final data = resp.data;
      if (data is! List) return;
      // Server returns newest-first; deliver oldest-first.
      for (final raw in data.reversed) {
        if (raw is Map) {
          final parsed = parsePushedNotification(
            Map<String, dynamic>.from(raw),
          );
          if (parsed != null) {
            await _deliver(parsed);
          }
        }
      }
    } catch (err) {
      Logger.root.fine('[BackgroundPush] Poll failed: $err');
    }
  }

  Future<void> _deliver(SnNotification notification) async {
    if (!_seenIds.add(notification.id)) return;
    await _advanceLastSeenAt(notification.createdAt);
    await onNotification(notification);
  }

  Future<void> _runStreamLoop() async {
    while (_running) {
      final cancelToken = CancelToken();
      _streamCancelToken = cancelToken;
      final parser = SseEventParser();
      try {
        final since = lastSeenAt;
        final response = await dio.get<ResponseBody>(
          '/metoer/notifications/stream',
          queryParameters: <String, dynamic>{
            'app': appId,
            if (since != null) 'since': since.toIso8601String(),
          },
          options: Options(
            responseType: ResponseType.stream,
            headers: const {'Accept': 'text/event-stream'},
            receiveTimeout: const Duration(seconds: 75),
          ),
          cancelToken: cancelToken,
        );

        final body = response.data;
        if (body == null) {
          throw StateError('Empty SSE stream body');
        }

        _streamConnected = true;
        _backoffIndex = 0;
        _schedulePollTimer();
        Logger.root.info('[BackgroundPush] SSE stream connected');

        final lineStream = body.stream
            .cast<List<int>>()
            .transform(utf8.decoder)
            .transform(const LineSplitter());

        await for (final line in lineStream) {
          if (!_running) break;
          final event = parser.addLine(line);
          if (event == null) continue;
          if (event.event == 'notification') {
            try {
              final decoded = jsonDecode(event.data);
              if (decoded is Map) {
                final parsed = parsePushedNotification(
                  Map<String, dynamic>.from(decoded),
                );
                if (parsed != null) {
                  await _deliver(parsed);
                }
              }
            } catch (err) {
              Logger.root.warning(
                '[BackgroundPush] Failed to decode SSE notification: $err',
              );
            }
          }
        }
      } catch (err) {
        if (!_running) break;
        Logger.root.fine('[BackgroundPush] SSE stream interrupted: $err');
      } finally {
        final wasConnected = _streamConnected;
        _streamConnected = false;
        if (_running && wasConnected) {
          _schedulePollTimer();
        }
      }

      if (!_running) break;
      await pollOnce();

      final delay = _reconnectBackoff[_backoffIndex];
      if (_backoffIndex < _reconnectBackoff.length - 1) {
        _backoffIndex++;
      }
      await Future<void>.delayed(delay);
    }
  }
}

/// Manages the lifecycle of the background SSE + polling notification service
/// across Android (native foreground service) and desktop (in-process Dart
/// client).
class BackgroundNotificationServiceController {
  BackgroundNotificationServiceController(this._ref);

  final Ref _ref;
  MixedNotificationStreamClient? _dartClient;

  /// Ensures the active push delivery mode is synchronized with the runtime
  /// services (called on app startup, login, and settings changes).
  Future<void> syncWithCurrentMode() async {
    if (!supportsBackgroundPushService) return;
    final prefs = _ref.read(sharedPreferencesProvider);
    final mode = readPushDeliveryMode(prefs);
    final token = storedAuthToken(prefs);

    if (mode != PushDeliveryMode.backgroundStream ||
        token == null ||
        token.isEmpty) {
      await stopService();
      return;
    }

    await startService();
  }

  Future<void> startService() async {
    if (!supportsBackgroundPushService) return;
    final serverUrl = _ref.read(serverUrlProvider);

    if (AndroidBackgroundPushBridge.isSupported) {
      await _dartClient?.stop();
      _dartClient = null;
      await AndroidBackgroundPushBridge.start(
        serverUrl: serverUrl,
        appId: kNotificationTenantAppId,
      );
      return;
    }

    // Desktop fallback: run the mixed SSE + polling client in Dart.
    if (_dartClient?.isRunning == true) return;
    final client = MixedNotificationStreamClient(
      dio: _ref.read(apiClientProvider),
      prefs: _ref.read(sharedPreferencesProvider),
      onNotification: (notification) async {
        // When WebSocket is connected, the WS listener already handles
        // notifications; this fallback only surfaces notifications when WS is
        // disconnected.
        if (_ref.mounted) {
          _ref.read(notificationStateProvider.notifier).add(notification);
        }
      },
    );
    _dartClient = client;
    client.start();
  }

  Future<void> stopService() async {
    if (AndroidBackgroundPushBridge.isSupported) {
      await AndroidBackgroundPushBridge.stop();
    }
    await _dartClient?.stop();
    _dartClient = null;
  }

  void dispose() {
    unawaited(_dartClient?.stop());
    _dartClient = null;
  }
}

final backgroundNotificationServiceProvider =
    Provider<BackgroundNotificationServiceController>((ref) {
      final controller = BackgroundNotificationServiceController(ref);
      ref.onDispose(controller.dispose);
      return controller;
    });

/// Deregisters Firebase Cloud Messaging both on the Metoer server and locally,
/// then switches to and starts the mixed SSE + polling background service.
Future<void> deregisterFirebaseAndEnableBackgroundPush(WidgetRef ref) async {
  final apiClient = ref.read(solarNetworkClientProvider).dio;

  // 1. Remove the current device's FCM subscription on the server.
  try {
    await apiClient.delete(
      '/metoer/notifications/subscription/current',
      queryParameters: {'provider': PushNotificationProvider.fcm.remoteType},
    );
  } on DioException catch (err) {
    // Compatibility fallback if the server does not expose /subscription/current DELETE.
    final status = err.response?.statusCode;
    if (status == 404 || status == 405) {
      await _deleteCurrentFcmSubscriptionsFallback(apiClient);
    } else {
      Logger.root.warning(
        '[BackgroundPush] Failed to deregister FCM subscription on server: $err',
      );
      rethrow;
    }
  }

  // 2. Disable Firebase auto-init and delete the local FCM registration token.
  if (Firebase.apps.isNotEmpty && !kIsWeb && !Platform.isLinux) {
    try {
      await FirebaseMessaging.instance.setAutoInitEnabled(false);
    } catch (err) {
      Logger.root.warning('[BackgroundPush] Failed to disable FCM auto-init: $err');
    }
    try {
      await FirebaseMessaging.instance.deleteToken();
    } catch (err) {
      Logger.root.warning('[BackgroundPush] Failed to delete local FCM token: $err');
    }
  }

  // 3. Persist the new mode and start the mixed SSE + polling service.
  await ref
      .read(pushDeliveryModeProvider.notifier)
      .setMode(PushDeliveryMode.backgroundStream);
  await ref.read(backgroundNotificationServiceProvider).startService();
}

/// Stops the mixed SSE + polling background service and re-registers Firebase
/// Cloud Messaging push notifications.
Future<void> restoreFirebasePush(BuildContext context, WidgetRef ref) async {
  await ref.read(backgroundNotificationServiceProvider).stopService();
  await ref
      .read(pushDeliveryModeProvider.notifier)
      .setMode(PushDeliveryMode.firebase);

  if (Firebase.apps.isNotEmpty && !kIsWeb && !Platform.isLinux) {
    try {
      await FirebaseMessaging.instance.setAutoInitEnabled(true);
    } catch (err) {
      Logger.root.warning('[BackgroundPush] Failed to re-enable FCM auto-init: $err');
    }
  }

  if (!context.mounted) return;
  final apiClient = ref.read(solarNetworkClientProvider).dio;
  await subscribePushNotification(
    apiClient,
    detailedErrors: true,
    context: context,
  );
}

Future<void> _deleteCurrentFcmSubscriptionsFallback(Dio apiClient) async {
  try {
    final resp = await apiClient.get<dynamic>(
      '/metoer/notifications/subscription/current',
    );
    final data = resp.data;
    if (data is Map &&
        data['id'] is String &&
        data['provider'] == PushNotificationProvider.fcm.remoteType) {
      await apiClient.delete('/metoer/notifications/subscription/${data['id']}');
    }
  } catch (err) {
    Logger.root.warning(
      '[BackgroundPush] Fallback FCM subscription removal failed: $err',
    );
  }
}

/// Decides whether the app should probe Firebase Cloud Messaging reachability
/// to offer switching to the direct SSE + polling background service.
///
/// Only runs when the Solar Network API is online (so offline devices do not
/// trigger a false positive), the user is currently on Firebase Push, and the
/// dialog has not already been shown/dismissed.
bool shouldProbeFirebaseReachability({
  required bool isSupportedPlatform,
  required PushDeliveryMode deliveryMode,
  required bool alreadySuggested,
  required bool hasConnectivity,
  required bool isServerOnline,
  required bool hasToken,
}) {
  return isSupportedPlatform &&
      deliveryMode == PushDeliveryMode.firebase &&
      !alreadySuggested &&
      hasConnectivity &&
      isServerOnline &&
      hasToken;
}

/// Probes whether Firebase Cloud Messaging is reachable on this device.
///
/// Returns `false` if Firebase failed to initialize (e.g., missing GMS) or if
/// requesting the FCM token fails/times out (e.g., Google services blocked in
/// Mainland China).
Future<bool> isFirebasePushReachable({
  Duration timeout = const Duration(seconds: 6),
}) async {
  if (Firebase.apps.isEmpty) return false;
  try {
    final token = await FirebaseMessaging.instance.getToken().timeout(timeout);
    return token != null && token.isNotEmpty;
  } catch (err) {
    Logger.root.info('[BackgroundPush] Firebase reachability probe failed: $err');
    return false;
  }
}

/// Shows a dialog suggesting that the user switch to the direct SSE + polling
/// background notification service when Firebase Push cannot be reached.
Future<void> showFirebaseUnreachableSseDialog(
  BuildContext context,
  WidgetRef ref,
) async {
  final prefs = ref.read(sharedPreferencesProvider);
  final shouldSwitch = await showDialog<bool>(
    context: context,
    useRootNavigator: true,
    builder: (dialogContext) {
      return AlertDialog(
        icon: const Icon(Symbols.cloud_off),
        title: Text('firebaseUnreachableDialogTitle'.tr()),
        content: Text('firebaseUnreachableDialogBody'.tr()),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text('firebaseUnreachableDialogDismiss'.tr()),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text('firebaseUnreachableDialogSwitch'.tr()),
          ),
        ],
      );
    },
  );

  await prefs.setBool(kAppFirebaseFallbackSuggested, true);

  if (shouldSwitch == true) {
    try {
      await deregisterFirebaseAndEnableBackgroundPush(ref);
      if (context.mounted) {
        showSnackBar('settingsDirectBackgroundPushEnabled'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    }
  }
}
