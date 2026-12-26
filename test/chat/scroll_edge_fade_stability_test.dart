import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/messages_notifier.dart';
import 'package:island/chat/pods/chat_room.dart';
import 'package:island/chat/pods/chat_room_state.dart';
import 'package:island/chat/widgets/room_message_list.dart';
import 'package:island/core/config.dart';
import 'package:island/core/database.dart';
import 'package:island/core/network.dart';
import 'package:island/core/websocket.dart';
import 'package:island/data/database.dart';
import 'package:island/data/message.dart';
import 'package:island/shared/widgets/scroll_edge_fade.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _EmptyResponseAdapter implements HttpClientAdapter {
  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions _,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async => ResponseBody.fromString(
    '{}',
    200,
    headers: {
      Headers.contentTypeHeader: ['application/json'],
    },
  );
}

class _FakeWebSocketService extends SolarWebSocketService {
  _FakeWebSocketService() : super(uri: () => Uri(), token: () async => null);

  final _controller = StreamController<WebSocketPacket>.broadcast();

  @override
  Stream<WebSocketPacket> get dataStream => _controller.stream;
}

class _FakeMessagesNotifier extends MessagesNotifier {
  @override
  FutureOr<List<LocalChatMessage>> build(String roomId) => const [];

  @override
  Future<void> loadMore({int? offset}) async {}

  @override
  Future<void> loadMoreBeforeOldest() async {}

  @override
  Future<MessageLoadGap?> compactForOlderScroll({
    int retainedMessagesPerSection = 100,
  }) async => null;
}

class _FakeRoomNotifier extends ChatRoomNotifier {
  @override
  Future<SnChatRoom?> build(String? identifier) async => null;
}

class _FakeIdentityNotifier extends ChatRoomIdentityNotifier {
  @override
  Future<SnChatMember?> build(String? identifier) async => null;
}

class _MountCounter extends StatefulWidget {
  const _MountCounter({
    required this.onMount,
    required this.onUnmount,
    required this.child,
  });

  final VoidCallback onMount;
  final VoidCallback onUnmount;
  final Widget child;

  @override
  State<_MountCounter> createState() => _MountCounterState();
}

class _MountCounterState extends State<_MountCounter> {
  @override
  void initState() {
    super.initState();
    widget.onMount();
  }

  @override
  void dispose() {
    widget.onUnmount();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

SnChatMember _member(String id) {
  final now = DateTime.utc(2026);
  return SnChatMember(
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    id: 'member-$id',
    chatRoomId: 'room-1',
    chatRoom: null,
    accountId: id,
    account: SnAccount(
      id: id,
      name: id,
      nick: id,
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
    ),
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

LocalChatMessage _message(String id, SnChatMember sender, DateTime createdAt) {
  return LocalChatMessage.fromRemoteMessage(
    SnChatMessage(
      createdAt: createdAt,
      updatedAt: createdAt,
      id: id,
      content: 'Message $id',
      type: 'text',
      senderId: sender.id,
      sender: sender,
      chatRoomId: 'room-1',
    ),
    MessageStatus.sent,
  );
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late AppDatabase db;
  late Dio dio;
  late _FakeWebSocketService ws;

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  setUp(() {
    db = AppDatabase.web();
    dio = Dio()..httpClientAdapter = _EmptyResponseAdapter();
    ws = _FakeWebSocketService();
  });

  tearDown(() async {
    await db.close();
    await ws._controller.close();
    dio.close();
  });

  testWidgets(
    'ScrollEdgeFade keeps scrollable mounted when fade state toggles and tolerates multiple positions',
    (tester) async {
      final controller = ScrollController();
      addTearDown(controller.dispose);

      var mounts = 0;
      var unmounts = 0;

      Widget buildFade(int itemCount) {
        return MaterialApp(
          home: Scaffold(
            body: SizedBox(
              height: 200,
              child: ScrollEdgeFade(
                controller: controller,
                builder: (context, scrollController) => _MountCounter(
                  onMount: () => mounts += 1,
                  onUnmount: () => unmounts += 1,
                  child: ListView.builder(
                    controller: scrollController,
                    itemCount: itemCount,
                    itemBuilder: (_, index) =>
                        SizedBox(height: 80, child: Text('Row $index')),
                  ),
                ),
              ),
            ),
          ),
        );
      }

      // Start non-scrollable -> becomes scrollable -> shrinks back to non-scrollable.
      await tester.pumpWidget(buildFade(1));
      await tester.pumpAndSettle();
      expect(mounts, 1);
      expect(unmounts, 0);

      await tester.pumpWidget(buildFade(10));
      await tester.pumpAndSettle();
      expect(mounts, 1);
      expect(unmounts, 0);

      await tester.pumpWidget(buildFade(1));
      await tester.pumpAndSettle();
      expect(mounts, 1);
      expect(unmounts, 0);

      // Two scroll views sharing one ScrollController (e.g. during a route
      // pop/push overlap) must not throw from ScrollController.position.
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Row(
              children: [
                Expanded(
                  child: SizedBox(
                    height: 200,
                    child: ScrollEdgeFade(
                      controller: controller,
                      builder: (context, scrollController) => ListView.builder(
                        controller: scrollController,
                        itemCount: 10,
                        itemBuilder: (_, i) =>
                            SizedBox(height: 60, child: Text('A$i')),
                      ),
                    ),
                  ),
                ),
                Expanded(
                  child: SizedBox(
                    height: 200,
                    child: ScrollEdgeFade(
                      controller: controller,
                      builder: (context, scrollController) => ListView.builder(
                        controller: scrollController,
                        itemCount: 10,
                        itemBuilder: (_, i) =>
                            SizedBox(height: 60, child: Text('B$i')),
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'RoomMessageList handles overlapping instances and leave/re-enter cleanly',
    (tester) async {
      SharedPreferences.setMockInitialValues({});
      final prefs = await SharedPreferences.getInstance();

      final alice = _member('alice');
      final baseTime = DateTime.now().add(const Duration(seconds: 1));
      // Same-sender messages within 3 minutes form a sticky bubble group that
      // allocates groupAvatarAnchorKey.
      final messages = List.generate(
        16,
        (i) => _message(
          'msg-$i',
          alice,
          baseTime.subtract(Duration(seconds: i * 5)),
        ),
      );

      final container = ProviderContainer(
        retry: (_, _) => null,
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          databaseProvider.overrideWithValue(db),
          tokenProvider.overrideWithValue(null),
          apiClientProvider.overrideWithValue(dio),
          websocketProvider.overrideWithValue(ws),
          messagesProvider('room-1').overrideWith(_FakeMessagesNotifier.new),
          chatRoomProvider('room-1').overrideWith(_FakeRoomNotifier.new),
          chatRoomIdentityProvider(
            'room-1',
          ).overrideWith(_FakeIdentityNotifier.new),
        ],
      );
      addTearDown(container.dispose);

      Widget buildRoomList({Key? key}) {
        return RoomMessageList(
          key: key,
          roomId: 'room-1',
          messages: messages,
          roomAsync: const AsyncValue.data(null),
          chatIdentity: AsyncValue.data(alice),
          onJump: (_) {},
          onLoadMessageGap: (_) async {},
        );
      }

      Widget wrap(Widget child) {
        return EasyLocalization(
          supportedLocales: const [Locale('en', 'US')],
          path: 'assets/i18n',
          saveLocale: false,
          child: Builder(
            builder: (context) => MaterialApp(
              locale: const Locale('en', 'US'),
              supportedLocales: const [Locale('en', 'US')],
              localizationsDelegates: context.localizationDelegates,
              home: UncontrolledProviderScope(
                container: container,
                child: Scaffold(body: SizedBox(height: 500, child: child)),
              ),
            ),
          ),
        );
      }

      await tester.runAsync(() async {
        await tester.pumpWidget(wrap(buildRoomList(key: const ValueKey('v1'))));
        await Future<void>.delayed(const Duration(milliseconds: 200));
      });
      await tester.pumpAndSettle(
        const Duration(milliseconds: 100),
        EnginePhase.sendSemanticsUpdate,
        const Duration(seconds: 2),
      );
      expect(tester.takeException(), isNull);

      // Leave
      await tester.pumpWidget(wrap(const SizedBox.shrink()));
      await tester.pumpAndSettle(
        const Duration(milliseconds: 100),
        EnginePhase.sendSemanticsUpdate,
        const Duration(seconds: 2),
      );
      expect(tester.takeException(), isNull);

      // Re-enter
      await tester.pumpWidget(wrap(buildRoomList(key: const ValueKey('v2'))));
      await tester.pumpAndSettle(
        const Duration(milliseconds: 100),
        EnginePhase.sendSemanticsUpdate,
        const Duration(seconds: 2),
      );
      expect(tester.takeException(), isNull);

      // Overlapping instances for the same room (route transition / multi-window)
      await tester.pumpWidget(
        wrap(
          Stack(
            children: [
              Positioned.fill(child: buildRoomList(key: const ValueKey('v2'))),
              Positioned.fill(child: buildRoomList(key: const ValueKey('v3'))),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle(
        const Duration(milliseconds: 100),
        EnginePhase.sendSemanticsUpdate,
        const Duration(seconds: 2),
      );
      expect(tester.takeException(), isNull);
    },
  );
}
