import 'dart:async';
import 'dart:developer' as developer;
import 'dart:io';
import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart' hide TextDirection;
import 'package:firebase_analytics/firebase_analytics.dart';
import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart' as legacy_material;
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:image_picker_android/image_picker_android.dart';
import 'package:island/core/log_recorder.dart';
import 'package:island/core/services/analytics_service.dart';
import 'package:island/core/network.dart';
import 'package:island/core/session_cookie.dart';
import 'package:island/core/network/relay.dart';
import 'package:island/shared/services/location_search_service.dart';
import 'package:island/shared/widgets/app_wrapper.dart';
import 'package:island/firebase_options.dart';
import 'package:island/core/config.dart';
import 'package:island/core/context_menu_context.dart';
import 'package:island/core/lifecycle.dart';
import 'package:island/core/auth_wiring.dart';
import 'package:island/core/drive_wiring.dart';
import 'package:island/core/theme.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/core/websocket.dart';
import 'package:island/posts/pods/realtime_posts.dart';
import 'package:island/posts/widgets/compose/quick_compose_overlay.dart';
import 'package:island/route.dart';
import 'package:island/core/services/deeplink_service.dart';
import 'package:island/chat/pods/native_call_bridge.dart';
import 'package:island/core/services/widget_sync_service.dart';
import 'package:island/core/services/timezone.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/core/services/notify.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:island/plugins/plugin.dart';
import 'package:logging/logging.dart';
import 'package:relative_time/relative_time.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:image_picker_platform_interface/image_picker_platform_interface.dart';
import 'package:flutter_native_splash/flutter_native_splash.dart';
import 'package:island/core/desktop_window.dart';
import 'package:protocol_handler/protocol_handler.dart';
import 'package:island/core/multiview/multiview.dart' as mvd;
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window_observer.dart';

final List<LogRecord> _earlyLogs = [];
var _firebaseIsReady = false;

@pragma('vm:entry-point')
Future<void> _firebaseMessagingBackgroundHandler(RemoteMessage message) async {
  await Firebase.initializeApp(options: DefaultFirebaseOptions.currentPlatform);
  if (!kIsWeb && Platform.isAndroid) {
    await NativeCallBackgroundBridge.ensureInitialized();
    final handled =
        await NativeCallBackgroundBridge.showIncomingCallFromPayload(
          message.data,
        );
    if (handled) return;
  }
  Logger.root.info('[Notification] Background FCM: ${message.messageId}');
  // Show a local notification from FCM data payload (replaces previous)
  final data = message.data;
  final title =
      data['title'] ??
      (data['notification'] is Map
          ? (data['notification'] as Map)['title']
          : null) ??
      'Notification';
  final body =
      data['body'] ??
      (data['notification'] is Map
              ? (data['notification'] as Map)['body']
              : null)
          as String?;
  final actionUri = data['meta'] is Map
      ? (data['meta'] as Map)['action_uri'] as String?
      : null;
  if (body != null) {
    await showBackgroundNotificationFromFcm(
      title: title.toString(),
      body: body,
      payload: actionUri,
    );
  }
}

void main(List<String> args) async {
  Logger.root.level = Level.ALL;
  final earlyLogSubscription = Logger.root.onRecord.listen((record) {
    _earlyLogs.add(record);
  });

  final widgetsBinding = SolianWidgetsFlutterBinding();
  // Cap Flutter's decoded RGBA image cache (off-heap/GPU memory) so feeds and
  // kept-alive tabs don't balloon native RSS.
  PaintingBinding.instance.imageCache.maximumSize = 200;
  PaintingBinding.instance.imageCache.maximumSizeBytes = 50 << 20;

  if (!kIsWeb && (Platform.isAndroid || Platform.isIOS)) {
    Logger.root.info(
      "[SplashScreen] Keeping the flash screen to loading other resources...",
    );
    FlutterNativeSplash.preserve(widgetsBinding: widgetsBinding);
  }

  if (!kIsWeb && (Platform.isLinux || Platform.isMacOS || Platform.isWindows)) {
    Logger.root.info("[SplashScreen] Initializing desktop window manager...");
    await protocolHandler.register('solian');
    Logger.root.info("[SplashScreen] Desktop window manager is ready!");
  }

  Future<void> appRunner() async {
    final prefs = await SharedPreferences.getInstance();

    // A browser that just came back from the console's shared sign-in page
    // holds its session cookie but no token pair yet. Trading the cookie for a
    // pair here — before anything reads the store — means the app boots signed
    // in, instead of showing the login screen to someone who just signed in.
    // Native builds have no cookie jar; the helper is a no-op there.
    await adoptSharedSession(
      prefs: prefs,
      serverUrl:
          prefs.getString(kNetworkServerStoreKey) ?? kNetworkServerDefault,
    );

    try {
      await EasyLocalization.ensureInitialized();
      EasyLocalization.logger.enableBuildModes = [];

      if (kIsWeb || !Platform.isLinux) {
        await Firebase.initializeApp(
          options: DefaultFirebaseOptions.currentPlatform,
        );
        _firebaseIsReady = true;
      }
      Logger.root.info("[SplashScreen] Firebase is ready!");
    } catch (err, stackTrace) {
      Logger.root.severe(
        "[SplashScreen] Failed to initialize Firebase.",
        err,
        stackTrace,
      );
    }

    if (_firebaseIsReady) {
      try {
        FirebaseMessaging.onBackgroundMessage(
          _firebaseMessagingBackgroundHandler,
        );
      } catch (err, stackTrace) {
        Logger.root.severe(
          "[SplashScreen] Failed to register Firebase Messaging.",
          err,
          stackTrace,
        );
      }
    }

    if (!kIsWeb && Platform.isAndroid) {
      await NativeCallBackgroundBridge.ensureInitialized();
    }

    try {
      Logger.root.info("[SplashScreen] Loading timezone database...");
      await initializeTzdb();
      Logger.root.info("[SplashScreen] Time zone database was loaded!");
    } catch (err) {
      Logger.root.severe(
        "[SplashScreen] Failed to load timezone database...",
        err,
      );
    }

    try {
      Logger.root.info("[Analytics] Initializing Analytics service...");
      final analyticsService = AnalyticsService();
      analyticsService.initialize();
    } catch (err) {
      Logger.root.severe(
        "[Analytics] Failed to initialize Analytics service...",
        err,
      );
    }

    try {
      Logger.root.info(
        "[LocationSearch] Initializing LocationSearch service...",
      );
      await LocationSearchService.instance.initialize();
      Logger.root.info("[LocationSearch] LocationSearch service is ready!");
    } catch (err) {
      Logger.root.severe(
        "[LocationSearch] Failed to initialize LocationSearch service...",
        err,
      );
    }

    final appProviderContainer = ProviderContainer(
      retry: (retryCount, error) {
        if (retryCount > 3) return null;
        if (error is DioException) {
          if (error.response?.statusCode == 401) return null;
          if (error.response?.statusCode == 403) return null;
          if (error.response?.statusCode == 404) return null;
          if (error.response?.statusCode == 500) return null;
        }
        return const Duration(milliseconds: 300);
      },
      observers: [ProviderLogger()],
      overrides: [
        sharedPreferencesProvider.overrideWithValue(prefs),
        ...driveHostOverrides(),
        ...authHostOverrides(),
      ],
    );

    try {
      Logger.root.info("[Plugin] Initializing plugin system...");
      // Clear stale state from previous hot restart
      PluginController.resetInstance();
      PluginManager().dispose();

      final controller = PluginController.instance;
      // Foundation APIs
      controller.registerApi('hooks', HooksApi());
      controller.registerApi('events', EventsApi());
      controller.registerApi('commands', CommandsApi());
      UiApi.onOpenPane = (title, descriptor, pluginId) {
        final host = PluginPaneHost.instance;
        final pluginManager = PluginManager();
        final plugin = pluginManager.plugins[pluginId];
        final pluginName = plugin?.manifest.name ?? pluginId;
        final type = descriptor['type'] as String? ?? 'text';
        descriptor.remove('type');
        final descObj = PluginUiDescriptor(type: type, data: descriptor);
        host.addPane(
          descriptor: descObj,
          pluginId: pluginId,
          pluginName: pluginName,
          title: title,
        );
      };
      controller.registerApi('ui', UiApi());
      controller.registerApi('tasks', BackgroundTaskApi());
      // Host-specific APIs (dashboard, Solar Network, notify UI, icons)
      controller.registerApi('notify', NotifyApi());
      controller.registerApi('icons', IconsApi());
      controller.registerApi('dashboard', DashboardApi());
      controller.registerApi(
        'network',
        PluginNetworkApi(prefs, appProviderContainer.read(apiClientProvider)),
      );
      controller.registerApi('ws', PluginWebsocketApi());
      await controller.initialize();
      PluginEventBridge().activate();
      Logger.root.info(
        "[Plugin] Plugin system ready with ${controller.plugins.length} plugins",
      );
    } catch (err) {
      Logger.root.severe("[Plugin] Failed to initialize plugin system...", err);
    }

    HttpOverrides.global = createAppHttpOverridesFromPrefs(prefs);
    // Written down before anything dials, so the route in use — and where its
    // name resolves — is the first thing in the log.
    unawaited(logRelayConfig(prefs));

    mvd.WindowOptions? mainWindowOptions;

    if (!kIsWeb &&
        (Platform.isMacOS || Platform.isLinux || Platform.isWindows)) {
      const defaultSize = Size(360, 640);
      // Restore the user-adjusted window geometry. A window that was closed
      // while maximized is re-maximized after creation at its last normal
      // bounds instead. When only a size was persisted (older versions), the
      // window launches centered at that size.
      final restoredBounds = _getWindowBoundsFromPrefs(prefs);
      final restoredMaximized = prefs.getBool(kAppWindowMaximized) ?? false;
      Size initialSize = restoredBounds?.size ?? defaultSize;
      final useNativeWindowFrame =
          prefs.getBool(kAppDesktopNativeWindowFrame) ?? false;
      mainWindowOptions = mvd.WindowOptions(
        size: initialSize,
        minimumSize: defaultSize,
        alignment: Alignment.center,
        backgroundColor: Colors.transparent,
        titleBarStyle: useNativeWindowFrame
            ? mvd.TitleBarStyle.normal
            : mvd.TitleBarStyle.hidden,
        windowButtonVisibility: true,
        title: 'Solar Network',
        maximize: restoredMaximized,
        showOnInit: false,
      );
      Logger.root.info(
        "[SplashScreen] Desktop window prepared with size: ${initialSize.width}x${initialSize.height}",
      );
    }

    if (!kIsWeb && Platform.isAndroid) {
      final ImagePickerPlatform imagePickerImplementation =
          ImagePickerPlatform.instance;
      if (imagePickerImplementation is ImagePickerAndroid) {
        imagePickerImplementation.useAndroidPhotoPicker = true;
      }
      Logger.root.info("[SplashScreen] Android image picker is ready!");
    }

    if (!kIsWeb && (Platform.isAndroid || Platform.isIOS)) {
      FlutterNativeSplash.remove();
      Logger.root.info("[SplashScreen] Now hiding splash screen...");
    }

    await earlyLogSubscription.cancel();
    Logger.root.onRecord.listen((record) {
      developer.log(
        record.message,
        time: record.time,
        level: record.level.value,
        name: record.loggerName,
      );
    });
    for (final record in _earlyLogs) {
      developer.log(
        record.message,
        time: record.time,
        level: record.level.value,
        name: record.loggerName,
      );
    }
    _earlyLogs.clear();

    Widget buildScopedApp(Widget child) {
      return UncontrolledProviderScope(
        container: appProviderContainer,
        child: Directionality(
          textDirection: TextDirection.ltr,
          child: EasyLocalization(
            supportedLocales: const [
              Locale('en', 'US'),
              Locale('zh', 'CN'),
              Locale('zh', 'TW'),
              Locale('zh', 'OG'),
              Locale('ja', 'JP'),
              Locale('ko', 'KR'),
              Locale('es', 'ES'),
            ],
            path: 'assets/i18n',
            fallbackLocale: const Locale('en', 'US'),
            useFallbackTranslations: true,
            child: child,
          ),
        ),
      );
    }

    // Must finish before the first ContextMenuWidget mounts; see the helper.
    await ensureNativeContextMenuReady();

    final isDesktop =
        !kIsWeb && (Platform.isMacOS || Platform.isLinux || Platform.isWindows);
    if (isDesktop) {
      multiViewDesktopEnabled = true;
      mvd.runMultiApp(
        home: (context, id) => const IslandApp(),
        globalScope: (child) => buildScopedApp(child),
        config: mvd.MultiAppConfig(
          mainWindowOptions: mainWindowOptions,
          globalWindowOptions: const mvd.WindowOptions(
            backgroundColor: Colors.transparent,
            titleBarStyle: mvd.TitleBarStyle.normal,
            windowButtonVisibility: true,
          ),
          generalParams: mvd.MultiPlatformParams(
            // The main window hides to the tray; secondary windows should not
            // force the process to quit.
            closeAppAfterLastWindowClosed: false,
            // Fade windows in and out instead of popping them on screen, which
            // also hides the first composited frame of frameless windows.
            // Driving the fade from a timer (fps) rather than display frames
            // avoids the alpha=0 stall seen on macOS: a fully transparent
            // window drives no frames, so a display-frame fade never advances.
            //
            // On Windows, multiview_desktop implements the fade by toggling
            // WS_EX_LAYERED via SetWindowLong without SWP_FRAMECHANGED, which
            // causes DWM to paint a non-functional native title bar over
            // TitleBarStyle.hidden windows after the fade completes.
            animation: Platform.isWindows
                ? mvd.ViewAnimationConfig.disabled
                : mvd.ViewAnimationConfig.openClose(
                    fps: 60,
                    curve: Curves.easeOutCubic,
                    windowOpenDuration: const Duration(milliseconds: 160),
                    windowCloseDuration: const Duration(milliseconds: 120),
                    modelessFadeInOnOpen: false,
                    modelessFadeOutOnClose: false,
                    popupFadeInOnOpen: false,
                    popupFadeOutOnClose: false,
                  ),
          ),
          macosParams: const mvd.MacosPlatformParams(
            saveLastWindowToReopen: true,
          ),
          observers: appWindowObservers,
        ),
      );
    } else {
      runApp(buildScopedApp(const IslandApp()));
    }
  }

  await appRunner();
}

// 以下是 IslandApp 等代码保持不变...
// ponytail: non-final so call window can swap to its own overlay key
GlobalKey<OverlayState> globalOverlay = GlobalKey<OverlayState>();
final globalScaffoldMessengerKey = GlobalKey<ScaffoldMessengerState>();

class IslandApp extends HookConsumerWidget {
  const IslandApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // Always initialize the recorder. Production persists only explicitly
    // marked chat sender diagnostics; developer mode keeps the full viewer.
    ref.read(logsProvider);

    useEffect(() {
      if (!multiViewDesktopEnabled) return null;
      var cancelled = false;
      WidgetsBinding.instance.endOfFrame.then((_) async {
        if (cancelled) return;
        final prefs = ref.read(sharedPreferencesProvider);
        final bounds = _getWindowBoundsFromPrefs(prefs);
        final opacity = prefs.getDouble(kAppWindowOpacity) ?? 1.0;
        try {
          if (bounds != null && (bounds.left != 0 || bounds.top != 0)) {
            await mvd.MultiViewDesktop.main.setPosition(bounds.topLeft);
          }
          Logger.root.info('[SplashScreen] Desktop window is ready');
        } catch (error) {
          Logger.root.warning(
            '[SplashScreen] Desktop window bootstrap failed: $error',
          );
        } finally {
          if (!cancelled) {
            desktopCompleteShowMainWindow();
            // Windows recalculates the non-client area once the window is
            // shown, which can restore the system title bar after the startup
            // options hid it. Re-assert the chosen frame after the first
            // post-show frame so the customized title bar is not doubled.
            final nativeFrame = ref.read(desktopNativeWindowFrameProvider);
            desktopSetMainWindowTitleBarStyle(nativeFrame);
            WidgetsBinding.instance.addPostFrameCallback((_) {
              if (!cancelled) {
                desktopSetMainWindowTitleBarStyle(nativeFrame);
              }
            });
            if (opacity < 1.0) {
              // `completeShow` resets opacity to 1.0 when showing the window,
              // so re-apply a custom translucent preference on the next frame.
              WidgetsBinding.instance.addPostFrameCallback((_) {
                if (!cancelled) desktopSetMainWindowOpacity(opacity);
              });
            }
          }
        }
      });
      return () {
        cancelled = true;
      };
    }, []);

    final theme = ref.watch(themeProvider);
    final settings = ref.watch(appSettingsProvider);
    final router = ref.watch(routerProvider);

    IslandUIFoundation.configureOverlay(globalOverlay);
    IslandUIFoundation.configureNavigator(router.navigatorKey);
    IslandUIFoundation.configureHaptic(() => settings.notifyWithHaptic);

    ThemeMode getThemeMode() {
      final themeMode = settings.themeMode ?? 'system';
      switch (themeMode) {
        case 'light':
          return ThemeMode.light;
        case 'dark':
          return ThemeMode.dark;
        case 'system':
        default:
          return ThemeMode.system;
      }
    }

    void handleMessage(RemoteMessage notification) {
      final uri = notification.data['meta']?['action_uri'] as String?;
      if (uri != null && uri.isNotEmpty) {
        unawaited(handleActionUri(ref.read(routerProvider), uri));
      }
    }

    useEffect(() {
      ref.listen<HttpOverrides?>(appHttpOverridesProvider, (_, overrides) {
        HttpOverrides.global = overrides;
      });

      // The dial follows the route in force (the overrides read it per dial),
      // so this is about what a route change cannot reach: a connection that is
      // already open — the realtime channel above all — and the clients' cached
      // HttpClients, which were built under the previous overrides.
      ref.listen(activeRelayRouteProvider, (previous, next) {
        if (previous == next) return;
        final server = Uri.tryParse(ref.read(serverUrlProvider)) ?? Uri();
        Logger.root.info(
          '[relay] Route changed from ${previous ?? 'direct'} to '
          '${next ?? 'direct'}'
          '${next == null ? '' : ' — ${describeRelayConfig(route: next, serverHost: server.host, serverPort: relayRequestPort(server))}'}',
        );
        // The route changed, so every client built under the old overrides has
        // to be rebuilt (and flushed — see [refreshNetworkClients]).
        refreshNetworkClients(ref);
        unawaited(ref.read(websocketProvider).reconnect());
      });

      if (!_firebaseIsReady ||
          (!kIsWeb && (Platform.isLinux || Platform.isWindows))) {
        return null;
      }

      FirebaseMessaging.instance.getInitialMessage().then((message) {
        if (message != null) {
          handleMessage(message);
        }
      });

      final onMessageOpenedAppSubscription = FirebaseMessaging
          .onMessageOpenedApp
          .listen(handleMessage);

      final onMessageSubscription = FirebaseMessaging.onMessage.listen((
        message,
      ) {
        Logger.root.info('[Notification] foreground FCM: ${message.messageId}');
        handleMessage(message);
      });

      return () {
        onMessageOpenedAppSubscription.cancel();
        onMessageSubscription.cancel();
      };
    }, []);

    useEffect(() {
      ref.listen(websocketStateProvider, (_, state) {
        Logger.root.info('[WebSocket] $state');
        if (state == WebSocketState.connected()) {
          ref.read(realtimePostsProvider).startListening();
        }
      });
      ref.listen(userInfoProvider, (_, user) {
        if (user.value != null) {
          WidgetSyncService().sendCfgToAppGroup();
        }
      });
      return null;
    }, []);

    return MaterialApp.router(
      title: 'Solar Network',
      scaffoldMessengerKey: globalScaffoldMessengerKey,
      color: Colors.transparent,
      theme: theme.light,
      darkTheme: theme.dark,
      themeMode: getThemeMode(),
      routerConfig: router.config(
        navigatorObservers: () {
          return [
            QuickComposeNavigatorObserver(),
            if (_firebaseIsReady &&
                (kIsWeb ||
                    Platform.isAndroid ||
                    Platform.isIOS ||
                    Platform.isMacOS))
              FirebaseAnalyticsObserver(analytics: FirebaseAnalytics.instance),
          ];
        },
      ),
      supportedLocales: context.supportedLocales,
      scrollBehavior: AppScrollBehavior(),
      localizationsDelegates: [
        ...context.localizationDelegates,
        ...material_ui.GlobalMaterialLocalizations.delegates,
        flutter_localizations.GlobalMaterialLocalizations.delegate,
        flutter_localizations.GlobalCupertinoLocalizations.delegate,
        RelativeTimeLocalizations.delegate,
        IslandEditorLocalizations.delegate,
      ],
      locale: context.locale,
      builder: (context, child) {
        // ignore: deprecated_member_use
        return MaterialUiCompatibilityBridge(
          // Legacy packages still read Theme.of(context) from Flutter's
          // material.dart library.
          //
          // The bridge maps only colorScheme/textTheme/platform into the
          // legacy ThemeData, dropping every other customization — including
          // inputDecorationTheme — so legacy widgets (sheets, dialogs, any
          // flutter/material subtree) fall back to the Material 3 default
          // underline fields. Re-apply the app's input decoration on top of
          // the bridged theme so the outline border covers those too.
          child: Builder(
            builder: (bridgeContext) {
              final legacyTheme = legacy_material.Theme.of(bridgeContext);
              return legacy_material.Theme(
                data: legacyTheme.copyWith(
                  inputDecorationTheme: _toLegacyInputDecoration(
                    Theme.of(bridgeContext).inputDecorationTheme,
                  ),
                ),
                child: legacy_material.Material(
                  type: legacy_material.MaterialType.transparency,
                  child: Overlay(
                    key: globalOverlay,
                    initialEntries: [
                      OverlayEntry(
                        builder: (_) {
                          return WindowScaffold(
                            child: AppWrapper(
                              child: child ?? const SizedBox.shrink(),
                            ),
                          );
                        },
                      ),
                    ],
                  ),
                ),
              );
            },
          ),
        );
      },
    );
  }
}

/// Maps the app theme's input decoration (material_ui fork types) onto the
/// legacy `flutter/material` ThemeData the compatibility bridge produces.
legacy_material.InputDecorationThemeData _toLegacyInputDecoration(
  InputDecorationThemeData? input,
) {
  return legacy_material.InputDecorationThemeData(
    border: _toLegacyInputBorder(input?.border),
    enabledBorder: _toLegacyInputBorder(input?.enabledBorder),
    focusedBorder: _toLegacyInputBorder(input?.focusedBorder),
    errorBorder: _toLegacyInputBorder(input?.errorBorder),
    focusedErrorBorder: _toLegacyInputBorder(input?.focusedErrorBorder),
    disabledBorder: _toLegacyInputBorder(input?.disabledBorder),
    filled: input?.filled ?? false,
    fillColor: input?.fillColor,
    contentPadding: input?.contentPadding,
    hintStyle: input?.hintStyle,
    labelStyle: input?.labelStyle,
    floatingLabelStyle: input?.floatingLabelStyle,
    helperStyle: input?.helperStyle,
    errorStyle: input?.errorStyle,
    prefixIconColor: input?.prefixIconColor,
    suffixIconColor: input?.suffixIconColor,
  );
}

legacy_material.InputBorder? _toLegacyInputBorder(InputBorder? border) {
  if (border == null) return null;
  if (border == InputBorder.none) return legacy_material.InputBorder.none;
  return switch (border) {
    OutlineInputBorder(:final borderRadius, :final borderSide) =>
      legacy_material.OutlineInputBorder(
        borderRadius: borderRadius,
        borderSide: borderSide,
      ),
    UnderlineInputBorder(:final borderRadius, :final borderSide) =>
      legacy_material.UnderlineInputBorder(
        borderRadius: borderRadius,
        borderSide: borderSide,
      ),
    _ => null,
  };
}

/// Reads the persisted window bounds (position + size) from shared
/// preferences. Older versions only stored the size; that is restored as a
/// zero-origin rect so the caller still launches centered at that size.
Rect? _getWindowBoundsFromPrefs(SharedPreferences prefs) {
  final positionString = prefs.getString(kAppWindowPosition);
  final sizeString = prefs.getString(kAppWindowSize);
  if (positionString == null && sizeString == null) return null;

  Rect? rect;
  if (positionString != null) {
    try {
      final parts = positionString.split(',');
      if (parts.length == 2) {
        rect = Rect.fromLTWH(
          double.parse(parts[0]),
          double.parse(parts[1]),
          0,
          0,
        );
      }
    } catch (e) {
      Logger.root.severe(
        "[SplashScreen] Failed to parse saved window position",
        e,
      );
    }
  }

  if (rect == null && sizeString != null) {
    try {
      final parts = sizeString.split(',');
      if (parts.length == 2) {
        rect = Rect.fromLTWH(
          0,
          0,
          double.parse(parts[0]),
          double.parse(parts[1]),
        );
      }
    } catch (e) {
      Logger.root.severe("[SplashScreen] Failed to parse saved window size", e);
    }
  }

  if (rect != null && sizeString != null) {
    try {
      final parts = sizeString.split(',');
      if (parts.length == 2) {
        rect = Rect.fromLTWH(
          rect.left,
          rect.top,
          double.parse(parts[0]),
          double.parse(parts[1]),
        );
      }
    } catch (e) {
      Logger.root.severe("[SplashScreen] Failed to parse saved window size", e);
    }
  }

  if (rect == null || rect.width < 1 || rect.height < 1) return null;
  return rect;
}
