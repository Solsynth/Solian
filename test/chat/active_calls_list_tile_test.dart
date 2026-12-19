import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/pods/active_calls.dart';
import 'package:island/chat/pods/chat_summary.dart';
import 'package:island/chat/widgets/chat_room_list_tile.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/websocket.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:relative_time/relative_time.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _MapAdapter implements HttpClientAdapter {
  final Object payload;

  _MapAdapter(this.payload);

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    return ResponseBody.fromString(
      jsonEncode(payload),
      200,
      headers: {
        Headers.contentTypeHeader: const ['application/json'],
      },
    );
  }
}

class _FakeWebSocketService extends SolarWebSocketService {
  final StreamController<WebSocketPacket> controller =
      StreamController<WebSocketPacket>.broadcast();

  _FakeWebSocketService() : super(uri: () => Uri(), token: () async => null);

  @override
  Stream<WebSocketPacket> get dataStream => controller.stream;
}

class _SignedOutUserInfo extends UserInfoNotifier {
  @override
  Future<SnAccount?> build() async => null;
}

class _StaticSummary extends ChatSummary {
  final Map<String, SnChatSummary> value;

  _StaticSummary(this.value);

  @override
  Future<Map<String, SnChatSummary>> build() async => value;
}

class _StaticActiveCalls extends ActiveCalls {
  final Map<String, RoomActiveCallStatus> value;

  _StaticActiveCalls(this.value);

  @override
  Future<Map<String, RoomActiveCallStatus>> build() async => value;
}

SnAccount _account(String id, String nick) {
  final now = DateTime.utc(2026);
  return SnAccount(
    id: id,
    name: id,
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

SnChatMember _member(String roomId, SnAccount account) {
  final now = DateTime.utc(2026);
  return SnChatMember(
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    id: 'member-${account.id}',
    chatRoomId: roomId,
    chatRoom: null,
    accountId: account.id,
    account: account,
    nick: null,
    notify: 0,
    joinedAt: now,
    breakUntil: null,
    timeoutUntil: null,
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

SnChatRoom _room(String id, String name) {
  final now = DateTime.utc(2026);
  return SnChatRoom(
    id: id,
    name: name,
    description: null,
    type: 0,
    picture: null,
    background: null,
    realmId: null,
    accountId: null,
    realm: null,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    members: const [],
    isPinned: false,
  );
}

SnChatMessage _message(String roomId, SnAccount sender, String text) {
  final now = DateTime.utc(2026);
  return SnChatMessage(
    id: 'msg-1',
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    type: 'text',
    content: text,
    meta: const {},
    membersMentioned: const [],
    editedAt: null,
    attachments: const [],
    reactionsCount: const {},
    reactionsMade: const {},
    repliedMessageId: null,
    forwardedMessageId: null,
    senderId: 'member-${sender.id}',
    chatRoomId: roomId,
    sender: _member(roomId, sender),
  );
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  test('ActiveCalls fetches /active and applies WebSocket updates', () async {
    final dio = Dio(BaseOptions(baseUrl: 'http://localhost'))
      ..httpClientAdapter = _MapAdapter({
        'room-1': {
          'room_id': 'room-1',
          'call_id': 'call-1',
          'participant_count': 2,
          'participants': [
            {'identity': 'alice', 'name': 'Alice', 'account_id': 'acc-1'},
            {'identity': 'bob', 'name': 'Bob', 'account_id': 'acc-2'},
          ],
        },
      });
    final fakeWs = _FakeWebSocketService();
    addTearDown(fakeWs.controller.close);

    final container = ProviderContainer(
      overrides: [
        apiClientProvider.overrideWithValue(dio),
        websocketProvider.overrideWithValue(fakeWs),
      ],
    );
    addTearDown(container.dispose);

    final initial = await container.read(activeCallsProvider.future);
    expect(initial.keys, contains('room-1'));
    expect(initial['room-1']?.participantCount, 2);
    expect(
      initial['room-1']?.participants.map((p) => p.displayName),
      ['Alice', 'Bob'],
    );

    fakeWs.controller.add(
      const WebSocketPacket(
        type: 'call.participants.updated',
        data: {
          'room_id': 'room-2',
          'call_id': 'call-2',
          'participant_count': 1,
          'participants': [
            {'identity': 'carol', 'name': 'Carol', 'account_id': 'acc-3'},
          ],
        },
      ),
    );
    await Future<void>.delayed(Duration.zero);

    final afterJoin = container.read(activeCallsProvider).value!;
    expect(afterJoin['room-2']?.participantCount, 1);

    fakeWs.controller.add(
      const WebSocketPacket(
        type: 'call.participants.updated',
        data: {
          'room_id': 'room-1',
          'call_id': 'call-1',
          'participant_count': 0,
          'participants': [],
        },
      ),
    );
    await Future<void>.delayed(Duration.zero);

    final afterLeave = container.read(activeCallsProvider).value!;
    expect(afterLeave.containsKey('room-1'), isFalse);
    expect(afterLeave['room-2']?.participantCount, 1);
  });

  testWidgets(
    'ChatRoomListTile renders call status badge in front of last message preview',
    (tester) async {
      SharedPreferences.setMockInitialValues({});
      final prefs = await SharedPreferences.getInstance();
      final sender = _account('alice', 'Alice');
      final room = _room('room-1', 'General');
      final summary = SnChatSummary(
        unreadCount: 0,
        hasUnread: false,
        lastMessage: _message('room-1', sender, 'See you in voice!'),
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            sharedPreferencesProvider.overrideWithValue(prefs),
            userInfoProvider.overrideWith(_SignedOutUserInfo.new),
            chatSummaryProvider.overrideWith(
              () => _StaticSummary({'room-1': summary}),
            ),
            activeCallsProvider.overrideWith(
              () => _StaticActiveCalls({
                'room-1': const RoomActiveCallStatus(
                  roomId: 'room-1',
                  callId: 'call-1',
                  participantCount: 3,
                  participants: [
                    ActiveCallParticipant(identity: 'alice', name: 'Alice'),
                    ActiveCallParticipant(identity: 'bob', name: 'Bob'),
                    ActiveCallParticipant(identity: 'carol', name: 'Carol'),
                  ],
                ),
              }),
            ),
          ],
          child: MaterialApp(
            theme: ThemeData.light(),
            localizationsDelegates: const [
              RelativeTimeLocalizations.delegate,
            ],
            home: Scaffold(
              body: ChatRoomListTile(room: room),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      final callIconFinder = find.byIcon(Symbols.call);
      final countFinder = find.text('3');
      final messageFinder = find.text('See you in voice!');

      expect(callIconFinder, findsOneWidget);
      expect(countFinder, findsOneWidget);
      expect(messageFinder, findsOneWidget);

      // The call status badge must sit in front of (to the left of) the last
      // message preview on the subtitle row.
      expect(
        tester.getTopLeft(callIconFinder).dx,
        lessThan(tester.getTopLeft(messageFinder).dx),
      );
    },
  );
}
