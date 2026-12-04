import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart';
import 'package:gap/gap.dart';
import 'package:material_ui/material_ui.dart' as mui;
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/posts/pods/post_chain.dart';
import 'package:island/posts/widgets/compose/post_chained_section.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:dio/dio.dart';
import 'package:island/core/network.dart';
import 'package:island/creators/screens/publishers_form.dart';
import 'package:island/posts/widgets/compose/post_shared.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnPost _post(String id, String content, {int replies = 0}) {
  return SnPost.fromJson({
    'id': id,
    'type': 0,
    'content': content,
    'replies_count': replies,
    'chained_posts': const [],
    'publisher': {'id': 'publisher-$id', 'name': 'alice', 'nick': 'Alice'},
    'created_at': '2026-01-01T00:00:00Z',
    'updated_at': '2026-01-01T00:00:00Z',
  });
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  /// Stands in for `GET /sphere/posts/{id}/replies`, so a reply preview can be
  /// exercised without a live server.
  Dio repliesClient(Map<String, List<SnPost>> repliesByPostId) {
    final dio = Dio(BaseOptions(baseUrl: 'https://chain.test'));
    dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (options, handler) {
          final match = RegExp(
            r'^/sphere/posts/([^/]+)/replies$',
          ).firstMatch(options.path);
          if (match == null) {
            handler.reject(
              DioException(
                requestOptions: options,
                response: Response(requestOptions: options, statusCode: 404),
              ),
            );
            return;
          }
          handler.resolve(
            Response(
              requestOptions: options,
              statusCode: 200,
              data: [
                for (final post in repliesByPostId[match.group(1)] ?? [])
                  post.toJson(),
              ],
            ),
          );
        },
      ),
    );
    return dio;
  }

  Future<void> pumpSection(
    WidgetTester tester,
    Widget section, {
    Dio? client,
  }) async {
    final prefs = await SharedPreferences.getInstance();
    await tester.runAsync(() async {
      await tester.pumpWidget(
        EasyLocalization(
          supportedLocales: const [Locale('en', 'US')],
          path: 'assets/i18n',
          saveLocale: false,
          child: Builder(
            builder: (context) => mui.MaterialApp(
              locale: const Locale('en', 'US'),
              supportedLocales: const [Locale('en', 'US')],
              home: mui.Material(
                child: ProviderScope(
                  overrides: [
                    sharedPreferencesProvider.overrideWithValue(prefs),
                    publishersManagedProvider.overrideWith(
                      (ref) async => <SnPublisher>[],
                    ),
                    apiClientProvider.overrideWith((ref) => client ?? Dio()),
                  ],
                  child: section,
                ),
              ),
              localizationsDelegates: context.localizationDelegates,
            ),
          ),
        ),
      );
      await Future<void>.delayed(const Duration(milliseconds: 100));
    });
    await tester.pumpAndSettle();
  }

  testWidgets('renders nothing when the head has no chained posts', (
    tester,
  ) async {
    final head = _post('head', 'root');
    await pumpSection(tester, PostChainedSection(head: head));
    expect(find.text('first', findRichText: true), findsNothing);
  });

  testWidgets('previews the replies of a chained post with replies', (
    tester,
  ) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [_post('c1', 'first', replies: 2).toJson()],
    });
    await pumpSection(
      tester,
      PostChainedSection(head: head),
      client: repliesClient({
        'c1': [_post('r1', 'chained reply one')],
      }),
    );

    expect(find.byType(PostReplyPreview), findsOneWidget);
    expect(find.text('chained reply one', findRichText: true), findsOneWidget);
    // The preview box and the "rest hidden" label both carry the count.
    expect(find.text('2 replies', findRichText: true), findsWidgets);
  });

  testWidgets('previews the replies of a preceding chain member', (
    tester,
  ) async {
    await pumpSection(
      tester,
      PostChainPrecedingSection(posts: [_post('head', 'root', replies: 1)]),
      client: repliesClient({
        'head': [_post('r1', 'preceding reply')],
      }),
    );

    expect(find.byType(PostReplyPreview), findsOneWidget);
    expect(find.text('preceding reply', findRichText: true), findsOneWidget);
    expect(find.text('1 reply', findRichText: true), findsOneWidget);
  });

  testWidgets('shows no reply preview for a chained post without replies', (
    tester,
  ) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [_post('c1', 'first').toJson()],
    });
    await pumpSection(
      tester,
      PostChainedSection(head: head),
      client: repliesClient({
        'c1': [_post('r1', 'unexpected reply')],
      }),
    );

    expect(find.byType(PostReplyPreview), findsNothing);
    expect(find.text('unexpected reply', findRichText: true), findsNothing);
  });

  testWidgets('renders each chained post threaded under the head', (
    tester,
  ) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [
        _post('c1', 'first').toJson(),
        _post('c2', 'second').toJson(),
      ],
    });
    await pumpSection(tester, PostChainedSection(head: head));
    expect(find.text('root'), findsNothing); // head body is not re-rendered
    expect(find.text('first', findRichText: true), findsOneWidget);
    expect(find.text('second', findRichText: true), findsOneWidget);
    // Each child avatar is drawn on the rail.
    expect(find.byType(PostAvatar), findsNWidgets(2));
  });

  testWidgets('aligns chained head content with its header column', (
    tester,
  ) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [_post('c1', 'first').toJson()],
    });
    await pumpSection(tester, PostItem(item: head));

    final headContent = find.text('root', findRichText: true);
    final childContent = find.text('first', findRichText: true);
    final headName = find.text('Alice').first;

    expect(
      tester.getTopLeft(headContent).dx,
      tester.getTopLeft(childContent).dx,
    );
    expect(tester.getTopLeft(headName).dx, tester.getTopLeft(headContent).dx);
    // Head and chained avatars share one column so the threading line runs
    // vertically through both.
    final avatars = find.byType(PostAvatar);
    expect(
      tester.getCenter(avatars.first).dx,
      tester.getCenter(avatars.last).dx,
    );
  });

  testWidgets('onPostTap is forwarded to chained posts', (tester) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [_post('c1', 'first').toJson()],
    });
    String? tapped;
    await pumpSection(
      tester,
      PostChainedSection(head: head, onPostTap: (id) => tapped = id),
    );
    await tester.tap(find.text('first', findRichText: true));
    await tester.pumpAndSettle();
    expect(tapped, 'c1');
  });

  testWidgets('keeps the rail continuous across a reply preview', (
    tester,
  ) async {
    // A preview only fits inside the rail because the rail is painted behind
    // the row rather than stretched through it by `IntrinsicHeight`: the
    // preview's own `LayoutBuilder` cannot answer intrinsic height.
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [
        _post('c1', 'first', replies: 1).toJson(),
        _post('c2', 'second').toJson(),
      ],
    });
    await pumpSection(
      tester,
      PostChainedSection(head: head),
      client: repliesClient({
        'c1': [_post('r1', 'reply to first')],
      }),
    );

    expect(find.byType(PostReplyPreview), findsOneWidget);
    expect(find.text('reply to first', findRichText: true), findsOneWidget);

    final lines = find.descendant(
      of: find.byType(PostChainedSection),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints?.minWidth == kPostThreadingLineWidth &&
            w.constraints?.maxWidth == kPostThreadingLineWidth,
      ),
    );
    // Only the non-last row draws a rail between its avatar and the next one.
    expect(lines, findsOneWidget);
    final avatars = find.byType(PostAvatar);
    final rail = tester.getRect(lines.first);
    final firstAvatar = tester.getRect(avatars.first);
    final secondAvatar = tester.getRect(avatars.last);
    expect(
      rail.top,
      moreOrLessEquals(firstAvatar.bottom + kPostThreadingAvatarGap, epsilon: 0.5),
    );
    expect(
      rail.bottom,
      moreOrLessEquals(secondAvatar.top - kPostThreadingAvatarGap, epsilon: 0.5),
    );
    expect(rail.center.dx, moreOrLessEquals(firstAvatar.center.dx, epsilon: 0.5));
    // The rail follows the preview instead of stopping at the avatar.
    expect(
      rail.bottom,
      greaterThan(tester.getRect(find.byType(PostReplyPreview)).bottom),
    );
  });

  testWidgets('spaces chained rows apart', (tester) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [
        _post('c1', 'first').toJson(),
        _post('c2', 'second').toJson(),
      ],
    });
    await pumpSection(tester, PostChainedSection(head: head));

    // One row gap per non-last child: in the rail column and the content
    // column of the first row; the last row carries none.
    final gaps = find
        .descendant(
          of: find.byType(PostChainedSection),
          matching: find.byType(Gap),
        )
        .evaluate()
        .where(
          (e) =>
              (e.renderObject as RenderBox?)?.size.height == kChainedRowGap,
        )
        .toList();
    expect(gaps.length, 2);

    // The rail-column gap sits directly under the child's avatar, inside
    // the rail span, so the thread column stays connected.
    final avatar = tester.getRect(find.byType(PostAvatar).first);
    final railGap = tester.getRect(
      find.byWidget(gaps.first.widget),
    );
    expect(railGap.top, moreOrLessEquals(avatar.bottom, epsilon: 0.5));
  });

  testWidgets('keeps the rail continuous across the row gap', (tester) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [
        _post('c1', 'first').toJson(),
        _post('c2', 'second').toJson(),
      ],
    });
    await pumpSection(tester, PostChainedSection(head: head));

    final lines = find.descendant(
      of: find.byType(PostChainedSection),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints?.minWidth == kPostThreadingLineWidth &&
            w.constraints?.maxWidth == kPostThreadingLineWidth,
      ),
    );
    expect(lines, findsOneWidget);

    // The rail spans from below the first avatar to above the second avatar.
    final avatars = find.byType(PostAvatar);
    final rail = tester.getRect(lines.first);
    expect(
      rail.top,
      moreOrLessEquals(
        tester.getRect(avatars.first).bottom + kPostThreadingAvatarGap,
        epsilon: 0.5,
      ),
    );
    expect(
      rail.bottom,
      moreOrLessEquals(
        tester.getRect(avatars.last).top - kPostThreadingAvatarGap,
        epsilon: 0.5,
      ),
    );
    expect(
      rail.center.dx,
      moreOrLessEquals(tester.getCenter(avatars.last).dx, epsilon: 0.5),
    );
  });

  testWidgets('collapses chains longer than three children', (tester) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [
        _post('c1', 'first').toJson(),
        _post('c2', 'second').toJson(),
        _post('c3', 'third').toJson(),
        _post('c4', 'fourth').toJson(),
        _post('c5', 'fifth').toJson(),
      ],
    });
    await pumpSection(tester, PostChainedSection(head: head));

    // Only the first three children render; the rest hide behind the row.
    expect(find.byType(PostAvatar), findsNWidgets(3));
    expect(find.text('first', findRichText: true), findsOneWidget);
    expect(find.text('third', findRichText: true), findsOneWidget);
    expect(find.text('fifth', findRichText: true), findsNothing);
    expect(find.text('Show 2 more'), findsOneWidget);

    await tester.tap(find.text('Show 2 more'));
    await tester.pumpAndSettle();

    expect(find.byType(PostAvatar), findsNWidgets(5));
    expect(find.text('fifth', findRichText: true), findsOneWidget);
    expect(find.text('Show 2 more'), findsNothing);
  });

  testWidgets('keeps the rail continuous in the collapsed state', (
    tester,
  ) async {
    final head = SnPost.fromJson({
      ..._post('head', 'root').toJson(),
      'chained_posts': [
        _post('c1', 'first').toJson(),
        _post('c2', 'second').toJson(),
        _post('c3', 'third').toJson(),
        _post('c4', 'fourth').toJson(),
      ],
    });
    await pumpSection(tester, PostChainedSection(head: head));

    final lines = find.descendant(
      of: find.byType(PostChainedSection),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints?.minWidth == kPostThreadingLineWidth &&
            w.constraints?.maxWidth == kPostThreadingLineWidth,
      ),
    );
    // All three visible child rows carry a rail down toward the expand row.
    expect(lines, findsNWidgets(3));
    final avatars = find.byType(PostAvatar);
    final third = tester.getRect(lines.at(2));
    expect(
      third.center.dx,
      moreOrLessEquals(tester.getCenter(avatars.last).dx, epsilon: 0.5),
    );
  });

  group('splitChainMembers', () {
    test('splits the chain around the current member', () {
      final chain = [
        _post('head', 'root'),
        _post('c1', 'first'),
        _post('c2', 'second'),
      ];

      final split = splitChainMembers(chain, 'c1');

      expect(split.preceding.map((e) => e.id), ['head']);
      expect(split.following.map((e) => e.id), ['c2']);
    });

    test('a chain head has nothing before it', () {
      final chain = [_post('head', 'root'), _post('c1', 'first')];

      final split = splitChainMembers(chain, 'head');

      expect(split.preceding, isEmpty);
      expect(split.following.map((e) => e.id), ['c1']);
    });

    test('an anchor missing from the chain reads as context only', () {
      final chain = [_post('head', 'root'), _post('c1', 'first')];

      final split = splitChainMembers(chain, 'invisible');

      expect(split.preceding.map((e) => e.id), ['head', 'c1']);
      expect(split.following, isEmpty);
    });
  });

  testWidgets('renders the members passed in place of the post own', (
    tester,
  ) async {
    // A chained post carries no members of its own: the detail screen passes the
    // rest of the chain in, and those are what renders.
    final current = SnPost.fromJson({
      ..._post('c1', 'first').toJson(),
      'chained_post_id': 'head',
      'chained_posts': [_post('stale', 'stale').toJson()],
    });

    await pumpSection(
      tester,
      PostChainedSection(
        head: current,
        children: [_post('c2', 'second')],
      ),
    );

    expect(find.text('second', findRichText: true), findsOneWidget);
    expect(find.text('stale', findRichText: true), findsNothing);
  });

  testWidgets('renders the members that precede a post, head first', (
    tester,
  ) async {
    await pumpSection(
      tester,
      Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          PostChainPrecedingSection(
            posts: [_post('head', 'root'), _post('c1', 'first')],
          ),
        ],
      ),
    );

    final root = tester.getRect(find.text('root', findRichText: true));
    final first = tester.getRect(find.text('first', findRichText: true));
    expect(root.top, lessThan(first.top));

    // The last row's rail runs all the way to the section's bottom edge, so the
    // post below continues it instead of the thread breaking off.
    final lines = find.descendant(
      of: find.byType(PostChainPrecedingSection),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints?.minWidth == kPostThreadingLineWidth &&
            w.constraints?.maxWidth == kPostThreadingLineWidth,
      ),
    );
    expect(lines, findsNWidgets(2));
    expect(
      tester.getRect(lines.last).bottom,
      moreOrLessEquals(
        tester.getRect(find.byType(PostChainPrecedingSection)).bottom,
        epsilon: 0.5,
      ),
    );
  });

  testWidgets('collapses long preambles to the rows closest to the post', (
    tester,
  ) async {
    await pumpSection(
      tester,
      PostChainPrecedingSection(
        posts: [for (var i = 0; i < 5; i++) _post('c$i', 'member$i')],
      ),
    );

    expect(find.byType(PostAvatar), findsNWidgets(3));
    expect(find.text('member2', findRichText: true), findsOneWidget);
    expect(find.text('member4', findRichText: true), findsOneWidget);
    expect(find.text('member0', findRichText: true), findsNothing);
    expect(find.text('Show 2 more'), findsOneWidget);

    await tester.tap(find.text('Show 2 more'));
    await tester.pumpAndSettle();

    expect(find.byType(PostAvatar), findsNWidgets(5));
    expect(find.text('member0', findRichText: true), findsOneWidget);
    expect(find.text('Show 2 more'), findsNothing);
  });

  testWidgets('onPostTap is forwarded from the preceding members', (
    tester,
  ) async {
    String? tapped;
    await pumpSection(
      tester,
      PostChainPrecedingSection(
        posts: [_post('head', 'root')],
        onPostTap: (id) => tapped = id,
      ),
    );

    await tester.tap(find.text('root', findRichText: true));
    await tester.pumpAndSettle();

    expect(tapped, 'head');
  });

  /// The chain columns the detail screen builds around the post it shows: the
  /// members before it, the post itself, then the members that follow. Each
  /// column is inset like the detail screen insets it, so the avatars are
  /// expected to land on one rail.
  Future<void> pumpChainColumns(
    WidgetTester tester, {
    required SnPost post,
    required List<SnPost> preceding,
    required List<SnPost> following,
  }) {
    return pumpSection(
      tester,
      Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          if (preceding.isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
              child: PostChainPrecedingSection(posts: preceding),
            ),
          PostItem(
            item: post,
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
            connectChainAbove: preceding.isNotEmpty,
            connectChainBelow: following.isNotEmpty,
          ),
          if (following.isNotEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: PostChainedSection(head: post, children: following),
            ),
        ],
      ),
    );
  }

  testWidgets('threads the post into the members above it', (tester) async {
    final post = _post('c1', 'current');
    await pumpChainColumns(
      tester,
      post: post,
      preceding: [_post('head', 'root')],
      following: const [],
    );

    // The upper line of the header carries the rail from the row above down to
    // just above the avatar (leaving [kPostThreadingAvatarGap] breathing room).
    final stub = find.descendant(
      of: find.byType(PostHeader),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints ==
                const BoxConstraints.tightFor(
                  width: kPostThreadingLineWidth,
                  height: 12 - kPostThreadingAvatarGap,
                ),
      ),
    );
    expect(stub, findsOneWidget);

    final precedingSection = find.byType(PostChainPrecedingSection);
    final avatars = find.byType(PostAvatar);
    final rowRail = find.descendant(
      of: precedingSection,
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints?.minWidth == kPostThreadingLineWidth &&
            w.constraints?.maxWidth == kPostThreadingLineWidth,
      ),
    );

    expect(
      tester.getRect(stub).top,
      moreOrLessEquals(tester.getRect(precedingSection).bottom, epsilon: 0.5),
    );
    expect(
      tester.getRect(stub).bottom,
      moreOrLessEquals(
        tester.getRect(avatars.last).top - kPostThreadingAvatarGap,
        epsilon: 0.5,
      ),
    );
    // Both avatars share the rail the rows are drawn on.
    expect(
      tester.getCenter(avatars.last).dx,
      moreOrLessEquals(tester.getCenter(avatars.first).dx, epsilon: 0.5),
    );
    expect(
      tester.getRect(stub).left,
      moreOrLessEquals(tester.getRect(rowRail).left, epsilon: 0.5),
    );
  });

  testWidgets('keeps the rail open for the members below the post', (
    tester,
  ) async {
    final post = _post('c1', 'current');
    await pumpChainColumns(
      tester,
      post: post,
      preceding: const [],
      following: [_post('c2', 'next')],
    );

    final itemRail = find.descendant(
      of: find.byType(PostItem).first,
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.constraints?.minWidth == kPostThreadingLineWidth &&
            w.constraints?.maxWidth == kPostThreadingLineWidth,
      ),
    );
    expect(itemRail, findsOneWidget);

    final avatars = find.byType(PostAvatar);
    expect(
      tester.getRect(itemRail).top,
      moreOrLessEquals(
        tester.getRect(avatars.first).bottom + kPostThreadingAvatarGap,
        epsilon: 0.5,
      ),
    );
    // The rail stops [kPostThreadingAvatarGap] above the following avatar.
    expect(
      tester.getRect(itemRail).bottom,
      moreOrLessEquals(
        tester.getRect(avatars.last).top - kPostThreadingAvatarGap,
        epsilon: 0.5,
      ),
    );
    expect(
      tester.getRect(itemRail).center.dx,
      moreOrLessEquals(tester.getCenter(avatars.first).dx, epsilon: 0.5),
    );
    expect(
      tester.getCenter(avatars.last).dx,
      moreOrLessEquals(tester.getCenter(avatars.first).dx, epsilon: 0.5),
    );
  });
}
