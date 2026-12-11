import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/widgets/message_item.dart';
import 'package:island/core/config.dart';
import 'package:island/core/widgets/content/cloud_file_collection.dart';
import 'package:island/data/message.dart';
import 'package:material_ui/material_ui.dart' as mui;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnChatMember _testMember() {
  final now = DateTime.utc(2026);
  final profile = SnAccountProfile(
    id: 'profile-1',
    experience: 0,
    level: 1,
    levelingProgress: 0,
    picture: null,
    background: null,
    verification: null,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
  );
  final account = SnAccount(
    id: 'account-1',
    name: 'test-user',
    nick: 'Test',
    language: 'en',
    isSuperuser: false,
    automatedId: null,
    profile: profile,
    perkSubscription: null,
    activatedAt: null,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
  );
  return SnChatMember(
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    id: 'member-room-1',
    chatRoomId: 'room-1',
    chatRoom: null,
    accountId: account.id,
    account: account,
    nick: null,
    notify: 0,
    joinedAt: now,
    breakUntil: null,
    timeoutUntil: null,
    chatGroupId: null,
    chatGroup: null,
    lastReadAt: null,
    status: null,
    realmNick: null,
    realmBio: null,
    realmExperience: null,
    realmLevel: null,
    realmLevelingProgress: null,
    realmLabel: null,
  );
}

List<SnCloudFileReference> _testImageAttachments(int count) {
  return [
    for (var i = 0; i < count; i++)
      SnCloudFileReference(
        id: 'img-$i',
        name: 'photo-$i.jpg',
        mimeType: 'image/jpeg',
        width: 400,
        height: 500,
      ),
  ];
}

LocalChatMessage _messageWithAttachments(int count, {String content = ''}) {
  final now = DateTime.utc(2026);
  final sender = _testMember();
  return LocalChatMessage.fromRemoteMessage(
    SnChatMessage(
      createdAt: now,
      updatedAt: now,
      id: 'msg-$count',
      content: content,
      senderId: sender.id,
      sender: sender,
      chatRoomId: 'room-1',
      attachments: _testImageAttachments(count),
    ),
    MessageStatus.sent,
  );
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  Future<void> pumpBubble(
    WidgetTester tester,
    LocalChatMessage message, {
    Size surfaceSize = const Size(800, 600),
  }) async {
    await tester.binding.setSurfaceSize(surfaceSize);
    addTearDown(() => tester.binding.setSurfaceSize(null));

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
              localizationsDelegates: context.localizationDelegates,
              home: mui.Scaffold(
                body: ProviderScope(
                  overrides: [
                    sharedPreferencesProvider.overrideWithValue(prefs),
                    serverUrlProvider.overrideWithValue('https://example.com'),
                    userInfoProvider.overrideWithBuild((ref, _) => null),
                  ],
                  child: MessageItemDisplayBubble(
                    message: message,
                    isCurrentUser: false,
                    progress: null,
                    showAvatar: false,
                    showBubbleAvatar: false,
                    isFirstInGroup: true,
                    isLastInGroup: true,
                    onJump: (_) {},
                    translatedText: null,
                    translating: false,
                  ),
                ),
              ),
            ),
          ),
        ),
      );
      await Future<void>.delayed(const Duration(milliseconds: 100));
    });
    await tester.pumpAndSettle();
  }

  testWidgets(
    'multi-file bubble renders stacked deck with Expand pill, wraps bubble width, and expands to horizontal ListView (no CarouselView)',
    (tester) async {
      await pumpBubble(tester, _messageWithAttachments(8, content: 'Trip!'));

      // Never uses CarouselView in chat messages.
      expect(find.byType(mui.CarouselView), findsNothing);
      expect(find.byType(CarouselView), findsNothing);

      // Collapsed state shows Expand 8 pill and does not stretch to full 800px.
      expect(find.text('Expand 8'), findsOneWidget);
      final bubbleContainer = find
          .ancestor(
            of: find.byType(CloudFileList),
            matching: find.byType(Container),
          )
          .first;
      final collapsedBubbleSize = tester.getSize(bubbleContainer);
      expect(collapsedBubbleSize.width, lessThan(450));

      // Tap Expand 8 to open horizontal scrollable strip.
      await tester.tap(find.text('Expand 8'));
      await tester.pumpAndSettle();

      expect(find.byType(mui.CarouselView), findsNothing);
      expect(find.byType(CarouselView), findsNothing);
      expect(find.text('Collapse 8'), findsOneWidget);

      final listViewFinder = find.descendant(
        of: find.byType(CloudFileList),
        matching: find.byType(ListView),
      );
      expect(listViewFinder, findsOneWidget);
      expect(
        tester.widget<ListView>(listViewFinder).scrollDirection,
        Axis.horizontal,
      );

      // Tap Collapse 8 to return to the stack.
      await tester.tap(find.text('Collapse 8'));
      await tester.pumpAndSettle();
      expect(find.text('Expand 8'), findsOneWidget);
      expect(listViewFinder, findsNothing);
    },
  );

  testWidgets('multi-file bubble fits on narrow mobile width without overflow', (
    tester,
  ) async {
    await pumpBubble(
      tester,
      _messageWithAttachments(5),
      surfaceSize: const Size(360, 640),
    );

    expect(find.text('Expand 5'), findsOneWidget);
    expect(tester.takeException(), isNull);

    await tester.tap(find.text('Expand 5'));
    await tester.pumpAndSettle();
    expect(find.text('Collapse 5'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
