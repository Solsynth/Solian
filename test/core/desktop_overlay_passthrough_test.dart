import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/desktop_overlay_passthrough.dart';
import 'package:material_ui/material_ui.dart';

class _FakePassthroughPlatform implements OverlayPassthroughPlatform {
  OverlayWindowGeometry? geometry;
  final List<bool> ignoreCalls = [];

  @override
  OverlayWindowGeometry? readGeometry(int viewId) => geometry;

  @override
  void setIgnoreMouseEvents(int viewId, bool ignore) {
    ignoreCalls.add(ignore);
  }
}

void main() {
  testWidgets(
    'DesktopOverlayPassthroughController ignores transparent whitespace and captures interactive regions',
    (tester) async {
      final registry = OverlayHitTestRegistry();
      addTearDown(registry.dispose);
      final platform = _FakePassthroughPlatform();
      final controller = DesktopOverlayPassthroughController(
        viewId: 42,
        registry: registry,
        platform: platform,
      );
      addTearDown(controller.dispose);

      // Window is 520x344, interactive capsule sits at top-center (160..360, 20..76).
      await tester.pumpWidget(
        OverlayHitTestScope(
          registry: registry,
          child: Directionality(
            textDirection: TextDirection.ltr,
            child: Align(
              alignment: Alignment.topLeft,
              child: SizedBox(
                width: 520,
                height: 344,
                child: Stack(
                  children: const [
                    Positioned(
                      left: 160,
                      top: 20,
                      width: 200,
                      height: 56,
                      child: OverlayInteractiveRegion(
                        child: SizedBox.expand(),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      );

      // Native window positioned at (100, 50) in screen space.
      const windowBounds = Rect.fromLTWH(100, 50, 520, 344);
      const logicalSize = Size(520, 344);

      // 1. Cursor in transparent whitespace below the capsule -> click-through.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(100 + 260, 50 + 220),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.start();
      expect(platform.ignoreCalls, [true]);
      expect(controller.isIgnoringMouseEvents, isTrue);
      expect(registry.isInteractiveNotifier.value, isFalse);

      // 2. Cursor moves onto the capsule -> interactive.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(100 + 200, 50 + 40),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false]);
      expect(controller.isIgnoringMouseEvents, isFalse);
      expect(registry.isInteractiveNotifier.value, isTrue);

      // 3. Cursor stays inside the capsule -> no redundant FFI call.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(100 + 210, 50 + 45),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false]);

      // 4. Cursor moves into left transparent margin -> click-through again.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(100 + 40, 50 + 40),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false, true]);
      expect(controller.isIgnoringMouseEvents, isTrue);
      expect(registry.isInteractiveNotifier.value, isFalse);

      // 5. Cursor leaves window completely -> stays click-through.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(10, 10),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false, true]);

      controller.stop(ignoreMouseEvents: true);
    },
  );

  testWidgets(
    'DesktopOverlayPassthroughController maps physical bounds on scaled displays',
    (tester) async {
      final registry = OverlayHitTestRegistry();
      addTearDown(registry.dispose);
      final platform = _FakePassthroughPlatform();
      final controller = DesktopOverlayPassthroughController(
        viewId: 7,
        registry: registry,
        platform: platform,
      );
      addTearDown(controller.dispose);

      await tester.pumpWidget(
        OverlayHitTestScope(
          registry: registry,
          child: const Directionality(
            textDirection: TextDirection.ltr,
            child: Align(
              alignment: Alignment.topLeft,
              child: SizedBox(
                width: 440,
                height: 88,
                child: Stack(
                  children: [
                    Positioned(
                      left: 120,
                      top: 24,
                      width: 200,
                      height: 48,
                      child: OverlayInteractiveRegion(
                        child: SizedBox.expand(),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      );

      // 2x DPI physical bounds (880x176) for 440x88 logical window at (200, 1000).
      const physicalBounds = Rect.fromLTWH(200, 1000, 880, 176);
      const logicalSize = Size(440, 88);

      // Physical cursor at logical (220, 48) -> inside pill.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(200 + 440, 1000 + 96),
        bounds: physicalBounds,
        logicalSize: logicalSize,
      );
      controller.start();
      expect(platform.ignoreCalls, [false]);

      // Physical cursor at logical (40, 48) -> transparent left whitespace.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(200 + 80, 1000 + 96),
        bounds: physicalBounds,
        logicalSize: logicalSize,
      );
      controller.evaluateNow();
      expect(platform.ignoreCalls, [false, true]);

      controller.stop(ignoreMouseEvents: true);
    },
  );

  testWidgets(
    'forceInteractive and gesture lock keep window interactive during hover and resize',
    (tester) async {
      final registry = OverlayHitTestRegistry();
      addTearDown(registry.dispose);
      final platform = _FakePassthroughPlatform();
      final controller = DesktopOverlayPassthroughController(
        viewId: 9,
        registry: registry,
        platform: platform,
      );
      addTearDown(controller.dispose);

      const windowBounds = Rect.fromLTWH(0, 0, 260, 340);
      const logicalSize = Size(260, 340);

      // Empty whitespace inside window, not hovered -> click-through.
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(100, 200),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.start();
      expect(platform.ignoreCalls, [true]);

      // Hover frame enabled -> whole window bounds become interactive.
      registry.forceInteractive = true;
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false]);

      // Gesture lock holds interactive even when cursor leaves window bounds.
      registry.lockInteractive();
      platform.geometry = const OverlayWindowGeometry(
        cursor: Offset(400, 400),
        bounds: windowBounds,
        logicalSize: logicalSize,
      );
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false]);

      // Releasing lock while cursor is outside returns to click-through.
      registry.unlockInteractive();
      controller.evaluateNow();
      expect(platform.ignoreCalls, [true, false, true]);

      controller.stop(ignoreMouseEvents: true);
    },
  );
}
