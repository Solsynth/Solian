import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:freezed_annotation/freezed_annotation.dart';
import 'package:island/core/services/analytics_service.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:island/core/desktop_window.dart';

part 'config.freezed.dart';
part 'config.g.dart';

String localeToLanguageCode(Locale locale) {
  final lang = locale.languageCode;
  final country = locale.countryCode;
  if (country != null && country.isNotEmpty) {
    return '$lang-$country';
  }
  return lang;
}

const kTokenPairStoreKey = 'dyn_user_tk';

const kNetworkServerDefault = 'https://api.solian.app';
const kNetworkServerStoreKey = 'app_server_url';

/// Product multi-tenant id for Solian (Island).
///
/// Used for both Ring notification `app` / `app_id` filtering and the Blade
/// wsgateway connection `namespace` query param. SolWatt uses
/// `dev.solsynth.solarwatt` for the same pair. See
/// Blade `docs/WEBSOCKET_GATEWAY.md`.
const kProductTenantId = 'dev.solsynth.solian';

/// Ring multi-tenant app id (alias of [kProductTenantId]).
const kNotificationTenantAppId = kProductTenantId;

/// Websocket gateway namespace (alias of [kProductTenantId]).
///
/// Connect with `GET /ws?namespace=…` so presence and pushes stay isolated
/// from other first-party clients (e.g. SolWatt).
const kWebsocketNamespace = kProductTenantId;

const kAppBackgroundStoreKey = 'app_has_background';
const kAppShowBackgroundImage = 'app_show_background_image';
const kAppColorSchemeStoreKey = 'app_color_scheme';
const kAppCustomColorsStoreKey = 'app_custom_colors';
const kAppNotifyWithHaptic = 'app_notify_with_haptic';
const kAppCustomFonts = 'app_custom_fonts';
const kAppDataSavingMode = 'app_data_saving_mode';
const kAppImageCompressionEnabled = 'app_image_compression_enabled';
const kAppImageCompressionQuality = 'app_image_compression_quality';
const kAppWeakConnectionMode = 'app_weak_connection_mode';
const kAppSoundEffects = 'app_sound_effects';
const kAppFestivalFeatures = 'app_feastival_features';
const kAppWindowSize = 'app_window_size';
const kAppWindowPosition = 'app_window_position';
const kAppWindowMaximized = 'app_window_maximized';
const kAppWindowOpacity = 'app_window_opacity';
const kAppCardTransparent = 'app_card_transparent';
const kAppEnterToSend = 'app_enter_to_send';
const kAppDefaultPoolId = 'app_default_pool_id';
const kAppMessageDisplayStyle = 'app_message_display_style';
const kAppAttachmentsListStyle = 'app_attachments_list_style';
const kAppAttachmentPreviewMode = 'app_attachment_preview_mode';
const kAppLinkCollapseMode = 'app_link_collapse_mode';
const kAppThemeMode = 'app_theme_mode';
const kAppDisableAnimation = 'app_disable_animation';
const kAppGroupedChatList = 'app_grouped_chat_list';
const kAppDeveloperMode = 'app_developer_mode';
const kFeaturedPostsCollapsedId =
    'featured_posts_collapsed_id'; // Key for storing the ID of the collapsed featured post
const kAppFirstLaunchAt = 'app_first_launch_at';
const kAppAskedReview = 'app_asked_review';
const kAppDashSearchEngine = 'app_dash_search_engine';
const kAppDefaultScreen = 'app_default_screen';
const kAppShowChatSystemMessages = 'app_show_chat_system_messages';
const kAppShowChatEventMessages = kAppShowChatSystemMessages;
const kAppChatEventMessageMode = 'app_chat_event_message_mode';
const kAppPushProvider = 'app_push_provider';
const kAppPushDeliveryMode = 'app_push_delivery_mode';
const kBackgroundPushLastSeenAt = 'app_bg_push_last_seen_at';
const kAppFirebaseFallbackSuggested = 'app_firebase_fallback_suggested';
const kAppRealmDisplayMode = 'app_realm_display_mode';
const kChatEventMessageModeVerbose = 'verbose';
const kChatEventMessageModeImportant = 'important';
const kChatEventMessageModeNone = 'none';
const kAppDashboardConfig = 'app_dashboard_config';
const kAppDashboardEnabled = 'app_dashboard_enabled';
const kRealmDisplayModeList = 'list';
const kRealmDisplayModeCard = 'card';
const kAppExploreSettings = 'app_explore_settings';
const kAppMediaProxyEnabled = 'app_media_proxy_enabled';
const kAppFriendStatusDesktopNotification =
    'app_friend_status_desktop_notification';
const kAppIpOverrideEnabled = 'app_ip_override_enabled';
const kAppIpOverrideList = 'app_ip_override_list';
const kAppIpOverrideMode = 'app_ip_override_mode';
const kAppIpOverrideDomains = 'app_ip_override_domains';
const kAppDesktopRpcServerEnabled = 'app_desktop_rpc_server_enabled';
const kAppDesktopUseSeparateCallWindow = 'app_desktop_use_separate_call_window';
const kAppDesktopCallOverlayAutoOpen = 'app_desktop_call_overlay_auto_open';
const kAppDesktopCallOverlayOpacity = 'app_desktop_call_overlay_opacity';
const kAppDesktopCallOverlayScale = 'app_desktop_call_overlay_scale';
const kAppDesktopTaskOverlay = 'app_desktop_task_overlay';
const kAppDesktopNotificationOverlay = 'app_desktop_notification_overlay';
const kAppMacosCallSoftwareVoiceProcessing =
    'app_macos_call_software_voice_processing';
const kAppOutgoingCallKitEnabled = 'app_outgoing_callkit_enabled';
const kAppDesktopNativeWindowFrame = 'app_desktop_native_window_frame';
const kAppLightboxOpenMode = 'app_lightbox_open_mode';
const kLightboxOpenModeInline = 'inline';
const kLightboxOpenModeWindow = 'window';
const kAppShakeDetectionEnabled = 'app_shake_detection_enabled';
const kAppBottomNavMenuButtonVisible = 'app_bottom_nav_menu_button_visible';
const kAppBottomNavHideOnScroll = 'app_bottom_nav_hide_on_scroll';
const kAppWeatherNoGeolocation = 'app_weather_no_geolocation';
const kAppAutoUploadAttachments = 'app_auto_upload_attachments';

const kAppUpdateChecksEnabled = 'app_update_checks_enabled';
const kAppUpdateChannel = 'app_update_channel';
const kDefaultUpdateChannel = 'stable';
const kSolsynthExpressProductId = '5260a14a-97f3-431c-9c2a-b174a4de7d97';
const kDistributionProductId = String.fromEnvironment(
  'DISTRIBUTION_PRODUCT_ID',
  defaultValue: kSolsynthExpressProductId,
);

/// True when this process runs from a Windows MSIX package, i.e. a Microsoft
/// Store install (or a sideloaded package).
///
/// Those builds are updated by Windows — the Store, or App Installer for a
/// sideloaded package — so the Solsynth Express in-app updater must stay out of
/// the way: it would download a plain installer that fights the packaged
/// install. MSIX always deploys under a `WindowsApps` directory, while the
/// `flutter build windows` output lives in the build tree.
bool get isWindowsPackagedBuild {
  if (kIsWeb || !Platform.isWindows) return false;
  final exe = Platform.resolvedExecutable.replaceAll(r'\', '/').toLowerCase();
  return exe.contains('/windowsapps/');
}

// Will be overrided by the ProviderScope
final sharedPreferencesProvider = Provider<SharedPreferences>((ref) {
  throw UnimplementedError();
});

class UpdateChecksEnabledNotifier extends Notifier<bool> {
  @override
  bool build() {
    // A packaged Windows build is updated by the Store, never in-app, so the
    // toggle cannot be switched back on there.
    if (isWindowsPackagedBuild) return false;
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppUpdateChecksEnabled) ?? true;
  }

  void setEnabled(bool value) {
    if (isWindowsPackagedBuild) return;
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppUpdateChecksEnabled, value);
    state = value;
  }
}

final updateChecksEnabledProvider =
    NotifierProvider<UpdateChecksEnabledNotifier, bool>(
      UpdateChecksEnabledNotifier.new,
    );

class UpdateChannelNotifier extends Notifier<String> {
  @override
  String build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getString(kAppUpdateChannel) ?? kDefaultUpdateChannel;
  }

  void setChannel(String value) {
    final channel = value.trim();
    if (channel.isEmpty) return;
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppUpdateChannel, channel);
    state = channel;
  }
}

final updateChannelProvider = NotifierProvider<UpdateChannelNotifier, String>(
  UpdateChannelNotifier.new,
);

final serverUrlProvider = Provider<String>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  return prefs.getString(kNetworkServerStoreKey) ?? kNetworkServerDefault;
});

final developerModeProvider = Provider<bool>((ref) {
  if (kDebugMode) return true;
  final prefs = ref.watch(sharedPreferencesProvider);
  return prefs.getBool(kAppDeveloperMode) ?? false;
});

@freezed
sealed class IpOverride with _$IpOverride {
  const factory IpOverride({required String ip, int? port}) = _IpOverride;

  factory IpOverride.fromJson(Map<String, dynamic> json) =>
      _$IpOverrideFromJson(json);
}

@freezed
sealed class IpOverrideSettings with _$IpOverrideSettings {
  const factory IpOverrideSettings({
    required bool enabled,
    required List<IpOverride> overrides,
  }) = _IpOverrideSettings;

  factory IpOverrideSettings.fromJson(Map<String, dynamic> json) =>
      _$IpOverrideSettingsFromJson(json);
}

enum IpOverrideMode { complete, mixed, off }

bool matchesIpOverrideDomain(Uri uri, String domain) {
  final trimmed = domain.trim().toLowerCase();
  if (trimmed.isEmpty) return false;
  final host = uri.host.toLowerCase();
  if (trimmed.startsWith('.')) {
    return host.endsWith(trimmed);
  }
  return host == trimmed;
}

final ipOverrideModeProvider = Provider<IpOverrideMode>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final rawMode = prefs.getString(kAppIpOverrideMode);
  if (rawMode != null) {
    return IpOverrideMode.values.firstWhere(
      (mode) => mode.name == rawMode,
      orElse: () => IpOverrideMode.off,
    );
  }

  final enabled = prefs.getBool(kAppIpOverrideEnabled) ?? false;
  return enabled ? IpOverrideMode.complete : IpOverrideMode.off;
});

final ipOverrideDomainsProvider = Provider<List<String>>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final serverUrl = ref.watch(serverUrlProvider);
  final defaults = <String>[];

  try {
    final host = Uri.parse(serverUrl).host;
    if (host.isNotEmpty) {
      defaults.add(host);
    }
  } catch (_) {}

  final rawDomains = prefs.getString(kAppIpOverrideDomains);
  if (rawDomains == null || rawDomains.isEmpty) {
    return defaults;
  }

  try {
    final decoded = jsonDecode(rawDomains);
    if (decoded is List) {
      final domains = decoded
          .map((item) => item.toString().trim())
          .where((item) => item.isNotEmpty)
          .toList();
      return domains.isNotEmpty ? domains : defaults;
    }
  } catch (_) {}

  return defaults;
});

final ipOverrideSettingsProvider = Provider<IpOverrideSettings>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final enabled = ref.watch(ipOverrideModeProvider) != IpOverrideMode.off;
  final rawList = prefs.getString(kAppIpOverrideList);
  List<IpOverride> overrides = [];
  if (rawList != null && rawList.isNotEmpty) {
    try {
      final decoded = jsonDecode(rawList) as List;
      overrides = decoded
          .map((e) => IpOverride.fromJson(e as Map<String, dynamic>))
          .toList();
    } catch (_) {}
  }
  return IpOverrideSettings(enabled: enabled, overrides: overrides);
});

final ipOverrideDomainSuffixProvider = Provider<String?>((ref) {
  final serverUrl = ref.watch(serverUrlProvider);
  try {
    final uri = Uri.parse(serverUrl);
    if (uri.host.contains('.')) {
      return uri.host;
    }
  } catch (_) {}
  return null;
});

class DesktopUseSeparateCallWindowNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    // Secondary windows now share the main engine; keep the Windows default
    // for users who prefer the in-window call view.
    final defaultEnabled = kIsWeb || !Platform.isWindows;
    return prefs.getBool(kAppDesktopUseSeparateCallWindow) ?? defaultEnabled;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDesktopUseSeparateCallWindow, value);
    state = value;
  }
}

final desktopUseSeparateCallWindowProvider =
    NotifierProvider<DesktopUseSeparateCallWindowNotifier, bool>(
      DesktopUseSeparateCallWindowNotifier.new,
    );

class DesktopCallOverlayAutoOpenNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppDesktopCallOverlayAutoOpen) ?? false;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDesktopCallOverlayAutoOpen, value);
    state = value;
  }
}

final desktopCallOverlayAutoOpenProvider =
    NotifierProvider<DesktopCallOverlayAutoOpenNotifier, bool>(
      DesktopCallOverlayAutoOpenNotifier.new,
    );

class DesktopCallOverlayOpacityNotifier extends Notifier<double> {
  @override
  double build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    final raw = prefs.getDouble(kAppDesktopCallOverlayOpacity) ?? 1.0;
    return raw.clamp(0.2, 1.0).toDouble();
  }

  void setOpacity(double value) {
    final clamped = value.clamp(0.2, 1.0).toDouble();
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setDouble(kAppDesktopCallOverlayOpacity, clamped);
    state = clamped;
  }
}

final desktopCallOverlayOpacityProvider =
    NotifierProvider<DesktopCallOverlayOpacityNotifier, double>(
      DesktopCallOverlayOpacityNotifier.new,
    );

class DesktopCallOverlayScaleNotifier extends Notifier<double> {
  @override
  double build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    final raw = prefs.getDouble(kAppDesktopCallOverlayScale) ?? 1.0;
    return raw.clamp(0.7, 1.6).toDouble();
  }

  void setScale(double value) {
    final clamped = value.clamp(0.7, 1.6).toDouble();
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setDouble(kAppDesktopCallOverlayScale, clamped);
    state = clamped;
  }
}

final desktopCallOverlayScaleProvider =
    NotifierProvider<DesktopCallOverlayScaleNotifier, double>(
      DesktopCallOverlayScaleNotifier.new,
    );

class DesktopTaskOverlayNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppDesktopTaskOverlay) ?? false;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDesktopTaskOverlay, value);
    state = value;
  }
}

final desktopTaskOverlayProvider =
    NotifierProvider<DesktopTaskOverlayNotifier, bool>(
      DesktopTaskOverlayNotifier.new,
    );

class DesktopNotificationOverlayNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppDesktopNotificationOverlay) ?? false;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDesktopNotificationOverlay, value);
    state = value;
  }
}

final desktopNotificationOverlayProvider =
    NotifierProvider<DesktopNotificationOverlayNotifier, bool>(
      DesktopNotificationOverlayNotifier.new,
    );

class MacosCallSoftwareVoiceProcessingNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppMacosCallSoftwareVoiceProcessing) ?? true;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppMacosCallSoftwareVoiceProcessing, value);
    state = value;
  }
}

final macosCallSoftwareVoiceProcessingProvider =
    NotifierProvider<MacosCallSoftwareVoiceProcessingNotifier, bool>(
      MacosCallSoftwareVoiceProcessingNotifier.new,
    );

class DesktopNativeWindowFrameNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppDesktopNativeWindowFrame) ?? false;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDesktopNativeWindowFrame, value);
    state = value;
    if (!kIsWeb &&
        (Platform.isMacOS || Platform.isWindows || Platform.isLinux)) {
      Future(() => desktopSetMainWindowTitleBarStyle(value));
    }
  }
}

final desktopNativeWindowFrameProvider =
    NotifierProvider<DesktopNativeWindowFrameNotifier, bool>(
      DesktopNativeWindowFrameNotifier.new,
    );

class LightboxOpenModeNotifier extends Notifier<String> {
  @override
  String build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    final mode = prefs.getString(kAppLightboxOpenMode);
    return mode == kLightboxOpenModeWindow
        ? kLightboxOpenModeWindow
        : kLightboxOpenModeInline;
  }

  void setMode(String value) {
    final normalized = value == kLightboxOpenModeWindow
        ? kLightboxOpenModeWindow
        : kLightboxOpenModeInline;
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppLightboxOpenMode, normalized);
    state = normalized;
  }
}

/// Where tapping a photo or video opens the media viewer: in the app window
/// ([kLightboxOpenModeInline]) or in its own native window
/// ([kLightboxOpenModeWindow], desktop only).
final lightboxOpenModeProvider =
    NotifierProvider<LightboxOpenModeNotifier, String>(
      LightboxOpenModeNotifier.new,
    );

class DesktopRpcServerEnabledNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppDesktopRpcServerEnabled) ?? true;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDesktopRpcServerEnabled, value);
    state = value;
  }
}

final desktopRpcServerEnabledProvider =
    NotifierProvider<DesktopRpcServerEnabledNotifier, bool>(
      DesktopRpcServerEnabledNotifier.new,
    );

class ShakeDetectionEnabledNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    if (kIsWeb) return false;
    return prefs.getBool(kAppShakeDetectionEnabled) ?? true;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppShakeDetectionEnabled, value);
    state = value;
  }
}

final shakeDetectionEnabledProvider =
    NotifierProvider<ShakeDetectionEnabledNotifier, bool>(
      ShakeDetectionEnabledNotifier.new,
    );

class BottomNavMenuButtonVisibleNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppBottomNavMenuButtonVisible) ?? true;
  }

  void setVisible(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppBottomNavMenuButtonVisible, value);
    state = value;
  }
}

/// Whether the drawer ("burger") button is rendered inside the bottom
/// navigation bar. The drawer itself stays reachable by edge swipe.
final bottomNavMenuButtonVisibleProvider =
    NotifierProvider<BottomNavMenuButtonVisibleNotifier, bool>(
      BottomNavMenuButtonVisibleNotifier.new,
    );

class BottomNavHideOnScrollNotifier extends Notifier<bool> {
  @override
  bool build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(kAppBottomNavHideOnScroll) ?? true;
  }

  void setEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppBottomNavHideOnScroll, value);
    state = value;
  }
}

/// Whether the bottom navigation bar slides away while the page scrolls down.
final bottomNavHideOnScrollProvider =
    NotifierProvider<BottomNavHideOnScrollNotifier, bool>(
      BottomNavHideOnScrollNotifier.new,
    );

@freezed
sealed class ThemeColors with _$ThemeColors {
  factory ThemeColors({
    int? primary,
    int? onPrimary,
    int? primaryContainer,
    int? secondary,
    int? onSecondary,
    int? secondaryContainer,
    int? tertiary,
    int? onTertiary,
    int? tertiaryContainer,
    int? surface,
    int? surfaceContainerHighest,
    int? background,
    int? outline,
    int? shadow,
    int? error,
  }) = _ThemeColors;

  factory ThemeColors.fromJson(Map<String, dynamic> json) =>
      _$ThemeColorsFromJson(json);
}

@freezed
sealed class DashboardConfig with _$DashboardConfig {
  factory DashboardConfig({
    required List<String> verticalLayouts,
    required List<String> horizontalLayouts,
    required bool showSearchBar,
    required bool showClockAndCountdown,
    @Default(true) bool countdownIncludeNotableDays,
  }) = _DashboardConfig;

  factory DashboardConfig.fromJson(Map<String, dynamic> json) =>
      _$DashboardConfigFromJson(json);
}

@freezed
sealed class ExploreSettings with _$ExploreSettings {
  const factory ExploreSettings({
    @Default('personalized') String mode,
    @Default(true) bool aggressiveMode,
    // Selected explore section: null = Explore, 'subscriptions', 'friends'.
    String? filter,
    @Default(<String>[]) List<String> selectedCategoryIds,
    @Default(<String>[]) List<String> selectedTagIds,
    // Timeline event types excluded from the explore feed query (e.g.
    // 'work.reviewed', 'work.status_updated', 'realm.joined', 'presence.friend').
    @Default(<String>[]) List<String> excludedEventTypes,
  }) = _ExploreSettings;

  factory ExploreSettings.fromJson(Map<String, dynamic> json) =>
      _$ExploreSettingsFromJson(json);
}

@freezed
sealed class AppSettings with _$AppSettings {
  const factory AppSettings({
    required bool dataSavingMode,
    required bool weakConnectionMode,
    required bool soundEffects,
    required bool festivalFeatures,
    required bool enterToSend,
    required bool showBackgroundImage,
    required bool notifyWithHaptic,
    required String? customFonts,
    required int? appColorScheme, // The color stored via the int type
    required ThemeColors? customColors,
    required Rect? windowBounds, // The window bounds for desktop platforms
    required bool windowMaximized, // Whether the desktop window is maximized
    required Size? windowSize, // The window size for desktop platforms
    required double windowOpacity, // The window opacity for desktop platforms
    required double cardTransparency, // The card background opacity
    required String? defaultPoolId,
    required String messageDisplayStyle,
    required String attachmentsListStyle,
    required String attachmentPreviewMode,
    required String linkCollapseMode,
    required String? themeMode,
    required bool disableAnimation,
    required bool groupedChatList,
    required String? firstLaunchAt,
    required bool askedReview,
    required String? dashSearchEngine,
    required String? defaultScreen,
    required String realmDisplayMode,
    required String chatEventMessageMode,
    required bool showChatSystemMessages,
    required DashboardConfig? dashboardConfig,
    // The dashboard tab is the app's landing surface; it can be turned off.
    required bool dashboardEnabled,
    required ExploreSettings exploreSettings,
    required bool mediaProxyEnabled,
    required bool imageCompressionEnabled,
    required int imageCompressionQuality,
    required bool friendStatusDesktopNotification,
    required bool outgoingCallKitEnabled,
    // Weather resolves its location from the public IP instead of the
    // device's location services.
    required bool weatherNoGeolocation,
    // Attachments start uploading as soon as they are picked.
    required bool autoUploadAttachments,
  }) = _AppSettings;
}

@riverpod
class AppSettingsNotifier extends _$AppSettingsNotifier {
  @override
  AppSettings build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    final legacyShowSystemMessages =
        prefs.getBool(kAppShowChatSystemMessages) ?? false;
    final chatEventMessageMode =
        prefs.getString(kAppChatEventMessageMode) ??
        (legacyShowSystemMessages
            ? kChatEventMessageModeVerbose
            : kChatEventMessageModeNone);

    return AppSettings(
      dataSavingMode: prefs.getBool(kAppDataSavingMode) ?? false,
      weakConnectionMode: prefs.getBool(kAppWeakConnectionMode) ?? false,
      soundEffects: prefs.getBool(kAppSoundEffects) ?? true,
      festivalFeatures: prefs.getBool(kAppFestivalFeatures) ?? true,
      enterToSend: prefs.getBool(kAppEnterToSend) ?? true,
      showBackgroundImage: prefs.getBool(kAppShowBackgroundImage) ?? true,
      notifyWithHaptic: prefs.getBool(kAppNotifyWithHaptic) ?? true,
      customFonts: prefs.getString(kAppCustomFonts),
      appColorScheme: prefs.getInt(kAppColorSchemeStoreKey),
      customColors: _getThemeColorsFromPrefs(prefs),
      windowBounds: _getWindowBoundsFromPrefs(prefs),
      windowMaximized: prefs.getBool(kAppWindowMaximized) ?? false,
      windowSize: _getWindowSizeFromPrefs(prefs),
      windowOpacity: prefs.getDouble(kAppWindowOpacity) ?? 1.0,
      cardTransparency: prefs.getDouble(kAppCardTransparent) ?? 1.0,
      defaultPoolId: prefs.getString(kAppDefaultPoolId),
      messageDisplayStyle: prefs.getString(kAppMessageDisplayStyle) ?? 'bubble',
      attachmentsListStyle: prefs.getString(kAppAttachmentsListStyle) ?? 'row',
      attachmentPreviewMode:
          prefs.getString(kAppAttachmentPreviewMode) ?? 'large',
      linkCollapseMode: prefs.getString(kAppLinkCollapseMode) ?? 'expand',
      themeMode: prefs.getString(kAppThemeMode) ?? 'system',
      disableAnimation: prefs.getBool(kAppDisableAnimation) ?? false,
      groupedChatList: prefs.getBool(kAppGroupedChatList) ?? false,
      askedReview: prefs.getBool(kAppAskedReview) ?? false,
      firstLaunchAt: prefs.getString(kAppFirstLaunchAt),
      dashSearchEngine: prefs.getString(kAppDashSearchEngine),
      defaultScreen: prefs.getString(kAppDefaultScreen),
      realmDisplayMode:
          prefs.getString(kAppRealmDisplayMode) ?? kRealmDisplayModeCard,
      chatEventMessageMode: chatEventMessageMode,
      showChatSystemMessages: chatEventMessageMode != kChatEventMessageModeNone,
      dashboardConfig: _getDashboardConfigFromPrefs(prefs),
      dashboardEnabled: prefs.getBool(kAppDashboardEnabled) ?? true,
      exploreSettings: _getExploreSettingsFromPrefs(prefs),
      mediaProxyEnabled: prefs.getBool(kAppMediaProxyEnabled) ?? true,
      imageCompressionEnabled:
          prefs.getBool(kAppImageCompressionEnabled) ?? true,
      imageCompressionQuality: (prefs.getInt(kAppImageCompressionQuality) ?? 80)
          .clamp(10, 100),
      friendStatusDesktopNotification:
          prefs.getBool(kAppFriendStatusDesktopNotification) ?? true,
      outgoingCallKitEnabled: prefs.getBool(kAppOutgoingCallKitEnabled) ?? true,
      weatherNoGeolocation: prefs.getBool(kAppWeatherNoGeolocation) ?? true,
      autoUploadAttachments: prefs.getBool(kAppAutoUploadAttachments) ?? true,
    );
  }

  Rect? _getWindowBoundsFromPrefs(SharedPreferences prefs) {
    final positionString = prefs.getString(kAppWindowPosition);
    final sizeString = prefs.getString(kAppWindowSize);
    if (positionString == null && sizeString == null) return null;

    Rect? rect;
    if (positionString != null) {
      try {
        final parts = positionString.split(',');
        if (parts.length == 2) {
          final left = double.parse(parts[0]);
          final top = double.parse(parts[1]);
          rect = Rect.fromLTWH(left, top, 0, 0);
        }
      } catch (e) {
        // Invalid format, fall through to legacy migration below.
      }
    }

    if (rect == null) {
      // No stored position: the window was previously launched centered from
      // its persisted size. Restore the same layout by anchoring that size at
      // the origin; the caller centers the window when no stored bounds exist.
      final size = _getWindowSizeFromPrefs(prefs);
      if (size != null) {
        rect = Rect.fromLTWH(0, 0, size.width, size.height);
      }
    } else if (sizeString != null) {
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
        // Invalid size format, keep only the position.
      }
    }
    return rect;
  }

  Size? _getWindowSizeFromPrefs(SharedPreferences prefs) {
    final sizeString = prefs.getString(kAppWindowSize);
    if (sizeString == null) return null;

    try {
      final parts = sizeString.split(',');
      if (parts.length == 2) {
        final width = double.parse(parts[0]);
        final height = double.parse(parts[1]);
        return Size(width, height);
      }
    } catch (e) {
      // Invalid format, return null
    }
    return null;
  }

  ThemeColors? _getThemeColorsFromPrefs(SharedPreferences prefs) {
    final jsonString = prefs.getString(kAppCustomColorsStoreKey);
    if (jsonString == null) return null;

    try {
      final json = jsonDecode(jsonString);
      return ThemeColors.fromJson(json);
    } catch (e) {
      return null;
    }
  }

  DashboardConfig? _getDashboardConfigFromPrefs(SharedPreferences prefs) {
    final jsonString = prefs.getString(kAppDashboardConfig);
    if (jsonString == null) return null;

    try {
      final json = jsonDecode(jsonString);
      return DashboardConfig.fromJson(json);
    } catch (e) {
      return null;
    }
  }

  ExploreSettings _getExploreSettingsFromPrefs(SharedPreferences prefs) {
    final jsonString = prefs.getString(kAppExploreSettings);
    if (jsonString == null) return const ExploreSettings();

    try {
      final json = jsonDecode(jsonString);
      return ExploreSettings.fromJson(json);
    } catch (e) {
      return const ExploreSettings();
    }
  }

  void setDefaultPoolId(String? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    if (value != null) {
      prefs.setString(kAppDefaultPoolId, value);
    } else {
      prefs.remove(kAppDefaultPoolId);
    }
    state = state.copyWith(defaultPoolId: value);
  }

  void setDataSavingMode(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDataSavingMode, value);
    state = state.copyWith(dataSavingMode: value);
  }

  void setWeakConnectionMode(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppWeakConnectionMode, value);
    state = state.copyWith(weakConnectionMode: value);
  }

  void setSoundEffects(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppSoundEffects, value);
    state = state.copyWith(soundEffects: value);
  }

  void setFeativalFeatures(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppFestivalFeatures, value);
    state = state.copyWith(festivalFeatures: value);
  }

  void setEnterToSend(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppEnterToSend, value);
    state = state.copyWith(enterToSend: value);
  }

  void setShowBackgroundImage(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppShowBackgroundImage, value);
    state = state.copyWith(showBackgroundImage: value);
  }

  void setNotifyWithHaptic(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppNotifyWithHaptic, value);
    state = state.copyWith(notifyWithHaptic: value);
  }

  void setCustomFonts(String? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppCustomFonts, value ?? '');
    state = state.copyWith(customFonts: value);
  }

  void setDefaultScreen(String? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppDefaultScreen, value ?? 'dashboard');
    state = state.copyWith(defaultScreen: value);
  }

  void setAppColorScheme(int? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setInt(kAppColorSchemeStoreKey, value ?? 0);
    state = state.copyWith(appColorScheme: value);
  }

  Future<void> setWindowBounds(Rect? bounds) async {
    final prefs = ref.read(sharedPreferencesProvider);
    state = state.copyWith(windowBounds: bounds, windowSize: bounds?.size);
    if (bounds != null) {
      await prefs.setString(kAppWindowPosition, '${bounds.left},${bounds.top}');
      await prefs.setString(kAppWindowSize, '${bounds.width},${bounds.height}');
    } else {
      await prefs.remove(kAppWindowPosition);
      await prefs.remove(kAppWindowSize);
    }
  }

  Future<void> setWindowMaximized(bool maximized) async {
    final prefs = ref.read(sharedPreferencesProvider);
    state = state.copyWith(windowMaximized: maximized);
    await prefs.setBool(kAppWindowMaximized, maximized);
  }

  Rect? getWindowBounds() {
    return state.windowBounds;
  }

  void setMessageDisplayStyle(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppMessageDisplayStyle, value);
    state = state.copyWith(messageDisplayStyle: value);
  }

  void setAttachmentsListStyle(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppAttachmentsListStyle, value);
    state = state.copyWith(attachmentsListStyle: value);
  }

  void setAttachmentPreviewMode(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppAttachmentPreviewMode, value);
    state = state.copyWith(attachmentPreviewMode: value);
  }

  void setLinkCollapseMode(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppLinkCollapseMode, value);
    state = state.copyWith(linkCollapseMode: value);
  }

  void setWindowOpacity(double value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setDouble(kAppWindowOpacity, value);
    state = state.copyWith(windowOpacity: value);
    Future(() => desktopSetMainWindowOpacity(value));
  }

  void setThemeMode(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    final oldValue = state.themeMode;
    prefs.setString(kAppThemeMode, value);
    state = state.copyWith(themeMode: value);

    AnalyticsService().logThemeChanged(oldValue ?? 'system', value);
  }

  void setAppTransparentBackground(double value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setDouble(kAppCardTransparent, value);
    state = state.copyWith(cardTransparency: value);
  }

  void setCustomColors(ThemeColors? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    if (value != null) {
      final json = jsonEncode(value.toJson());
      prefs.setString(kAppCustomColorsStoreKey, json);
    } else {
      prefs.remove(kAppCustomColorsStoreKey);
    }
    state = state.copyWith(customColors: value);
  }

  void setDisableAnimation(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDisableAnimation, value);
    state = state.copyWith(disableAnimation: value);
  }

  void setGroupedChatList(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppGroupedChatList, value);
    state = state.copyWith(groupedChatList: value);
  }

  void setDeveloperMode(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDeveloperMode, value);
    ref.invalidate(developerModeProvider);
  }

  void setFirstLaunchAt(String? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    if (value != null) {
      prefs.setString(kAppFirstLaunchAt, value);
    } else {
      prefs.remove(kAppFirstLaunchAt);
    }
    state = state.copyWith(firstLaunchAt: value);
  }

  void setAskedReview(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppAskedReview, value);
    state = state.copyWith(askedReview: value);
  }

  void setDashSearchEngine(String? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    if (value != null) {
      prefs.setString(kAppDashSearchEngine, value);
    } else {
      prefs.remove(kAppDashSearchEngine);
    }
    state = state.copyWith(dashSearchEngine: value);
  }

  void setRealmDisplayMode(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppRealmDisplayMode, value);
    state = state.copyWith(realmDisplayMode: value);
  }

  void setShowChatSystemMessages(bool value) {
    final mode = value
        ? kChatEventMessageModeVerbose
        : kChatEventMessageModeNone;
    setChatEventMessageMode(mode);
  }

  void setChatEventMessageMode(String value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppChatEventMessageMode, value);
    prefs.setBool(
      kAppShowChatSystemMessages,
      value != kChatEventMessageModeNone,
    );
    state = state.copyWith(
      chatEventMessageMode: value,
      showChatSystemMessages: value != kChatEventMessageModeNone,
    );
  }

  void setShowChatEventMessages(bool value) {
    setShowChatSystemMessages(value);
  }

  void setDashboardConfig(DashboardConfig? value) {
    final prefs = ref.read(sharedPreferencesProvider);
    if (value != null) {
      final json = jsonEncode(value.toJson());
      prefs.setString(kAppDashboardConfig, json);
    } else {
      prefs.remove(kAppDashboardConfig);
    }
    state = state.copyWith(dashboardConfig: value);
  }

  void setDashboardEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppDashboardEnabled, value);
    // A stored landing screen may not point at a page that no longer exists.
    final defaultScreen = state.defaultScreen;
    if (!value && (defaultScreen == null || defaultScreen == 'dashboard')) {
      prefs.setString(kAppDefaultScreen, 'explore');
      state = state.copyWith(dashboardEnabled: false, defaultScreen: 'explore');
      return;
    }
    state = state.copyWith(dashboardEnabled: value);
  }

  void resetDashboardConfig() {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.remove(kAppDashboardConfig);
    state = state.copyWith(dashboardConfig: null);
  }

  void setExploreSettings(ExploreSettings value) {
    final prefs = ref.read(sharedPreferencesProvider);
    final json = jsonEncode(value.toJson());
    prefs.setString(kAppExploreSettings, json);
    state = state.copyWith(exploreSettings: value);
  }

  void setMediaProxyEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppMediaProxyEnabled, value);
    state = state.copyWith(mediaProxyEnabled: value);
  }

  void setImageCompressionEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppImageCompressionEnabled, value);
    state = state.copyWith(imageCompressionEnabled: value);
  }

  void setImageCompressionQuality(int value) {
    final quality = value.clamp(10, 100);
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setInt(kAppImageCompressionQuality, quality);
    state = state.copyWith(imageCompressionQuality: quality);
  }

  void setFriendStatusDesktopNotification(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppFriendStatusDesktopNotification, value);
    state = state.copyWith(friendStatusDesktopNotification: value);
  }

  void setOutgoingCallKitEnabled(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppOutgoingCallKitEnabled, value);
    state = state.copyWith(outgoingCallKitEnabled: value);
  }

  void setWeatherNoGeolocation(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppWeatherNoGeolocation, value);
    state = state.copyWith(weatherNoGeolocation: value);
  }

  void setAutoUploadAttachments(bool value) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(kAppAutoUploadAttachments, value);
    state = state.copyWith(autoUploadAttachments: value);
  }

  void setIpOverrideMode(IpOverrideMode mode) {
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setString(kAppIpOverrideMode, mode.name);
    prefs.setBool(kAppIpOverrideEnabled, mode != IpOverrideMode.off);
    ref.invalidate(ipOverrideModeProvider);
    ref.invalidate(ipOverrideSettingsProvider);
    ref.invalidate(ipOverrideDomainsProvider);
  }

  void setIpOverrideDomains(List<String> domains) {
    final prefs = ref.read(sharedPreferencesProvider);
    final cleaned = domains
        .map((domain) => domain.trim())
        .where((domain) => domain.isNotEmpty)
        .toList();
    if (cleaned.isEmpty) {
      prefs.remove(kAppIpOverrideDomains);
    } else {
      prefs.setString(kAppIpOverrideDomains, jsonEncode(cleaned));
    }
    ref.invalidate(ipOverrideDomainsProvider);
  }

  void setIpOverrideEnabled(bool value) {
    setIpOverrideMode(value ? IpOverrideMode.complete : IpOverrideMode.off);
  }

  void setIpOverrideList(List<IpOverride> overrides) {
    final prefs = ref.read(sharedPreferencesProvider);
    if (overrides.isEmpty) {
      prefs.remove(kAppIpOverrideList);
    } else {
      final encoded = jsonEncode(overrides.map((o) => o.toJson()).toList());
      prefs.setString(kAppIpOverrideList, encoded);
    }
    ref.invalidate(ipOverrideSettingsProvider);
  }
}

final updateInfoProvider =
    NotifierProvider<UpdateInfoNotifier, (String?, String?)>(
      UpdateInfoNotifier.new,
    );

class UpdateInfoNotifier extends Notifier<(String?, String?)> {
  @override
  (String?, String?) build() {
    return (null, null);
  }

  void setUpdate(String newVersion, String newChangelog) {
    state = (newVersion, newChangelog);
  }
}
