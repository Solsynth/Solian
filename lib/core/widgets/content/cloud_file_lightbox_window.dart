import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/widgets/content/cloud_file_lightbox.dart';
import 'package:island/core/widgets/content/file_action_button.dart';
import 'package:island/core/widgets/content/file_detail_window.dart';
import 'package:material_ui/material_ui.dart';
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:island/core/multiview/multiview.dart' as mvd;
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Opens the media gallery in its own native window.
///
/// The window is independent from the app window, which lets a video or a
/// photo strip stay visible while the user keeps browsing posts or chats. It
/// is frameless: the gallery's own floating chrome doubles as the window
/// chrome, so the media extends all the way to the window edges.
Future<int> openCloudFileLightboxWindow({
  required List<IDisplayableCloudFile> items,
  int initialIndex = 0,
  String? heroTag,
  SnPost? sourcePost,
}) async {
  if (!multiViewDesktopEnabled || items.isEmpty) return -1;
  final title = items[initialIndex].name;
  final viewId = await mvd.openWindow(
    (context, viewId) => SecondaryWindowScope(
      viewId: viewId,
      child: CloudFileLightboxWindow(
        items: items,
        initialIndex: initialIndex,
        heroTag: heroTag,
        sourcePost: sourcePost,
      ),
    ),
    options: mvd.WindowOptions(
      size: const Size(960, 720),
      minimumSize: const Size(480, 360),
      title: title.isEmpty ? 'mediaViewer'.tr() : title,
      backgroundColor: MediaChromeTokens.stageBackground,
      titleBarStyle: mvd.TitleBarStyle.hidden,
      windowButtonVisibility: false,
      shellOverrides: const mvd.ViewShellOverrides(
        appearance: mvd.AppShellPatch(debugShowCheckedModeBanner: false),
      ),
    ),
  );
  desktopSetWindowTitleBarStyle(viewId, false, windowButtonVisibility: false);
  return viewId;
}

class CloudFileLightboxWindow extends HookConsumerWidget {
  final List<IDisplayableCloudFile> items;
  final int initialIndex;
  final String? heroTag;
  final SnPost? sourcePost;

  const CloudFileLightboxWindow({
    super.key,
    required this.items,
    this.initialIndex = 0,
    this.heroTag,
    this.sourcePost,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = ref.watch(themeProvider);
    final settings = ref.watch(appSettingsProvider);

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
          title: 'mediaViewer'.tr(),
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
          home: Builder(
            builder: (context) => _LightboxWindowFrame(
              child: CloudFileLightbox(
                items: items,
                initialIndex: initialIndex,
                heroTag: heroTag,
                sourcePost: sourcePost,
                allowWindowAction: false,
                windowChrome: true,
                onClose: () => mvd.MultiViewDesktop.of(context).closeWindow(),
                onOpenDetail: (item) {
                  openFileDetailWindow(id: item.id, sourcePost: sourcePost);
                  mvd.MultiViewDesktop.of(context).closeWindow();
                },
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// Frameless window around the gallery.
///
/// The native frame is hidden so the gallery's scrim and floating controls are
/// the window chrome. Native resize handles are gone with the frame, so edge
/// strips restore resizing the same way the mini-player window does.
class _LightboxWindowFrame extends StatelessWidget {
  final Widget child;

  const _LightboxWindowFrame({required this.child});

  @override
  Widget build(BuildContext context) {
    return Stack(
      fit: StackFit.expand,
      children: [
        child,
        _resizeStrip(
          edge: mvd.ResizeEdge.right,
          cursor: SystemMouseCursors.resizeLeftRight,
          right: 0,
          top: 0,
          bottom: 16,
          width: 6,
        ),
        _resizeStrip(
          edge: mvd.ResizeEdge.left,
          cursor: SystemMouseCursors.resizeLeftRight,
          left: 0,
          top: 0,
          bottom: 16,
          width: 6,
        ),
        _resizeStrip(
          edge: mvd.ResizeEdge.bottom,
          cursor: SystemMouseCursors.resizeUpDown,
          left: 0,
          right: 16,
          bottom: 0,
          height: 6,
        ),
        _resizeStrip(
          edge: mvd.ResizeEdge.bottomRight,
          cursor: SystemMouseCursors.resizeUpLeftDownRight,
          right: 0,
          bottom: 0,
          width: 16,
          height: 16,
        ),
      ],
    );
  }

  Widget _resizeStrip({
    required mvd.ResizeEdge edge,
    required MouseCursor cursor,
    double? left,
    double? top,
    double? right,
    double? bottom,
    double? width,
    double? height,
  }) {
    return Positioned(
      left: left,
      top: top,
      right: right,
      bottom: bottom,
      width: width,
      height: height,
      child: mvd.DragToResizeArea(
        resizeEdge: edge,
        child: MouseRegion(cursor: cursor, child: const SizedBox.expand()),
      ),
    );
  }
}
