import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_window.dart';

/// Persists the live desktop window geometry through [AppSettingsNotifier]
/// (which writes `kAppWindowPosition`, `kAppWindowSize` and
/// `kAppWindowMaximized` into shared preferences), so the next launch
/// restores the same window layout.
///
/// Reads the live window state rather than the notifier's cached copy, so a
/// caller can flush the freshest geometry right before the process exits
/// without waiting for a resize event to have propagated.
Future<void> saveWindowStateNow(WidgetRef ref) async {
  final bounds = desktopMainWindowBounds();
  if (bounds == null) return;
  final maximized = desktopIsMainWindowMaximized();
  final notifier = ref.read(appSettingsProvider.notifier);
  if (maximized) {
    await notifier.setWindowMaximized(true);
  } else {
    await notifier.setWindowBounds(bounds);
  }
}

/// Listens for native window geometry events during the session and persists
/// the window state as it changes, so the last layout survives app restarts
/// and force-kills. Works around lifecycle-only saves that run too late on
/// desktop: the plugin emits `resized`/`moved` while the interaction is
/// happening, which does not rely on a teardown signal.
///
/// Resize and move bursts during a live drag are debounced so the state is
/// written once the drag settles. Maximized is tracked as a flag because
/// maximizing changes the frame without a size event here, and the frame size
/// reported while maximized is not meaningful to persist.
class WindowStateListener extends DesktopWindowListenerAdapter {
  WindowStateListener(this._ref);

  final WidgetRef _ref;

  Timer? _saveTimer;

  /// Starts listening and records the current geometry as a baseline.
  Future<void> start() async {
    addDesktopWindowListener(this);
    // Callers start this from a widget effect, which runs during the build
    // phase here; persist after that phase instead of writing a provider.
    await Future.microtask(() => saveWindowStateNow(_ref));
  }

  void stop() {
    _saveTimer?.cancel();
    removeDesktopWindowListener(this);
  }

  void _scheduleSave() {
    _saveTimer?.cancel();
    _saveTimer = Timer(const Duration(milliseconds: 200), () {
      _saveTimer = null;
      unawaited(saveWindowStateNow(_ref).catchError((_) {}));
    });
  }

  @override
  void onWindowResized() => _scheduleSave();

  @override
  void onWindowMoved() => _scheduleSave();

  @override
  void onWindowMaximize() => _scheduleSave();

  @override
  void onWindowUnmaximize() => _scheduleSave();

  @override
  FutureOr<bool> onWindowClose() {
    // A final best-effort flush when the window is closed through the native
    // path. The tray "Exit App" action bypasses this.
    _saveTimer?.cancel();
    unawaited(saveWindowStateNow(_ref).catchError((_) {}));
    return true;
  }
}

/// Installs a fire-and-forget listener that flushes the window geometry when
/// the app is about to terminate through the native close path.
class WindowStateCloseHook {
  WindowStateCloseHook(this._ref);

  final WidgetRef _ref;

  static _NativeWindowCloseListener? _listener;

  void install() {
    if (_listener == null) {
      _listener = _NativeWindowCloseListener(() => saveWindowStateNow(_ref));
      addDesktopWindowListener(_listener!);
    }
  }

  /// Removes the hook; used by tests to reset module state between cases.
  static void remove() {
    if (_listener != null) {
      removeDesktopWindowListener(_listener!);
      _listener = null;
    }
  }
}

class _NativeWindowCloseListener extends DesktopWindowListenerAdapter {
  _NativeWindowCloseListener(this._onClose);

  final Future<void> Function() _onClose;

  @override
  FutureOr<bool> onWindowClose() {
    unawaited(_onClose().catchError((_) {}));
    return true;
  }
}
