import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import 'package:collection/collection.dart';
import 'package:dropdown_button2/dropdown_button2.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_colorpicker/flutter_colorpicker.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:file_saver/file_saver.dart';
import 'package:island/core/database.dart';
import 'package:island/data/database.dart';
import 'package:island/core/network.dart';
import 'package:island/core/network/relay.dart';
import 'package:island/core/widgets/content/network_status_sheet.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/stellar_program_tab.dart';
import 'package:island/core/services/app_icon_service.dart';
import 'package:island/core/services/background_notification_service.dart';
import 'package:island/core/services/push_provider.dart';
import 'package:island/core/services/cache_service.dart';
import 'package:island/core/services/color_extraction.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/core/navigation/tab_destinations.dart';
import 'package:solsynth_express/solsynth_express.dart';
import 'package:island/activity/activity_rpc.dart';
import 'package:island/discovery/widgets/discovery_profile_sheet.dart';
import 'package:island/misc/connectivity_self_check_screen.dart';
import 'package:island/misc/widgets/relay_route_sheet.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:path_provider/path_provider.dart';
import 'package:open_file/open_file.dart';
import 'package:share_plus/share_plus.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:island/core/config.dart';
import 'package:island/core/theme.dart';
import 'package:island/drive/screens/file_pool.dart';
import 'package:island/plugins/screens/plugin_manager_screen.dart';
import 'package:island/route.gr.dart';

const EdgeInsets _kSettingsTilePadding = EdgeInsets.only(
  left: SolSpace.xxl,
  right: SolSpace.xl,
);

@RoutePage()
class SettingsScreen extends HookConsumerWidget {
  const SettingsScreen({super.key});

  String _getLanguageDisplayName(Locale locale) {
    switch ('${locale.languageCode}-${locale.countryCode}') {
      case 'en-US':
        return 'English (US)';
      case 'es-ES':
        return 'Español (España)';
      case 'ja-JP':
        return '日本語 (日本)';
      case 'ko-KR':
        return '한국어 (대한민국)';
      case 'zh-CN':
        return '简体中文';
      case 'zh-OG':
        return '文言文 (华夏)';
      case 'zh-TW':
        return '繁體中文 (台灣)';
      default:
        return '${locale.languageCode}-${locale.countryCode}';
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final prefs = ref.watch(sharedPreferencesProvider);
    final controller = TextEditingController(text: serverUrl);
    final settings = ref.watch(appSettingsProvider);
    final isDesktop =
        !kIsWeb && (Platform.isWindows || Platform.isMacOS || Platform.isLinux);
    final isMacos = !kIsWeb && Platform.isMacOS;
    final isIos = !kIsWeb && Platform.isIOS;
    final isWide = isWideScreen(context);
    // Shared tone for the whole top area (app bar + category tab strip) so the
    // gray tab strip doesn't sit under a lighter/white app bar.
    final topBarColor = Theme.of(
      context,
    ).colorScheme.surfaceContainerHighest.withOpacity(0.55);
    final pools = ref.watch(poolsProvider);
    final user = ref.watch(userInfoProvider);
    final pushDeliveryMode = ref.watch(pushDeliveryModeProvider);
    final isSwitchingPushMode = useState(false);
    final docBasepath = useState<String?>(null);
    final updateChecksEnabled = ref.watch(updateChecksEnabledProvider);
    final updateChannel = ref.watch(updateChannelProvider);
    final latestReleaseRefreshNonce = useState(0);
    final updateService = UpdateService(
      channel: updateChannel,
      productId: kDistributionProductId,
      enabled: updateChecksEnabled,
    );
    final latestRelease = useFuture(
      useMemoized(() => updateService.fetchLatestRelease(), [
        latestReleaseRefreshNonce.value,
        updateChecksEnabled,
        updateChannel,
      ]),
    );
    final remoteChannels = useFuture(
      useMemoized(
        () => isWindowsPackagedBuild
            ? Future.value(const <DistributionChannel>[])
            : UpdateService(productId: kDistributionProductId).fetchChannels(),
        const [],
      ),
    );

    useEffect(() {
      getApplicationSupportDirectory().then((dir) {
        docBasepath.value = dir.path;
      });
      return null;
    }, []);

    final availableChannels =
        remoteChannels.data ?? const <DistributionChannel>[];
    final updateChannelNames = <String>{
      kDefaultUpdateChannel,
      updateChannel,
      ...availableChannels.map((channel) => channel.name),
    }.toList();
    final selectedCategoryId = useState('Appearance');
    final searchQuery = useState('');
    final searchController = useTextEditingController();
    final searchFocusNode = useFocusNode();

    // A disabled dashboard is not a landing option: neither the picker nor a
    // stale stored `dashboard` value may point at it.
    final defaultScreenOptions = <String>[
      if (settings.dashboardEnabled) 'dashboard',
      'explore',
      'chat',
      'account',
    ];
    final defaultScreenValue =
        settings.defaultScreen != null &&
            defaultScreenOptions.contains(settings.defaultScreen)
        ? settings.defaultScreen!
        : defaultScreenOptions.first;

    final categories = <_SettingCategory>[];

    bool matchesQuery(_SettingCategory category, String query) {
      if (query.isEmpty) return true;
      final q = query.toLowerCase().trim();
      if (q.isEmpty) return true;

      bool hit(String value) => value.toLowerCase().contains(q);

      if (hit(category.title) || hit(category.getLocalizedTitle(context))) {
        return true;
      }

      for (final term in category.searchTerms) {
        if (hit(term)) return true;
        // Allow i18n keys in searchTerms so localized labels are searchable.
        final translated = term.tr();
        if (translated != term && hit(translated)) return true;
      }
      return false;
    }

    categories.add(
      _SettingCategory(
        icon: Symbols.palette,
        title: 'Appearance',
        localizedTitleKey: 'settingsAppearance',
        searchTerms: [
          'theme',
          'theme mode',
          'dark mode',
          'light mode',
          'color scheme',
          'seed color',
          'custom colors',
          'opacity',
          'card background',
          'transparent app bar',
          'display language',
          'locale',
          'system language',
          'window opacity',
          'custom fonts',
          'typeface',
          'font family',
          'link preview',
          'link collapse',
          'background image',
          'wallpaper',
          'generate color',
          'app icon',
          'alternate icon',
          'settingsDisplayLanguage',
          'settingsThemeMode',
          'settingsColorScheme',
          'settingsCustomColors',
          'settingsCardBackgroundOpacity',
          'settingsWindowOpacity',
          'settingsCustomFonts',
          'settingsLinkCollapseMode',
          'settingsBackgroundImage',
          'settingsBackgroundImageEnable',
          'settingsBackgroundImageClear',
          'settingsBackgroundGenerateColor',
          'seedColor',
          'bottom navigation',
          'navigation bar',
          'menu button',
          'burger menu',
          'drawer button',
          'hide on scroll',
          'scroll hide',
          'settingsBottomNavMenuButton',
          'settingsBottomNavHideOnScroll',
        ],
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsDisplayLanguage').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.translate),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<Locale?>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  ...EasyLocalization.of(context)!.supportedLocales.mapIndexed((
                    idx,
                    ele,
                  ) {
                    return DropdownItem<Locale?>(
                      value: ele,
                      child: Text(_getLanguageDisplayName(ele)).fontSize(14),
                    );
                  }),
                  DropdownItem<Locale?>(
                    value: null,
                    child: Text('languageFollowSystem').tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<Locale?>(
                  EasyLocalization.of(context)!.currentLocale,
                ),
                onChanged: (Locale? value) {
                  if (value != null) {
                    EasyLocalization.of(context)!.setLocale(value);
                  } else {
                    EasyLocalization.of(context)!.resetLocale();
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 160,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsThemeMode').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.dark_mode),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: 'system',
                    child: Text('settingsThemeModeSystem').tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'light',
                    child: Text('settingsThemeModeLight').tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'dark',
                    child: Text('settingsThemeModeDark').tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier(settings.themeMode),
                onChanged: (String? value) {
                  if (value != null) {
                    ref.read(appSettingsProvider.notifier).setThemeMode(value);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          const _SettingsSubheader('settingsColorScheme'),
          ListTile(
            title: Text('seedColor').tr(),
            contentPadding: _kSettingsTilePadding,
            trailing: GestureDetector(
              onTap: () {
                showDialog(
                  context: context,
                  builder: (context) {
                    Color selectedColor = settings.appColorScheme != null
                        ? Color(settings.appColorScheme!)
                        : Colors.indigo;

                    return AlertDialog(
                      title: Text('seedColor').tr(),
                      content: SingleChildScrollView(
                        child: ColorPicker(
                          paletteType: PaletteType.hsv,
                          enableAlpha: true,
                          showLabel: true,
                          hexInputBar: true,
                          pickerColor: selectedColor,
                          onColorChanged: (color) {
                            selectedColor = color;
                          },
                        ),
                      ),
                      actions: [
                        TextButton(
                          onPressed: () => Navigator.of(context).pop(),
                          child: Text('cancel').tr(),
                        ),
                        TextButton(
                          onPressed: () {
                            ref
                                .read(appSettingsProvider.notifier)
                                .setAppColorScheme(selectedColor.value);
                            Navigator.of(context).pop();
                          },
                          child: Text('confirm').tr(),
                        ),
                      ],
                    );
                  },
                );
              },
              child: Container(
                width: 24,
                height: 24,
                margin: EdgeInsets.symmetric(horizontal: 2, vertical: 8),
                decoration: BoxDecoration(
                  color: settings.appColorScheme != null
                      ? Color(settings.appColorScheme!)
                      : Colors.indigo,
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: Theme.of(
                      context,
                    ).colorScheme.outline.withOpacity(0.5),
                    width: 2,
                  ),
                ),
              ),
            ),
          ),
          ExpansionTile(
            title: Text('settingsCustomColors'.tr()),
            tilePadding: const EdgeInsets.fromLTRB(24, 0, 26, 0),
            children: [
              _ColorPickerTile(
                titleKey: 'settingsColorPrimary',
                color: settings.customColors?.primary != null
                    ? Color(settings.customColors!.primary!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(current.copyWith(primary: color?.value));
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorOnPrimary',
                color: settings.customColors?.onPrimary != null
                    ? Color(settings.customColors!.onPrimary!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(onPrimary: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorPrimaryContainer',
                color: settings.customColors?.primaryContainer != null
                    ? Color(settings.customColors!.primaryContainer!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(primaryContainer: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorSecondary',
                color: settings.customColors?.secondary != null
                    ? Color(settings.customColors!.secondary!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(secondary: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorOnSecondary',
                color: settings.customColors?.onSecondary != null
                    ? Color(settings.customColors!.onSecondary!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(onSecondary: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorSecondaryContainer',
                color: settings.customColors?.secondaryContainer != null
                    ? Color(settings.customColors!.secondaryContainer!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(secondaryContainer: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorTertiary',
                color: settings.customColors?.tertiary != null
                    ? Color(settings.customColors!.tertiary!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(tertiary: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorOnTertiary',
                color: settings.customColors?.onTertiary != null
                    ? Color(settings.customColors!.onTertiary!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(onTertiary: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorTertiaryContainer',
                color: settings.customColors?.tertiaryContainer != null
                    ? Color(settings.customColors!.tertiaryContainer!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(tertiaryContainer: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorSurface',
                color: settings.customColors?.surface != null
                    ? Color(settings.customColors!.surface!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(current.copyWith(surface: color?.value));
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorSurfaceContainerHighest',
                color: settings.customColors?.surfaceContainerHighest != null
                    ? Color(settings.customColors!.surfaceContainerHighest!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(surfaceContainerHighest: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorBackground',
                color: settings.customColors?.background != null
                    ? Color(settings.customColors!.background!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(
                        current.copyWith(background: color?.value),
                      );
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorOutline',
                color: settings.customColors?.outline != null
                    ? Color(settings.customColors!.outline!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(current.copyWith(outline: color?.value));
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorShadow',
                color: settings.customColors?.shadow != null
                    ? Color(settings.customColors!.shadow!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(current.copyWith(shadow: color?.value));
                },
              ),
              _ColorPickerTile(
                titleKey: 'settingsColorError',
                color: settings.customColors?.error != null
                    ? Color(settings.customColors!.error!)
                    : null,
                onColorChanged: (color) {
                  final current = settings.customColors ?? ThemeColors();
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomColors(current.copyWith(error: color?.value));
                },
              ),
              ListTile(
                title: Text('settingsResetCustomColors'.tr()),
                trailing: const Icon(Symbols.restart_alt).padding(right: 2),
                contentPadding: EdgeInsets.symmetric(horizontal: 24),
                onTap: () {
                  ref.read(appSettingsProvider.notifier).setCustomColors(null);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ],
          ),
          ListTile(
            isThreeLine: true,
            minLeadingWidth: 48,
            title: Text('settingsCardBackgroundOpacity').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.opacity),
            subtitle: Padding(
              padding: const EdgeInsets.only(top: 8),
              child: SliderTheme(
                data: SliderThemeData(
                  trackHeight: 2,
                  thumbShape: const RoundSliderThumbShape(
                    enabledThumbRadius: 8,
                  ),
                  overlayShape: const RoundSliderOverlayShape(
                    overlayRadius: 24,
                  ),
                  trackShape: RoundedRectSliderTrackShape(),
                ),
                child: Slider(
                  value: settings.cardTransparency,
                  min: 0.0,
                  max: 1.0,
                  year2023: true,
                  padding: EdgeInsets.only(right: 24),
                  label: '${(settings.cardTransparency * 100).round()}%',
                  onChanged: (value) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setAppTransparentBackground(value);
                  },
                ),
              ),
            ),
          ),
          if (isDesktop)
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsWindowOpacity').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.opacity),
              isThreeLine: true,
              subtitle: Padding(
                padding: const EdgeInsets.only(top: 8),
                child: SliderTheme(
                  data: SliderThemeData(
                    trackHeight: 2,
                    thumbShape: const RoundSliderThumbShape(
                      enabledThumbRadius: 8,
                    ),
                    overlayShape: const RoundSliderOverlayShape(
                      overlayRadius: 24,
                    ),
                    trackShape: RoundedRectSliderTrackShape(),
                  ),
                  child: Slider(
                    value: settings.windowOpacity,
                    min: 0.1,
                    max: 1.0,
                    year2023: true,
                    padding: EdgeInsets.only(right: 24),
                    label: '${(settings.windowOpacity * 100).round()}%',
                    onChanged: (value) {
                      ref
                          .read(appSettingsProvider.notifier)
                          .setWindowOpacity(value);
                    },
                  ),
                ),
              ),
            ),
          if (isDesktop) const Divider(height: 24),
          ListTile(
            isThreeLine: true,
            minLeadingWidth: 48,
            title: Text('settingsCustomFonts').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.font_download),
            subtitle: Padding(
              padding: const EdgeInsets.only(top: 6),
              child: TextField(
                controller: TextEditingController(text: settings.customFonts),
                decoration: InputDecoration(
                  hintText: 'Nunito, Arial, sans-serif',
                  helperText: 'settingsCustomFontsHelper'.tr(),
                  suffixIcon: IconButton(
                    icon: const Icon(Symbols.restart_alt),
                    onPressed: () {
                      ref
                          .read(appSettingsProvider.notifier)
                          .setCustomFonts(null);
                      showSnackBar('settingsApplied'.tr());
                    },
                  ),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                  ),
                  isDense: true,
                ),
                onSubmitted: (value) {
                  ref
                      .read(appSettingsProvider.notifier)
                      .setCustomFonts(value.isEmpty ? null : value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsLinkCollapseMode').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.unfold_more),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: 'expand',
                    child: Text(
                      'settingsLinkCollapseModeExpand',
                    ).tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'collapse',
                    child: Text(
                      'settingsLinkCollapseModeCollapse',
                    ).tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<String>(
                  settings.linkCollapseMode,
                ),
                onChanged: (String? value) {
                  if (value != null) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setLinkCollapseMode(value);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          if (!isWide)
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsBottomNavMenuButton').tr(),
              subtitle: Text(
                'settingsBottomNavMenuButtonHelper',
              ).tr().fontSize(12),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.menu_rounded),
              trailing: Switch(
                value: ref.watch(bottomNavMenuButtonVisibleProvider),
                onChanged: (value) {
                  ref
                      .read(bottomNavMenuButtonVisibleProvider.notifier)
                      .setVisible(value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
          if (!isWide)
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsBottomNavHideOnScroll').tr(),
              subtitle: Text(
                'settingsBottomNavHideOnScrollHelper',
              ).tr().fontSize(12),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.swap_vert),
              trailing: Switch(
                value: ref.watch(bottomNavHideOnScrollProvider),
                onChanged: (value) {
                  ref
                      .read(bottomNavHideOnScrollProvider.notifier)
                      .setEnabled(value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
          if (!kIsWeb && docBasepath.value != null) ...[
            const _SettingsSubheader('settingsCategoryBackground'),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsBackgroundImage').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.image),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () async {
                final imagePicker = ref.read(imagePickerProvider);
                final image = await imagePicker.pickImage(
                  source: ImageSource.gallery,
                );
                if (image == null) return;

                await File(
                  image.path,
                ).copy('${docBasepath.value}/$kAppBackgroundImagePath');
                prefs.setBool(kAppBackgroundStoreKey, true);
                ref.invalidate(backgroundImageFileProvider);
                if (context.mounted) {
                  showSnackBar('settingsApplied'.tr());
                }
              },
            ),
            FutureBuilder<bool>(
              future: File(
                '${docBasepath.value}/$kAppBackgroundImagePath',
              ).exists(),
              builder: (context, snapshot) {
                if (!snapshot.hasData || !snapshot.data!) {
                  return const SizedBox.shrink();
                }

                return Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    ListTile(
                      minLeadingWidth: 48,
                      title: Text('settingsBackgroundImageEnable').tr(),
                      contentPadding: _kSettingsTilePadding,
                      leading: const Icon(Symbols.hide_image),
                      trailing: Switch(
                        value: settings.showBackgroundImage,
                        onChanged: (value) {
                          ref
                              .read(appSettingsProvider.notifier)
                              .setShowBackgroundImage(value);
                        },
                      ),
                    ),
                    ListTile(
                      minLeadingWidth: 48,
                      title: Text('settingsBackgroundImageClear').tr(),
                      contentPadding: _kSettingsTilePadding,
                      leading: const Icon(Symbols.texture),
                      trailing: const Icon(Symbols.chevron_right),
                      onTap: () {
                        File(
                          '${docBasepath.value}/$kAppBackgroundImagePath',
                        ).deleteSync();
                        prefs.remove(kAppBackgroundStoreKey);
                        ref.invalidate(backgroundImageFileProvider);
                        if (context.mounted) {
                          showSnackBar('settingsApplied'.tr());
                        }
                      },
                    ),
                    ListTile(
                      minLeadingWidth: 48,
                      title: Text('settingsBackgroundGenerateColor').tr(),
                      contentPadding: _kSettingsTilePadding,
                      leading: const Icon(Symbols.format_color_fill),
                      trailing: const Icon(Symbols.chevron_right),
                      onTap: () async {
                        showLoadingModal(context);
                        final colors =
                            await ColorExtractionService.getColorsFromImage(
                              FileImage(
                                File(
                                  '${docBasepath.value}/$kAppBackgroundImagePath',
                                ),
                              ),
                            );
                        if (colors.isEmpty) {
                          if (context.mounted) hideLoadingModal(context);
                          showErrorAlert(
                            'settingsBackgroundGenerateColorFailed'.tr(),
                          );
                          return;
                        }
                        if (!context.mounted) return;
                        final colorScheme = ColorScheme.fromSeed(
                          seedColor: colors.first,
                        );
                        final color = colorScheme.primary;
                        ref
                            .read(appSettingsProvider.notifier)
                            .setAppColorScheme(color.value);
                        if (context.mounted) {
                          hideLoadingModal(context);
                          showSnackBar('settingsApplied'.tr());
                        }
                      },
                    ),
                  ],
                );
              },
            ),
          ],
          if (isIos || (!kIsWeb && Platform.isMacOS))
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsAppIcon').tr(),
              subtitle: Text(
                (!kIsWeb && Platform.isMacOS)
                    ? 'settingsAppIconHelperMac'.tr()
                    : 'settingsAppIconHelper'.tr(),
              ),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.app_shortcut),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () {
                showModalBottomSheet(
                  context: context,
                  isScrollControlled: true,
                  useSafeArea: true,
                  builder: (_) => const _AppIconSheet(),
                );
              },
            ),
        ],
      ),
    );

    categories.add(
      _SettingCategory(
        icon: Symbols.chat,
        title: 'Chat',
        localizedTitleKey: 'settingsCategoryChat',
        searchTerms: [
          'message style',
          'bubble',
          'compact',
          'attachments',
          'attachment preview',
          'enter to send',
          'grouped chat list',
          'chat event messages',
          'call window',
          'separate window',
          'desktop call window',
          'voice call',
          'voice processing',
          'software voice processing',
          'microphone',
          'obs',
          'screen capture',
          'settingsMessageDisplayStyle',
          'settingsAttachmentsListStyle',
          'settingsAttachmentsStyle',
          'settingsEnterToSend',
          'settingsGroupedChatList',
          'settingsShowChatEventMessages',
          'settingsDesktopUseSeparateCallWindow',
          'settingsMacosCallSoftwareVoiceProcessing',
          'settingsOutgoingCallKit',
          'settingsCalls',
        ],
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsMessageDisplayStyle').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.chat),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: 'bubble',
                    child: Text(
                      'settingsMessageDisplayStyleBubble',
                    ).tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'column',
                    child: Text(
                      'settingsMessageDisplayStyleColumn',
                    ).tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'compact',
                    child: Text(
                      'settingsMessageDisplayStyleCompact',
                    ).tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<String>(
                  settings.messageDisplayStyle,
                ),
                onChanged: (String? value) {
                  if (value != null) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setMessageDisplayStyle(value);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsAttachmentsListStyle').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.attachment),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: 'row',
                    child: Text(
                      'settingsAttachmentsListStyleRow',
                    ).tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'column',
                    child: Text(
                      'settingsAttachmentsListStyleColumn',
                    ).tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<String>(
                  settings.attachmentsListStyle,
                ),
                onChanged: (String? value) {
                  if (value != null) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setAttachmentsListStyle(value);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsAttachmentsStyle').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.image),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: 'large',
                    child: Text(
                      'settingsAttachmentPreviewLarge',
                    ).tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'small',
                    child: Text(
                      'settingsAttachmentPreviewSmall',
                    ).tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<String>(
                  settings.attachmentPreviewMode,
                ),
                onChanged: (String? value) {
                  if (value != null) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setAttachmentPreviewMode(value);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsEnterToSend').tr(),
            subtitle: isDesktop
                ? Text('settingsEnterToSendDesktopHint').tr().fontSize(12)
                : null,
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.send),
            trailing: Switch(
              value: settings.enterToSend,
              onChanged: (value) {
                ref.read(appSettingsProvider.notifier).setEnterToSend(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsGroupedChatList').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.chat),
            trailing: Switch(
              value: settings.groupedChatList,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setGroupedChatList(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: const Text('settingsShowChatEventMessages').tr(),
            subtitle: const Text('showChatEventsMessagesHelper').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.info),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: kChatEventMessageModeVerbose,
                    child: Text('settingsChatEventMessageModeVerbose').tr(),
                  ),
                  DropdownItem<String>(
                    value: kChatEventMessageModeImportant,
                    child: Text('settingsChatEventMessageModeImportant').tr(),
                  ),
                  DropdownItem<String>(
                    value: kChatEventMessageModeNone,
                    child: Text('settingsChatEventMessageModeNone').tr(),
                  ),
                ],
                valueListenable: ValueNotifier<String>(
                  settings.chatEventMessageMode,
                ),
                onChanged: (value) {
                  if (value == null) return;
                  ref
                      .read(appSettingsProvider.notifier)
                      .setChatEventMessageMode(value);
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          if (isDesktop || isIos) ...[
            const Divider(height: 24),
            const _SettingsSubheader('settingsCalls'),
            if (isDesktop) ...[
              ListTile(
                minLeadingWidth: 48,
                title: Text('settingsDesktopUseSeparateCallWindow').tr(),
                subtitle: Text(
                  'settingsDesktopUseSeparateCallWindowHelper'.tr(),
                ),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.open_in_new),
                trailing: Switch(
                  value: ref.watch(desktopUseSeparateCallWindowProvider),
                  onChanged: (value) {
                    ref
                        .read(desktopUseSeparateCallWindowProvider.notifier)
                        .setEnabled(value);
                    showSnackBar('settingsApplied'.tr());
                  },
                ),
              ),
              ListTile(
                minLeadingWidth: 48,
                title: Text('settingsDesktopCallOverlayAutoOpen').tr(),
                subtitle: Text('settingsDesktopCallOverlayAutoOpenHelper'.tr()),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.picture_in_picture_alt),
                trailing: Switch(
                  value: ref.watch(desktopCallOverlayAutoOpenProvider),
                  onChanged: (value) {
                    ref
                        .read(desktopCallOverlayAutoOpenProvider.notifier)
                        .setEnabled(value);
                    showSnackBar('settingsApplied'.tr());
                  },
                ),
              ),
              Builder(
                builder: (context) {
                  final overlayOpacity = ref.watch(
                    desktopCallOverlayOpacityProvider,
                  );
                  return ListTile(
                    minLeadingWidth: 48,
                    title: Text('settingsDesktopCallOverlayOpacity').tr(),
                    subtitle: Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: SliderTheme(
                        data: SliderThemeData(
                          trackHeight: 2,
                          thumbShape: const RoundSliderThumbShape(
                            enabledThumbRadius: 8,
                          ),
                          overlayShape: const RoundSliderOverlayShape(
                            overlayRadius: 24,
                          ),
                          trackShape: RoundedRectSliderTrackShape(),
                        ),
                        child: Slider(
                          value: overlayOpacity,
                          min: 0.2,
                          max: 1.0,
                          divisions: 16,
                          year2023: true,
                          padding: const EdgeInsets.only(right: 24),
                          label: '${(overlayOpacity * 100).round()}%',
                          onChanged: (value) {
                            ref
                                .read(
                                  desktopCallOverlayOpacityProvider.notifier,
                                )
                                .setOpacity(value);
                          },
                        ),
                      ),
                    ),
                    trailing: Text('${(overlayOpacity * 100).round()}%'),
                    contentPadding: _kSettingsTilePadding,
                    leading: const Icon(Symbols.opacity),
                  );
                },
              ),
              Builder(
                builder: (context) {
                  final overlayScale = ref.watch(
                    desktopCallOverlayScaleProvider,
                  );
                  return ListTile(
                    minLeadingWidth: 48,
                    title: Text('settingsDesktopCallOverlayScale').tr(),
                    subtitle: Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: SliderTheme(
                        data: SliderThemeData(
                          trackHeight: 2,
                          thumbShape: const RoundSliderThumbShape(
                            enabledThumbRadius: 8,
                          ),
                          overlayShape: const RoundSliderOverlayShape(
                            overlayRadius: 24,
                          ),
                          trackShape: RoundedRectSliderTrackShape(),
                        ),
                        child: Slider(
                          value: overlayScale,
                          min: 0.7,
                          max: 1.6,
                          divisions: 18,
                          year2023: true,
                          padding: const EdgeInsets.only(right: 24),
                          label: '${(overlayScale * 100).round()}%',
                          onChanged: (value) {
                            ref
                                .read(desktopCallOverlayScaleProvider.notifier)
                                .setScale(value);
                          },
                        ),
                      ),
                    ),
                    trailing: Text('${(overlayScale * 100).round()}%'),
                    contentPadding: _kSettingsTilePadding,
                    leading: const Icon(Symbols.photo_size_select_large),
                  );
                },
              ),
            ],
            if (isMacos)
              ListTile(
                minLeadingWidth: 48,
                title: Text('settingsMacosCallSoftwareVoiceProcessing').tr(),
                subtitle: Text(
                  'settingsMacosCallSoftwareVoiceProcessingHelper'.tr(),
                ),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.mic),
                trailing: Switch(
                  value: ref.watch(macosCallSoftwareVoiceProcessingProvider),
                  onChanged: (value) {
                    ref
                        .read(macosCallSoftwareVoiceProcessingProvider.notifier)
                        .setEnabled(value);
                    showSnackBar('settingsApplied'.tr());
                  },
                ),
              ),
            if (isIos)
              ListTile(
                minLeadingWidth: 48,
                title: Text('settingsOutgoingCallKit').tr(),
                subtitle: Text('settingsOutgoingCallKitHelper'.tr()),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.call),
                trailing: Switch(
                  value: settings.outgoingCallKitEnabled,
                  onChanged: (value) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setOutgoingCallKitEnabled(value);
                    showSnackBar('settingsApplied'.tr());
                  },
                ),
              ),
          ],
        ],
      ),
    );

    categories.add(
      _SettingCategory(
        icon: Symbols.notifications,
        title: 'Notifications',
        localizedTitleKey: 'settingsCategoryNotifications',
        searchTerms: [
          'sound effects',
          'festival features',
          'haptic feedback',
          'vibration',
          'friend status',
          'desktop notification',
          'firebase',
          'push',
          'background service',
          'sse',
          'polling',
          'settingsSoundEffects',
          'settingsFestivalFeatures',
          'settingsNotifyWithHaptic',
          'settingsFriendStatusDesktopNotification',
          'settingsDirectBackgroundPush',
        ],
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsSoundEffects').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.volume_up),
            trailing: Switch(
              value: settings.soundEffects,
              onChanged: (value) {
                ref.read(appSettingsProvider.notifier).setSoundEffects(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsFestivalFeatures').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.celebration),
            trailing: Switch(
              value: settings.festivalFeatures,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setFeativalFeatures(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsNotifyWithHaptic').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.vibration),
            trailing: Switch(
              value: settings.notifyWithHaptic,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setNotifyWithHaptic(value);
              },
            ),
          ),
          if (isDesktop)
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsFriendStatusDesktopNotification').tr(),
              subtitle: Text(
                'settingsFriendStatusDesktopNotificationHelper'.tr(),
              ).fontSize(12),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.notifications_active),
              trailing: Switch(
                value: settings.friendStatusDesktopNotification,
                onChanged: (value) {
                  ref
                      .read(appSettingsProvider.notifier)
                      .setFriendStatusDesktopNotification(value);
                },
              ),
            ),
          if (supportsBackgroundPushService)
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsDirectBackgroundPush').tr(),
              subtitle: Text(
                'settingsDirectBackgroundPushHelper'.tr(),
              ).fontSize(12),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.stream),
              trailing: Switch(
                value: pushDeliveryMode == PushDeliveryMode.backgroundStream,
                onChanged: isSwitchingPushMode.value
                    ? null
                    : (enabled) async {
                        isSwitchingPushMode.value = true;
                        try {
                          if (enabled) {
                            await deregisterFirebaseAndEnableBackgroundPush(
                              ref,
                            );
                            if (context.mounted) {
                              showSnackBar(
                                'settingsDirectBackgroundPushEnabled'.tr(),
                              );
                            }
                          } else {
                            await restoreFirebasePush(context, ref);
                            if (context.mounted) {
                              showSnackBar(
                                'settingsDirectBackgroundPushDisabled'.tr(),
                              );
                            }
                          }
                        } catch (err) {
                          showErrorAlert(err);
                        } finally {
                          if (context.mounted) {
                            isSwitchingPushMode.value = false;
                          }
                        }
                      },
              ),
            ),
        ],
      ),
    );

    if (isDesktop) {
      categories.add(
        _SettingCategory(
          icon: Symbols.desktop_windows,
          title: 'Desktop',
          localizedTitleKey: 'settingsDesktop',
          searchTerms: [
            'rpc server',
            'discord rpc',
            'settingsRpcServer',
            'settingsDesktopRpcServerEnabled',
            'window frame',
            'native frame',
            'title bar',
            'custom title bar',
            'os frame',
            'system window frame',
            'window decorations',
            'settingsWindowFrame',
            'settingsDesktopNativeWindowFrame',
            'settingsDesktopNativeWindowFrameHelper',
            'media viewer',
            'lightbox',
            'photo viewer',
            'video viewer',
            'separate window',
            'media window',
            'settingsMediaViewer',
            'settingsLightboxOpenMode',
            'settingsLightboxOpenModeInline',
            'settingsLightboxOpenModeWindow',
            'overlay',
            'floating',
            'task overlay',
            'notification overlay',
            'friend status overlay',
            'achievement overlay',
            'settingsOverlays',
            'settingsDesktopTaskOverlay',
            'settingsDesktopTaskOverlayHelper',
            'settingsDesktopNotificationOverlay',
            'settingsDesktopNotificationOverlayHelper',
          ],
          children: [
            const _SettingsSubheader('settingsWindowFrame'),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsDesktopNativeWindowFrame').tr(),
              subtitle: Text('settingsDesktopNativeWindowFrameHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.window),
              trailing: Switch(
                value: ref.watch(desktopNativeWindowFrameProvider),
                onChanged: (value) {
                  ref
                      .read(desktopNativeWindowFrameProvider.notifier)
                      .setEnabled(value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
            const Divider(height: 24),
            const _SettingsSubheader('settingsOverlays'),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsDesktopTaskOverlay').tr(),
              subtitle: Text('settingsDesktopTaskOverlayHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.progress_activity),
              trailing: Switch(
                value: ref.watch(desktopTaskOverlayProvider),
                onChanged: (value) {
                  ref
                      .read(desktopTaskOverlayProvider.notifier)
                      .setEnabled(value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsDesktopNotificationOverlay').tr(),
              subtitle: Text('settingsDesktopNotificationOverlayHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.notifications_active),
              trailing: Switch(
                value: ref.watch(desktopNotificationOverlayProvider),
                onChanged: (value) {
                  ref
                      .read(desktopNotificationOverlayProvider.notifier)
                      .setEnabled(value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
            const Divider(height: 24),
            const _SettingsSubheader('settingsMediaViewer'),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsLightboxOpenMode').tr(),
              subtitle: Text('settingsLightboxOpenModeHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.photo_library),
              trailing: DropdownButtonHideUnderline(
                child: DropdownButton2<String>(
                  underline: const SizedBox.shrink(),
                  isExpanded: true,
                  items: [
                    DropdownItem<String>(
                      value: kLightboxOpenModeInline,
                      child: Text(
                        'settingsLightboxOpenModeInline',
                      ).tr().fontSize(14),
                    ),
                    DropdownItem<String>(
                      value: kLightboxOpenModeWindow,
                      child: Text(
                        'settingsLightboxOpenModeWindow',
                      ).tr().fontSize(14),
                    ),
                  ],
                  valueListenable: ValueNotifier<String>(
                    ref.watch(lightboxOpenModeProvider),
                  ),
                  onChanged: (value) {
                    if (value == null) return;
                    ref.read(lightboxOpenModeProvider.notifier).setMode(value);
                    showSnackBar('settingsApplied'.tr());
                  },
                  buttonStyleData: const ButtonStyleData(
                    padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                    height: 40,
                    width: 160,
                  ),
                ),
              ),
            ),
            const Divider(height: 24),
            const _SettingsSubheader('settingsRpcServer'),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsDesktopRpcServerEnabled').tr(),
              subtitle: Text('settingsDesktopRpcServerEnabledHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.dns),
              trailing: Switch(
                value: ref.watch(desktopRpcServerEnabledProvider),
                onChanged: (value) {
                  ref.read(rpcServerStateProvider.notifier).toggleServer(value);
                  showSnackBar('settingsApplied'.tr());
                },
              ),
            ),
            _DesktopRpcServerPreview(),
          ],
        ),
      );
    }
    categories.add(
      _SettingCategory(
        icon: Symbols.link,
        title: 'Connection',
        localizedTitleKey: 'settingsCategoryConnection',
        searchTerms: [
          'server url',
          'media proxy',
          'image compression',
          'compression quality',
          'compressionSettings',
          'compressionQuality',
          'default pool',
          'ip override',
          'dns override',
          'mixed domains',
          'override entries',
          'speed test',
          'cloudflare',
          'connectivity',
          'self check',
          'health check',
          'connection status',
          'network status',
          'data saving',
          'weak connection',
          'periodic sync',
          'chat recovery',
          'settingsServerUrl',
          'settingsMediaProxy',
          'settingsIpOverride',
          'relay',
          'relay route',
          'settingsRelayRoute',
          'settingsIpOverrideDomains',
          'settingsIpOverrideEntries',
          'cfIpSpeedTest',
          'connectivitySelfCheck',
          'settingsDefaultPool',
          'settingsConnectionStatus',
          'settingsDataSavingMode',
        ],
        children: [
          ListTile(
            isThreeLine: true,
            minLeadingWidth: 48,
            title: Text('settingsServerUrl').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.link),
            subtitle: Padding(
              padding: const EdgeInsets.only(top: 6),
              child: TextField(
                controller: controller,
                decoration: InputDecoration(
                  hintText: kNetworkServerDefault,
                  suffixIcon: IconButton(
                    icon: const Icon(Symbols.restart_alt),
                    onPressed: () {
                      controller.text = kNetworkServerDefault;
                      prefs.setString(
                        kNetworkServerStoreKey,
                        kNetworkServerDefault,
                      );
                      ref.invalidate(serverUrlProvider);
                      refreshNetworkClients(ref);
                      showSnackBar('settingsApplied'.tr());
                    },
                  ),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                  ),
                  isDense: true,
                ),
                onSubmitted: (value) {
                  if (value.isNotEmpty) {
                    prefs.setString(kNetworkServerStoreKey, value);
                    ref.invalidate(serverUrlProvider);
                    refreshNetworkClients(ref);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
              ),
            ),
          ),
          Builder(
            builder: (context) {
              final relay = ref.watch(activeRelayRouteProvider);
              return ListTile(
                minLeadingWidth: 48,
                title: Text('settingsRelayRoute').tr(),
                subtitle: Text(
                  relay == null
                      ? 'settingsRelayRouteDirectHelper'.tr()
                      : relay.region.trim().isEmpty
                      ? 'settingsRelayRouteViaHost'.tr(
                          args: [relay.displayHost],
                        )
                      : 'settingsRelayRouteVia'.tr(
                          args: [
                            relay.displayHost,
                            relayDisplayName(relay.region, relay.host),
                          ],
                        ),
                ),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.route),
                trailing: const Icon(Symbols.chevron_right),
                onTap: () {
                  showModalBottomSheet(
                    context: context,
                    isScrollControlled: true,
                    useSafeArea: true,
                    builder: (_) => const RelayRouteSheet(),
                  );
                },
              );
            },
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsMediaProxy').tr(),
            subtitle: Text('settingsMediaProxyHelper'.tr()),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.speed),
            trailing: Switch(
              value: settings.mediaProxyEnabled,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setMediaProxyEnabled(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('compressionSettings').tr(),
            subtitle: Text('compressionHint').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.compress),
            trailing: Switch(
              value: settings.imageCompressionEnabled,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setImageCompressionEnabled(value);
              },
            ),
          ),
          if (settings.imageCompressionEnabled)
            ListTile(
              isThreeLine: true,
              minLeadingWidth: 48,
              title: Text('compressionQuality').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.tune),
              subtitle: Padding(
                padding: const EdgeInsets.only(top: 8),
                child: SliderTheme(
                  data: SliderThemeData(year2023: true),
                  child: Slider(
                    padding: .zero,
                    value: settings.imageCompressionQuality.toDouble(),
                    min: 10,
                    max: 100,
                    divisions: 18,
                    label: '${settings.imageCompressionQuality}%',
                    onChanged: (value) {
                      ref
                          .read(appSettingsProvider.notifier)
                          .setImageCompressionQuality(value.round());
                    },
                  ),
                ),
              ),
            ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsDataSavingMode').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.data_saver_on_rounded),
            trailing: Switch(
              value: settings.dataSavingMode,
              onChanged: (value) {
                ref.read(appSettingsProvider.notifier).setDataSavingMode(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsWeakConnectionMode').tr(),
            subtitle: Text(
              'settingsWeakConnectionModeHelper',
            ).tr().fontSize(12),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.network_check),
            trailing: Switch(
              value: settings.weakConnectionMode,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setWeakConnectionMode(value);
              },
            ),
          ),
          const Divider(height: 24),
          const _SettingsSubheader('settingsIpOverride'),
          Builder(
            builder: (context) {
              final ipOverrideMode = ref.watch(ipOverrideModeProvider);
              return ListTile(
                minLeadingWidth: 48,
                title: Text('settingsIpOverride').tr(),
                subtitle: Text(
                  'settingsIpOverrideModeHelper'.tr(
                    args: [_ipOverrideModeLabel(ipOverrideMode)],
                  ),
                ),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.dns),
                trailing: const Icon(Symbols.chevron_right),
                onTap: () {
                  showModalBottomSheet(
                    context: context,
                    isScrollControlled: true,
                    useSafeArea: true,
                    builder: (_) => _IpOverrideModeSheet(ref: ref),
                  );
                },
              );
            },
          ),
          Builder(
            builder: (context) {
              final domains = ref.watch(ipOverrideDomainsProvider);
              return ListTile(
                minLeadingWidth: 48,
                title: Text('settingsIpOverrideDomains').tr(),
                subtitle: Text(
                  domains.isNotEmpty
                      ? domains.join(', ')
                      : 'settingsIpOverrideDomainsHelper'.tr(),
                ),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.edit),
                trailing: const Icon(Symbols.chevron_right),
                onTap: () {
                  _showIpOverrideDomainsEditor(context, ref);
                },
              );
            },
          ),
          Builder(
            builder: (context) {
              final ipOverrideSettings = ref.watch(ipOverrideSettingsProvider);
              return ListTile(
                minLeadingWidth: 48,
                title: Text('settingsIpOverrideEntries').tr(),
                subtitle: Text(
                  ipOverrideSettings.overrides.isNotEmpty
                      ? ipOverrideSettings.overrides
                            .map(
                              (entry) => entry.port == null
                                  ? entry.ip
                                  : '${entry.ip}:${entry.port}',
                            )
                            .join(', ')
                      : 'settingsIpOverrideEntriesEmpty'.tr(),
                ),
                contentPadding: _kSettingsTilePadding,
                leading: const Icon(Symbols.edit),
                trailing: const Icon(Symbols.chevron_right),
                onTap: () {
                  _showIpOverrideEntriesEditor(context, ref);
                },
              );
            },
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('cfIpSpeedTest').tr(),
            subtitle: Text('cfIpSpeedTestSubtitle').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.speed),
            trailing: const Icon(Symbols.chevron_right),
            onTap: () {
              context.router.push(const CfIpSpeedTestRoute());
            },
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('connectivitySelfCheck').tr(),
            subtitle: Text('connectivitySelfCheckSubtitle').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.health_and_safety),
            trailing: const Icon(Symbols.chevron_right),
            onTap: () {
              Navigator.push(
                context,
                MaterialPageRoute(
                  builder: (_) => const ConnectivitySelfCheckScreen(),
                ),
              );
            },
          ),
          if (user.value != null)
            pools.when(
              data: (data) {
                final validPools = data;
                final currentPoolId = resolveDefaultPoolId(
                  ref.read(appSettingsProvider),
                  data,
                );

                return ListTile(
                  isThreeLine: true,
                  minLeadingWidth: 48,
                  title: Text('settingsDefaultPool').tr(),
                  contentPadding: _kSettingsTilePadding,
                  leading: const Icon(Symbols.cloud),
                  subtitle: Text(
                    'settingsDefaultPoolHelper'.tr(),
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                  trailing: DropdownButtonHideUnderline(
                    child: DropdownButton2<String>(
                      underline: const SizedBox.shrink(),
                      isExpanded: true,
                      items: validPools.map((p) {
                        return DropdownItem<String>(
                          value: p.id,
                          child: Tooltip(
                            message: p.name,
                            child: Text(
                              p.name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ).fontSize(14),
                          ),
                        );
                      }).toList(),
                      valueListenable: ValueNotifier<String?>(currentPoolId),
                      onChanged: (value) {
                        ref
                            .read(appSettingsProvider.notifier)
                            .setDefaultPoolId(value);
                        showSnackBar('settingsApplied'.tr());
                      },
                      buttonStyleData: const ButtonStyleData(
                        padding: EdgeInsets.symmetric(
                          horizontal: 16,
                          vertical: 5,
                        ),
                        height: 40,
                        width: 120,
                      ),
                    ),
                  ),
                );
              },
              loading: () => ListTile(
                minLeadingWidth: 48,
                title: Text('loading'.tr()),
                leading: const CircularProgressIndicator(),
              ),
              error: (err, st) => ListTile(
                minLeadingWidth: 48,
                title: Text('settingsDefaultPool').tr(),
                subtitle: Text('errorGeneric'.tr(args: ['$err'])),
                leading: const Icon(Symbols.error, color: Colors.red),
              ),
            ),
          const Divider(height: 24),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsConnectionStatus'.tr()),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.wifi),
            trailing: const Icon(Symbols.chevron_right),
            onTap: () {
              showModalBottomSheet(
                context: context,
                isScrollControlled: true,
                builder: (context) => NetworkStatusSheet(),
              );
            },
          ),
        ],
      ),
    );

    categories.add(
      _SettingCategory(
        icon: Symbols.tune,
        title: 'General',
        localizedTitleKey: 'settingsCategoryGeneral',
        searchTerms: [
          'disable animation',
          'reduce motion',
          'developer mode',
          'debug',
          'default screen',
          'home screen',
          'startup',
          'dashboard',
          'disable dashboard',
          'hide dashboard',
          'settingsDashboardEnabled',
          'settingsDashboardEnabledHelper',
          'search engine',
          'web search',
          'weather',
          'geolocation',
          'location services',
          'gps',
          'ip location',
          'auto upload',
          'automatic upload',
          'upload attachments',
          'settingsDisableAnimation',
          'settingsDefaultScreen',
          'settingsWeatherNoGeolocation',
          'settingsWeatherNoGeolocationHelper',
          'settingsAutoUploadAttachments',
          'settingsAutoUploadAttachmentsHelper',
        ],
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsDisableAnimation').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.animation),
            trailing: Switch(
              value: settings.disableAnimation,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setDisableAnimation(value);
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsDeveloperMode').tr(),
            subtitle: Text('settingsDeveloperModeHelper').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.developer_mode),
            trailing: Switch(
              value: ref.watch(developerModeProvider),
              onChanged: kDebugMode
                  ? null
                  : (value) {
                      ref
                          .read(appSettingsProvider.notifier)
                          .setDeveloperMode(value);
                    },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsDefaultScreen').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.home),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  ...defaultScreenOptions.map(
                    (screen) => DropdownItem<String>(
                      value: screen,
                      child: Text(screen).tr().fontSize(14),
                    ),
                  ),
                ],
                valueListenable: ValueNotifier<String>(defaultScreenValue),
                onChanged: (String? value) {
                  if (value != null) {
                    ref
                        .read(appSettingsProvider.notifier)
                        .setDefaultScreen(value);
                    showSnackBar('settingsApplied'.tr());
                  }
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsDashboardEnabled').tr(),
            subtitle: Text('settingsDashboardEnabledHelper').tr().fontSize(12),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.dashboard_rounded),
            trailing: Switch(
              value: settings.dashboardEnabled,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setDashboardEnabled(value);
                showSnackBar('settingsApplied'.tr());
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsWeatherNoGeolocation').tr(),
            subtitle: Text('settingsWeatherNoGeolocationHelper').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.location_off),
            trailing: Switch(
              value: settings.weatherNoGeolocation,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setWeatherNoGeolocation(value);
                showSnackBar('settingsApplied'.tr());
              },
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsAutoUploadAttachments').tr(),
            subtitle: Text('settingsAutoUploadAttachmentsHelper').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.cloud_upload),
            trailing: Switch(
              value: settings.autoUploadAttachments,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setAutoUploadAttachments(value);
                showSnackBar('settingsApplied'.tr());
              },
            ),
          ),
        ],
      ),
    );

    // Which destinations the bottom bar and the rail carry used to be a
    // "Customize Navigation" entry inside the drawer (and the expanded rail);
    // the navigation surfaces are now purely for navigating, so the editor
    // lives here.
    categories.add(
      _SettingCategory(
        icon: Symbols.bottom_navigation,
        title: 'Navigation',
        localizedTitleKey: 'settingsCategoryNavigation',
        searchTerms: [
          'navigation',
          'rail',
          'side bar',
          'bottom navigation',
          'tab bar',
          'customize navigation',
          'restore defaults',
          'settingsCategoryNavigation',
          'customizeNavigation',
          'customizeNavigationHelper',
          'bottomNavigation',
          'railNavigation',
        ],
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('customizeNavigation').tr(),
            subtitle: Text('customizeNavigationHelper').tr().fontSize(12),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.tune_rounded),
            trailing: const Icon(Symbols.chevron_right),
            onTap: () {
              showModalBottomSheet(
                context: context,
                isScrollControlled: true,
                useSafeArea: true,
                useRootNavigator: true,
                builder: (_) => const NavigationCustomizationSheet(),
              );
            },
          ),
        ],
      ),
    );

    final exploreSettings = settings.exploreSettings;

    // The explore timeline algorithm (section, ranking, aggressive mode) and
    // the persistent subscription filters used to live in a sheet on the
    // explore screen; they are global preferences, so they belong here.
    categories.add(
      _SettingCategory(
        icon: Symbols.explore,
        title: 'Explore',
        localizedTitleKey: 'settingsCategoryExplore',
        searchTerms: [
          'explore',
          'timeline',
          'feed',
          'algorithm',
          'ranking',
          'preferred',
          'personalized',
          'top',
          'latest',
          'aggressive mode',
          'discovery profile',
          'subscription filters',
          'categories',
          'tags',
          'settingsCategoryExplore',
          'settingsExploreSection',
          'settingsExploreSectionHelper',
          'explorePreferred',
          'exploreAggressiveMode',
          'exploreAggressiveModeDescription',
          'exploreDiscoveryProfile',
          'exploreDiscoveryProfileDescription',
          'exploreModePersonalized',
          'exploreModeTop',
          'exploreModeLatest',
        ],
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsExploreSection').tr(),
            subtitle: Text('settingsExploreSectionHelper').tr().fontSize(12),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.segment),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String?>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String?>(
                    value: null,
                    child: Text('explore').tr().fontSize(14),
                  ),
                  DropdownItem<String?>(
                    value: 'subscriptions',
                    child: Text('exploreFilterSubscriptions').tr().fontSize(14),
                  ),
                  DropdownItem<String?>(
                    value: 'friends',
                    child: Text('exploreFilterFriends').tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<String?>(exploreSettings.filter),
                onChanged: (value) {
                  ref
                      .read(appSettingsProvider.notifier)
                      .setExploreSettings(
                        exploreSettings.copyWith(filter: value),
                      );
                  showSnackBar('settingsApplied'.tr());
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 160,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('explorePreferred').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.tune),
            trailing: DropdownButtonHideUnderline(
              child: DropdownButton2<String>(
                underline: const SizedBox.shrink(),
                isExpanded: true,
                items: [
                  DropdownItem<String>(
                    value: 'personalized',
                    child: Text('exploreModePersonalized').tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'top',
                    child: Text('exploreModeTop').tr().fontSize(14),
                  ),
                  DropdownItem<String>(
                    value: 'latest',
                    child: Text('exploreModeLatest').tr().fontSize(14),
                  ),
                ],
                valueListenable: ValueNotifier<String>(exploreSettings.mode),
                onChanged: (value) {
                  if (value == null) return;
                  ref
                      .read(appSettingsProvider.notifier)
                      .setExploreSettings(
                        exploreSettings.copyWith(mode: value),
                      );
                  showSnackBar('settingsApplied'.tr());
                },
                buttonStyleData: const ButtonStyleData(
                  padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                  height: 40,
                  width: 140,
                ),
              ),
            ),
          ),
          ListTile(
            minLeadingWidth: 48,
            title: Text('exploreAggressiveMode').tr(),
            subtitle: Text(
              'exploreAggressiveModeDescription',
            ).tr().fontSize(12),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.bolt),
            trailing: Switch(
              value: exploreSettings.aggressiveMode,
              onChanged: (value) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setExploreSettings(
                      exploreSettings.copyWith(aggressiveMode: value),
                    );
                showSnackBar('settingsApplied'.tr());
              },
            ),
          ),
          if (exploreSettings.mode == 'personalized')
            ListTile(
              minLeadingWidth: 48,
              title: Text('exploreDiscoveryProfile').tr(),
              subtitle: Text(
                'exploreDiscoveryProfileDescription',
              ).tr().fontSize(12),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.mindfulness),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () => showDiscoveryProfileSheet(context),
            ),
        ],
      ),
    );

    categories.add(
      _SettingCategory(
        icon: Symbols.storage,
        title: 'Storage',
        localizedTitleKey: 'settingsStorage',
        searchTerms: [
          'cache',
          'disk space',
          'database',
          'clear cache',
          'reset database',
          'export database',
          'sqlite',
          'settingsClearCache',
          'settingsChatRoomStorage',
          'settingsDatabaseExport',
        ],
        children: [_StorageSettingsSection()],
      ),
    );

    categories.add(
      _SettingCategory(
        icon: Symbols.update,
        title: 'Update',
        localizedTitleKey: 'settingsUpdate',
        searchTerms: [
          'release',
          'version',
          'force update',
          'cleanup',
          'github',
          'check for updates',
          'settingsCheckForUpdates',
          'settingsGithubLatestVersion',
          'settingsCleanPreviousUpdates',
        ],
        children: [
          if (isWindowsPackagedBuild)
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsStoreManagedUpdates').tr(),
              subtitle: Text('settingsStoreManagedUpdatesHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.storefront),
            )
          else ...[
            const _SettingsSubheader('settingsCheckForUpdatesSection'),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsCheckForUpdates').tr(),
              subtitle: Text('settingsCheckForUpdatesHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.update),
              trailing: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Switch(
                    value: updateChecksEnabled,
                    onChanged: (value) {
                      ref
                          .read(updateChecksEnabledProvider.notifier)
                          .setEnabled(value);
                    },
                  ),
                  IconButton(
                    icon: const Icon(Symbols.refresh),
                    tooltip: 'refresh'.tr(),
                    onPressed: () {
                      latestReleaseRefreshNonce.value++;
                    },
                  ),
                ],
              ),
              onTap: () async {
                await UpdateService(
                  channel: updateChannel,
                  productId: kDistributionProductId,
                  enabled: true,
                ).checkForUpdates(context);
              },
            ),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsReleaseChannel').tr(),
              subtitle:
                  remoteChannels.connectionState == ConnectionState.waiting
                  ? Text('settingsReleaseChannelFetching'.tr())
                  : remoteChannels.hasError
                  ? Text('settingsReleaseChannelFetchFailed'.tr())
                  : null,
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.tune),
              trailing: DropdownButtonHideUnderline(
                child: DropdownButton2<String>(
                  underline: const SizedBox.shrink(),
                  isExpanded: true,
                  items: updateChannelNames
                      .map(
                        (name) => DropdownItem<String>(
                          value: name,
                          child: Text(
                            availableChannels
                                    .firstWhereOrNull(
                                      (channel) => channel.name == name,
                                    )
                                    ?.label() ??
                                name,
                          ).fontSize(14),
                        ),
                      )
                      .toList(),
                  valueListenable: ValueNotifier<String>(updateChannel),
                  onChanged: (value) {
                    if (value != null) {
                      ref
                          .read(updateChannelProvider.notifier)
                          .setChannel(value);
                    }
                  },
                  buttonStyleData: const ButtonStyleData(
                    padding: EdgeInsets.symmetric(horizontal: 16, vertical: 5),
                    height: 40,
                    width: 140,
                  ),
                ),
              ),
            ),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsGithubLatestVersion').tr(),
              subtitle: latestRelease.connectionState == ConnectionState.waiting
                  ? Text('settingsGithubLatestVersionLoading').tr()
                  : latestRelease.hasError
                  ? Text('settingsGithubLatestVersionUnavailable').tr()
                  : Text(
                      '${'settingsGithubLatestVersionValue'.tr()}: ${latestRelease.data?.tagName ?? '-'}',
                    ),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.cloud_download),
              trailing: const Icon(Symbols.chevron_right),
              onTap: latestRelease.data == null
                  ? null
                  : () async {
                      await updateService.showUpdateSheet(
                        context,
                        latestRelease.data!,
                      );
                    },
            ),
            ListTile(
              minLeadingWidth: 48,
              title: Text('settingsCleanPreviousUpdates').tr(),
              subtitle: Text('settingsCleanPreviousUpdatesHelper').tr(),
              contentPadding: _kSettingsTilePadding,
              leading: const Icon(Symbols.cleaning_services),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () async {
                final cleaned = await UpdateService()
                    .cleanupPreviousUpdateArtifacts();
                if (!context.mounted) return;
                showSnackBar(
                  cleaned == 0
                      ? 'settingsCleanPreviousUpdatesNone'.tr()
                      : 'settingsCleanPreviousUpdatesDone'.tr(
                          args: ['$cleaned'],
                        ),
                );
              },
            ),
          ],
        ],
      ),
    );

    categories.add(
      _SettingCategory(
        icon: Symbols.extension,
        title: 'Plugins',
        localizedTitleKey: 'settingsCategoryPlugins',
        searchTerms: [
          'plugins',
          'javascript',
          'scripts',
          'extensions',
          'automation',
          'hooks',
          'commands',
          'events',
          'settingsManagePlugins',
        ],
        embedInWide: isWide,
        wideContent: (context) => const PluginManagerContent(),
        children: [
          ListTile(
            minLeadingWidth: 48,
            title: Text('settingsManagePlugins').tr(),
            subtitle: Text('settingsManagePluginsDescription').tr(),
            contentPadding: _kSettingsTilePadding,
            leading: const Icon(Symbols.extension),
            trailing: const Icon(Symbols.chevron_right),
            onTap: () {
              showModalBottomSheet(
                context: context,
                isScrollControlled: true,
                useSafeArea: true,
                builder: (_) => SheetScaffold(
                  titleText: 'Plugins',
                  heightFactor: 0.85,
                  child: const PluginManagerContent(),
                ),
              );
            },
          ),
        ],
      ),
    );

    Widget buildSettingsList(
      BoxConstraints constraints,
      List<_SettingCategory> visibleCategories,
      _SettingCategory selectedCategory,
    ) {
      void selectCategory(_SettingCategory category) {
        selectedCategoryId.value = category.title;
      }

      if (isWide) {
        final colorScheme = Theme.of(context).colorScheme;
        return SizedBox(
          height: constraints.maxHeight,
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(
                width: 240,
                child: Material(
                  color: colorScheme.surfaceContainerLow,
                  child: ListView.builder(
                    padding: const EdgeInsets.fromLTRB(12, 12, 12, 24),
                    itemCount: visibleCategories.length,
                    itemBuilder: (context, i) {
                      final category = visibleCategories[i];
                      final selected = selectedCategory.title == category.title;
                      return Padding(
                        padding: const EdgeInsets.only(bottom: 4),
                        child: ListTile(
                          selected: selected,
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                          selectedTileColor: colorScheme.primaryContainer
                              .withOpacity(0.45),
                          leading: Icon(
                            category.icon,
                            color: selected
                                ? colorScheme.onPrimaryContainer
                                : colorScheme.onSurfaceVariant,
                          ),
                          title: Text(
                            category.getLocalizedTitle(context),
                            style: TextStyle(
                              fontWeight: selected
                                  ? FontWeight.w600
                                  : FontWeight.w500,
                              color: selected
                                  ? colorScheme.onPrimaryContainer
                                  : colorScheme.onSurface,
                            ),
                          ),
                          visualDensity: VisualDensity.compact,
                          onTap: () => selectCategory(category),
                        ),
                      );
                    },
                  ),
                ),
              ),
              Expanded(
                child:
                    selectedCategory.embedInWide &&
                        selectedCategory.wideContent != null
                    ? selectedCategory.wideContent!(context)
                    : SingleChildScrollView(
                        padding: const EdgeInsets.only(bottom: 24),
                        child: _SettingsSection(
                          title: selectedCategory.title,
                          localizedTitleKey: selectedCategory.localizedTitleKey,
                          children: selectedCategory.children,
                        ),
                      ),
              ),
            ],
          ),
        );
      }

      // Narrow layout with category tabs
      final selectedIndex = visibleCategories.indexOf(selectedCategory);
      // Key only on the set of visible categories, not on the current selection.
      // Tapping a tab changes `selectedCategory`, so including it here used to
      // recreate the DefaultTabController on every tap, resetting its animation
      // to the end value and making the tab indicator jump instead of slide.
      final tabBarKey = ValueKey(
        visibleCategories.map((category) => category.title).join('|'),
      );
      return Column(
        children: [
          Material(
            color: topBarColor,
            child: DefaultTabController(
              key: tabBarKey,
              length: visibleCategories.length,
              initialIndex: selectedIndex,
              child: TabBar(
                isScrollable: true,
                tabAlignment: TabAlignment.start,
                onTap: (index) => selectCategory(visibleCategories[index]),
                tabs: visibleCategories
                    .map(
                      (category) => Tab(
                        icon: Icon(category.icon, size: 20),
                        text: category.getLocalizedTitle(context),
                      ),
                    )
                    .toList(),
              ),
            ),
          ),
          Expanded(
            child: AnimatedSwitcher(
              duration: const Duration(milliseconds: 200),
              switchInCurve: Curves.easeOut,
              switchOutCurve: Curves.easeIn,
              layoutBuilder: (currentChild, previousChildren) => Stack(
                fit: StackFit.expand,
                children: [...previousChildren, ?currentChild],
              ),
              child: KeyedSubtree(
                key: ValueKey(selectedCategory.title),
                child: selectedCategory.wideContent != null
                    ? selectedCategory.wideContent!(context)
                    : SingleChildScrollView(
                        padding: const EdgeInsets.only(bottom: 24),
                        child: _SettingsSection(
                          title: selectedCategory.title,
                          localizedTitleKey: selectedCategory.localizedTitleKey,
                          children: selectedCategory.children,
                        ),
                      ),
              ),
            ),
          ),
        ],
      );
    }

    // Center the search field in the app bar. Keep the left and right margins
    // symmetric so the field stays visually centered even with the leading
    // back button.
    final searchBarWidth = math.min(
      420.0,
      math.max(160.0, MediaQuery.sizeOf(context).width - 144),
    );

    return AppScaffold(
      isNoBackground: false,
      appBar: AppBar(
        centerTitle: true,
        title: SizedBox(
          width: searchBarWidth,
          child: SearchBar(
            controller: searchController,
            focusNode: searchFocusNode,
            constraints: const BoxConstraints(minHeight: 36),
            // Flat, shadowless search field so it blends into the app bar
            // instead of floating above it with the default M3 elevation
            // (6dp + shadow).
            elevation: const WidgetStatePropertyAll(0),
            shadowColor: const WidgetStatePropertyAll(Colors.transparent),
            surfaceTintColor: const WidgetStatePropertyAll(Colors.transparent),
            // One tone deeper than the surrounding top bar so the field still
            // reads clearly against the unified gray background.
            backgroundColor: WidgetStatePropertyAll(
              Theme.of(context).colorScheme.surfaceContainerHighest,
            ),
            hintText: 'searchSettings'.tr(),
            hintStyle: WidgetStatePropertyAll(
              TextStyle(
                fontSize: 14,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
            textStyle: const WidgetStatePropertyAll(TextStyle(fontSize: 14)),
            onTapOutside: (_) => searchFocusNode.unfocus(),
            trailing: [
              if (searchQuery.value.isNotEmpty)
                IconButton(
                  onPressed: () {
                    searchController.clear();
                    searchQuery.value = '';
                    searchFocusNode.unfocus();
                  },
                  icon: Icon(
                    Symbols.close,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(),
                  visualDensity: VisualDensity.compact,
                ),
            ],
            onChanged: (value) => searchQuery.value = value,
            leading: Icon(
              Symbols.search,
              size: 20,
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        leading: const AutoLeadingButton(),
        elevation: 0,
        // Match the category tab strip so the entire top reads as one surface.
        backgroundColor: topBarColor,
        surfaceTintColor: Colors.transparent,
        scrolledUnderElevation: 0,
      ),
      body: LayoutBuilder(
        builder: (context, constraints) {
          final filteredCategories = categories
              .where((category) => matchesQuery(category, searchQuery.value))
              .toList();

          if (filteredCategories.isEmpty) {
            return EmptyState(
              icon: Symbols.search_off,
              title: 'searchSettingsNoResults'.tr(),
            );
          }

          final selectedCategory =
              filteredCategories.firstWhereOrNull(
                (c) => c.title == selectedCategoryId.value,
              ) ??
              filteredCategories.first;

          if (selectedCategoryId.value != selectedCategory.title) {
            // Keep selection valid when search filters remove the prior category.
            WidgetsBinding.instance.addPostFrameCallback((_) {
              if (selectedCategoryId.value != selectedCategory.title) {
                selectedCategoryId.value = selectedCategory.title;
              }
            });
          }

          return buildSettingsList(
            constraints,
            filteredCategories,
            selectedCategory,
          );
        },
      ),
    );
  }
}

class _SettingCategory {
  final IconData icon;
  final String title;
  final String? localizedTitleKey;
  final List<String> searchTerms;
  final List<Widget> children;
  final bool embedInWide;
  final WidgetBuilder? wideContent;

  _SettingCategory({
    required this.icon,
    required this.title,
    this.localizedTitleKey,
    required this.searchTerms,
    required this.children,
    this.embedInWide = false,
    this.wideContent,
  });

  String getLocalizedTitle(BuildContext context) {
    if (localizedTitleKey != null) return localizedTitleKey!.tr();
    return title;
  }
}

// Helper widget for displaying settings sections with titles
class _SettingsSection extends StatelessWidget {
  final String title;
  final String? localizedTitleKey;
  final List<Widget> children;

  const _SettingsSection({
    required this.title,
    this.localizedTitleKey,
    required this.children,
  });

  @override
  Widget build(BuildContext context) {
    final displayTitle = localizedTitleKey != null
        ? localizedTitleKey!.tr()
        : title;
    final colorScheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(24, 20, 24, 8),
          child: Text(
            displayTitle,
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
              color: colorScheme.onSurface,
              fontWeight: FontWeight.w700,
              letterSpacing: -0.2,
            ),
          ),
        ),
        ...children,
        const SizedBox(height: SolSpace.xl),
      ],
    );
  }
}

class _SettingsSubheader extends StatelessWidget {
  final String titleKey;

  const _SettingsSubheader(this.titleKey);

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(24, 16, 24, 4),
      child: Text(
        titleKey.tr(),
        style: Theme.of(context).textTheme.titleSmall?.copyWith(
          color: Theme.of(context).colorScheme.primary,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

// Helper widget for color picker tiles
class _ColorPickerTile extends StatelessWidget {
  final String titleKey;
  final Color? color;
  final ValueChanged<Color?> onColorChanged;

  const _ColorPickerTile({
    required this.titleKey,
    required this.color,
    required this.onColorChanged,
  });

  @override
  Widget build(BuildContext context) {
    final title = titleKey.tr();
    return ListTile(
      title: Text(title),
      contentPadding: const EdgeInsets.symmetric(horizontal: 24),
      trailing: GestureDetector(
        onTap: () {
          showDialog(
            context: context,
            builder: (context) {
              Color selectedColor = color ?? Colors.transparent;

              return AlertDialog(
                title: Text(title),
                content: SingleChildScrollView(
                  child: ColorPicker(
                    paletteType: PaletteType.hsv,
                    enableAlpha: true,
                    showLabel: true,
                    hexInputBar: true,
                    pickerColor: selectedColor,
                    onColorChanged: (newColor) {
                      selectedColor = newColor;
                    },
                  ),
                ),
                actions: [
                  TextButton(
                    onPressed: () => Navigator.of(context).pop(),
                    child: Text('cancel').tr(),
                  ),
                  TextButton(
                    onPressed: () {
                      onColorChanged(selectedColor);
                      Navigator.of(context).pop();
                    },
                    child: Text('confirm').tr(),
                  ),
                  TextButton(
                    onPressed: () {
                      onColorChanged(null);
                      Navigator.of(context).pop();
                    },
                    child: Text('reset').tr(),
                  ),
                ],
              );
            },
          );
        },
        child: Container(
          width: 24,
          height: 24,
          margin: EdgeInsets.symmetric(horizontal: 2, vertical: 8),
          decoration: BoxDecoration(
            color: color ?? Colors.transparent,
            shape: BoxShape.circle,
            border: Border.all(
              color: Theme.of(context).colorScheme.outline.withOpacity(0.5),
              width: 2,
            ),
          ),
        ),
      ),
    );
  }
}

class _StorageSettingsSection extends HookConsumerWidget {
  const _StorageSettingsSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isIOS = !kIsWeb && Platform.isIOS;
    final isDesktop =
        !kIsWeb && (Platform.isMacOS || Platform.isWindows || Platform.isLinux);
    final theme = Theme.of(context);
    final diskSpace = useState<DiskSpaceInfo?>(null);
    final flutterCacheSize = useState(0);
    final nativeCacheSize = useState(0);
    final databaseSize = useState(0);
    final databasePath = useState<String?>(null);
    final databaseFilePath = useState<String?>(null);
    final loading = useState(true);
    final clearing = useState(false);
    final resettingDb = useState(false);

    Future<int> calculateDatabaseSize() async {
      if (kIsWeb || databasePath.value == null) return 0;
      try {
        final dbDir = Directory(databasePath.value!);
        if (await dbDir.exists()) {
          return await CacheService.getDirectorySize(dbDir);
        }
        return 0;
      } catch (e) {
        debugPrint('Failed to calculate database size: $e');
        return 0;
      }
    }

    useEffect(() {
      CacheService.getDiskSpace().then((space) {
        diskSpace.value = space;
      });
      getDatabaseDirectoryPath().then((path) async {
        databasePath.value = path;
        databaseFilePath.value = await getDatabaseFilePath();
        databaseSize.value = await calculateDatabaseSize();
      });
      CacheService.getFlutterCacheSize().then((size) {
        flutterCacheSize.value = size;
      });
      CacheService.getNativeCacheSize().then((size) {
        nativeCacheSize.value = size;
      });
      loading.value = false;
      return null;
    }, []);

    Future<void> clearFlutterCache() async {
      clearing.value = true;
      await CacheService.clearFlutterCache();
      flutterCacheSize.value = await CacheService.getFlutterCacheSize();
      clearing.value = false;
      if (context.mounted) {
        showSnackBar('settingsCacheCleared'.tr());
      }
    }

    Future<void> clearNativeCache() async {
      clearing.value = true;
      await CacheService.clearNativeCache();
      nativeCacheSize.value = await CacheService.getNativeCacheSize();
      clearing.value = false;
      if (context.mounted) {
        showSnackBar('settingsCacheCleared'.tr());
      }
    }

    Future<void> clearAllCache() async {
      clearing.value = true;
      await CacheService.clearAllCaches();
      flutterCacheSize.value = await CacheService.getFlutterCacheSize();
      nativeCacheSize.value = await CacheService.getNativeCacheSize();
      clearing.value = false;
      if (context.mounted) {
        showSnackBar('settingsCacheCleared'.tr());
      }
    }

    Future<void> exportDatabase() async {
      final sourcePath = databaseFilePath.value;
      if (kIsWeb || sourcePath == null) return;

      showLoadingModal(context);
      var databaseClosed = false;
      try {
        final db = ref.read(databaseProvider);
        await db.close();
        databaseClosed = true;

        final source = File(sourcePath);
        if (!await source.exists()) {
          throw StateError('Database file does not exist: $sourcePath');
        }

        final tempDir = await getTemporaryDirectory();
        final timestamp = DateTime.now().millisecondsSinceEpoch;
        final fileName = 'island_database_$timestamp.sqlite';
        final exportFile = await source.copy('${tempDir.path}/$fileName');

        // Reopen the provider before handing the copy to the platform share
        // or save dialog.
        ref.invalidate(databaseProvider);
        databaseClosed = false;

        if (!context.mounted) return;
        hideLoadingModal(context);

        const mimeType = 'application/vnd.sqlite3';
        if (isDesktop) {
          await FileSaver.instance.saveFile(
            name: fileName,
            file: exportFile,
            mimeType: MimeType.custom,
            customMimeType: mimeType,
          );
          if (context.mounted) {
            showSnackBar('settingsExportSaved'.tr());
          }
        } else {
          final box = context.findRenderObject() as RenderBox?;
          await Share.shareXFiles(
            [XFile(exportFile.path, mimeType: mimeType)],
            sharePositionOrigin: box == null
                ? null
                : box.localToGlobal(Offset.zero) & box.size,
          );
        }
      } catch (e) {
        if (databaseClosed) {
          ref.invalidate(databaseProvider);
        }
        if (context.mounted) {
          hideLoadingModal(context);
          showErrorAlert(e);
        }
      }
    }

    Future<void> resetDb() async {
      final db = ref.read(databaseProvider);
      final stats = await db.getDatabaseStats();
      if (!context.mounted) return;
      final confirmed = await showModalBottomSheet<bool>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (sheetContext) =>
            _DatabaseResetSheet(stats: stats, sizeBytes: databaseSize.value),
      );
      if (confirmed != true) return;
      resettingDb.value = true;
      try {
        await resetDatabase(ref, deleteStorage: true);
        databaseSize.value = await calculateDatabaseSize();
        if (context.mounted) {
          showSnackBar('settingsDatabaseResetSuccess'.tr());
        }
      } catch (e) {
        if (context.mounted) {
          showErrorAlert(e);
        }
      } finally {
        resettingDb.value = false;
      }
    }

    Future<void> openDatabaseFolder() async {
      if (!isDesktop || databasePath.value == null) return;

      try {
        await OpenFile.open(databasePath.value!);
      } catch (e) {
        if (context.mounted) {
          showErrorAlert(e);
        }
      }
    }

    if (loading.value) {
      return const Padding(
        padding: EdgeInsets.all(24),
        child: Center(child: CircularProgressIndicator()),
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (diskSpace.value != null)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 24),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      'settingsStorageUsed'.tr(),
                      style: theme.textTheme.bodyMedium,
                    ),
                    Text(
                      'settingsStorageUsedPercent'.tr(
                        args: [
                          (diskSpace.value!.usedPercentage * 100)
                              .toStringAsFixed(0),
                        ],
                      ),
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: theme.colorScheme.primary,
                        fontWeight: FontWeight.bold,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                ClipRRect(
                  borderRadius: BorderRadius.circular(4),
                  child: LinearProgressIndicator(
                    value: diskSpace.value!.usedPercentage.clamp(0.0, 1.0),
                    minHeight: 8,
                    backgroundColor: theme.colorScheme.surfaceContainerHighest,
                  ),
                ),
                const SizedBox(height: 8),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      '${CacheService.formatBytes(diskSpace.value!.usedSpace)} / ${CacheService.formatBytes(diskSpace.value!.totalSpace)}',
                      style: theme.textTheme.bodySmall,
                    ),
                    Text(
                      '${'settingsStorageFree'.tr()}: ${CacheService.formatBytes(diskSpace.value!.freeSpace)}',
                      style: theme.textTheme.bodySmall,
                    ),
                  ],
                ),
              ],
            ),
          )
        else
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 24),
            child: Text(
              'settingsStorageNotAvailable'.tr(),
              style: theme.textTheme.bodySmall?.copyWith(
                fontStyle: FontStyle.italic,
              ),
            ),
          ),
        const Divider(height: 24),
        ListTile(
          minLeadingWidth: 48,
          title: Text('settingsChatRoomStorage').tr(),
          subtitle: Text('settingsChatRoomStorageHelper').tr(),
          contentPadding: _kSettingsTilePadding,
          leading: const Icon(Symbols.storage),
          trailing: const Icon(Symbols.chevron_right),
          onTap: () {
            context.router.push(const ChatRoomStorageRoute());
          },
        ),
        const Divider(height: 24),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'settingsAppCache'.tr(),
                style: theme.textTheme.titleSmall?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              const SizedBox(height: 12),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Symbols.cached, size: 20),
                title: Text('settingsFlutterCache'.tr()),
                trailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      CacheService.formatBytes(flutterCacheSize.value),
                      style: theme.textTheme.bodySmall,
                    ),
                    const SizedBox(width: 8),
                    if (clearing.value)
                      const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    else
                      TextButton(
                        onPressed: clearFlutterCache,
                        child: Text('settingsClearCache'.tr()),
                      ),
                  ],
                ),
              ),
              if (isIOS)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Symbols.android, size: 20),
                  title: Text('settingsNativeCache'.tr()),
                  trailing: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        CacheService.formatBytes(nativeCacheSize.value),
                        style: theme.textTheme.bodySmall,
                      ),
                      const SizedBox(width: 8),
                      if (clearing.value)
                        const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      else
                        TextButton(
                          onPressed: clearNativeCache,
                          child: Text('settingsClearCache'.tr()),
                        ),
                    ],
                  ),
                ),
              if (!isIOS && flutterCacheSize.value > 0)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      onPressed: clearing.value ? null : clearAllCache,
                      icon: clearing.value
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Symbols.delete_outline),
                      label: Text('settingsClearCache'.tr()),
                    ),
                  ),
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(24, 16, 24, 0),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'settingsDatabase'.tr(),
                style: theme.textTheme.titleSmall?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              const SizedBox(height: 12),
              if (isDesktop)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Symbols.folder_open, size: 20),
                  title: Text('settingsOpenDatabaseFolder'.tr()),
                  subtitle: Text(
                    databasePath.value ?? 'unknown'.tr(),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: openDatabaseFolder,
                ),
              if (!kIsWeb)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Symbols.upload_file, size: 20),
                  title: Text('settingsDatabaseExport'.tr()),
                  subtitle: Text(
                    databaseFilePath.value ?? 'unknown'.tr(),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: exportDatabase,
                ),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Symbols.storage, size: 20),
                title: Text('settingsDatabaseSize'.tr()),
                trailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    if (kIsWeb)
                      Text(
                        'settingsStorageNotAvailable'.tr(),
                        style: theme.textTheme.bodySmall,
                      )
                    else
                      Text(
                        CacheService.formatBytes(databaseSize.value),
                        style: theme.textTheme.bodySmall,
                      ),
                    const SizedBox(width: 8),
                    if (resettingDb.value)
                      const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    else
                      TextButton(
                        onPressed: resetDb,
                        child: Text('settingsDatabaseReset'.tr()),
                      ),
                  ],
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
      ],
    );
  }
}

String _ipOverrideModeLabel(IpOverrideMode mode) {
  return switch (mode) {
    IpOverrideMode.complete => 'settingsIpOverrideModeComplete'.tr(),
    IpOverrideMode.mixed => 'settingsIpOverrideModeMixed'.tr(),
    IpOverrideMode.off => 'settingsIpOverrideModeOff'.tr(),
  };
}

class _IpOverrideModeSheet extends StatelessWidget {
  final WidgetRef ref;

  const _IpOverrideModeSheet({required this.ref});

  @override
  Widget build(BuildContext context) {
    final mode = ref.watch(ipOverrideModeProvider);
    final domains = ref.watch(ipOverrideDomainsProvider);

    return SheetScaffold(
      titleText: 'settingsIpOverride'.tr(),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SegmentedButton<IpOverrideMode>(
              segments: [
                ButtonSegment(
                  value: IpOverrideMode.complete,
                  label: Text('settingsIpOverrideModeComplete').tr(),
                ),
                ButtonSegment(
                  value: IpOverrideMode.mixed,
                  label: Text('settingsIpOverrideModeMixed').tr(),
                ),
                ButtonSegment(
                  value: IpOverrideMode.off,
                  label: Text('settingsIpOverrideModeOff').tr(),
                ),
              ],
              selected: {mode},
              onSelectionChanged: (selected) {
                ref
                    .read(appSettingsProvider.notifier)
                    .setIpOverrideMode(selected.first);
                context.pop();
              },
              showSelectedIcon: false,
            ),
            const SizedBox(height: 16),
            Text(
              'settingsIpOverrideModeDescription'.tr(
                args: [_ipOverrideModeLabel(mode)],
              ),
            ),
            const SizedBox(height: 16),
            OutlinedButton.icon(
              onPressed: () => _showIpOverrideDomainsEditor(context, ref),
              icon: const Icon(Symbols.list),
              label: Text('settingsIpOverrideDomains').tr(),
            ),
            const SizedBox(height: 8),
            Text(
              domains.isEmpty
                  ? 'settingsIpOverrideDomainsHelper'.tr()
                  : domains.join('\n'),
            ),
          ],
        ),
      ),
    );
  }
}

/// Upsell banner shown inside the app-icon picker when the user is not a
/// Stellar Program member and the seasonal variants are locked.
class _AppIconLockedBanner extends StatelessWidget {
  const _AppIconLockedBanner({required this.onGetStellar});

  final VoidCallback onGetStellar;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      margin: const EdgeInsets.fromLTRB(24, 16, 24, 0),
      padding: const EdgeInsets.fromLTRB(16, 8, 8, 8),
      decoration: BoxDecoration(
        color: scheme.secondaryContainer,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Row(
        children: [
          Icon(Symbols.stars, color: scheme.onSecondaryContainer),
          const SizedBox(width: 12),
          Expanded(
            child: Text(
              'settingsAppIconRequiresStellar'.tr(),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: scheme.onSecondaryContainer,
              ),
            ),
          ),
          TextButton(
            onPressed: onGetStellar,
            child: Text('settingsAppIconGetStellar'.tr()),
          ),
        ],
      ),
    );
  }
}

class _AppIconSheet extends HookConsumerWidget {
  const _AppIconSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final currentIcon = useState<String?>(null);
    final isStellarMember =
        ref.watch(accountStellarSubscriptionProvider).value?.isActive == true;

    useEffect(() {
      AppIconService.instance.getState().then((state) {
        currentIcon.value = state?.iconName;
      });
      return null;
    }, []);

    Future<void> select(String? name) async {
      try {
        await AppIconService.instance.setIcon(name);
        currentIcon.value = name;
        if (context.mounted) {
          context.pop();
          showSnackBar('settingsAppIconApplied'.tr());
        }
      } catch (_) {
        if (context.mounted) {
          context.pop();
          showErrorAlert('settingsAppIconFailed'.tr());
        }
      }
    }

    void openStore() {
      context.pop();
      context.router.navigatePath('/account/me/store');
    }

    Widget iconTile({
      required String? name,
      required String asset,
      required String label,
      bool stellarOnly = false,
    }) {
      final locked = stellarOnly && !isStellarMember;
      final selected = name == currentIcon.value;
      return InkWell(
        onTap: () => locked ? openStore() : select(name),
        borderRadius: BorderRadius.circular(18),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Stack(
              clipBehavior: Clip.none,
              children: [
                Opacity(
                  opacity: locked ? 0.45 : 1,
                  child: Container(
                    width: 72,
                    height: 72,
                    decoration: BoxDecoration(
                      borderRadius: BorderRadius.circular(17),
                      border: Border.all(
                        color: selected
                            ? theme.colorScheme.primary
                            : theme.colorScheme.outlineVariant,
                        width: selected ? 3 : 1,
                      ),
                    ),
                    padding: const EdgeInsets.all(2),
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(13),
                      child: Image.asset(
                        asset,
                        fit: BoxFit.cover,
                        errorBuilder: (context, error, stack) => Container(
                          color: theme.colorScheme.surfaceContainerHighest,
                          child: Icon(
                            Symbols.app_shortcut,
                            size: 28,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
                if (locked)
                  Positioned(
                    right: -2,
                    top: -2,
                    child: Container(
                      padding: const EdgeInsets.all(4),
                      decoration: BoxDecoration(
                        color: theme.colorScheme.secondaryContainer,
                        shape: BoxShape.circle,
                      ),
                      child: Icon(
                        Symbols.lock,
                        size: 14,
                        color: theme.colorScheme.onSecondaryContainer,
                      ),
                    ),
                  ),
              ],
            ),
            const SizedBox(height: 6),
            Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodySmall?.copyWith(
                color: locked
                    ? theme.colorScheme.onSurfaceVariant
                    : (selected ? theme.colorScheme.primary : null),
                fontWeight: !locked && selected ? FontWeight.w600 : null,
              ),
            ),
          ],
        ),
      );
    }

    return SheetScaffold(
      titleText: 'settingsAppIcon'.tr(),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (!isStellarMember) _AppIconLockedBanner(onGetStellar: openStore),
          Expanded(
            child: GridView.count(
              crossAxisCount: 2,
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              mainAxisSpacing: 16,
              crossAxisSpacing: 12,
              childAspectRatio: 1.0,
              padding: const EdgeInsets.fromLTRB(24, 24, 24, 8),
              children: [
                Center(
                  child: iconTile(
                    name: null,
                    asset: AppIconService.defaultIconAsset,
                    label: 'settingsAppIconDefault'.tr(),
                  ),
                ),
                Center(
                  child: iconTile(
                    name: AppIconService.legacyIconName,
                    asset: AppIconService.legacyIconAsset,
                    label: 'settingsAppIconLegacy'.tr(),
                  ),
                ),
                Center(
                  child: iconTile(
                    name: AppIconService.christmasIconName,
                    asset: AppIconService.christmasIconAsset,
                    label: 'settingsAppIconChristmas'.tr(),
                    stellarOnly: true,
                  ),
                ),
                Center(
                  child: iconTile(
                    name: AppIconService.newYearIconName,
                    asset: AppIconService.newYearIconAsset,
                    label: 'settingsAppIconNewYear'.tr(),
                    stellarOnly: true,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _DatabaseResetSheet extends StatelessWidget {
  final Map<String, int> stats;
  final int sizeBytes;

  const _DatabaseResetSheet({required this.stats, required this.sizeBytes});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final entries = <(IconData, String, int)>[
      (
        Symbols.chat,
        'settingsDatabaseResetStatMessages'.tr(),
        stats['messages'] ?? 0,
      ),
      (
        Symbols.forum,
        'settingsDatabaseResetStatChatRooms'.tr(),
        stats['chatRooms'] ?? 0,
      ),
      (
        Symbols.group,
        'settingsDatabaseResetStatChatMembers'.tr(),
        stats['chatMembers'] ?? 0,
      ),
      (
        Symbols.public,
        'settingsDatabaseResetStatRealms'.tr(),
        stats['realms'] ?? 0,
      ),
      (
        Symbols.draft,
        'settingsDatabaseResetStatPostDrafts'.tr(),
        stats['postDrafts'] ?? 0,
      ),
    ];

    return SheetScaffold(
      titleText: 'settingsDatabaseResetSheetTitle'.tr(),
      heightFactor: 0.75,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              margin: const EdgeInsets.symmetric(horizontal: 4, vertical: 8),
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
              decoration: BoxDecoration(
                color: theme.colorScheme.errorContainer.withOpacity(0.55),
                borderRadius: BorderRadius.circular(24),
                border: Border.all(
                  color: theme.colorScheme.error.withOpacity(0.15),
                ),
              ),
              child: Row(
                children: [
                  Container(
                    width: 40,
                    height: 40,
                    decoration: BoxDecoration(
                      color: theme.colorScheme.errorContainer,
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      Symbols.warning_rounded,
                      fill: 1,
                      size: 22,
                      color: theme.colorScheme.error,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(
                      'settingsDatabaseResetSheetDescription'.tr(),
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: theme.colorScheme.onSurface,
                        height: 1.25,
                      ),
                    ),
                  ),
                ],
              ),
            ),
            Card(
              elevation: 0,
              color: theme.colorScheme.surfaceContainerLow,
              margin: EdgeInsets.zero,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(20),
              ),
              child: Column(
                children: [
                  for (var i = 0; i < entries.length; i++) ...[
                    ListTile(
                      dense: true,
                      contentPadding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 2,
                      ),
                      leading: Container(
                        width: 32,
                        height: 32,
                        decoration: BoxDecoration(
                          color: theme.colorScheme.surfaceContainerHighest,
                          shape: BoxShape.circle,
                        ),
                        child: Icon(entries[i].$1, size: 18),
                      ),
                      title: Text(entries[i].$2),
                      trailing: Text(
                        entries[i].$3.toString(),
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                  ],
                  Padding(
                    padding: const EdgeInsets.fromLTRB(4, 8, 4, 14),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 14,
                        vertical: 12,
                      ),
                      decoration: BoxDecoration(
                        color: theme.colorScheme.surfaceContainerHighest,
                        borderRadius: BorderRadius.circular(16),
                      ),
                      child: Row(
                        children: [
                          const Icon(Symbols.storage, size: 18),
                          const SizedBox(width: 10),
                          Expanded(child: Text('settingsDatabaseSize'.tr())),
                          Text(
                            CacheService.formatBytes(sizeBytes),
                            style: theme.textTheme.titleMedium?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
            Text(
              'settingsDatabaseResetConfirm'.tr(),
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ).padding(horizontal: 16),
            const SizedBox(height: 16),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                TextButton(
                  onPressed: () => Navigator.pop(context, false),
                  child: Text(
                    MaterialLocalizations.of(context).cancelButtonLabel,
                  ),
                ),
                const SizedBox(width: 8),
                _LongPressConfirmButton(
                  label: 'settingsDatabaseResetHoldToConfirm'.tr(),
                  icon: Symbols.delete_forever,
                  onCompleted: () => Navigator.pop(context, true),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

void _showIpOverrideDomainsEditor(BuildContext context, WidgetRef ref) {
  final domains = ref.read(ipOverrideDomainsProvider);
  final controller = TextEditingController(text: domains.join('\n'));

  Future<void> save() async {
    final lines = controller.text
        .split(RegExp(r'[\n,]'))
        .map((line) => line.trim())
        .where((line) => line.isNotEmpty)
        .toList();
    ref.read(appSettingsProvider.notifier).setIpOverrideDomains(lines);
  }

  showModalBottomSheet(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) {
      return SheetScaffold(
        titleText: 'settingsIpOverrideDomains'.tr(),
        onClose: () => Navigator.pop(sheetContext),
        child: Padding(
          padding: EdgeInsets.only(
            left: 16,
            right: 16,
            bottom: MediaQuery.of(sheetContext).viewInsets.bottom + 16,
            top: 12,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('settingsIpOverrideDomainsHelper'.tr()),
              const SizedBox(height: 12),
              Expanded(
                child: TextField(
                  controller: controller,
                  maxLines: null,
                  expands: true,
                  keyboardType: TextInputType.multiline,
                  textAlignVertical: TextAlignVertical.top,
                  decoration: const InputDecoration(
                    border: OutlineInputBorder(),
                    hintText: 'io.solian.app\nmedia.solian.app',
                    alignLabelWithHint: true,
                  ),
                ),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  TextButton(
                    onPressed: () {
                      controller.text = '';
                      save();
                      Navigator.pop(sheetContext);
                    },
                    child: Text('clear').tr(),
                  ),
                  const Spacer(),
                  TextButton(
                    onPressed: () => Navigator.pop(sheetContext),
                    child: Text('cancel').tr(),
                  ),
                  const SizedBox(width: 8),
                  FilledButton(
                    onPressed: () async {
                      await save();
                      if (sheetContext.mounted) Navigator.pop(sheetContext);
                      showSnackBar('settingsApplied'.tr());
                    },
                    child: Text('confirm').tr(),
                  ),
                ],
              ),
            ],
          ),
        ),
      );
    },
  );
}

void _showIpOverrideEntriesEditor(BuildContext context, WidgetRef ref) {
  final settings = ref.read(ipOverrideSettingsProvider);
  final controller = TextEditingController(
    text: settings.overrides
        .map(
          (override) => override.port == null
              ? override.ip
              : '${override.ip}:${override.port}',
        )
        .join('\n'),
  );

  Future<void> save() async {
    final lines = controller.text
        .split(RegExp(r'[\n,]'))
        .map((line) => line.trim())
        .where((line) => line.isNotEmpty)
        .toList();

    final overrides = <IpOverride>[];
    for (final line in lines) {
      final idx = line.lastIndexOf(':');
      if (idx > 0 && idx < line.length - 1 && !line.contains(']')) {
        final ip = line.substring(0, idx).trim();
        final port = int.tryParse(line.substring(idx + 1).trim());
        if (ip.isNotEmpty) {
          overrides.add(IpOverride(ip: ip, port: port));
        }
      } else {
        overrides.add(IpOverride(ip: line));
      }
    }

    ref.read(appSettingsProvider.notifier).setIpOverrideList(overrides);
  }

  showModalBottomSheet(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) {
      return SheetScaffold(
        titleText: 'settingsIpOverrideEntries'.tr(),
        onClose: () => Navigator.pop(sheetContext),
        child: Padding(
          padding: EdgeInsets.only(
            left: 16,
            right: 16,
            bottom: MediaQuery.of(sheetContext).viewInsets.bottom + 16,
            top: 12,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('settingsIpOverrideEntriesHelper'.tr()),
              const SizedBox(height: 12),
              Expanded(
                child: TextField(
                  controller: controller,
                  maxLines: null,
                  expands: true,
                  keyboardType: TextInputType.multiline,
                  textAlignVertical: TextAlignVertical.top,
                  decoration: const InputDecoration(
                    border: OutlineInputBorder(),
                    hintText: '192.168.1.10\n192.168.1.11:443',
                    alignLabelWithHint: true,
                  ),
                ),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  TextButton(
                    onPressed: () {
                      controller.text = '';
                      save();
                      Navigator.pop(sheetContext);
                    },
                    child: Text('clear').tr(),
                  ),
                  const Spacer(),
                  TextButton(
                    onPressed: () => Navigator.pop(sheetContext),
                    child: Text('cancel').tr(),
                  ),
                  const SizedBox(width: 8),
                  FilledButton(
                    onPressed: () async {
                      await save();
                      if (sheetContext.mounted) Navigator.pop(sheetContext);
                      showSnackBar('settingsIpOverrideEntriesSaved'.tr());
                    },
                    child: Text('confirm').tr(),
                  ),
                ],
              ),
            ],
          ),
        ),
      );
    },
  );
}

class _LongPressConfirmButton extends StatefulWidget {
  final String label;
  final IconData icon;
  final VoidCallback onCompleted;

  const _LongPressConfirmButton({
    required this.label,
    required this.icon,
    required this.onCompleted,
  });

  @override
  State<_LongPressConfirmButton> createState() =>
      _LongPressConfirmButtonState();
}

class _LongPressConfirmButtonState extends State<_LongPressConfirmButton>
    with SingleTickerProviderStateMixin {
  static const _holdDuration = Duration(milliseconds: 1200);

  late final AnimationController _controller;
  bool _completed = false;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(vsync: this, duration: _holdDuration)
      ..addStatusListener((status) {
        if (status == AnimationStatus.completed && !_completed) {
          _completed = true;
          widget.onCompleted();
        }
      });
  }

  void _startHold() {
    if (_controller.isAnimating || _completed) return;
    _controller.forward(from: 0);
  }

  void _cancelHold() {
    if (_controller.isCompleted || _completed) return;
    _controller.stop();
    _controller.reset();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Listener(
      onPointerDown: (_) => _startHold(),
      onPointerUp: (_) => _cancelHold(),
      onPointerCancel: (_) => _cancelHold(),
      behavior: HitTestBehavior.opaque,
      child: GestureDetector(
        onLongPress: () {},
        behavior: HitTestBehavior.opaque,
        child: AnimatedBuilder(
          animation: _controller,
          builder: (context, _) {
            final isHolding = _controller.value > 0;
            return ClipRRect(
              borderRadius: BorderRadius.circular(999),
              child: Stack(
                children: [
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 10,
                    ),
                    decoration: BoxDecoration(
                      color: scheme.errorContainer,
                      borderRadius: BorderRadius.circular(999),
                    ),
                    child: Opacity(
                      opacity: 0,
                      child: _content(scheme, isHolding: false),
                    ),
                  ),
                  Positioned.fill(
                    child: Align(
                      alignment: Alignment.centerLeft,
                      child: FractionallySizedBox(
                        widthFactor: _controller.value,
                        child: Container(color: scheme.error),
                      ),
                    ),
                  ),
                  Positioned.fill(
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 16,
                        vertical: 10,
                      ),
                      alignment: Alignment.center,
                      child: _content(scheme, isHolding: isHolding),
                    ),
                  ),
                ],
              ),
            );
          },
        ),
      ),
    );
  }

  Widget _content(ColorScheme scheme, {required bool isHolding}) {
    final color = isHolding ? scheme.onError : scheme.onErrorContainer;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(widget.icon, size: 18, color: color),
        const SizedBox(width: 6),
        Text(
          widget.label,
          style: Theme.of(context).textTheme.labelLarge?.copyWith(
            color: color,
            fontWeight: FontWeight.w600,
          ),
        ),
      ],
    );
  }
}

class _DesktopRpcServerPreview extends HookConsumerWidget {
  const _DesktopRpcServerPreview();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final enabled = ref.watch(desktopRpcServerEnabledProvider);
    if (!enabled) {
      return const SizedBox.shrink();
    }

    final serverState = ref.watch(rpcServerStateProvider);
    final showPackets = useState(false);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        ListTile(
          minLeadingWidth: 48,
          title: Text('settingsRpcServerStatus'.tr()),
          contentPadding: _kSettingsTilePadding,
          leading: Icon(
            serverState.status == 'Server running'
                ? Symbols.check_circle
                : Symbols.info,
            color: serverState.status == 'Server running'
                ? Theme.of(context).colorScheme.primary
                : null,
          ),
          subtitle: Text(serverState.status),
        ),
        if (serverState.currentActivityData != null) ...[
          Padding(
            padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'settingsRpcServerCurrentActivity'.tr(),
                  style: Theme.of(context).textTheme.labelMedium?.copyWith(
                    color: Theme.of(context).colorScheme.primary,
                  ),
                ),
                const SizedBox(height: 4),
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: Theme.of(
                      context,
                    ).colorScheme.surfaceContainerHighest.withOpacity(0.5),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: SelectableText(
                    const JsonEncoder.withIndent(
                      '  ',
                    ).convert(serverState.currentActivityData),
                    style: Theme.of(
                      context,
                    ).textTheme.bodySmall?.copyWith(fontFamily: 'monospace'),
                  ),
                ),
              ],
            ),
          ),
        ],
        ListTile(
          minLeadingWidth: 48,
          title: Text('settingsRpcServerPackets'.tr()),
          subtitle: Text(
            'settingsRpcServerPacketsHelper'.tr(
              args: [serverState.recentPackets.length.toString()],
            ),
          ),
          contentPadding: _kSettingsTilePadding,
          leading: const Icon(Symbols.swap_horiz),
          trailing: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (serverState.recentPackets.isNotEmpty)
                IconButton(
                  icon: const Icon(Symbols.delete_sweep),
                  tooltip: 'settingsRpcServerClearPackets'.tr(),
                  onPressed: () {
                    ref.read(rpcServerStateProvider.notifier).clearPackets();
                  },
                ),
              IconButton(
                icon: Icon(
                  showPackets.value ? Symbols.expand_less : Symbols.expand_more,
                ),
                onPressed: () {
                  showPackets.value = !showPackets.value;
                },
              ),
            ],
          ),
        ),
        if (showPackets.value) ...[
          if (serverState.recentPackets.isEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 0, 24, 16),
              child: Text(
                'settingsRpcServerNoPackets'.tr(),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            )
          else
            Container(
              margin: const EdgeInsets.fromLTRB(24, 0, 24, 16),
              constraints: const BoxConstraints(maxHeight: 300),
              decoration: BoxDecoration(
                color: Theme.of(
                  context,
                ).colorScheme.surfaceContainerHighest.withOpacity(0.5),
                borderRadius: BorderRadius.circular(8),
              ),
              child: ListView.builder(
                shrinkWrap: true,
                itemCount: serverState.recentPackets.length,
                padding: EdgeInsets.symmetric(vertical: 8),
                reverse: true,
                itemBuilder: (context, index) {
                  final packet =
                      serverState.recentPackets[serverState
                              .recentPackets
                              .length -
                          1 -
                          index];
                  final direction = packet['direction'] as String? ?? 'unknown';
                  final type = packet['type'] as String? ?? 'unknown';
                  final timestamp = packet['timestamp'] as String?;

                  return Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 12,
                      vertical: 4,
                    ),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Icon(
                          direction == 'incoming'
                              ? Symbols.arrow_downward
                              : direction == 'outgoing'
                              ? Symbols.arrow_upward
                              : Symbols.circle,
                          size: 14,
                          color: direction == 'incoming'
                              ? Theme.of(context).colorScheme.primary
                              : direction == 'outgoing'
                              ? Theme.of(context).colorScheme.tertiary
                              : Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                type,
                                style: Theme.of(context).textTheme.bodySmall
                                    ?.copyWith(fontWeight: FontWeight.w600),
                              ),
                              if (timestamp != null)
                                Text(
                                  timestamp.substring(11, timestamp.length - 4),
                                  style: Theme.of(context).textTheme.bodySmall
                                      ?.copyWith(
                                        fontSize: 10,
                                        color: Theme.of(
                                          context,
                                        ).colorScheme.onSurfaceVariant,
                                      ),
                                ),
                            ],
                          ),
                        ),
                        IconButton(
                          icon: const Icon(Symbols.code, size: 14),
                          padding: EdgeInsets.zero,
                          constraints: const BoxConstraints(
                            minWidth: 24,
                            minHeight: 24,
                          ),
                          onPressed: () {
                            showDialog(
                              context: context,
                              builder: (context) => AlertDialog(
                                title: Text(type),
                                content: SingleChildScrollView(
                                  child: SelectableText(
                                    const JsonEncoder.withIndent(
                                      '  ',
                                    ).convert(packet),
                                    style: const TextStyle(
                                      fontFamily: 'monospace',
                                    ),
                                  ),
                                ),
                                actions: [
                                  TextButton(
                                    onPressed: () => Navigator.pop(context),
                                    child: Text('close'.tr()),
                                  ),
                                ],
                              ),
                            );
                          },
                        ),
                      ],
                    ),
                  );
                },
              ),
            ),
        ],
      ],
    );
  }
}
