import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/widgets/message_content.dart';
import 'package:island/chat/widgets/message_item.dart';
import 'package:island/core/config.dart';
import 'package:island/core/theme.dart';
import 'package:island/data/message.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnChatMember _member() {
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
    nick: 'Test User',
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

LocalChatMessage _localMessage({
  String type = 'text',
  String? content,
  Map<String, dynamic> meta = const {},
  MessageStatus status = MessageStatus.pending,
}) {
  final now = DateTime.utc(2026);
  final sender = _member();
  final remote = SnChatMessage(
    createdAt: now,
    updatedAt: now,
    id: 'message-1',
    type: type,
    content: content,
    meta: meta,
    senderId: sender.id,
    sender: sender,
    chatRoomId: 'room-1',
  );
  return LocalChatMessage.fromRemoteMessage(remote, status);
}

Future<void> _pumpBubble(
  WidgetTester tester, {
  required LocalChatMessage message,
  Map<int, double?>? progress,
  bool isCurrentUser = true,
}) async {
  SharedPreferences.setMockInitialValues({});
  final preferences = await SharedPreferences.getInstance();
  final container = ProviderContainer(
    overrides: [sharedPreferencesProvider.overrideWithValue(preferences)],
  );
  addTearDown(container.dispose);
  final theme = createAppTheme(
    Brightness.light,
    container.read(appSettingsProvider),
  );
  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MaterialApp(
        theme: theme,
        home: Scaffold(
          body: MessageItemDisplayBubble(
            message: message,
            isCurrentUser: isCurrentUser,
            progress: progress,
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
  );
  await tester.pump();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  testWidgets(
    'uploading placeholder renders a single progress bar without duplicate indicators',
    (tester) async {
      final message = _localMessage(
        type: 'placeholder',
        meta: const {
          'placeholder_kind': 'uploading',
          'placeholder_content': 'Sending photos',
          'placeholder_progress': 0.42,
        },
        status: MessageStatus.pending,
      );

      await _pumpBubble(
        tester,
        message: message,
        // Even if room state still carries progress for this message, the
        // placeholder should not render a second bar.
        progress: const {0: 0.42},
      );

      expect(find.byType(MessageUploadProgressBar), findsOneWidget);
      expect(find.byType(LinearProgressIndicator), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.text('Sending photos'), findsOneWidget);
      expect(find.text('42%'), findsOneWidget);
    },
  );

  testWidgets(
    'multi-file direct upload aggregates into a single progress bar',
    (tester) async {
      final message = _localMessage(
        type: 'text',
        content: 'Here are the files',
        status: MessageStatus.pending,
      );

      await _pumpBubble(
        tester,
        message: message,
        progress: const {0: 1.0, 1: 0.5, 2: 0.0},
      );

      expect(find.byType(MessageUploadProgressBar), findsOneWidget);
      expect(find.byType(LinearProgressIndicator), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.text('50%'), findsOneWidget);

      final bar = tester.widget<LinearProgressIndicator>(
        find.byType(LinearProgressIndicator),
      );
      expect(bar.value, closeTo(0.5, 0.001));
    },
  );

  testWidgets('failed upload still shows error indicator', (tester) async {
    final message = _localMessage(
      type: 'placeholder',
      meta: const {
        'placeholder_kind': 'uploading',
        'placeholder_progress': 0.3,
      },
      status: MessageStatus.failed,
    );

    await _pumpBubble(tester, message: message);

    expect(find.byIcon(Icons.error_outline), findsOneWidget);
  });

  testWidgets('text-only pending message keeps its pending spinner', (
    tester,
  ) async {
    final message = _localMessage(
      type: 'text',
      content: 'Hello',
      status: MessageStatus.pending,
    );

    await _pumpBubble(tester, message: message);

    expect(find.byType(LinearProgressIndicator), findsNothing);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
  });
}
