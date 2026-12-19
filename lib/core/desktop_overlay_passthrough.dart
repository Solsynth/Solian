import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/multiview/multiview.dart' as mvd;

/// Snapshot of cursor and window geometry used to determine whether the OS
/// cursor is currently over an interactive region of an overlay window.
class OverlayWindowGeometry {
  /// Cursor position in the same coordinate space as [bounds].
  final Offset cursor;

  /// Native window bounds in the same coordinate space as [cursor].
  final Rect bounds;

  /// Window size in Flutter logical pixels (matching `RenderBox` coordinates).
  final Size logicalSize;

  const OverlayWindowGeometry({
    required this.cursor,
    required this.bounds,
    required this.logicalSize,
  });
}

/// Platform abstraction for querying cursor/window geometry and toggling
/// native mouse-event pass-through on an overlay window.
abstract interface class OverlayPassthroughPlatform {
  OverlayWindowGeometry? readGeometry(int viewId);

  void setIgnoreMouseEvents(int viewId, bool ignore);
}

class _MvdOverlayPassthroughPlatform implements OverlayPassthroughPlatform {
  const _MvdOverlayPassthroughPlatform();

  @override
  OverlayWindowGeometry? readGeometry(int viewId) {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return null;
    try {
      final win = mvd.MultiViewDesktop.fromId(viewId);
      if (defaultTargetPlatform == TargetPlatform.windows) {
        final bounds = win.getPhysicalBounds();
        final logicalSize = win.getSize();
        final cursor = mvd.MultiViewDesktop.screen.cursorPhysicalPoint();
        return OverlayWindowGeometry(
          cursor: cursor,
          bounds: bounds,
          logicalSize: logicalSize,
        );
      }
      final bounds = win.getBounds();
      final cursor = mvd.MultiViewDesktop.screen.cursorPoint();
      return OverlayWindowGeometry(
        cursor: cursor,
        bounds: bounds,
        logicalSize: bounds.size,
      );
    } catch (_) {
      return null;
    }
  }

  @override
  void setIgnoreMouseEvents(int viewId, bool ignore) {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return;
    try {
      mvd.MultiViewDesktop.fromId(viewId).setIgnoreMouseEvents(ignore);
    } catch (_) {}
  }
}

class _OverlayInteractiveRegionEntry {
  final BuildContext context;
  EdgeInsets hitPadding;

  _OverlayInteractiveRegionEntry({
    required this.context,
    required this.hitPadding,
  });

  Rect? computeRect() {
    if (!context.mounted) return null;
    final renderObject = context.findRenderObject();
    if (renderObject is! RenderBox ||
        !renderObject.attached ||
        !renderObject.hasSize) {
      return null;
    }
    final size = renderObject.size;
    if (size.isEmpty) return null;
    final origin = renderObject.localToGlobal(Offset.zero);
    return Rect.fromLTRB(
      origin.dx - hitPadding.left,
      origin.dy - hitPadding.top,
      origin.dx + size.width + hitPadding.right,
      origin.dy + size.height + hitPadding.bottom,
    );
  }
}

/// Tracks the interactive widget bounds inside a transparent native desktop
/// overlay window so transparent whitespace can pass clicks through to windows
/// underneath.
class OverlayHitTestRegistry {
  final Set<_OverlayInteractiveRegionEntry> _entries = {};

  /// When true, any cursor position inside the window bounds is treated as
  /// interactive (for example, while a hover-revealed frame is visible).
  bool forceInteractive = false;

  int _gestureLockCount = 0;

  /// Whether an active pointer gesture (such as a manual resize drag) is
  /// holding the window interactive even if the cursor briefly leaves bounds.
  bool get hasGestureLock => _gestureLockCount > 0;

  /// Reactive notifier reflecting whether the overlay window is currently
  /// capturing mouse events (`true`) or passing them through (`false`).
  final ValueNotifier<bool> isInteractiveNotifier = ValueNotifier<bool>(false);

  void lockInteractive() {
    _gestureLockCount++;
  }

  void unlockInteractive() {
    if (_gestureLockCount > 0) {
      _gestureLockCount--;
    }
  }

  void _register(_OverlayInteractiveRegionEntry entry) {
    _entries.add(entry);
  }

  void _unregister(_OverlayInteractiveRegionEntry entry) {
    _entries.remove(entry);
  }

  /// Returns `true` if [localPoint] (in window-local logical coordinates)
  /// falls inside any registered interactive region, or if [forceInteractive]
  /// is enabled.
  bool hitTest(Offset localPoint) {
    if (forceInteractive) return true;
    for (final entry in _entries) {
      final rect = entry.computeRect();
      if (rect != null && rect.contains(localPoint)) {
        return true;
      }
    }
    return false;
  }

  void clear() {
    _entries.clear();
    forceInteractive = false;
    _gestureLockCount = 0;
  }

  void dispose() {
    clear();
    isInteractiveNotifier.dispose();
  }
}

/// Provides an [OverlayHitTestRegistry] to descendant
/// [OverlayInteractiveRegion] widgets inside a desktop overlay window.
class OverlayHitTestScope extends InheritedWidget {
  final OverlayHitTestRegistry registry;

  const OverlayHitTestScope({
    super.key,
    required this.registry,
    required super.child,
  });

  static OverlayHitTestRegistry? maybeOf(BuildContext context) {
    return context
        .dependOnInheritedWidgetOfExactType<OverlayHitTestScope>()
        ?.registry;
  }

  @override
  bool updateShouldNotify(OverlayHitTestScope oldWidget) =>
      registry != oldWidget.registry;
}

/// Marks [child] as an interactive region inside an [OverlayHitTestScope].
///
/// Outside an [OverlayHitTestScope] (for example, in-app overlays or tests),
/// this widget is a transparent no-op wrapper.
class OverlayInteractiveRegion extends StatefulWidget {
  final Widget child;
  final EdgeInsets hitPadding;

  const OverlayInteractiveRegion({
    super.key,
    required this.child,
    this.hitPadding = EdgeInsets.zero,
  });

  @override
  State<OverlayInteractiveRegion> createState() =>
      _OverlayInteractiveRegionState();
}

class _OverlayInteractiveRegionState extends State<OverlayInteractiveRegion> {
  OverlayHitTestRegistry? _registry;
  _OverlayInteractiveRegionEntry? _entry;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final nextRegistry = OverlayHitTestScope.maybeOf(context);
    if (nextRegistry == _registry) return;
    _detach();
    _registry = nextRegistry;
    if (nextRegistry != null) {
      final entry = _OverlayInteractiveRegionEntry(
        context: context,
        hitPadding: widget.hitPadding,
      );
      _entry = entry;
      nextRegistry._register(entry);
    }
  }

  @override
  void didUpdateWidget(OverlayInteractiveRegion oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.hitPadding != widget.hitPadding) {
      _entry?.hitPadding = widget.hitPadding;
    }
  }

  void _detach() {
    final entry = _entry;
    if (entry != null) {
      _registry?._unregister(entry);
      _entry = null;
    }
  }

  @override
  void dispose() {
    _detach();
    _registry = null;
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

/// Polls the OS cursor position while a transparent desktop overlay window is
/// visible and toggles native `setIgnoreMouseEvents` so only registered
/// [OverlayInteractiveRegion] bounds capture clicks while transparent
/// whitespace passes clicks through to underlying windows.
class DesktopOverlayPassthroughController {
  final int viewId;
  final OverlayHitTestRegistry registry;
  final Duration pollInterval;
  final OverlayPassthroughPlatform _platform;

  Timer? _timer;
  bool _active = false;
  bool? _lastIgnoring;

  DesktopOverlayPassthroughController({
    required this.viewId,
    required this.registry,
    this.pollInterval = const Duration(milliseconds: 25),
    OverlayPassthroughPlatform? platform,
  }) : _platform = platform ?? const _MvdOverlayPassthroughPlatform();

  bool get isActive => _active;

  bool get isIgnoringMouseEvents => _lastIgnoring ?? true;

  /// Begins polling cursor position and syncing mouse-event pass-through.
  void start() {
    if (_active) return;
    _active = true;
    evaluateNow();
    _timer = Timer.periodic(pollInterval, (_) => evaluateNow());
  }

  /// Stops polling and optionally restores full click-through on the window.
  void stop({bool ignoreMouseEvents = true}) {
    _timer?.cancel();
    _timer = null;
    _active = false;
    if (ignoreMouseEvents) {
      _applyIgnoring(true);
    }
  }

  /// Evaluates the current cursor position once and updates native
  /// `setIgnoreMouseEvents` if the state changed.
  void evaluateNow() {
    if (!_active) return;
    if (registry.hasGestureLock) {
      _applyIgnoring(false);
      return;
    }

    final geometry = _platform.readGeometry(viewId);
    if (geometry == null) return;

    final bounds = geometry.bounds;
    final logicalSize = geometry.logicalSize;
    final bool shouldIgnore;
    if (bounds.isEmpty ||
        logicalSize.isEmpty ||
        !bounds.contains(geometry.cursor)) {
      shouldIgnore = true;
    } else {
      final localPoint = Offset(
        (geometry.cursor.dx - bounds.left) * logicalSize.width / bounds.width,
        (geometry.cursor.dy - bounds.top) * logicalSize.height / bounds.height,
      );
      shouldIgnore = !registry.hitTest(localPoint);
    }

    _applyIgnoring(shouldIgnore);
  }

  void _applyIgnoring(bool ignore) {
    if (_lastIgnoring == ignore) return;
    _lastIgnoring = ignore;
    _platform.setIgnoreMouseEvents(viewId, ignore);
    final interactive = !ignore;
    if (registry.isInteractiveNotifier.value != interactive) {
      registry.isInteractiveNotifier.value = interactive;
    }
  }

  void dispose() {
    _timer?.cancel();
    _timer = null;
    _active = false;
    _lastIgnoring = null;
  }
}
