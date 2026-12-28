/// Web implementation of the multiview facade.
///
/// `multiview_desktop` links `dart:ffi` and `dart:io`, so the web target cannot
/// compile it at all. Shared widgets still reference its types and statics for
/// secondary native windows, so this file mirrors only the surface Solian uses
/// with inert implementations. Secondary native windows never exist on the web
/// and every call site is guarded by `multiViewDesktopEnabled` /
/// `isMultiViewDesktopSupported`, so these stubs are never exercised.
///
/// When a new `multiview_desktop` member is used from shared code, add it here
/// too, otherwise `flutter build web` fails.
library;

import 'dart:async';

import 'package:flutter/widgets.dart';

/// Close strategy when windows shut down. Mirrors `multiview_desktop` so shared
/// code can name it on web.
enum CloseMode { none, softCascade, forceSecondary, destroy }

/// Native title-bar appearance for an OS window.
enum TitleBarStyle { normal, hidden }

/// Edge or corner used when starting a native resize drag.
enum ResizeEdge {
  top,
  left,
  right,
  bottom,
  topLeft,
  bottomLeft,
  topRight,
  bottomRight,
}

/// Inert stand-in for `multiview_desktop`'s per-window options.
class WindowOptions {
  const WindowOptions({
    this.size,
    this.minimumSize,
    this.maximumSize,
    this.maximize,
    this.alignment = Alignment.center,
    this.backgroundColor,
    this.titleBarStyle,
    this.windowButtonVisibility,
    this.title,
    this.fullScreen,
    this.alwaysOnTop,
    this.showOnInit,
    this.shellOverrides,
  });

  final Size? size;
  final Size? minimumSize;
  final Size? maximumSize;
  final bool? maximize;
  final Alignment? alignment;
  final Color? backgroundColor;
  final TitleBarStyle? titleBarStyle;
  final bool? windowButtonVisibility;
  final String? title;
  final bool? fullScreen;
  final bool? alwaysOnTop;
  final bool? showOnInit;
  final ViewShellOverrides? shellOverrides;
}

/// Inert stand-in for the app-wide shell patch.
class AppShellPatch {
  const AppShellPatch({this.debugShowCheckedModeBanner});

  final bool? debugShowCheckedModeBanner;
}

/// Inert stand-in for per-view shell overrides.
class ViewShellOverrides {
  const ViewShellOverrides({this.appearance});

  final AppShellPatch? appearance;
}

/// Inert stand-in for native open/close animations.
class ViewAnimationConfig {
  const ViewAnimationConfig();

  static const disabled = ViewAnimationConfig();

  factory ViewAnimationConfig.openClose({
    int? fps,
    Curve curve = Curves.easeIn,
    Duration windowOpenDuration = const Duration(milliseconds: 150),
    Duration windowCloseDuration = const Duration(milliseconds: 150),
    Duration modelessOpenDuration = const Duration(milliseconds: 150),
    Duration modelessCloseDuration = const Duration(milliseconds: 150),
    Duration popupOpenDuration = const Duration(milliseconds: 150),
    Duration popupCloseDuration = const Duration(milliseconds: 150),
    bool windowFadeInOnOpen = true,
    bool windowFadeOutOnClose = true,
    bool modelessFadeInOnOpen = true,
    bool modelessFadeOutOnClose = true,
    bool popupFadeInOnOpen = true,
    bool popupFadeOutOnClose = true,
  }) => const ViewAnimationConfig();
}

/// Inert stand-in for cross-platform behavior parameters.
class MultiPlatformParams {
  const MultiPlatformParams({
    this.closeAppAfterLastWindowClosed = true,
    this.enableDynamicAnchor = false,
    this.animation = const ViewAnimationConfig(),
  });

  final bool closeAppAfterLastWindowClosed;
  final bool enableDynamicAnchor;
  final ViewAnimationConfig animation;
}

/// Inert stand-in for macOS lifecycle parameters.
class MacosPlatformParams {
  const MacosPlatformParams({
    this.saveLastWindowToReopen = true,
    this.onTerminate,
    this.onTaskbarTap,
  });

  final bool saveLastWindowToReopen;
  final Future<bool> Function()? onTerminate;
  final Function? onTaskbarTap;
}

/// Inert stand-in for the `runMultiApp` configuration.
class MultiAppConfig {
  const MultiAppConfig({
    this.generalParams = const MultiPlatformParams(),
    this.macosParams = const MacosPlatformParams(),
    this.mainWindowOptions,
    this.globalWindowOptions,
    this.observers = const <WindowObserver>[],
  });

  final MultiPlatformParams generalParams;
  final MacosPlatformParams macosParams;
  final WindowOptions? mainWindowOptions;
  final WindowOptions? globalWindowOptions;
  final List<WindowObserver> observers;
}

/// Inert stand-in for native window lifecycle observers.
abstract class WindowObserver {
  void onWindowOpened(int viewId, {int? parentViewId}) {}

  void onDialogOpened(int dialogId, {required int parentViewId}) {}

  void onWindowClosed(int viewId) {}

  void onDialogClose(int dialogId) {}

  void onAnchorChanged(int? previousViewId, int? newViewId) {}

  void onWindowEvent(int viewId, String eventName) {}

  void onDialogEvent(int viewId, String eventName) {}
}

/// Inert stand-in for the native window event interface.
abstract interface class WindowListenerCallbacks {
  FutureOr<bool> onWindowClose();

  void onWindowFocus();

  void onWindowBlur();

  void onWindowMaximize();

  void onWindowUnmaximize();

  void onWindowMinimize();

  void onWindowRestore();

  void onWindowResize();

  void onWindowResized();

  void onWindowMove();

  void onWindowMoved();

  void onWindowEnterFullScreen();

  void onWindowLeaveFullScreen();

  void onWindowEvent(String eventName);
}

/// Inert stand-in for a connected display.
class Display {
  const Display({
    required this.id,
    this.name,
    this.size = Size.zero,
    this.visiblePosition,
    this.visibleSize,
  });

  final String id;
  final String? name;
  final Size size;
  final Offset? visiblePosition;
  final Size? visibleSize;

  /// Visible work area in logical pixels.
  Rect get visibleRect => Rect.fromLTWH(
    visiblePosition?.dx ?? 0,
    visiblePosition?.dy ?? 0,
    visibleSize?.width ?? size.width,
    visibleSize?.height ?? size.height,
  );
}

/// Inert stand-in for connected-display queries.
class MultiViewDesktopScreen {
  const MultiViewDesktopScreen._();

  static const MultiViewDesktopScreen instance = MultiViewDesktopScreen._();

  Display primary() => const Display(id: 'web');

  List<Display> all() => const <Display>[];

  Offset cursorPoint() => Offset.zero;

  Offset cursorPhysicalPoint() => Offset.zero;
}

/// Inert stand-in for the macOS-only window APIs.
class MultiViewDesktopMacos {
  const MultiViewDesktopMacos();

  bool isHideFromCollection() => false;

  void hideFromCollection(bool isHideFromCollection) {}

  bool isVisibleOnAllWorkspaces() => false;

  void setVisibleOnAllWorkspaces(
    bool visible, {
    bool visibleOnFullScreen = false,
  }) {}

  void setBadgeLabel({String? label}) {}

  bool isOnActiveSpace() => true;
}

const int _kMainViewId = 0;

/// Inert stand-in for a native OS window handle.
///
/// Every member is a no-op: the web target never owns more than the browser
/// view, and all call sites are gated on desktop multi-view support.
class MultiViewDesktop {
  const MultiViewDesktop._(this.id);

  const MultiViewDesktop.of(BuildContext context) : id = _kMainViewId;

  const MultiViewDesktop.fromId(int viewId) : id = viewId;

  final int id;

  static const MultiViewDesktop main = MultiViewDesktop._(_kMainViewId);

  static const MultiViewDesktopScreen screen = MultiViewDesktopScreen.instance;

  MultiViewDesktopMacos get macos => const MultiViewDesktopMacos();

  static int getIdByContext(BuildContext context) => _kMainViewId;

  static Future<bool> closeApp({CloseMode? closeMode}) async => false;

  static void addListenerForView(
    int publicViewId,
    WindowListenerCallbacks listener,
  ) {}

  static void removeListenerForView(
    int publicViewId,
    WindowListenerCallbacks listener,
  ) {}

  void show() {}

  void hide() {}

  void completeShow() {}

  bool isVisible() => false;

  void focus() {}

  void blur() {}

  bool isFocused() => false;

  String getTitle() => '';

  void setTitle(String title) {}

  void setTitleBarStyle(
    TitleBarStyle style, {
    bool closeVisibility = true,
    bool maximizeVisibility = true,
    bool minimizeVisibility = true,
  }) {}

  void setOpacity(double opacity) {}

  double getOpacity() => 1;

  void setHasShadow(bool value) {}

  bool hasShadow() => false;

  void setIgnoreMouseEvents(bool ignore, {bool mouseMoveEvents = false}) {}

  void setPreventClose(bool isPreventClose) {}

  bool isPreventClose() => false;

  void hideCurrentAppTabFromTaskbar(bool isHide) {}

  Rect getBounds() => Rect.zero;

  Rect getPhysicalBounds() => Rect.zero;

  Size getSize() => Size.zero;

  Offset getPosition() => Offset.zero;

  Future<void> setPosition(Offset position) async {}

  Future<bool> setSize(Size size) async => false;

  void setMinimumSize(Size size) {}

  void setMaximumSize(Size size) {}

  void maximize({bool vertically = false}) {}

  void unmaximize() {}

  bool isMaximized() => false;

  void minimize() {}

  bool isMinimized() => false;

  void restore() {}

  void setFullScreen(bool isFullScreen) {}

  bool isFullScreen() => false;

  void setResizable(bool isResizable) {}

  bool isResizable() => false;

  void setMovable(bool isMovable) {}

  bool isMovable() => false;

  void setMinimizable(bool isMinimizable) {}

  bool isMinimizable() => false;

  void setMaximizable(bool isMaximizable) {}

  bool isMaximizable() => false;

  void setClosable(bool isClosable) {}

  bool isClosable() => false;

  void setAlwaysOnTop(bool isAlwaysOnTop) {}

  bool isAlwaysOnTop() => false;

  void startDragging() {}

  void startResizing(ResizeEdge edge) {}

  Future<bool> closeWindow() async => false;
}

/// Drag area that moves the current OS window. Inert without native windows.
class DragToMoveArea extends StatelessWidget {
  const DragToMoveArea({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => child;
}

/// Drag area that resizes the current OS window. Inert without native windows.
class DragToResizeArea extends StatelessWidget {
  const DragToResizeArea({
    super.key,
    required this.resizeEdge,
    required this.child,
    this.enableResizeEdge,
  });

  final ResizeEdge resizeEdge;
  final Widget child;
  final bool? enableResizeEdge;

  @override
  Widget build(BuildContext context) => child;
}

/// Opens a secondary OS window. There are none on the web.
Future<int> openWindow(
  Widget Function(BuildContext context, int publicId) childBuilder, {
  WindowOptions? options,
  BuildContext? parentContext,
}) async => -1;

/// Runs the app with the multiview engine. Unsupported on the web, where
/// `runApp` is used instead.
Never runMultiApp({
  required Widget Function(BuildContext globalScopeContext, int publicId) home,
  Widget Function(Widget child)? globalScope,
  MultiAppConfig? config,
}) {
  throw UnsupportedError(
    'multiview_desktop is only available on macOS, Windows, and Linux',
  );
}
