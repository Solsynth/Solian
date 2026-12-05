import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/posts/widgets/compose/compose_embed_previews.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  Future<void> pumpPreviews(WidgetTester tester, ComposeState state) async {
    await tester.runAsync(() async {
      await tester.pumpWidget(
        EasyLocalization(
          supportedLocales: const [Locale('en', 'US')],
          path: 'assets/i18n',
          saveLocale: false,
          child: ProviderScope(
            child: Builder(
              builder: (context) => MaterialApp(
                locale: const Locale('en', 'US'),
                supportedLocales: const [Locale('en', 'US')],
                localizationsDelegates: context.localizationDelegates,
                theme: ThemeData(
                  colorScheme: ColorScheme.fromSeed(seedColor: Colors.indigo),
                ),
                home: Scaffold(body: ComposeEmbedPreviews(state: state)),
              ),
            ),
          ),
        ),
      );
      // Localization assets load through real async IO; give them a beat.
      await Future<void>.delayed(const Duration(milliseconds: 100));
    });
    await tester.pumpAndSettle();
  }

  testWidgets('embed chips preview what is attached and remove it', (
    tester,
  ) async {
    final state = ComposeLogic.createState();
    addTearDown(() => ComposeLogic.dispose(state));

    await pumpPreviews(tester, state);
    expect(find.text('Somewhere'), findsNothing);

    state.embeds.value = [
      {'type': 'location', 'name': 'Somewhere'},
    ];
    await tester.pump();
    expect(find.text('Somewhere'), findsOneWidget);

    await tester.tap(find.byIcon(Symbols.close));
    await tester.pump();
    expect(state.embeds.value, isEmpty);
    expect(find.text('Somewhere'), findsNothing);
  });

  testWidgets('embed view tile shows its host and path', (tester) async {
    final state = ComposeLogic.createState();
    addTearDown(() => ComposeLogic.dispose(state));

    state.embedView.value = const SnPostEmbedView(
      uri: 'https://example.com/embed',
    );
    await pumpPreviews(tester, state);

    expect(find.text('example.com/embed'), findsOneWidget);

    await tester.tap(find.byIcon(Symbols.close));
    await tester.pump();
    expect(state.embedView.value, isNull);
  });

  testWidgets('multiple embeds stack as list tiles', (tester) async {
    final state = ComposeLogic.createState();
    addTearDown(() => ComposeLogic.dispose(state));

    state.embeds.value = [
      {'type': 'location', 'name': 'Somewhere'},
      {'type': 'fund', 'title': 'Rent split'},
    ];
    await pumpPreviews(tester, state);

    expect(find.byIcon(Symbols.location_on), findsOneWidget);
    expect(find.byIcon(Symbols.account_balance_wallet), findsOneWidget);
    expect(find.text('Somewhere'), findsOneWidget);
    expect(find.text('Rent split'), findsOneWidget);
  });

  testWidgets('work status chip uses its title', (tester) async {
    final state = ComposeLogic.createState();
    addTearDown(() => ComposeLogic.dispose(state));

    state.embeds.value = [
      {'type': 'work_status', 'title': 'Watching Dune'},
    ];
    await pumpPreviews(tester, state);

    expect(find.text('Watching Dune'), findsOneWidget);
    expect(find.byIcon(Symbols.checklist), findsOneWidget);
  });
}
