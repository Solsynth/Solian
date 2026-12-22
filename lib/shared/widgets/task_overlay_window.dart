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
import 'package:island/core/desktop_overlay_passthrough.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/task_overlay.dart';
import 'package:island/shared/widgets/task_overlay_state.dart';
import 'package:island/tasks/app_task.dart';
import 'package:logging/logging.dart';
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:island/core/multiview/multiview.dart' as mvd;

const Size _kTaskOverlayWindowSize = Size(440, 88);
const Duration _kTaskOverlayExitCloseDelay = Duration(milliseconds: 320);

/// Manages a single frameless, always-on-top desktop task overlay window via
/// `multiview_desktop`.
///
/// The native window is created once when the setting is enabled (via
/// [warmUp]) and kept invisible + click-through (`opacity: 0`,
/// `ignoreMouseEvents: true`) while idle. Toggling visibility via opacity and
/// mouse-event pass-through avoids calling native `show()` / `openWindow()`
/// when tasks start, so the overlay never steals focus from the main window or
/// other apps. Tapping the floating pill focuses the main window and opens the
/// tasks sheet there.
class TaskOverlayWindowController {
  TaskOverlayWindowController._();

  static final TaskOverlayWindowController instance =
      TaskOverlayWindowController._();

  int? _windowId;
  bool _opening = false;
  bool _shouldBeVisible = false;
  bool _isShowing = false;
  Timer? _hideTimer;
  Timer? _warmUpTimer;
  final OverlayHitTestRegistry _hitTestRegistry = OverlayHitTestRegistry();
  DesktopOverlayPassthroughController? _passthrough;

  bool get isOpen => _windowId != null;

  bool get isVisible => _windowId != null && _isShowing;

  /// Pre-warms the hidden, click-through native overlay window so subsequent
  /// task appearances never call `openWindow` or `show` and never steal focus.
  Future<void> warmUp() {
    // Defer off the current frame/build stack so native FFI `createWindow`
    // never triggers `PlatformDispatcher._addView` -> `didChangeMetrics`
    // during `WindowScaffold.build`.
    _warmUpTimer?.cancel();
    final completer = Completer<void>();
    _warmUpTimer = Timer(Duration.zero, () async {
      _warmUpTimer = null;
      try {
        await _ensureWindowCreated();
      } finally {
        if (!completer.isCompleted) completer.complete();
      }
    });
    return completer.future;
  }

  /// Syncs the native overlay window visibility with the current [tasks].
  void sync(List<AppTask> tasks) {
    final snapshot = buildTaskOverlaySnapshot(tasks, now: DateTime.now());
    _shouldBeVisible = snapshot.isVisible;
    // Run off the current frame/notifier stack so native FFI calls never
    // re-enter Flutter's scheduler mid-frame.
    Timer.run(() => unawaited(_sync(snapshot.isVisible)));
  }

  Future<void> _sync(bool visible) async {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return;

    if (visible) {
      _hideTimer?.cancel();
      _hideTimer = null;
      await _ensureWindowCreated();
      if (_shouldBeVisible) {
        _applyVisibility(visible: true);
      }
      return;
    }

    if (_windowId != null && _isShowing && _hideTimer == null) {
      _hideTimer = Timer(_kTaskOverlayExitCloseDelay, () {
        _hideTimer = null;
        if (!_shouldBeVisible) {
          _applyVisibility(visible: false);
        }
      });
    }
  }

  Future<void> _ensureWindowCreated() async {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return;
    if (_windowId != null || _opening) return;

    _opening = true;
    final mainWasFocused = _isMainWindowFocused();

    try {
      final id = await mvd.openWindow(
        (context, viewId) => SecondaryWindowScope(
          viewId: viewId,
          child: TaskOverlayWindowApp(
            viewId: viewId,
            hitTestRegistry: _hitTestRegistry,
          ),
        ),
        options: mvd.WindowOptions(
          size: _kTaskOverlayWindowSize,
          minimumSize: _kTaskOverlayWindowSize,
          maximumSize: _kTaskOverlayWindowSize,
          alwaysOnTop: true,
          alignment: Alignment.bottomCenter,
          backgroundColor: Colors.transparent,
          title: 'Task Overlay',
          titleBarStyle: mvd.TitleBarStyle.hidden,
          windowButtonVisibility: false,
          shellOverrides: const mvd.ViewShellOverrides(
            appearance: mvd.AppShellPatch(debugShowCheckedModeBanner: false),
          ),
        ),
      );
      _windowId = id;
      desktopSetWindowTitleBarStyle(id, false, windowButtonVisibility: false);
      _passthrough?.dispose();
      _passthrough = DesktopOverlayPassthroughController(
        viewId: id,
        registry: _hitTestRegistry,
      );
      _configureWindow(id);
      _applyVisibility(visible: _shouldBeVisible);
      unawaited(_positionWindow(id));
      unawaited(_restoreFocusAfterOpen(id, mainWasFocused: mainWasFocused));
      Logger.root.info('[TaskOverlayWindow] Opened desktop task overlay $id');
    } catch (e) {
      Logger.root.warning('[TaskOverlayWindow] Failed to open overlay: $e');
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
    // Native macOS `show` dispatches `focusWindow` asynchronously; restore
    // once more after that tick so the main window keeps keyboard focus.
    await Future<void>.delayed(const Duration(milliseconds: 60));
    if (_windowId == id) {
      restore();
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
        _passthrough?.start();
      } else {
        _passthrough?.stop(ignoreMouseEvents: true);
        win.setIgnoreMouseEvents(true);
        win.setOpacity(0.0);
      }
    } catch (e) {
      Logger.root.fine(
        '[TaskOverlayWindow] Failed to update overlay visibility: $e',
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
      if (!kIsWeb && Platform.isMacOS) {
        win.macos.setVisibleOnAllWorkspaces(true, visibleOnFullScreen: true);
        win.macos.hideFromCollection(true);
      } else {
        // On macOS, hideCurrentAppTabFromTaskbar switches the whole process
        // to NSApplication.ActivationPolicy.accessory (hiding the Dock icon
        // and menu bar). Windows/Linux hide only this window's taskbar tab.
        win.hideCurrentAppTabFromTaskbar(true);
      }
    } catch (e) {
      Logger.root.warning(
        '[TaskOverlayWindow] Failed to configure overlay window: $e',
      );
    }
  }

  Future<void> _positionWindow(int id) async {
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      final rect = mvd.MultiViewDesktop.screen.primary().visibleRect;
      final size = win.getSize();
      const bottomMargin = 16.0;
      final target = Offset(
        rect.left + (rect.width - size.width) / 2,
        rect.bottom - size.height - bottomMargin,
      );
      await win.setPosition(target);
    } catch (e) {
      Logger.root.fine('[TaskOverlayWindow] Failed to position overlay: $e');
    }
  }

  Future<void> close() async {
    _warmUpTimer?.cancel();
    _warmUpTimer = null;
    _hideTimer?.cancel();
    _hideTimer = null;
    _shouldBeVisible = false;
    _isShowing = false;
    _passthrough?.dispose();
    _passthrough = null;
    _hitTestRegistry.clear();
    final id = _windowId;
    if (id == null) return;
    _windowId = null;
    try {
      await mvd.MultiViewDesktop.fromId(id).closeWindow();
    } catch (e) {
      Logger.root.warning('[TaskOverlayWindow] Failed to close overlay: $e');
    }
  }

  /// Called by [SolianWindowObserver] when a native window is disposed.
  void handleWindowClosed(int viewId) {
    if (_windowId != viewId) return;
    _hideTimer?.cancel();
    _hideTimer = null;
    _passthrough?.dispose();
    _passthrough = null;
    _hitTestRegistry.clear();
    _isShowing = false;
    _windowId = null;
  }
}

/// Root widget for the native desktop task overlay window.
class TaskOverlayWindowApp extends HookConsumerWidget {
  final int viewId;
  final OverlayHitTestRegistry? hitTestRegistry;

  const TaskOverlayWindowApp({
    super.key,
    required this.viewId,
    this.hitTestRegistry,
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
          title: 'taskOverlay'.tr(),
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
          home: hitTestRegistry != null
              ? OverlayHitTestScope(
                  registry: hitTestRegistry!,
                  child: _TaskOverlayWindowBody(),
                )
              : _TaskOverlayWindowBody(),
        ),
      ),
    );
  }
}

class _TaskOverlayWindowBody extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Material(
      color: Colors.transparent,
      child: TaskOverlay(
        onTap: () {
          if (multiViewDesktopEnabled) {
            try {
              final main = mvd.MultiViewDesktop.main;
              main.show();
              main.focus();
            } catch (_) {}
          }
          showTaskOverlaySheet(ref);
        },
      ),
    );
  }
}
