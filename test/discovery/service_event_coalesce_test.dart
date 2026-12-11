import 'package:flutter_test/flutter_test.dart';
import 'package:island/discovery/widgets/service_event_item.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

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

  test('coalesces short-term bursts per user and event type', () {
    final feed = <SnTimelineEvent>[
      _postEvent('p1', base),
      _serviceEvent(
        id: 'e1',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(minutes: 5)),
        payload: {'catalog_id': 'w3', 'rating': 9},
      ),
      _postEvent('p2', base.subtract(const Duration(minutes: 10))),
      _serviceEvent(
        id: 'e2',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(minutes: 15)),
        payload: {'catalog_id': 'w2', 'rating': 8},
      ),
      // Duplicate update to w2 should be dropped.
      _serviceEvent(
        id: 'e3',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(minutes: 20)),
        payload: {'catalog_id': 'w2', 'rating': 7},
      ),
      // Different user stays separate.
      _serviceEvent(
        id: 'e4',
        accountId: 'bob',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(minutes: 25)),
        payload: {'catalog_id': 'w9', 'rating': 10},
      ),
      // Same user outside the 2h window starts a fresh row.
      _serviceEvent(
        id: 'e5',
        accountId: 'alice',
        eventType: 'work.reviewed',
        createdAt: base.subtract(const Duration(hours: 3)),
        payload: {'catalog_id': 'w0', 'rating': 6},
      ),
    ];

    final rows = coalesceExploreTimelineEvents(feed);
    expect(rows.length, 5);
    expect(rows.map((r) => r.dataIndex).toList(), [0, 1, 2, 5, 6]);

    final aliceBurst = rows[1].dataOverride!;
    expect(aliceBurst['bundled_count'], 2);
    final bundled = aliceBurst['bundled_events'] as List;
    expect(bundled.length, 2);
    expect((bundled[0] as Map)['payload']['catalog_id'], 'w3');
    expect((bundled[1] as Map)['payload']['catalog_id'], 'w2');

    // Bob's single event is untouched.
    expect(rows[3].dataOverride, isNull);
    // Alice's older event outside the window is untouched.
    expect(rows[4].dataOverride, isNull);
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
        createdAt: base.subtract(const Duration(minutes: 30)),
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
}
