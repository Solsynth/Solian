import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart' as legacy_material;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/relationship_pod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/theme.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/desktop_window_frame.dart';
import 'package:logging/logging.dart';
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:island/core/multiview/multiview.dart' as mvd;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Router for a native chat window.
///
/// The window gets its own navigator for the chat pages so it never touches the
/// main window's stack. Anything outside the chat scope (profiles, posts,
/// files, realms, settings) opens in the main window instead: a chat window is
/// too narrow to replace, and navigating it away would hide the conversation
/// the window exists for.
class ChatWindowRouter extends RootStackRouter {
  ChatWindowRouter({required this.roomId, required this.mainRouter});

  final String roomId;
  final AppRouter mainRouter;

  static const Set<String> chatScopeRouteNames = {
    ChatListRoute.name,
    ChatRoomRoute.name,
    ChatDetailRoute.name,
    SearchMessagesRoute.name,
  };

  static bool isChatScopedRoute(PageRouteInfo route) =>
      chatScopeRouteNames.contains(route.routeName);

  static void _ignoreNavigationFailure(NavigationFailure failure) {}

  Future<T?> _openInMainWindow<T>(PageRouteInfo route) async {
    desktopShowMainWindow();
    await mainRouter.push(route, onFailure: _ignoreNavigationFailure);
    return null;
  }

  @override
  Future<T?> push<T extends Object?>(
    PageRouteInfo route, {
    OnNavigationFailure? onFailure,
  }) {
    if (!isChatScopedRoute(route)) return _openInMainWindow(route);
    return super.push(route, onFailure: onFailure);
  }

  @override
  Future<dynamic> navigate(
    PageRouteInfo route, {
    OnNavigationFailure? onFailure,
  }) {
    if (!isChatScopedRoute(route)) return _openInMainWindow(route);
    return super.navigate(route, onFailure: onFailure);
  }

  @override
  Future<T?> replace<T extends Object?>(
    PageRouteInfo route, {
    OnNavigationFailure? onFailure,
  }) {
    if (!isChatScopedRoute(route)) return _openInMainWindow(route);
    return super.replace(route, onFailure: onFailure);
  }

  @override
  Future<void> navigatePath(
    String path, {
    bool includePrefixMatches = false,
    OnNavigationFailure? onFailure,
  }) {
    final matches = matcher.match(path, includePrefixMatches: false);
    if (matches == null ||
        matches.isEmpty ||
        matches.any((match) => match.path == '*')) {
      desktopShowMainWindow();
      return mainRouter.navigatePath(
        path,
        includePrefixMatches: includePrefixMatches,
        onFailure: onFailure ?? _ignoreNavigationFailure,
      );
    }
    return super.navigatePath(
      path,
      includePrefixMatches: includePrefixMatches,
      onFailure: onFailure,
    );
  }

  @override
  RouteType get defaultRouteType => RouteType.material();

  @override
  List<AutoRoute> get routes => [
    AutoRoute(page: ChatListRoute.page, path: '/', initial: true),
    AutoRoute(page: ChatRoomRoute.page, path: '/rooms/:id'),
    AutoRoute(page: ChatDetailRoute.page, path: '/rooms/:id/detail'),
    AutoRoute(page: SearchMessagesRoute.page, path: '/rooms/:id/search'),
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
  final prefs = await SharedPreferences.getInstance();
  final useNativeFrame = prefs.getBool(kAppDesktopNativeWindowFrame) ?? false;
  final id = await mvd.openWindow(
    (context, viewId) => SecondaryWindowScope(
      viewId: viewId,
      child: ChatWindowApp(
        room: room,
        viewId: viewId,
        useNativeFrame: useNativeFrame,
      ),
    ),
    options: mvd.WindowOptions(
      size: const Size(440, 760),
      minimumSize: const Size(360, 480),
      title: title,
      backgroundColor: Colors.transparent,
      titleBarStyle: useNativeFrame
          ? mvd.TitleBarStyle.normal
          : mvd.TitleBarStyle.hidden,
      windowButtonVisibility: true,
      shellOverrides: const mvd.ViewShellOverrides(
        appearance: mvd.AppShellPatch(debugShowCheckedModeBanner: false),
      ),
    ),
  );
  _chatWindowViewIds[room.id] = id;
  desktopSetWindowTitleBarStyle(id, useNativeFrame);
  Logger.root.info('[ChatWindow] Opened window $id for room ${room.id}');
  return id;
}

/// Called by the app window observer when a native window is disposed.
void handleChatWindowClosed(int viewId) {
  _chatWindowViewIds.removeWhere((_, id) => id == viewId);
}

/// Title a chat window shows for [room].
///
/// Titled rooms use their name. Direct messages have none, so - like the chat
/// list - they show the other members' names, preferring relationship aliases
/// over nicknames.
String _chatWindowTitle(WidgetRef ref, SnChatRoom room) {
  final name = room.name;
  if (name != null && name.isNotEmpty) return name;
  if (room.type != 1) return 'chat'.tr();

  final currentUserId = ref.watch(
    userInfoProvider.select((user) => user.value?.id),
  );
  final members = (room.members ?? const <SnChatMember>[])
      .where((member) => member.accountId != currentUserId)
      .toList(growable: false);
  if (members.isEmpty) return 'directMessage'.tr();

  final names = <String>[];
  for (final member in members) {
    final alias = ref.watch(relationshipAliasProvider(member.accountId)).value;
    names.add(
      (alias != null && alias.isNotEmpty) ? alias : member.account.nick,
    );
  }
  return names.join(', ');
}

class ChatWindowApp extends HookConsumerWidget {
  final SnChatRoom room;

  /// Native view id, used to keep the OS window title in sync with the room.
  final int? viewId;

  /// Whether the window kept the operating system title bar. When it did not,
  /// the app draws its own band so content never runs under the window
  /// controls.
  final bool useNativeFrame;

  const ChatWindowApp({
    super.key,
    required this.room,
    this.viewId,
    this.useNativeFrame = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = ref.watch(themeProvider);
    final settings = ref.watch(appSettingsProvider);
    final router = useMemoized(() {
      final router = ChatWindowRouter(
        roomId: room.id,
        mainRouter: ref.read(routerProvider),
      );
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
    final title = _chatWindowTitle(ref, room);

    useEffect(() {
      final id = viewId;
      if (!multiViewDesktopEnabled || id == null) return null;
      try {
        mvd.MultiViewDesktop.fromId(id).setTitle(title);
      } catch (_) {
        // The window may already be closing; the title is cosmetic.
      }
      return null;
    }, [title, viewId]);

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
          title: title,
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
            final content = legacy_material.Material(
              type: legacy_material.MaterialType.transparency,
              child: Overlay(
                key: overlayKey,
                initialEntries: [
                  OverlayEntry(
                    builder: (_) => child ?? const SizedBox.shrink(),
                  ),
                ],
              ),
            );
            final showTitleBar = !useNativeFrame && multiViewDesktopEnabled;
            // ignore: deprecated_member_use
            return MaterialUiCompatibilityBridge(
              child: showTitleBar
                  ? Column(
                      children: [
                        SecondaryWindowTitleBar(
                          title: Text(
                            title,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: Theme.of(context).colorScheme.onSurface,
                              fontSize: 13,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                        ),
                        Expanded(child: content),
                      ],
                    )
                  : content,
            );
          },
        ),
      ),
    );
  }
}
