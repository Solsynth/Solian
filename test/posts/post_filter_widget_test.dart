import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/explore_card.dart';
import 'package:island/posts/pods/post_list.dart';
import 'package:island/posts/widgets/compose/filters/post_filter.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

class _PostFilterHost extends StatefulWidget {
  final PostListQuery initialQuery;
  final bool hideSearch;
  final bool showSearchAtTop;
  final ValueChanged<PostListQuery> onQueryChanged;

  const _PostFilterHost({
    required this.initialQuery,
    required this.onQueryChanged,
    this.hideSearch = false,
    this.showSearchAtTop = false,
  });

  @override
  State<_PostFilterHost> createState() => _PostFilterHostState();
}

class _PostFilterHostState extends State<_PostFilterHost>
    with SingleTickerProviderStateMixin {
  late final TabController _tabController;
  late PostListQuery _query;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 3, vsync: this);
    _query = widget.initialQuery;
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return PostFilterWidget(
      categoryTabController: _tabController,
      initialQuery: _query,
      hideSearch: widget.hideSearch,
      showSearchAtTop: widget.showSearchAtTop,
      onQueryChanged: (next) {
        setState(() => _query = next);
        widget.onQueryChanged(next);
      },
    );
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late SharedPreferences prefs;
  late ThemeData theme;

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    prefs = await SharedPreferences.getInstance();
    final container = ProviderContainer(
      overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
    );
    theme = createAppTheme(
      Brightness.light,
      container.read(appSettingsProvider),
    );
    container.dispose();
  });

  Widget wrap(Widget child, {required double width, double? height}) {
    return ProviderScope(
      overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
      child: MaterialApp(
        theme: theme,
        home: Scaffold(
          body: SizedBox(width: width, height: height, child: child),
        ),
      ),
    );
  }

  testWidgets('does not stretch vertically in a tight-height sidebar', (
    tester,
  ) async {
    PostListQuery? latest;
    await tester.pumpWidget(
      wrap(
        _PostFilterHost(
          initialQuery: const PostListQuery(includeReplies: false),
          hideSearch: true,
          onQueryChanged: (q) => latest = q,
        ),
        width: 296,
        height: 800,
      ),
    );
    await tester.pumpAndSettle();

    final cardRect = tester.getRect(find.byType(ExploreCard));
    expect(cardRect.height, lessThan(300));

    // Expand advanced filters inside the narrow 296px sidebar; must not overflow.
    await tester.tap(find.byIcon(Symbols.tune));
    await tester.pumpAndSettle();

    expect(find.byIcon(Symbols.travel_explore), findsOneWidget);
    expect(find.byIcon(Symbols.sort), findsOneWidget);
    expect(find.byIcon(Symbols.swap_vert), findsOneWidget);
    expect(tester.takeException(), isNull);
    expect(latest, isNull);
  });

  testWidgets('wide layout places quick chips and advanced toggle in one row', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1000, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    await tester.pumpWidget(
      wrap(
        _PostFilterHost(
          initialQuery: const PostListQuery(includeReplies: false),
          showSearchAtTop: true,
          onQueryChanged: (_) {},
        ),
        width: 900,
      ),
    );
    await tester.pumpAndSettle();

    final searchRect = tester.getRect(find.byType(TextField));
    final typeRect = tester.getRect(find.byIcon(Symbols.category));
    final advancedRect = tester.getRect(find.byIcon(Symbols.tune));

    // Search field sits above the filter row when showSearchAtTop is true.
    expect(searchRect.bottom, lessThan(typeRect.top));
    // Type chip and Advanced Filters toggle align on the same horizontal row.
    expect((typeRect.center.dy - advancedRect.center.dy).abs(), lessThan(2));
  });

  testWidgets('typing in top search does not auto-expand advanced filters', (
    tester,
  ) async {
    PostListQuery? latest;
    await tester.pumpWidget(
      wrap(
        _PostFilterHost(
          initialQuery: const PostListQuery(includeReplies: false),
          showSearchAtTop: true,
          onQueryChanged: (q) => latest = q,
        ),
        width: 600,
      ),
    );
    await tester.pumpAndSettle();

    await tester.enterText(find.byType(TextField), 'solian');
    await tester.pumpAndSettle();

    expect(latest?.queryTerm, 'solian');
    // Advanced filters stay collapsed.
    final crossFade = tester.widget<AnimatedCrossFade>(
      find.byType(AnimatedCrossFade),
    );
    expect(crossFade.crossFadeState, CrossFadeState.showFirst);
  });
}
