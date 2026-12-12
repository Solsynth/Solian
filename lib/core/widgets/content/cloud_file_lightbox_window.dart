import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/widgets/content/cloud_file_lightbox.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:material_ui/material_ui.dart';
import 'package:multiview_desktop/multiview_desktop.dart' as mvd;
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Opens the media gallery in its own native window.
///
/// The window is independent from the app window, which lets a video or a
/// photo strip stay visible while the user keeps browsing posts or chats.
Future<int> openCloudFileLightboxWindow({
  required List<IDisplayableCloudFile> items,
  int initialIndex = 0,
  String? heroTag,
  SnPost? sourcePost,
}) async {
  if (!multiViewDesktopEnabled || items.isEmpty) return -1;
  final title = items[initialIndex].name;
  return mvd.openWindow(
    (context, viewId) => CloudFileLightboxWindow(
      items: items,
      initialIndex: initialIndex,
      heroTag: heroTag,
      sourcePost: sourcePost,
    ),
    options: mvd.WindowOptions(
      size: const Size(960, 720),
      minimumSize: const Size(480, 360),
      title: title.isEmpty ? 'mediaViewer'.tr() : title,
      backgroundColor: Colors.black,
      titleBarStyle: mvd.TitleBarStyle.normal,
      windowButtonVisibility: true,
    ),
  );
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
            flutter_localizations.GlobalMaterialLocalizations.delegate,
            flutter_localizations.GlobalCupertinoLocalizations.delegate,
          ],
          home: Builder(
            builder: (context) => CloudFileLightbox(
              items: items,
              initialIndex: initialIndex,
              heroTag: heroTag,
              sourcePost: sourcePost,
              allowWindowAction: false,
              onClose: () => mvd.MultiViewDesktop.of(context).closeWindow(),
              onOpenDetail: (item) {
                ref
                    .read(routerProvider)
                    .push(FileDetailRoute(id: item.id, sourcePost: sourcePost));
                mvd.MultiViewDesktop.of(context).closeWindow();
              },
            ),
          ),
        ),
      ),
    );
  }
}
