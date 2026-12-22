import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart' as legacy_material;
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/theme.dart';
import 'package:island/drive/file_permissions.dart';
import 'package:island/drive/files/file_detail.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/desktop_window_frame.dart';
import 'package:logging/logging.dart';
import 'package:material_ui/material_ui.dart';
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:island/core/multiview/multiview.dart' as mvd;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Opens the file detail page in its own native window.
Future<int> openFileDetailWindow({
  required String id,
  String? heroTag,
  SnPost? sourcePost,
}) async {
  if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return -1;

  final prefs = await SharedPreferences.getInstance();
  final useNativeFrame = prefs.getBool(kAppDesktopNativeWindowFrame) ?? false;
  final viewId = await mvd.openWindow(
    (context, viewId) => SecondaryWindowScope(
      viewId: viewId,
      child: FileDetailWindow(
        fileId: id,
        heroTag: heroTag,
        sourcePost: sourcePost,
        viewId: viewId,
        useNativeFrame: useNativeFrame,
      ),
    ),
    options: mvd.WindowOptions(
      size: const Size(920, 720),
      minimumSize: const Size(520, 420),
      title: 'fileInfoTitle'.tr(),
      backgroundColor: Colors.transparent,
      titleBarStyle: useNativeFrame
          ? mvd.TitleBarStyle.normal
          : mvd.TitleBarStyle.hidden,
      windowButtonVisibility: true,
    ),
  );
  desktopSetWindowTitleBarStyle(viewId, useNativeFrame);
  Logger.root.info('[FileDetailWindow] Opened window $viewId for file $id');
  return viewId;
}

/// Opens the file detail page the desktop way: its own window when native
/// windows are available, an in-app route everywhere else.
void openFileDetail(
  BuildContext context, {
  required String id,
  String? heroTag,
  SnPost? sourcePost,
}) {
  if (multiViewDesktopEnabled && isMultiViewDesktopSupported) {
    openFileDetailWindow(id: id, heroTag: heroTag, sourcePost: sourcePost);
    return;
  }

  final route = FileDetailRoute(
    id: id,
    heroTag: heroTag,
    sourcePost: sourcePost,
  );
  final router = StackRouterScope.of(context)?.controller;
  if (router != null) {
    router.push(route);
    return;
  }
  ProviderScope.containerOf(
    context,
    listen: false,
  ).read(routerProvider).push(route);
}

class FileDetailWindow extends HookConsumerWidget {
  final String fileId;
  final String? heroTag;
  final SnPost? sourcePost;
  final int? viewId;
  final bool useNativeFrame;

  const FileDetailWindow({
    super.key,
    required this.fileId,
    this.heroTag,
    this.sourcePost,
    this.viewId,
    this.useNativeFrame = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = ref.watch(themeProvider);
    final settings = ref.watch(appSettingsProvider);
    final title =
        ref.watch(driveFileInfoProvider(fileId)).value?.name ??
        'fileInfoTitle'.tr();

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
        builder: (context) => MaterialApp(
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
          builder: (context, child) {
            // ignore: deprecated_member_use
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
            // The page draws a transparent app bar so the media stage shows
            // through. In its own window there is no app background behind it,
            // so paint the window surface here or the desktop shows through.
            final surface = Theme.of(context).colorScheme.surface;
            // ignore: deprecated_member_use
            return Material(
              color: surface,
              child: MaterialUiCompatibilityBridge(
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
              ),
            );
          },
          home: Builder(
            builder: (context) => FileDetailScreen(
              id: fileId,
              heroTag: heroTag,
              sourcePost: sourcePost,
              onClose: () => mvd.MultiViewDesktop.of(context).closeWindow(),
            ),
          ),
        ),
      ),
    );
  }
}
