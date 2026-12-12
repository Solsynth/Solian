import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/widgets/content/lightbox_launcher.dart';

void main() {
  testWidgets('secondary windows are detectable from descendants', (
    tester,
  ) async {
    late BuildContext inner;
    await tester.pumpWidget(
      SecondaryWindowScope(
        viewId: 7,
        child: Builder(
          builder: (context) {
            inner = context;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    expect(SecondaryWindowScope.isSecondary(inner), isTrue);
    expect(SecondaryWindowScope.maybeOf(inner)?.viewId, 7);
  });

  testWidgets('the main window is not a secondary window', (tester) async {
    late BuildContext inner;
    await tester.pumpWidget(
      Builder(
        builder: (context) {
          inner = context;
          return const SizedBox.shrink();
        },
      ),
    );

    expect(SecondaryWindowScope.isSecondary(inner), isFalse);
  });

  test('media viewer always windows from a secondary window', () {
    expect(
      shouldOpenLightboxInWindow(
        mode: kLightboxOpenModeInline,
        isSecondaryWindow: true,
      ),
      isTrue,
    );
    expect(
      shouldOpenLightboxInWindow(
        mode: kLightboxOpenModeInline,
        isSecondaryWindow: false,
      ),
      isFalse,
    );
    expect(
      shouldOpenLightboxInWindow(
        mode: kLightboxOpenModeWindow,
        isSecondaryWindow: false,
      ),
      isTrue,
    );
  });
}
