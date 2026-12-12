import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/friend_status_toast.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/notification.dart';
import 'package:island/notifications/notification_overlay_window.dart';
import 'package:island/shared/widgets/task_overlay.dart';
import 'package:island/shared/widgets/task_overlay_window.dart';
import 'package:island/tasks/app_task.dart';
import 'package:island/tasks/tasks_notifier.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _FixedTasks extends Tasks {
  _FixedTasks(this.tasks);

  final List<AppTask> tasks;

  @override
  List<AppTask> build() => tasks;
}

void main() {
  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  test(
    'desktopTaskOverlayProvider and desktopNotificationOverlayProvider default to false and persist',
    () async {
      final prefs = await SharedPreferences.getInstance();
      final container = ProviderContainer(
        overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
      );
      addTearDown(container.dispose);

      expect(container.read(desktopTaskOverlayProvider), isFalse);
      expect(container.read(desktopNotificationOverlayProvider), isFalse);

      container.read(desktopTaskOverlayProvider.notifier).setEnabled(true);
      container
          .read(desktopNotificationOverlayProvider.notifier)
          .setEnabled(true);

      expect(container.read(desktopTaskOverlayProvider), isTrue);
      expect(container.read(desktopNotificationOverlayProvider), isTrue);
      expect(prefs.getBool(kAppDesktopTaskOverlay), isTrue);
      expect(prefs.getBool(kAppDesktopNotificationOverlay), isTrue);
    },
  );

  test('resolveNotificationOverlaySize clamps row count between 1 and 5', () {
    final one = resolveNotificationOverlaySize(1);
    final zero = resolveNotificationOverlaySize(0);
    final three = resolveNotificationOverlaySize(3);
    final five = resolveNotificationOverlaySize(5);
    final ten = resolveNotificationOverlaySize(10);

    expect(zero, one);
    expect(three.height, greaterThan(one.height));
    expect(five.height, greaterThan(three.height));
    expect(ten, five);
  });

  test(
    'overlay window controllers degrade safely when multiViewDesktopEnabled is false',
    () async {
      expect(multiViewDesktopEnabled, isFalse);

      final task = AppTask(
        id: 't1',
        type: AppTaskType.driveUpload,
        title: 'Uploading file',
        status: AppTaskStatus.inProgress,
        progress: 0.4,
        createdAt: DateTime.now(),
        updatedAt: DateTime.now(),
      );
      TaskOverlayWindowController.instance.sync([task]);
      await TaskOverlayWindowController.instance.close();
      expect(TaskOverlayWindowController.instance.isOpen, isFalse);

      final now = DateTime.utc(2026);
      final account = SnAccount(
        id: 'acc-1',
        name: 'alice',
        nick: 'Alice',
        language: 'en',
        isSuperuser: false,
        automatedId: null,
        profile: SnAccountProfile(
          id: 'profile-acc-1',
          experience: 0,
          level: 1,
          levelingProgress: 0.0,
          picture: null,
          background: null,
          verification: null,
          createdAt: now,
          updatedAt: now,
          deletedAt: null,
        ),
        perkSubscription: null,
        badges: const [],
        contacts: const [],
        activatedAt: now,
        createdAt: now,
        updatedAt: now,
        deletedAt: null,
      );
      final item = NotificationItem.friendStatus(
        event: FriendStatusChangeEvent(
          account: account,
          changeType: FriendStatusChangeType.online,
        ),
        index: 0,
      );
      NotificationOverlayWindowController.instance.sync([item]);
      await NotificationOverlayWindowController.instance.close();
      expect(NotificationOverlayWindowController.instance.isOpen, isFalse);
    },
  );

  testWidgets('TaskOverlayHost with renderInApp: false hides in-app pill', (
    tester,
  ) async {
    final prefs = await SharedPreferences.getInstance();
    final task = AppTask(
      id: 't-headless',
      type: AppTaskType.driveUpload,
      title: 'Headless task',
      status: AppTaskStatus.inProgress,
      progress: 0.5,
      createdAt: DateTime.now(),
      updatedAt: DateTime.now(),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          tasksProvider.overrideWith(() => _FixedTasks([task])),
        ],
        child: MaterialApp(
          theme: ThemeData(
            colorScheme: ColorScheme.fromSeed(seedColor: Colors.indigo),
          ),
          home: const Scaffold(body: TaskOverlayHost(renderInApp: false)),
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(TaskOverlay), findsNothing);
    expect(find.text('Headless task'), findsNothing);
  });

  testWidgets('TaskOverlay invokes custom onTap when provided', (tester) async {
    final prefs = await SharedPreferences.getInstance();
    final task = AppTask(
      id: 't-tap',
      type: AppTaskType.driveUpload,
      title: 'Tap test task',
      status: AppTaskStatus.inProgress,
      progress: 0.5,
      createdAt: DateTime.now(),
      updatedAt: DateTime.now(),
    );

    var tapped = false;
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          tasksProvider.overrideWith(() => _FixedTasks([task])),
        ],
        child: MaterialApp(
          theme: ThemeData(
            colorScheme: ColorScheme.fromSeed(seedColor: Colors.indigo),
          ),
          home: Scaffold(body: TaskOverlay(onTap: () => tapped = true)),
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 600));

    await tester.tap(find.byType(InkWell));
    await tester.pump();

    expect(tapped, isTrue);
  });
}
