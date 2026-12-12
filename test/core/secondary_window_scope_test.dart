import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/widgets/content/lightbox_launcher.dart';
import 'package:island/shared/widgets/page_app_bar.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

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

  testWidgets('the navigation toggle closes a secondary window', (
    tester,
  ) async {
    await _pumpLeading(tester, secondary: true);

    expect(find.byIcon(Symbols.close), findsOneWidget);
    expect(find.byIcon(Symbols.menu_rounded), findsNothing);

    // Closing is a no-op without native multi-view, but it must not throw.
    await tester.tap(find.byIcon(Symbols.close));
    await tester.pump();
  });

  testWidgets('the main window keeps the navigation drawer toggle', (
    tester,
  ) async {
    await _pumpLeading(tester, secondary: false);

    expect(find.byIcon(Symbols.menu_rounded), findsOneWidget);
    expect(find.byIcon(Symbols.close), findsNothing);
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

Future<void> _pumpLeading(
  WidgetTester tester, {
  required bool secondary,
}) async {
  const leading = SolDrawerButton();
  await tester.runAsync(() async {
    await tester.pumpWidget(
      EasyLocalization(
        supportedLocales: const [Locale('en', 'US')],
        path: 'assets/i18n',
        saveLocale: false,
        child: Builder(
          builder: (context) => MaterialApp(
            locale: const Locale('en', 'US'),
            supportedLocales: const [Locale('en', 'US')],
            localizationsDelegates: context.localizationDelegates,
            home: Scaffold(
              appBar: AppBar(
                leading: secondary
                    ? const SecondaryWindowScope(viewId: 7, child: leading)
                    : leading,
              ),
            ),
          ),
        ),
      ),
    );
    // EasyLocalization paints nothing until its asset bundle resolves, which
    // needs real time rather than the test clock.
    await Future<void>.delayed(const Duration(milliseconds: 200));
  });
  for (var i = 0; i < 12; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}
