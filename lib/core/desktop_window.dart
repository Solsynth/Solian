import 'dart:async';
import 'dart:ui' show Offset, Rect, Size;

import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/multiview/multiview.dart' as mvd;

/// Thin app-level facade over the main native window.
///
/// `window_manager` assumes a single Flutter view and its macOS registrar view
/// is nil under `multiview_desktop`. Window chrome therefore goes through the
/// multi-view library, which owns the main OS window.
bool get desktopWindowAvailable =>
    multiViewDesktopEnabled && isMultiViewDesktopSupported;

mvd.MultiViewDesktop? get _mainWindow {
  if (!desktopWindowAvailable) return null;
  try {
    return mvd.MultiViewDesktop.main;
  } catch (_) {
    return null;
  }
}

void desktopShowMainWindow() {
  final win = _mainWindow;
  if (win == null) return;
  try {
    win.show();
    win.focus();
  } catch (_) {}
}

void desktopHideMainWindow() {
  try {
    _mainWindow?.hide();
  } catch (_) {}
}

void desktopFocusMainWindow() {
  try {
    _mainWindow?.focus();
  } catch (_) {}
}

void desktopCompleteShowMainWindow() {
  try {
    _mainWindow?.completeShow();
  } catch (_) {}
}

bool desktopIsMainWindowFocused() {
  try {
    return _mainWindow?.isFocused() ?? false;
  } catch (_) {
    return false;
  }
}

bool desktopIsMainWindowVisible() {
  try {
    return _mainWindow?.isVisible() ?? false;
  } catch (_) {
    return false;
  }
}

Rect? desktopMainWindowBounds() {
  try {
    return _mainWindow?.getBounds();
  } catch (_) {
    return null;
  }
}

bool desktopIsMainWindowMaximized() {
  try {
    return _mainWindow?.isMaximized() ?? false;
  } catch (_) {
    return false;
  }
}

void desktopMinimizeMainWindow() {
  try {
    _mainWindow?.minimize();
  } catch (_) {}
}

void desktopToggleMainWindowMaximize() {
  final win = _mainWindow;
  if (win == null) return;
  try {
    if (win.isMaximized()) {
      win.unmaximize();
    } else {
      win.maximize();
    }
  } catch (_) {}
}

void desktopSetMainWindowTitleBarStyle(bool nativeFrame) {
  try {
    _mainWindow?.setTitleBarStyle(
      nativeFrame ? mvd.TitleBarStyle.normal : mvd.TitleBarStyle.hidden,
    );
  } catch (_) {}
}

/// Reapplies the native frame style to a secondary window.
///
/// Windows only recalculates the non-client area reliably once the window is
/// visible, so a style set while it was still hidden can leave the native
/// title bar on screen next to the in-app frame.
void desktopSetWindowTitleBarStyle(
  int viewId,
  bool nativeFrame, {
  bool windowButtonVisibility = true,
}) {
  if (!multiViewDesktopEnabled) return;
  try {
    mvd.MultiViewDesktop.fromId(viewId).setTitleBarStyle(
      nativeFrame ? mvd.TitleBarStyle.normal : mvd.TitleBarStyle.hidden,
      closeVisibility: windowButtonVisibility,
      maximizeVisibility: windowButtonVisibility,
      minimizeVisibility: windowButtonVisibility,
    );
  } catch (_) {}
}

void desktopSetMainWindowOpacity(double opacity) {
  try {
    _mainWindow?.setOpacity(opacity.clamp(0.0, 1.0).toDouble());
  } catch (_) {}
}

void desktopSetMainWindowPosition(Offset position) {
  final win = _mainWindow;
  if (win == null) return;
  try {
    win.setPosition(position);
  } catch (_) {}
}

void desktopSetMainWindowMinimumSize(Size size) {
  try {
    _mainWindow?.setMinimumSize(size);
  } catch (_) {}
}

int? get desktopMainWindowViewId {
  if (!desktopWindowAvailable) return null;
  try {
    return mvd.MultiViewDesktop.main.id;
  } catch (_) {
    return null;
  }
}

void addDesktopWindowListener(mvd.WindowListenerCallbacks listener) {
  final id = desktopMainWindowViewId;
  if (id == null) return;
  try {
    mvd.MultiViewDesktop.addListenerForView(id, listener);
  } catch (_) {}
}

void removeDesktopWindowListener(mvd.WindowListenerCallbacks listener) {
  final id = desktopMainWindowViewId;
  if (id == null) return;
  try {
    mvd.MultiViewDesktop.removeListenerForView(id, listener);
  } catch (_) {}
}

/// Closes every app window and lets the native runner quit its event loop.
///
/// Force destroy skips close handshakes so window prevent-close hooks cannot
/// block an explicit tray quit. Returns false when multi-view is unavailable
/// or the close cycle could not finish.
Future<bool> desktopCloseAppWindows() async {
  if (!desktopWindowAvailable) return false;
  try {
    return await mvd.MultiViewDesktop.closeApp(
      closeMode: mvd.CloseMode.destroy,
    );
  } catch (_) {
    return false;
  }
}

/// Empty implementation of the library listener surface, so callers only
/// override the events they care about.
class DesktopWindowListenerAdapter implements mvd.WindowListenerCallbacks {
  const DesktopWindowListenerAdapter();

  @override
  FutureOr<bool> onWindowClose() => true;

  @override
  void onWindowFocus() {}

  @override
  void onWindowBlur() {}

  @override
  void onWindowMaximize() {}

  @override
  void onWindowUnmaximize() {}

  @override
  void onWindowMinimize() {}

  @override
  void onWindowRestore() {}

  @override
  void onWindowResize() {}

  @override
  void onWindowResized() {}

  @override
  void onWindowMove() {}

  @override
  void onWindowMoved() {}

  @override
  void onWindowEnterFullScreen() {}

  @override
  void onWindowLeaveFullScreen() {}

  @override
  void onWindowEvent(String eventName) {}
}
