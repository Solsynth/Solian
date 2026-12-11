import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/core/config.dart';
import 'package:island/discovery/widgets/friend_presence_widgets.dart';
import 'package:island/discovery/widgets/service_event_item.dart';
import 'package:island/shared/widgets/hover_horizontal_scroll_list.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _TestUserInfo extends UserInfoNotifier {
  final SnAccount _account;
  _TestUserInfo(this._account);

  @override
  Future<SnAccount?> build() async => _account;
}

SnAccount _testAccount(String id, String name, String nick) {
  final now = DateTime.utc(2026, 12, 11);
  return SnAccount(
    id: id,
    name: name,
    nick: nick,
    language: 'en',
    isSuperuser: false,
    automatedId: null,
    profile: SnAccountProfile(
      id: 'profile-$id',
      experience: 0,
      level: 1,
      levelingProgress: 0,
      picture: null,
      background: null,
      verification: null,
      createdAt: now,
      updatedAt: now,
      deletedAt: null,
    ),
    perkSubscription: null,
    activatedAt: null,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
  );
}

SnTimelineEvent _serviceEvent({
  required String id,
  required String accountId,
  required String eventType,
  required DateTime createdAt,
  required Map<String, dynamic> payload,
  int? bundledCount,
  List<Map<String, dynamic>>? bundledEvents,
}) {
  return SnTimelineEvent(
    id: id,
    type: 'service.event',
    resourceIdentifier: id,
    data: <String, dynamic>{
      'source': 'pulsar',
      'event_type': eventType,
      'account_id': accountId,
      'payload': payload,
      'bundled_count': ?bundledCount,
      'bundled_events': ?bundledEvents,
    },
    createdAt: createdAt,
    updatedAt: createdAt,
    deletedAt: null,
  );
}

SnTimelineEvent _postEvent(String id, DateTime createdAt) {
  return SnTimelineEvent(
    id: id,
    type: 'posts.new',
    resourceIdentifier: id,
    data: <String, dynamic>{'id': id},
    createdAt: createdAt,
    updatedAt: createdAt,
    deletedAt: null,
  );
}

void main() {
  final base = DateTime.utc(2026, 12, 11, 10, 0);

  test(
    'groups contiguous service events by user and domain regardless of time gap',
    () {
      final feed = <SnTimelineEvent>[
        _serviceEvent(
          id: 'b1',
          accountId: 'bluewhale',
          eventType: 'work.status_updated',
          createdAt: base,
          payload: {'catalog_id': 'w-blue', 'status': 'plan_to_watch'},
        ),
        // ZhiH reviewed and updated status on the same game, plus reviewed
        // another game 18 hours earlier — all with no posts in between.
        _serviceEvent(
          id: 'z1',
          accountId: 'zhih',
          eventType: 'work.status_updated',
          createdAt: base.subtract(const Duration(minutes: 5)),
          payload: {'catalog_id': 'ghostrunner', 'status': 'on_hold'},
        ),
        _serviceEvent(
          id: 'z2',
          accountId: 'zhih',
          eventType: 'work.reviewed',
          createdAt: base.subtract(const Duration(minutes: 6)),
          payload: {'catalog_id': 'ghostrunner', 'rating': 6},
        ),
        _serviceEvent(
          id: 'z3',
          accountId: 'zhih',
          eventType: 'work.reviewed',
          createdAt: base.subtract(const Duration(hours: 18)),
          payload: {'catalog_id': 'forza4', 'rating': 8},
        ),
        // A post separates the contiguous run.
        _postEvent('p1', base.subtract(const Duration(hours: 19))),
        // ZhiH event after a post starts a fresh row.
        _serviceEvent(
          id: 'z4',
          accountId: 'zhih',
          eventType: 'work.reviewed',
          createdAt: base.subtract(const Duration(hours: 20)),
          payload: {'catalog_id': 'other', 'rating': 9},
        ),
      ];

      final rows = coalesceExploreTimelineEvents(feed);
      expect(rows.length, 4);
      expect(rows.map((r) => r.dataIndex).toList(), [0, 1, 4, 5]);

      final zhihBurst = rows[1].dataOverride!;
      // Upgraded lead from work.status_updated to work.reviewed for ghostrunner.
      expect(zhihBurst['event_type'], 'work.reviewed');
      expect(zhihBurst['bundled_count'], 2);
      final bundled = zhihBurst['bundled_events'] as List;
      expect(bundled.length, 2);
      expect((bundled[0] as Map)['payload']['catalog_id'], 'ghostrunner');
      expect((bundled[1] as Map)['payload']['catalog_id'], 'forza4');
    },
  );

  test('filters excluded event types client-side as well', () {
    final feed = <SnTimelineEvent>[
      _postEvent('p1', base),
      _serviceEvent(
        id: 'e1',
        accountId: 'alice',
        eventType: 'work.status_updated',
        createdAt: base.subtract(const Duration(minutes: 1)),
        payload: {'catalog_id': 'w1', 'status': 'watching'},
      ),
      _serviceEvent(
        id: 'e2',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(minutes: 2)),
        payload: {'catalog_id': 'w2', 'rating': 8},
      ),
      SnTimelineEvent(
        id: 'd1',
        type: 'discovery.v2',
        resourceIdentifier: 'discovery:post',
        data: const <String, dynamic>{'items': []},
        createdAt: base.subtract(const Duration(minutes: 3)),
        updatedAt: base.subtract(const Duration(minutes: 3)),
        deletedAt: null,
      ),
    ];

    final rows = coalesceExploreTimelineEvents(
      feed,
      excludedEventTypes: const {'work.status_updated', 'discovery'},
    );
    expect(rows.length, 2);
    expect(rows.map((r) => r.dataIndex).toList(), [0, 2]);
  });

  test('merges server-bundled events across pagination boundaries', () {
    final feed = <SnTimelineEvent>[
      _serviceEvent(
        id: 'e1',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base,
        payload: {'catalog_id': 'w4'},
        bundledCount: 4,
        bundledEvents: [
          {'id': 'e1', 'event_type': 'work.reviewed', 'payload': {'catalog_id': 'w4'}},
          {'id': 'e2', 'event_type': 'work.reviewed', 'payload': {'catalog_id': 'w3'}},
        ],
      ),
      _serviceEvent(
        id: 'e3',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(hours: 10)),
        payload: {'catalog_id': 'w2'},
        bundledCount: 2,
        bundledEvents: [
          {'id': 'e3', 'event_type': 'work.reviewed', 'payload': {'catalog_id': 'w2'}},
          {'id': 'e4', 'event_type': 'work.reviewed', 'payload': {'catalog_id': 'w1'}},
        ],
      ),
    ];

    final rows = coalesceExploreTimelineEvents(feed);
    expect(rows.length, 1);
    final merged = rows.single.dataOverride!;
    // 2 overflow from first bundle + 4 unique embedded items = 6 total.
    expect(merged['bundled_count'], 6);
    expect((merged['bundled_events'] as List).length, 4);
  });

  testWidgets('grouped service events scroll horizontally instead of expanding', (
    tester,
  ) async {
    final account = _testAccount('alice', 'alice', 'Alice');
    final data = <String, dynamic>{
      'source': 'pulsar',
      'event_type': 'work.reviewed',
      'account_id': 'alice',
      'payload': <String, dynamic>{
        'catalog_id': 'w1',
        'work_title': 'Ghostrunner',
        'work_domain': 'game',
        'rating': 8,
        'body': 'Fast paced cyberpunk action with a great soundtrack.',
      },
      'bundled_count': 3,
      'bundled_events': <Map<String, dynamic>>[
        <String, dynamic>{
          'id': 'e1',
          'event_type': 'work.reviewed',
          'payload': <String, dynamic>{
            'catalog_id': 'w1',
            'work_title': 'Ghostrunner',
            'work_domain': 'game',
            'rating': 8,
            'body': 'Fast paced cyberpunk action with a great soundtrack.',
          },
        },
        <String, dynamic>{
          'id': 'e2',
          'event_type': 'work.status_updated',
          'payload': <String, dynamic>{
            'catalog_id': 'w2',
            'work_title': 'Forza Horizon 4',
            'work_domain': 'game',
            'status': 'completed',
          },
        },
        <String, dynamic>{
          'id': 'e3',
          'event_type': 'work.reviewed',
          'payload': <String, dynamic>{
            'catalog_id': 'w3',
            'work_title': 'Hades II',
            'work_domain': 'game',
            'rating': 9,
          },
        },
      ],
    };

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          serverUrlProvider.overrideWith((_) => 'https://example.test'),
          userInfoProvider.overrideWith(() => _TestUserInfo(account)),
          friendAccountMapProvider.overrideWithValue({'alice': account}),
        ],
        child: MaterialApp(
          home: Scaffold(
            body: Center(
              child: SizedBox(
                width: 390,
                child: ServiceEventItem(data: data, createdAt: base),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byType(HoverHorizontalScrollList), findsOneWidget);
    expect(find.text('+2'), findsOneWidget);
    expect(find.text('Ghostrunner'), findsOneWidget);
    expect(find.text('Forza Horizon 4'), findsOneWidget);
    expect(find.text('Hades II'), findsOneWidget);

    // Drag horizontally to verify scrolling works smoothly.
    final scrollView = find.byType(SingleChildScrollView);
    expect(scrollView, findsOneWidget);
    final beforeX = tester.getTopLeft(find.text('Hades II')).dx;
    await tester.drag(scrollView, const Offset(-350, 0));
    await tester.pumpAndSettle();
    final afterX = tester.getTopLeft(find.text('Hades II')).dx;
    expect(afterX, lessThan(beforeX));
  });

  testWidgets('single service event does not use horizontal scroll strip', (
    tester,
  ) async {
    final account = _testAccount('alice', 'alice', 'Alice');
    final data = <String, dynamic>{
      'source': 'pulsar',
      'event_type': 'work.reviewed',
      'account_id': 'alice',
      'payload': <String, dynamic>{
        'catalog_id': 'w1',
        'work_title': 'Ghostrunner',
        'work_domain': 'game',
        'rating': 8,
      },
    };

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          serverUrlProvider.overrideWith((_) => 'https://example.test'),
          userInfoProvider.overrideWith(() => _TestUserInfo(account)),
          friendAccountMapProvider.overrideWithValue({'alice': account}),
        ],
        child: MaterialApp(
          home: Scaffold(
            body: Center(
              child: SizedBox(
                width: 390,
                child: ServiceEventItem(data: data, createdAt: base),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byType(HoverHorizontalScrollList), findsNothing);
    expect(find.text('Ghostrunner'), findsOneWidget);
  });
}
