import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart' as legacy_material;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/theme.dart';
import 'package:island/route.gr.dart';
import 'package:logging/logging.dart';
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:multiview_desktop/multiview_desktop.dart' as mvd;
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Router for a native chat window.
///
/// The window gets its own navigator so it can push a room's detail page,
/// search, a profile or a file without touching the main window's stack. The
/// chat list stays available as the leading button's fallback, which keeps the
/// window useful even after the room is left.
class ChatWindowRouter extends RootStackRouter {
  ChatWindowRouter({required this.roomId});

  final String roomId;

  @override
  RouteType get defaultRouteType => RouteType.material();

  @override
  List<AutoRoute> get routes => [
    AutoRoute(page: ChatListRoute.page, path: '/', initial: true),
    AutoRoute(page: ChatRoomRoute.page, path: 'rooms/:id'),
    AutoRoute(page: ChatDetailRoute.page, path: 'rooms/:id/detail'),
    AutoRoute(page: SearchMessagesRoute.page, path: 'rooms/:id/search'),
    AutoRoute(page: AccountProfileRoute.page, path: 'accounts/:name'),
    AutoRoute(page: FileDetailRoute.page, path: 'files/:id'),
    AutoRoute(page: PostDetailRoute.page, path: 'posts/:id'),
    AutoRoute(page: RealmDetailRoute.page, path: 'realms/:slug'),
  ];

  RouteInformation get initialRouteInformation =>
      RouteInformation(uri: Uri.parse('/rooms/${Uri.encodeComponent(roomId)}'));
}

final Map<String, int> _chatWindowViewIds = {};

/// Opens (or focuses) the external window for [room].
Future<int> createChatWindow(SnChatRoom room) async {
  if (!multiViewDesktopEnabled) return -1;

  final existingId = _chatWindowViewIds[room.id];
  if (existingId != null) {
    try {
      final existing = mvd.MultiViewDesktop.fromId(existingId);
      existing.show();
      existing.focus();
      return existingId;
    } catch (_) {
      _chatWindowViewIds.remove(room.id);
    }
  }

  final title = room.name ?? 'chat'.tr();
  final id = await mvd.openWindow(
    (context, viewId) => ChatWindowApp(room: room),
    options: mvd.WindowOptions(
      size: const Size(440, 760),
      minimumSize: const Size(360, 480),
      title: title,
      backgroundColor: Colors.transparent,
      titleBarStyle: mvd.TitleBarStyle.hidden,
      windowButtonVisibility: true,
    ),
  );
  _chatWindowViewIds[room.id] = id;
  Logger.root.info('[ChatWindow] Opened window $id for room ${room.id}');
  return id;
}

/// Called by the app window observer when a native window is disposed.
void handleChatWindowClosed(int viewId) {
  _chatWindowViewIds.removeWhere((_, id) => id == viewId);
}

class ChatWindowApp extends HookConsumerWidget {
  final SnChatRoom room;

  const ChatWindowApp({super.key, required this.room});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = ref.watch(themeProvider);
    final settings = ref.watch(appSettingsProvider);
    final router = useMemoized(() {
      final router = ChatWindowRouter(roomId: room.id);
      router.routeInfoProvider(
        initialRouteInformation: router.initialRouteInformation,
      );
      return router;
    }, [room.id]);

    ThemeMode getThemeMode() {
      switch (settings.themeMode ?? 'system') {
        case 'light':
          return ThemeMode.light;
        case 'dark':
          return ThemeMode.dark;
        default:
          return ThemeMode.system;
      }
    }

    final overlayKey = useMemoized(() => GlobalKey<OverlayState>());

    return EasyLocalization(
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
      child: Builder(
        builder: (context) => MaterialApp.router(
          title: room.name ?? 'chat'.tr(),
          debugShowCheckedModeBanner: false,
          theme: theme.light,
          darkTheme: theme.dark,
          themeMode: getThemeMode(),
          supportedLocales: context.supportedLocales,
          locale: context.locale,
          localizationsDelegates: [
            ...context.localizationDelegates,
            ...material_ui.GlobalMaterialLocalizations.delegates,
            flutter_localizations.GlobalMaterialLocalizations.delegate,
            flutter_localizations.GlobalCupertinoLocalizations.delegate,
          ],
          routerConfig: router.config(
            placeholder: (_) => const ColoredBox(color: Colors.transparent),
          ),
          builder: (context, child) {
            // ignore: deprecated_member_use
            return MaterialUiCompatibilityBridge(
              child: legacy_material.Material(
                type: legacy_material.MaterialType.transparency,
                child: Overlay(
                  key: overlayKey,
                  initialEntries: [
                    OverlayEntry(
                      builder: (_) => child ?? const SizedBox.shrink(),
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}
