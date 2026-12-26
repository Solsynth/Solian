import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/messages_notifier.dart';
import 'package:island/chat/pods/chat_online_count.dart';
import 'package:island/chat/pods/chat_room.dart';
import 'package:island/chat/pods/chat_summary.dart';
import 'package:island/chat/widgets/call_button.dart';
import 'package:island/chat/widgets/chat_room_join_bar.dart';
import 'package:island/chat/widgets/chat_room_screen.dart';
import 'package:island/chat/widgets/public_room_preview.dart';
import 'package:island/chat/widgets/room_app_bar.dart';
import 'package:island/core/config.dart';
import 'package:island/core/theme.dart';
import 'package:island/data/message.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/shared/widgets/pill_surface.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnChatRoom _room({
  required String id,
  required String name,
  bool isPublic = false,
  bool isCommunity = true,
  int type = 0,
}) {
  final now = DateTime.utc(2026);
  return SnChatRoom(
    id: id,
    name: name,
    description: null,
    type: type,
    picture: null,
    background: null,
    realmId: null,
    accountId: null,
    realm: null,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    members: const [],
    isPublic: isPublic,
    isCommunity: isCommunity,
  );
}

class _FakeUserInfo extends UserInfoNotifier {
  @override
  Future<SnAccount?> build() async => null;
}

class _FakeChatSummary extends ChatSummary {
  @override
  Future<Map<String, SnChatSummary>> build() async => const {};
}

class _FakeOnlineCount extends ChatOnlineCountNotifier {
  @override
  Future<SnChatOnlineStatus> build(String chatroomId) async =>
      const SnChatOnlineStatus(onlineCount: 0, onlineAccounts: []);
}

class _FakeChatRoom extends ChatRoomNotifier {
  _FakeChatRoom(this.room);

  final SnChatRoom room;

  @override
  Future<SnChatRoom?> build(String? identifier) async => room;
}

class _FakeChatRoomIdentity extends ChatRoomIdentityNotifier {
  @override
  Future<SnChatMember?> build(String? identifier) async => null;
}

class _FakeMessages extends MessagesNotifier {
  @override
  Future<List<LocalChatMessage>> build(String roomId) async => const [];
}

Future<void> _pumpUnjoinedRoom(
  WidgetTester tester, {
  required SnChatRoom room,
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{});
  final prefs = await SharedPreferences.getInstance();

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        sharedPreferencesProvider.overrideWithValue(prefs),
        userInfoProvider.overrideWith(_FakeUserInfo.new),
        chatSummaryProvider.overrideWith(_FakeChatSummary.new),
        chatRoomProvider(room.id).overrideWith(() => _FakeChatRoom(room)),
        chatRoomIdentityProvider(
          room.id,
        ).overrideWith(_FakeChatRoomIdentity.new),
        chatOnlineCountProvider(room.id).overrideWith(_FakeOnlineCount.new),
        messagesProvider(room.id).overrideWith(_FakeMessages.new),
        realmsJoinedProvider.overrideWith((ref) async => const []),
      ],
      child: Consumer(
        builder: (context, ref, _) => MaterialApp(
          theme: createAppTheme(
            Brightness.light,
            ref.watch(appSettingsProvider),
          ),
          home: ChatRoomScreen(id: room.id),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await EasyLocalization.ensureInitialized();
  });

  testWidgets(
    'unjoined public room uses PillAppBar + RoomAppBar and floating pill join bar',
    (tester) async {
      final room = _room(
        id: 'public-room',
        name: 'Solar Commons',
        isPublic: true,
        isCommunity: true,
      );

      await _pumpUnjoinedRoom(tester, room: room);

      expect(find.byType(PillAppBar), findsOneWidget);
      expect(find.byType(RoomAppBar), findsOneWidget);
      expect(find.text('Solar Commons'), findsOneWidget);
      expect(find.byType(AudioCallButton), findsNothing);
      expect(find.byType(PublicRoomPreview), findsOneWidget);

      final joinBar = find.byType(ChatRoomJoinBar);
      expect(joinBar, findsOneWidget);

      final joinPill = find.descendant(
        of: joinBar,
        matching: find.byType(PillSurface),
      );
      expect(joinPill, findsOneWidget);

      final surface = tester.widget<PillSurface>(joinPill);
      expect(surface.radius, BorderRadius.circular(32));
    },
  );

  testWidgets(
    'unjoined private community room aligns titlebar and floating join pill',
    (tester) async {
      final room = _room(
        id: 'private-community',
        name: 'Builders Lounge',
        isPublic: false,
        isCommunity: true,
      );

      await _pumpUnjoinedRoom(tester, room: room);

      expect(find.byType(PillAppBar), findsOneWidget);
      expect(find.byType(RoomAppBar), findsOneWidget);
      expect(find.text('Builders Lounge'), findsOneWidget);
      expect(find.byType(AudioCallButton), findsNothing);

      final joinBar = find.byType(ChatRoomJoinBar);
      expect(joinBar, findsOneWidget);
      expect(
        find.descendant(of: joinBar, matching: find.byType(PillSurface)),
        findsOneWidget,
      );
      expect(
        find.descendant(of: joinBar, matching: find.byType(FilledButton)),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'unjoined invite-only room aligns titlebar and hides join button',
    (tester) async {
      final room = _room(
        id: 'invite-only',
        name: 'Secret Council',
        isPublic: false,
        isCommunity: false,
      );

      await _pumpUnjoinedRoom(tester, room: room);

      expect(find.byType(PillAppBar), findsOneWidget);
      expect(find.byType(RoomAppBar), findsOneWidget);
      expect(find.text('Secret Council'), findsOneWidget);
      expect(find.byType(AudioCallButton), findsNothing);

      final joinBar = find.byType(ChatRoomJoinBar);
      expect(joinBar, findsOneWidget);
      expect(
        find.descendant(of: joinBar, matching: find.byType(PillSurface)),
        findsOneWidget,
      );
      expect(
        find.descendant(of: joinBar, matching: find.byType(FilledButton)),
        findsNothing,
      );
    },
  );

  testWidgets('inline ChatRoomJoinBar renders without PillSurface', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final prefs = await SharedPreferences.getInstance();
    final room = _room(
      id: 'inline-room',
      name: 'Inline Room',
      isPublic: true,
      isCommunity: true,
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          chatRoomIdentityProvider(
            room.id,
          ).overrideWith(_FakeChatRoomIdentity.new),
          realmsJoinedProvider.overrideWith((ref) async => const []),
        ],
        child: Consumer(
          builder: (context, ref, _) => MaterialApp(
            theme: createAppTheme(
              Brightness.light,
              ref.watch(appSettingsProvider),
            ),
            home: Scaffold(body: ChatRoomJoinBar(room: room, floating: false)),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byType(ChatRoomJoinBar), findsOneWidget);
    expect(find.byType(PillSurface), findsNothing);
    expect(find.byType(FilledButton), findsOneWidget);
  });
}
