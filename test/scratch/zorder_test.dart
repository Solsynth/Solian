import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

/// Mirrors QuickComposeController's new cover-tracking z-order logic.
class FakeDockController {
  final GlobalKey dockKey = GlobalKey(debugLabel: 'dock');
  OverlayEntry? entry;
  OverlayState? overlay;
  bool dockTapped = false;
  bool isClosing = false;
  final List<Route<dynamic>> coveringRoutes = [];

  static bool mustCoverDock(Route<dynamic> route) =>
      route is PopupRoute || (route is PageRoute && !route.opaque);

  OverlayEntry _newEntry() {
    return OverlayEntry(
      builder: (_) => GestureDetector(
        key: dockKey,
        behavior: HitTestBehavior.opaque,
        onTap: () => dockTapped = true,
        child: Container(
          color: const Color(0xFFFF0000),
          width: double.infinity,
          height: double.infinity,
          alignment: Alignment.center,
          child: const Text('DOCK', textDirection: TextDirection.ltr),
        ),
      ),
    );
  }

  void ensure(OverlayState overlay) {
    this.overlay = overlay;
    if (entry == null) {
      entry = _newEntry();
      overlay.insert(entry!);
    }
  }

  void onRoutePushed(Route<dynamic> route) {
    if (isClosing) return;
    if (mustCoverDock(route)) {
      coveringRoutes.add(route);
      if (route is TransitionRoute) {
        route.animation?.addStatusListener(_onCoverAnimationChanged);
      }
    }
    scheduleMicrotask(reassertPosition);
  }

  void onRouteExited(Route<dynamic> route) {
    if (route is TransitionRoute) {
      route.animation?.removeStatusListener(_onCoverAnimationChanged);
    }
    coveringRoutes.remove(route);
    scheduleMicrotask(reassertPosition);
  }

  void _onCoverAnimationChanged(AnimationStatus status) {
    if (status != AnimationStatus.completed &&
        status != AnimationStatus.dismissed) {
      return;
    }
    WidgetsBinding.instance.addPostFrameCallback((_) {
      scheduleMicrotask(reassertPosition);
    });
  }

  void reassertPosition() {
    if (entry == null || overlay == null || !overlay!.mounted) return;
    if (isClosing) return;
    coveringRoutes.removeWhere(
      (route) => !route.isActive || route.overlayEntries.isEmpty,
    );
    if (coveringRoutes.isEmpty) return;
    final anchor = coveringRoutes.first.overlayEntries.first;
    entry!.remove();
    entry = _newEntry();
    overlay!.insert(entry!, below: anchor);
  }
}

class FakeObserver extends NavigatorObserver {
  final FakeDockController controller;
  FakeObserver(this.controller);

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    super.didPush(route, previousRoute);
    controller.onRoutePushed(route);
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) {
    super.didPop(route, previousRoute);
    controller.onRouteExited(route);
  }
}

void main() {
  testWidgets('dock stays below popup menu after the transition settles',
      (tester) async {
    final controller = FakeDockController();
    final observer = FakeObserver(controller);
    late BuildContext pageContext;

    await tester.pumpWidget(MaterialApp(
      navigatorObservers: [observer],
      home: Builder(
        builder: (context) {
          pageContext = context;
          return const Center(child: Text('PAGE'));
        },
      ),
    ));

    await tester.pumpAndSettle();
    controller.ensure(Navigator.of(pageContext, rootNavigator: true).overlay!);
    await tester.pumpAndSettle();

    // Open the popup menu programmatically (dock covers the page).
    showMenu<String>(
      context: pageContext,
      position: const RelativeRect.fromLTRB(100, 100, 100, 100),
      items: const [
        PopupMenuItem(value: 'a', child: Text('MENUITEM')),
      ],
    );
    await tester.pumpAndSettle(); // menu fully open, transition settled

    final menuCenter = tester.getCenter(find.text('MENUITEM'));
    controller.dockTapped = false;
    await tester.tapAt(menuCenter);
    await tester.pumpAndSettle();

    // The menu must win the tap even after its push transition settled
    // (which is when the Navigator's history flush hoists foreign entries).
    expect(
      find.text('MENUITEM'),
      findsNothing,
      reason: 'tap should have selected the menu item (menu on top of dock)',
    );
    expect(
      controller.dockTapped,
      isFalse,
      reason: 'dock must stay below the popup menu after the flush',
    );
  });

  testWidgets('non-opaque page route (attention modal) covers the dock',
      (tester) async {
    final controller = FakeDockController();
    final observer = FakeObserver(controller);
    late BuildContext pageContext;

    await tester.pumpWidget(MaterialApp(
      navigatorObservers: [observer],
      home: Builder(
        builder: (context) {
          pageContext = context;
          return const Center(child: Text('PAGE'));
        },
      ),
    ));

    await tester.pumpAndSettle();
    controller.ensure(Navigator.of(pageContext, rootNavigator: true).overlay!);
    await tester.pumpAndSettle();

    // Push a non-opaque page route, like showAttentionModal does.
    Navigator.of(pageContext, rootNavigator: true).push(PageRouteBuilder<void>(
      opaque: false,
      pageBuilder: (_, _, _) => Center(
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: () {},
          child: const Text('MODAL', textDirection: TextDirection.ltr),
        ),
      ),
    ));
    await tester.pumpAndSettle();

    final modalCenter = tester.getCenter(find.text('MODAL'));
    controller.dockTapped = false;
    await tester.tapAt(modalCenter);
    await tester.pumpAndSettle();

    expect(
      controller.dockTapped,
      isFalse,
      reason: 'non-opaque modal page route must cover the dock',
    );
  });

  testWidgets('dock returns above pages after the popup closes',
      (tester) async {
    final controller = FakeDockController();
    final observer = FakeObserver(controller);
    late BuildContext pageContext;

    await tester.pumpWidget(MaterialApp(
      navigatorObservers: [observer],
      home: Builder(
        builder: (context) {
          pageContext = context;
          return const Center(child: Text('PAGE'));
        },
      ),
    ));

    await tester.pumpAndSettle();
    controller.ensure(Navigator.of(pageContext, rootNavigator: true).overlay!);
    await tester.pumpAndSettle();

    showMenu<String>(
      context: pageContext,
      position: const RelativeRect.fromLTRB(100, 100, 100, 100),
      items: const [
        PopupMenuItem(value: 'a', child: Text('MENUITEM')),
      ],
    );
    await tester.pumpAndSettle();

    // Select the item → the menu pops.
    await tester.tap(find.text('MENUITEM'), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(find.text('MENUITEM'), findsNothing);

    // Dock should be back on top of the page.
    controller.dockTapped = false;
    await tester.tapAt(const Offset(400, 300));
    await tester.pumpAndSettle();
    expect(controller.dockTapped, isTrue, reason: 'dock above the page again');
  });
}
