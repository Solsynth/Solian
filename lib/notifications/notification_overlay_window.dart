import 'dart:async';
import 'dart:io' show Platform;

import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart' as legacy_material;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/notification.dart';
import 'package:island/core/theme.dart';
import 'package:island/notifications/notification_item.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:logging/logging.dart';
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:multiview_desktop/multiview_desktop.dart' as mvd;

const double _kTopOverlayWidth = 520;
const double _kTopOverlayRowHeight = 64;
const double _kTopOverlayVerticalPadding = 24;
const int _kTopOverlayMaxVisibleRows = 5;

/// Computes the native top overlay window size for [itemCount] stacked
/// notification / friend-status / achievement capsules.
Size resolveNotificationOverlaySize(int itemCount) {
  final rows = itemCount.clamp(1, _kTopOverlayMaxVisibleRows);
  return Size(
    _kTopOverlayWidth,
    rows * _kTopOverlayRowHeight + _kTopOverlayVerticalPadding,
  );
}

/// Manages a single frameless, always-on-top desktop top overlay window via
/// `multiview_desktop` for all `notificationStateProvider` items (friend
/// status toasts, achievement/quest progression capsules, and pushed
/// notifications).
///
/// The native window is created once when the setting is enabled (via
/// [warmUp]) and kept invisible + click-through (`opacity: 0`,
/// `ignoreMouseEvents: true`) while idle. Toggling visibility via opacity and
/// mouse-event pass-through avoids calling native `show()` / `openWindow()`
/// when new items arrive, so the overlay never steals focus from the main
/// window or other apps.
class NotificationOverlayWindowController {
  NotificationOverlayWindowController._();

  static final NotificationOverlayWindowController instance =
      NotificationOverlayWindowController._();

  int? _windowId;
  bool _opening = false;
  int _lastItemCount = 0;
  bool _isShowing = false;

  bool get isOpen => _windowId != null;

  bool get isVisible => _windowId != null && _isShowing;

  /// Pre-warms the hidden, click-through native overlay window so subsequent
  /// notifications never call `openWindow` or `show` and never steal focus.
  Future<void> warmUp() async {
    await _ensureWindowCreated(resolveNotificationOverlaySize(1));
  }

  /// Syncs the native overlay window visibility and size with [notifications].
  void sync(List<NotificationItem> notifications) {
    unawaited(_sync(notifications));
  }

  Future<void> _sync(List<NotificationItem> notifications) async {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return;

    final itemCount = notifications.length;
    _lastItemCount = itemCount;

    if (itemCount == 0) {
      _applyVisibility(visible: false);
      return;
    }

    final targetSize = resolveNotificationOverlaySize(itemCount);
    await _ensureWindowCreated(targetSize);

    final id = _windowId;
    if (id == null) return;
    await _resizeIfNeeded(id, targetSize);
    _applyVisibility(visible: true);
  }

  Future<void> _ensureWindowCreated(Size initialSize) async {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return;
    if (_windowId != null || _opening) return;

    _opening = true;
    final mainWasFocused = _isMainWindowFocused();

    try {
      final id = await mvd.openWindow(
        (context, viewId) => SecondaryWindowScope(
          viewId: viewId,
          child: NotificationOverlayWindowApp(viewId: viewId),
        ),
        options: mvd.WindowOptions(
          size: initialSize,
          minimumSize: initialSize,
          maximumSize: initialSize,
          alwaysOnTop: true,
          alignment: Alignment.topCenter,
          backgroundColor: Colors.transparent,
          title: 'Top Overlay',
          titleBarStyle: mvd.TitleBarStyle.hidden,
          windowButtonVisibility: false,
          shellOverrides: const mvd.ViewShellOverrides(
            appearance: mvd.AppShellPatch(debugShowCheckedModeBanner: false),
          ),
        ),
      );
      _windowId = id;
      _configureWindow(id);
      _applyVisibility(visible: _lastItemCount > 0);
      unawaited(_positionWindow(id, initialSize));
      unawaited(_restoreFocusAfterOpen(id, mainWasFocused: mainWasFocused));
      Logger.root.info(
        '[NotificationOverlayWindow] Opened desktop top overlay $id',
      );

      if (_lastItemCount > 0) {
        await _resizeIfNeeded(
          id,
          resolveNotificationOverlaySize(_lastItemCount),
        );
      }
    } catch (e) {
      Logger.root.warning(
        '[NotificationOverlayWindow] Failed to open overlay: $e',
      );
    } finally {
      _opening = false;
    }
  }

  bool _isMainWindowFocused() {
    try {
      return mvd.MultiViewDesktop.main.isFocused();
    } catch (_) {
      return false;
    }
  }

  Future<void> _restoreFocusAfterOpen(
    int id, {
    required bool mainWasFocused,
  }) async {
    void restore() {
      try {
        mvd.MultiViewDesktop.fromId(id).blur();
        if (mainWasFocused) {
          mvd.MultiViewDesktop.main.focus();
        }
      } catch (_) {}
    }

    restore();
    await Future<void>.delayed(const Duration(milliseconds: 60));
    if (_windowId == id) {
      restore();
    }
  }

  Future<void> _resizeIfNeeded(int id, Size targetSize) async {
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      final currentSize = win.getSize();
      if ((currentSize.height - targetSize.height).abs() > 1) {
        win.setMinimumSize(targetSize);
        win.setMaximumSize(targetSize);
        await win.setSize(targetSize);
        await _positionWindow(id, targetSize);
      }
    } catch (e) {
      Logger.root.fine(
        '[NotificationOverlayWindow] Failed to resize overlay: $e',
      );
    }
  }

  void _applyVisibility({required bool visible}) {
    final id = _windowId;
    if (id == null) return;
    _isShowing = visible;
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      if (visible) {
        win.setOpacity(1.0);
        win.setIgnoreMouseEvents(false);
      } else {
        win.setIgnoreMouseEvents(true);
        win.setOpacity(0.0);
      }
    } catch (e) {
      Logger.root.fine(
        '[NotificationOverlayWindow] Failed to update overlay visibility: $e',
      );
    }
  }

  void _configureWindow(int id) {
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      win.setAlwaysOnTop(true);
      win.setResizable(false);
      win.setMaximizable(false);
      win.setMinimizable(false);
      win.setHasShadow(false);
      win.hideCurrentAppTabFromTaskbar(true);
      if (!kIsWeb && Platform.isMacOS) {
        win.macos.setVisibleOnAllWorkspaces(true, visibleOnFullScreen: true);
        win.macos.hideFromCollection(true);
      }
    } catch (e) {
      Logger.root.warning(
        '[NotificationOverlayWindow] Failed to configure overlay window: $e',
      );
    }
  }

  Future<void> _positionWindow(int id, Size size) async {
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      final rect = mvd.MultiViewDesktop.screen.primary().visibleRect;
      const topMargin = 16.0;
      final target = Offset(
        rect.left + (rect.width - size.width) / 2,
        rect.top + topMargin,
      );
      await win.setPosition(target);
    } catch (e) {
      Logger.root.fine(
        '[NotificationOverlayWindow] Failed to position overlay: $e',
      );
    }
  }

  Future<void> close() async {
    _lastItemCount = 0;
    _isShowing = false;
    final id = _windowId;
    if (id == null) return;
    _windowId = null;
    try {
      await mvd.MultiViewDesktop.fromId(id).closeWindow();
    } catch (e) {
      Logger.root.warning(
        '[NotificationOverlayWindow] Failed to close overlay: $e',
      );
    }
  }

  /// Called by [SolianWindowObserver] when a native window is disposed.
  void handleWindowClosed(int viewId) {
    if (_windowId != viewId) return;
    _isShowing = false;
    _windowId = null;
  }
}

/// Root widget for the native desktop top overlay window.
class NotificationOverlayWindowApp extends HookConsumerWidget {
  final int viewId;

  const NotificationOverlayWindowApp({super.key, required this.viewId});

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
          title: 'notificationOverlay'.tr(),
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
          home: const _NotificationOverlayWindowBody(),
        ),
      ),
    );
  }
}

class _NotificationOverlayWindowBody extends HookConsumerWidget {
  const _NotificationOverlayWindowBody();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isPaused = useState(false);
    final notifications = ref.watch(notificationStateProvider);
    final visibleItems = notifications
        .take(_kTopOverlayMaxVisibleRows)
        .toList(growable: false);

    if (visibleItems.isEmpty) {
      return const SizedBox.shrink();
    }

    return Material(
      color: Colors.transparent,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 12),
        child: Align(
          alignment: Alignment.topCenter,
          child: MouseRegion(
            opaque: false,
            hitTestBehavior: HitTestBehavior.deferToChild,
            onEnter: (_) => isPaused.value = true,
            onExit: (_) => isPaused.value = false,
            child: Column(
              spacing: 8,
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                for (final item in visibleItems)
                  AnimatedNotificationItem<NotificationItem>(
                    key: Key(item.id),
                    item: item,
                    itemBuilder:
                        (context, item, onDismiss, isDesktop, progress) =>
                            NotificationItemWidget(
                              item: item,
                              onDismiss: onDismiss,
                              isDesktop: isDesktop,
                              progress: progress,
                            ),
                    isDesktop: true,
                    pauseAutoDismiss: isPaused.value,
                    onDismiss: () {
                      ref
                          .read(notificationStateProvider.notifier)
                          .dismiss(item.id);
                    },
                    onRemove: () {
                      ref
                          .read(notificationStateProvider.notifier)
                          .remove(item.id);
                    },
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
