import 'dart:async';
import 'dart:math' as math;
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/core/theme.dart';
import 'package:island/posts/compose.dart';
import 'package:island/posts/screens/compose_post.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// A single authoring request active in [QuickComposeController].
class QuickComposeRequest {
  final int id;
  final SnPost? originalPost;
  final PostComposeInitialState? initialState;
  final SnPost? replyingTo;
  final SnPost? forwardingTo;
  final SnPost? chainingTo;

  const QuickComposeRequest({
    required this.id,
    this.originalPost,
    this.initialState,
    this.replyingTo,
    this.forwardingTo,
    this.chainingTo,
  });

  bool get isBlankNewPost =>
      originalPost == null &&
      initialState == null &&
      replyingTo == null &&
      forwardingTo == null &&
      chainingTo == null;
}

/// Manages the Gmail-style bottom-right floating compose sheet.
///
/// Mounted as an [OverlayEntry] inside the root [Navigator]'s [Overlay] so that:
/// - The sheet stays anchored in the bottom-right across tabs and pages.
/// - Every modal, bottom sheet, dialog, popup menu and autocomplete inside the
///   composer finds the root [Navigator] and renders *above* the dock (via
///   [QuickComposeNavigatorObserver]).
/// - Touches outside the dock pass straight through to the underlying page.
class QuickComposeController extends ChangeNotifier {
  QuickComposeController._();

  static final QuickComposeController instance = QuickComposeController._();

  final GlobalKey<_QuickComposeDockState> _dockKey =
      GlobalKey<_QuickComposeDockState>(debugLabel: 'quick_compose_dock');

  QuickComposeRequest? _activeRequest;
  Completer<bool?>? _completer;
  OverlayEntry? _entry;
  OverlayState? _overlay;
  int _nextId = 0;

  bool _isMinimized = false;
  bool _isExpanded = false;
  bool _isClosing = false;
  bool _reassertScheduled = false;

  /// Routes currently mounted that must paint above the dock: popup menus,
  /// modal bottom sheets, dialogs, and non-opaque page routes (the attention
  /// modals). The dock sits below the lowest one's first entry.
  final List<Route<dynamic>> _coveringRoutes = <Route<dynamic>>[];

  QuickComposeRequest? get activeRequest => _activeRequest;
  bool get isOpen => _activeRequest != null;
  bool get isMinimized => _isMinimized;
  bool get isExpanded => _isExpanded;
  bool get isClosing => _isClosing;

  /// Opens (or updates) the floating compose dock and resolves to `true` once
  /// a post is published, or `null` when dismissed.
  Future<bool?> show(
    BuildContext context, {
    SnPost? originalPost,
    PostComposeInitialState? initialState,
    SnPost? replyingTo,
    SnPost? forwardingTo,
    SnPost? chainingTo,
  }) {
    final overlay = Navigator.of(context, rootNavigator: true).overlay;
    if (overlay == null) {
      return Future.value(null);
    }

    final isBlankRequest =
        originalPost == null &&
        initialState == null &&
        replyingTo == null &&
        forwardingTo == null &&
        chainingTo == null;

    // If a blank compose dock is already open (e.g. minimized), just restore it
    // instead of resetting the user's in-progress draft.
    if (_activeRequest != null &&
        !_isClosing &&
        _activeRequest!.isBlankNewPost &&
        isBlankRequest &&
        _completer != null &&
        !_completer!.isCompleted) {
      if (_isMinimized) {
        _isMinimized = false;
        notifyListeners();
      }
      bringToFront();
      return _completer!.future;
    }

    final previous = _completer;
    if (previous != null && !previous.isCompleted) {
      previous.complete(null);
    }

    final completer = Completer<bool?>();
    _completer = completer;
    _activeRequest = QuickComposeRequest(
      id: ++_nextId,
      originalPost: originalPost,
      initialState: initialState,
      replyingTo: replyingTo,
      forwardingTo: forwardingTo,
      chainingTo: chainingTo,
    );
    _isMinimized = false;
    _isClosing = false;

    _ensureOverlayInserted(overlay);
    notifyListeners();
    _dockKey.currentState?.animateIn();
    return completer.future;
  }

  /// Animates the dock closed and resolves the pending [show] future.
  void close(bool submitted) {
    if (!isOpen || _isClosing) return;

    final completer = _completer;
    _completer = null;
    _isClosing = true;
    notifyListeners();

    if (completer != null && !completer.isCompleted) {
      completer.complete(submitted ? true : null);
    }

    final dockState = _dockKey.currentState;
    if (dockState != null && dockState.mounted) {
      dockState.animateOut().then((_) {
        // Only tear down if a new show() hasn't reopened the dock mid-close.
        if (_isClosing) {
          _finalizeClose();
        }
      });
    } else {
      _finalizeClose();
    }
  }

  void _finalizeClose() {
    _activeRequest = null;
    _isMinimized = false;
    _isExpanded = false;
    _isClosing = false;
    _reassertScheduled = false;
    _clearCoveringRoutes();
    _removeOverlay();
    notifyListeners();
  }

  void toggleMinimized() {
    if (!isOpen || _isClosing) return;
    _isMinimized = !_isMinimized;
    if (_isMinimized) {
      // Drop focus before hiding the editor with Offstage so the soft
      // keyboard closes instead of staying attached to an invisible editor.
      FocusManager.instance.primaryFocus?.unfocus();
    }
    notifyListeners();
  }

  void toggleExpanded() {
    if (!isOpen || _isClosing) return;
    if (_isMinimized) {
      _isMinimized = false;
    }
    _isExpanded = !_isExpanded;
    notifyListeners();
  }

  /// Keeps the dock above newly pushed [PageRoute]s without losing editor state
  /// by reparenting the keyed dock widget into a fresh [OverlayEntry].
  void bringToFront() {
    final overlay = _overlay;
    if (!isOpen || overlay == null || !overlay.mounted) return;
    _entry?.remove();
    _entry = _createOverlayEntry();
    overlay.insert(_entry!);
  }

  /// Whether [route] must paint above the dock: any [PopupRoute] (popup menus,
  /// modal bottom sheets, dialogs, date pickers) and every non-opaque page
  /// route — the attention modals fade in over the page and must cover the
  /// dock the same way.
  static bool _mustCoverDock(Route<dynamic> route) =>
      route is PopupRoute || (route is PageRoute && !route.opaque);

  /// Called by [QuickComposeNavigatorObserver] when a route was pushed.
  ///
  /// The push's history flush runs synchronously *before* this notification
  /// and re-appends the dock — a route-foreign overlay entry — on top of the
  /// whole overlay, so whatever was just pushed is underneath it until the
  /// position is re-asserted.
  void onRoutePushed(Route<dynamic> route) {
    if (!isOpen || _isClosing) return;
    if (_mustCoverDock(route)) {
      _coveringRoutes.add(route);
      if (route is TransitionRoute) {
        route.animation?.addStatusListener(_onCoverAnimationChanged);
      }
    }
    _scheduleReassert();
  }

  /// Called by [QuickComposeNavigatorObserver] when a route was popped or
  /// removed. The accompanying history flush hoists the dock back on top of
  /// the remaining routes; if another modal is still open, the dock has to be
  /// tucked back beneath it.
  void onRouteExited(Route<dynamic> route) {
    _clearCoverRoute(route);
    if (isOpen && !_isClosing) _scheduleReassert();
  }

  void _clearCoverRoute(Route<dynamic> route) {
    if (route is TransitionRoute) {
      route.animation?.removeStatusListener(_onCoverAnimationChanged);
    }
    _coveringRoutes.remove(route);
  }

  void _clearCoveringRoutes() {
    for (final route in List<Route<dynamic>>.of(_coveringRoutes)) {
      _clearCoverRoute(route);
    }
    _coveringRoutes.clear();
  }

  /// A cover route's push/pop transition just settled.
  ///
  /// The Navigator flushes its route history the moment a transition completes
  /// ([TickerFuture.whenCompleteOrCancel]), and that flush re-appends the
  /// dock on top of everything — including the just-opened modal. That flush
  /// runs in a microtask, so deferring via a nested microtask runs right after
  /// the flush and *before* the next frame paints, avoiding a 1-frame flash
  /// where the dock pops in front of the modal.
  void _onCoverAnimationChanged(AnimationStatus status) {
    if (status != AnimationStatus.completed &&
        status != AnimationStatus.dismissed) {
      return;
    }
    if (!isOpen || _isClosing) return;
    _scheduleReassert(afterFlushMicrotask: true);
  }

  /// Puts the dock back where it belongs: below every mounted cover route,
  /// or — when none are left — on top, which the Navigator's own history
  /// flushes already guarantee for route-foreign entries.
  void _reassertPosition() {
    _reassertScheduled = false;
    final overlay = _overlay;
    if (_entry == null || overlay == null || !overlay.mounted) return;
    if (!isOpen || _isClosing) return;
    // A cover route stays listed until it leaves the navigator; its entries
    // are inserted into the overlay by the navigator's history flush, so an
    // active route's first entry is always a valid anchor.
    _coveringRoutes.removeWhere(
      (route) => !route.isActive || route.overlayEntries.isEmpty,
    );
    if (_coveringRoutes.isEmpty) return;
    final anchor = _coveringRoutes.first.overlayEntries.first;
    _entry!.remove();
    _entry = _createOverlayEntry();
    overlay.insert(_entry!, below: anchor);
  }

  /// Re-asserts the dock's position before the next frame builds. Coalesced so
  /// multiple route notifications in the same turn only move the entry once.
  void _scheduleReassert({bool afterFlushMicrotask = false}) {
    if (_reassertScheduled) return;
    _reassertScheduled = true;
    if (afterFlushMicrotask) {
      scheduleMicrotask(() => scheduleMicrotask(_reassertPosition));
    } else {
      scheduleMicrotask(_reassertPosition);
    }
  }

  void _ensureOverlayInserted(OverlayState overlay) {
    if (_entry != null && _overlay == overlay && overlay.mounted) {
      bringToFront();
      return;
    }
    _removeOverlay();
    _overlay = overlay;
    _entry = _createOverlayEntry();
    overlay.insert(_entry!);
  }

  void _removeOverlay() {
    _entry?.remove();
    _entry = null;
    _overlay = null;
  }

  OverlayEntry _createOverlayEntry() {
    return OverlayEntry(builder: (_) => _QuickComposeDock(key: _dockKey));
  }
}

/// Keeps the floating compose dock above newly pushed [PageRoute]s while
/// placing it below popup routes (bottom sheets, dialogs, dropdowns, popup
/// menus) and non-opaque page routes (attention modals) so their backdrops and
/// surfaces always cover the dock.
class QuickComposeNavigatorObserver extends NavigatorObserver {
  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    super.didPush(route, previousRoute);
    QuickComposeController.instance.onRoutePushed(route);
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) {
    super.didPop(route, previousRoute);
    QuickComposeController.instance.onRouteExited(route);
  }

  @override
  void didRemove(Route<dynamic> route, Route<dynamic>? previousRoute) {
    super.didRemove(route, previousRoute);
    QuickComposeController.instance.onRouteExited(route);
  }

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) {
    super.didReplace(newRoute: newRoute, oldRoute: oldRoute);
    if (newRoute != null) {
      QuickComposeController.instance.onRoutePushed(newRoute);
    }
    if (oldRoute != null) {
      QuickComposeController.instance.onRouteExited(oldRoute);
    }
  }
}

class _QuickComposeDock extends ConsumerStatefulWidget {
  const _QuickComposeDock({super.key});

  @override
  ConsumerState<_QuickComposeDock> createState() => _QuickComposeDockState();
}

class _QuickComposeDockState extends ConsumerState<_QuickComposeDock>
    with SingleTickerProviderStateMixin {
  static const double _minimizedWidth = 320;
  static const double _minimizedHeight = 52;
  static const double _normalWidth = 540;
  static const double _normalHeight = 600;
  static const double _expandedWidth = 700;
  static const double _expandedHeight = 740;

  late final AnimationController _entryController;
  late final Animation<double> _fadeAnimation;
  late final Animation<Offset> _slideAnimation;
  late final Animation<double> _scaleAnimation;

  bool _lastIsMinimized = false;
  bool _lastIsExpanded = false;
  DateTime? _animateSizeUntil;

  @override
  void initState() {
    super.initState();
    _entryController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 260),
      reverseDuration: const Duration(milliseconds: 200),
    );
    final curved = CurvedAnimation(
      parent: _entryController,
      curve: Curves.easeOutCubic,
      reverseCurve: Curves.easeInCubic,
    );
    _fadeAnimation = curved;
    _slideAnimation = Tween<Offset>(
      begin: const Offset(0, 0.12),
      end: Offset.zero,
    ).animate(curved);
    _scaleAnimation = Tween<double>(begin: 0.96, end: 1.0).animate(curved);

    QuickComposeController.instance.addListener(_onChanged);
    _entryController.forward();
  }

  @override
  void dispose() {
    QuickComposeController.instance.removeListener(_onChanged);
    _entryController.dispose();
    super.dispose();
  }

  void animateIn() {
    if (!mounted) return;
    _entryController.forward();
  }

  Future<void> animateOut() async {
    if (!mounted) return;
    await _entryController.reverse();
  }

  void _onChanged() {
    if (mounted) setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final controller = QuickComposeController.instance;
    final request = controller.activeRequest;
    if (request == null) return const SizedBox.shrink();

    final colorScheme = Theme.of(context).colorScheme;
    final media = MediaQuery.of(context);
    final screenSize = media.size;
    final viewInsetsBottom = media.viewInsets.bottom;
    final statusTop = media.padding.top;
    final isWide = isWideScreen(context);

    final horizontalMargin = isWide ? SolSpace.xl : SolSpace.md;
    final maxAvailableWidth = math.max(
      280.0,
      screenSize.width - horizontalMargin * 2,
    );
    final maxAvailableHeight = math.max(
      260.0,
      screenSize.height - statusTop - viewInsetsBottom - SolSpace.xl,
    );

    final targetWidth = controller.isMinimized
        ? math.min(_minimizedWidth, maxAvailableWidth)
        : controller.isExpanded
        ? math.min(_expandedWidth, maxAvailableWidth)
        : math.min(_normalWidth, maxAvailableWidth);

    final targetHeight = controller.isMinimized
        ? _minimizedHeight
        : controller.isExpanded
        ? math.min(_expandedHeight, maxAvailableHeight)
        : math.min(_normalHeight, maxAvailableHeight);

    // Only animate size changes driven by minimize/expand toggles; follow
    // viewport/keyboard resizes immediately so the dock doesn't lag or flash.
    final now = DateTime.now();
    final layoutModeChanged =
        controller.isMinimized != _lastIsMinimized ||
        controller.isExpanded != _lastIsExpanded;
    if (layoutModeChanged) {
      _lastIsMinimized = controller.isMinimized;
      _lastIsExpanded = controller.isExpanded;
      _animateSizeUntil = now.add(const Duration(milliseconds: 240));
    }
    final shouldAnimateSize =
        _animateSizeUntil != null && now.isBefore(_animateSizeUntil!);

    const dockRadius = BorderRadius.vertical(
      top: Radius.circular(SolRadius.sheet),
    );

    return Align(
      alignment: Alignment.bottomRight,
      child: Padding(
        padding: EdgeInsets.only(
          right: horizontalMargin,
          left: horizontalMargin,
          bottom: viewInsetsBottom,
        ),
        child: FadeTransition(
          opacity: _fadeAnimation,
          child: SlideTransition(
            position: _slideAnimation,
            child: ScaleTransition(
              scale: _scaleAnimation,
              alignment: Alignment.bottomRight,
              child: IgnorePointer(
                ignoring: controller.isClosing,
                child: AnimatedContainer(
                  duration: shouldAnimateSize
                      ? const Duration(milliseconds: 220)
                      : Duration.zero,
                  curve: Curves.easeOutCubic,
                  width: targetWidth,
                  height: targetHeight,
                  decoration: BoxDecoration(
                    borderRadius: dockRadius,
                    boxShadow: [
                      BoxShadow(
                        color: Colors.black.withValues(alpha: 0.18),
                        blurRadius: 32,
                        spreadRadius: 2,
                        offset: const Offset(0, 10),
                      ),
                      BoxShadow(
                        color: Colors.black.withValues(alpha: 0.06),
                        blurRadius: 8,
                        offset: const Offset(0, 2),
                      ),
                    ],
                  ),
                  child: Material(
                    color: colorScheme.surfaceContainerLow,
                    shape: const RoundedRectangleBorder(
                      borderRadius: dockRadius,
                    ),
                    clipBehavior: Clip.antiAlias,
                    child: PostComposePane(
                      key: ValueKey('quick-compose-${request.id}'),
                      originalPost: request.originalPost,
                      initialState: request.initialState,
                      replyingTo: request.replyingTo,
                      forwardingTo: request.forwardingTo,
                      chainingTo: request.chainingTo,
                      chrome: PostComposeChrome.dock,
                      isMinimized: controller.isMinimized,
                      isExpanded: controller.isExpanded,
                      onToggleMinimize: controller.toggleMinimized,
                      onToggleExpand: controller.toggleExpanded,
                      onFinished: controller.close,
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
