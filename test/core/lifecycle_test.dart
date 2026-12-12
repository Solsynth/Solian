import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/lifecycle.dart';

void main() {
  group('normalizeAppLifecycleState', () {
    test('hidden never reaches observers on multi-window desktops', () {
      if (!isMultiViewDesktopSupported) {
        expect(
          normalizeAppLifecycleState(AppLifecycleState.hidden),
          AppLifecycleState.hidden,
        );
        return;
      }
      expect(
        normalizeAppLifecycleState(AppLifecycleState.hidden),
        AppLifecycleState.inactive,
        reason:
            'hidden -> resumed is an illegal transition when other windows '
            'stay visible',
      );
    });

    test('other states pass through', () {
      for (final state in [
        AppLifecycleState.resumed,
        AppLifecycleState.inactive,
        AppLifecycleState.paused,
        AppLifecycleState.detached,
      ]) {
        expect(normalizeAppLifecycleState(state), state);
      }
    });
  });
}
