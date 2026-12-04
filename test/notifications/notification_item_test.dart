import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/notification.dart';
import 'package:island/notifications/notification_item.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnNotification _notification({
  String title = 'New reply',
  String body = 'Alice replied to your post',
  String subtitle = '',
  String topic = 'post.replies',
  Map<String, dynamic> meta = const {},
}) {
  return SnNotification(
    createdAt: DateTime.utc(2026),
    id: 'notif-1',
    topic: topic,
    title: title,
    subtitle: subtitle,
    body: body,
    meta: meta,
    viewedAt: null,
    accountId: 'alice',
  );
}

Widget _app({
  required NotificationItem item,
  VoidCallback? onDismiss,
  bool isDesktop = false,
  Animation<double> progress = const AlwaysStoppedAnimation<double>(0.75),
}) {
  return ProviderScope(
    child: MaterialApp(
      home: Scaffold(
        body: Align(
          alignment: Alignment.topCenter,
          child: NotificationItemWidget(
            item: item,
            onDismiss: onDismiss ?? () {},
            isDesktop: isDesktop,
            progress: progress,
          ),
        ),
      ),
    ),
  );
}

Finder _capsule() => find
    .descendant(
      of: find.byType(NotificationItemWidget),
      matching: find.byType(InkWell),
    )
    .first;

Future<void> _settleUnfold(WidgetTester tester) async {
  await tester.pump(const Duration(milliseconds: 400));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('system notification renders as an Island capsule', (
    tester,
  ) async {
    final item = NotificationItem.system(
      notification: _notification(),
      index: 0,
    );

    await tester.pumpWidget(_app(item: item));
    await _settleUnfold(tester);

    expect(find.text('New reply'), findsOneWidget);
    expect(find.text('Alice replied to your post'), findsOneWidget);
    expect(find.byType(Card), findsNothing);
    expect(find.byType(LinearProgressIndicator), findsNothing);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);

    final material = tester.widget<Material>(
      find
          .descendant(
            of: find.byType(NotificationItemWidget),
            matching: find.byType(Material),
          )
          .first,
    );
    expect(material.shape, isA<StadiumBorder>());
  });

  testWidgets('starts as a bare circle, unfolds, and retracts on dismiss', (
    tester,
  ) async {
    final item = NotificationItem.system(
      notification: _notification(),
      index: 0,
    );

    await tester.pumpWidget(_app(item: item));

    final collapsed = tester.getSize(_capsule());
    expect(collapsed.width, collapsed.height);

    await _settleUnfold(tester);
    final expanded = tester.getSize(_capsule());
    expect(expanded.width, greaterThan(collapsed.width));
    expect(expanded.height, collapsed.height);

    await tester.pumpWidget(_app(item: item.copyWith(dismissed: true)));
    await tester.pump(const Duration(milliseconds: 200));
    await tester.pumpAndSettle();

    final retracted = tester.getSize(_capsule());
    expect(retracted.width, retracted.height);
    expect(retracted.width, lessThan(expanded.width));
  });

  testWidgets('tapping a notification without action_uri dismisses it', (
    tester,
  ) async {
    var dismissed = false;
    final item = NotificationItem.system(
      notification: _notification(),
      index: 0,
    );

    await tester.pumpWidget(
      _app(item: item, onDismiss: () => dismissed = true),
    );
    await _settleUnfold(tester);

    await tester.tap(_capsule());
    await tester.pump();

    expect(dismissed, isTrue);
  });

  testWidgets('system notification items declare selfSurfaced and stack slot', (
    tester,
  ) async {
    final item = NotificationItem.system(
      notification: _notification(),
      index: 0,
    );

    expect(item.selfSurfaced, isTrue);
    expect(item.stackAdvance, greaterThan(0));
  });
}
