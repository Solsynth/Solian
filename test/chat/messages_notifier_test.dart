import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/chat/pods/chat_room.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/messages_notifier.dart';
import 'package:island/chat/pods/chat_outbox.dart';
import 'package:island/chat/pods/chat_room_state.dart';
import 'package:island/core/config.dart';
import 'package:island/core/database.dart';
import 'package:island/core/network.dart';
import 'package:island/core/websocket.dart';
import 'package:island/data/database.dart';
import 'package:island/data/message.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnChatRoom room(String id) {
  final now = DateTime.utc(2026);
  return SnChatRoom(
    id: id,
    name: 'Test room',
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
    members: null,
  );
}

SnChatMember member(String roomId) {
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
    id: 'member-$roomId',
    chatRoomId: roomId,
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

SnChatMessage message(String roomId) {
  final now = DateTime.utc(2026);
  final sender = member(roomId);
  return SnChatMessage(
    createdAt: now,
    updatedAt: now,
    id: 'message-1',
    content: 'hello',
    senderId: sender.id,
    sender: sender,
    chatRoomId: roomId,
  );
}

class _StaticChatRoomNotifier extends ChatRoomNotifier {
  @override
  Future<SnChatRoom?> build(String? roomId) async => room(roomId!);
}

class _AnonymousChatRoomIdentityNotifier extends ChatRoomIdentityNotifier {
  @override
  Future<SnChatMember?> build(String? _) async => null;
}

class _EmptyResponseAdapter implements HttpClientAdapter {
  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions _,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async => ResponseBody.fromString(
    '[]',
    200,
    headers: {
      Headers.contentTypeHeader: ['application/json'],
    },
  );
}

/// Adapter that holds the request in flight until the test completes it,
/// simulating a slow/weak network.
class _BlockingResponseAdapter implements HttpClientAdapter {
  final Completer<ResponseBody> completer = Completer<ResponseBody>();

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions _,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) {
    return completer.future;
  }
}

class _BatchedMessagesResponseAdapter implements HttpClientAdapter {
  final List<Map<String, dynamic>> newestMessages;
  final List<Map<String, dynamic>> olderMessages;
  final Completer<void> olderRequestStarted = Completer<void>();
  final Completer<ResponseBody> olderResponse = Completer<ResponseBody>();

  _BatchedMessagesResponseAdapter({
    required this.newestMessages,
    required this.olderMessages,
  });

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) {
    final offset = int.tryParse(options.queryParameters['offset'].toString());
    final messages = offset == 0 ? newestMessages : olderMessages;
    if (offset != 0 && !olderRequestStarted.isCompleted) {
      olderRequestStarted.complete();
      return olderResponse.future;
    }

    return Future.value(
      ResponseBody.fromString(
        jsonEncode(messages),
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
          'x-total': ['60'],
        },
      ),
    );
  }
}

/// Serves an empty message list but a single-page room member list carrying
/// the canonical member, so sender repair resolves the bare sender.
class _MembersRepairAdapter implements HttpClientAdapter {
  final List<Map<String, dynamic>> members;

  _MembersRepairAdapter({required this.members});

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async {
    if (options.path.endsWith('/members')) {
      return ResponseBody.fromString(
        jsonEncode(members),
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
          'x-total': ['${members.length}'],
        },
      );
    }
    // Message endpoints return an empty list.
    return ResponseBody.fromString(
      '[]',
      200,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
        'x-total': ['0'],
      },
    );
  }
}

/// Serves a fixed newest page and empty older pages with a configurable
/// x-total, counting message-list requests at offset 0 so a drop-and-reload
/// (which fetches the newest page twice) is observable.
class _CountingMessagesAdapter implements HttpClientAdapter {
  final List<Map<String, dynamic>> newestMessages;
  final int totalCount;
  int pageZeroFetches = 0;

  _CountingMessagesAdapter({
    required this.newestMessages,
    required this.totalCount,
  });

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async {
    if (options.path.endsWith('/members')) {
      return ResponseBody.fromString(
        '[]',
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
          'x-total': ['0'],
        },
      );
    }
    final offset = int.tryParse(options.queryParameters['offset'].toString());
    final messages = offset == 0
        ? newestMessages
        : const <Map<String, dynamic>>[];
    if (offset == 0) pageZeroFetches += 1;
    return ResponseBody.fromString(
      jsonEncode(messages),
      200,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
        'x-total': ['$totalCount'],
      },
    );
  }
}

/// Serves a single fetchable target message plus a newest page, so a jump can
/// load the target's window while the loaded timeline stays observable.
class _JumpTargetAdapter implements HttpClientAdapter {
  final Map<String, dynamic> target;
  final List<Map<String, dynamic>> newestMessages;
  int targetFetches = 0;

  _JumpTargetAdapter({required this.target, required this.newestMessages});

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async {
    if (options.path.endsWith('/members')) {
      return ResponseBody.fromString(
        '[]',
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
          'x-total': ['0'],
        },
      );
    }
    // Legacy servers do not implement /messages/range.
    if (options.path.endsWith('/messages/range')) {
      return ResponseBody.fromString(
        '{"message":"not found"}',
        404,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
        },
      );
    }
    // GET .../messages/<id> — the single-message fetch a jump uses when the
    // target is not stored locally.
    if (options.path.contains('/messages/')) {
      targetFetches += 1;
      return ResponseBody.fromString(
        jsonEncode(target),
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
        },
      );
    }
    final offset = int.tryParse(options.queryParameters['offset'].toString());
    final messages = offset == 0
        ? newestMessages
        : const <Map<String, dynamic>>[];
    return ResponseBody.fromString(
      jsonEncode(messages),
      200,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
        'x-total': ['${newestMessages.length}'],
      },
    );
  }
}

/// Records every requested pagination offset so the offset `loadMore` derives
/// from the in-memory row count is assertable.
class _OffsetRecordingAdapter implements HttpClientAdapter {
  final List<Map<String, dynamic>> newestMessages;
  final int totalCount;
  final List<int> requestedOffsets = [];

  _OffsetRecordingAdapter({
    required this.newestMessages,
    required this.totalCount,
  });

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async {
    if (options.path.endsWith('/members')) {
      return ResponseBody.fromString(
        '[]',
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
          'x-total': ['0'],
        },
      );
    }
    final offset =
        int.tryParse(options.queryParameters['offset'].toString()) ?? 0;
    requestedOffsets.add(offset);
    final messages = offset == 0
        ? newestMessages
        : const <Map<String, dynamic>>[];
    return ResponseBody.fromString(
      jsonEncode(messages),
      200,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
        'x-total': ['$totalCount'],
      },
    );
  }
}

Map<String, dynamic> messageJson(String id, DateTime createdAt) {
  final json = message('room-1').toJson();
  json['id'] = id;
  json['created_at'] = createdAt.toIso8601String();
  json['updated_at'] = createdAt.toIso8601String();
  return json;
}

/// Seeds [total] locally synced rows for room-1. The first twenty carry the
/// ids the newest page serves, so a forced reload finds them already cached
/// and adds no rows.
Future<void> _seedLocalHistory(
  AppDatabase database,
  int total, {
  required DateTime newest,
}) async {
  for (var i = 0; i < total; i++) {
    final json = i < 20
        ? messageJson('new-$i', newest.subtract(Duration(minutes: i)))
        : messageJson('local-$i', newest.subtract(Duration(minutes: 20 + i)));
    await database.saveMessageWithSender(
      LocalChatMessage.fromRemoteMessage(
        SnChatMessage.fromJson(json),
        MessageStatus.sent,
      ),
    );
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('MessagesNotifier top-level actions', () {
    late AppDatabase database;
    late ProviderContainer container;
    late ProviderSubscription<AsyncValue<List<LocalChatMessage>>> subscription;

    setUp(() async {
      database = AppDatabase.web();
      SharedPreferences.setMockInitialValues({});
      final preferences = await SharedPreferences.getInstance();

      container = ProviderContainer(
        retry: (_, _) => null,
        overrides: [
          databaseProvider.overrideWithValue(database),
          sharedPreferencesProvider.overrideWithValue(preferences),
          tokenProvider.overrideWithValue(null),
          apiClientProvider.overrideWithValue(
            Dio()..httpClientAdapter = _EmptyResponseAdapter(),
          ),
          weakInternetModeProvider.overrideWithValue(false),
          chatRoomProvider('room-1').overrideWith(_StaticChatRoomNotifier.new),
          chatRoomIdentityProvider(
            'room-1',
          ).overrideWith(_AnonymousChatRoomIdentityNotifier.new),
        ],
      );
      subscription = container.listen(messagesProvider('room-1'), (_, _) {});
      await container.read(messagesProvider('room-1').future);
    });

    tearDown(() async {
      subscription.close();
      container.dispose();
      await database.close();
    });

    test('empty sends are ignored before any sending work starts', () async {
      final notifier = container.read(messagesProvider('room-1').notifier);

      await notifier.sendMessage('  ', const []);

      expect(container.read(messagesProvider('room-1')).value, isEmpty);
    });

    test('empty search without filters returns immediately', () async {
      final notifier = container.read(messagesProvider('room-1').notifier);

      final results = await notifier.getSearchResults('   ');

      expect(results, isEmpty);
    });

    test('blank shared search clears the visible result set', () async {
      final notifier = container.read(messagesProvider('room-1').notifier);

      await notifier.searchMessages('   ');

      expect(container.read(messagesProvider('room-1')).value, isEmpty);
    });
    test(
      'emits a stored realtime message when global sync won the race',
      () async {
        final remote = message('room-1');
        final stored = LocalChatMessage.fromRemoteMessage(
          remote,
          MessageStatus.sent,
        );
        await database.saveMessageWithSender(stored);

        final notifier = container.read(messagesProvider('room-1').notifier);
        await notifier.receiveMessage(remote);
        // State emission is coalesced to a microtask; let it land.
        await pumpEventQueue();

        expect(
          container
              .read(messagesProvider('room-1'))
              .value!
              .map((item) => item.id),
          contains(remote.id),
        );
      },
    );
    test(
      'deleting a message keeps the tombstone mark and drops the body',
      () async {
        final notifier = container.read(messagesProvider('room-1').notifier);
        await notifier.receiveMessage(message('room-1'));
        await pumpEventQueue();

        await notifier.receiveMessageDeletion('message-1');
        await pumpEventQueue();

        final stored = container
            .read(messagesProvider('room-1'))
            .value!
            .singleWhere((item) => item.id == 'message-1');
        // The mark is what the timeline renders from; the deleted body must not
        // survive locally as a placeholder string.
        expect(stored.deletedAt, isNotNull);
        expect(stored.isDeleted, isTrue);
        expect(stored.content, isNull);

        final persisted = await database.getMessageById('message-1');
        expect(persisted!.deletedAt, isNotNull);
        expect(persisted.isDeleted, isTrue);
        expect(persisted.content, isNull);
      },
    );
    test(
      'renders newest messages before background older-history prefetch completes',
      () async {
        final now = DateTime.utc(2026, 1, 1, 12);
        final newest = List.generate(
          20,
          (index) =>
              messageJson('new-$index', now.subtract(Duration(minutes: index))),
        );
        final older = List.generate(
          40,
          (index) => messageJson(
            'old-$index',
            now.subtract(Duration(minutes: 20 + index)),
          ),
        );
        final adapter = _BatchedMessagesResponseAdapter(
          newestMessages: newest,
          olderMessages: older,
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        final notifier = container.read(messagesProvider('room-1').notifier);
        final load = notifier.loadInitial(forceRemoteRefresh: true);

        await adapter.olderRequestStarted.future;
        await load;
        expect(
          container
              .read(messagesProvider('room-1'))
              .value!
              .map((item) => item.id),
          orderedEquals(List.generate(20, (index) => 'new-$index')),
        );

        adapter.olderResponse.complete(
          ResponseBody.fromString(
            jsonEncode(older),
            200,
            headers: {
              Headers.contentTypeHeader: ['application/json'],
              'x-total': ['60'],
            },
          ),
        );
        for (var i = 0; i < 5; i++) {
          await pumpEventQueue();
        }

        expect(container.read(messagesProvider('room-1')).value, hasLength(60));
      },
    );

    test('global syncing flag clears when the room notifier is disposed '
        'mid-load (slow network, user leaves the room)', () async {
      // Hold the room's message fetch in flight so the load outlives the
      // room-scoped notifier.
      final blocking = _BlockingResponseAdapter();
      container.read(apiClientProvider).httpClientAdapter = blocking;

      final notifier = container.read(messagesProvider('room-1').notifier);
      final load = notifier.loadInitial(forceRemoteRefresh: true);

      await pumpEventQueue();
      expect(container.read(chatSyncingProvider), isTrue);

      // Drop the last listener while the request is still pending, which
      // disposes the room-scoped notifier.
      subscription.close();
      await pumpEventQueue();

      // The slow request eventually resolves, but the notifier is already
      // disposed: the global syncing flag must still be cleared.
      blocking.completer.complete(
        ResponseBody.fromString(
          '[]',
          200,
          headers: {
            Headers.contentTypeHeader: ['application/json'],
          },
        ),
      );
      await load;
      await pumpEventQueue();

      expect(container.read(chatSyncingProvider), isFalse);
    });

    test('upload progress mutates an unmodifiable-meta placeholder without '
        'throwing', () async {
      final notifier = container.read(messagesProvider('room-1').notifier);

      // The SDK freezed getter exposes `meta` through an
      // EqualUnmodifiableMapView, so a placeholder parsed from the server
      // (as in MessageSender._sendWithAttachmentPlaceholder) carries an
      // unmodifiable meta map. In-place progress writes used to throw
      // "Unsupported operation: Cannot modify unmodifiable map".
      final placeholderJson = {
        'id': 'placeholder-1',
        'type': 'placeholder',
        'content': null,
        'meta': {'placeholder_kind': 'uploading'},
        'created_at': DateTime.utc(2026).toIso8601String(),
        'updated_at': DateTime.utc(2026).toIso8601String(),
        'sender_id': 'member-room-1',
        'sender': member('room-1').toJson(),
        'chat_room_id': 'room-1',
      };
      final placeholderMessage = SnChatMessage.fromJson(placeholderJson);
      expect(
        () => placeholderMessage.meta['placeholder_kind'] = 'boom',
        throwsUnsupportedError,
      );

      // Same path MessageSender takes: parse into a pending LocalChatMessage.
      final placeholder = LocalChatMessage.fromRemoteMessage(
        placeholderMessage,
        MessageStatus.pending,
      );
      await notifier.receiveMessage(
        placeholderMessage,
        applySideEffects: false,
      );
      // State emission is coalesced to a microtask; let it land.
      await pumpEventQueue();
      expect(
        container
            .read(messagesProvider('room-1'))
            .value!
            .map((item) => item.id),
        contains('placeholder-1'),
      );

      // Own upload progress (sender path)
      notifier.updatePendingMessageProgress('placeholder-1', 0.42);
      // Remote upload progress via typing events (receiver path)
      notifier.updatePlaceholderProgressBySender('member-room-1', 0.66);

      final visible = container
          .read(messagesProvider('room-1'))
          .value!
          .firstWhere((item) => item.id == 'placeholder-1');
      expect(visible.meta['placeholder_progress'], 0.66);
      expect(
        () => placeholder.meta['placeholder_kind'] = 'boom',
        throwsUnsupportedError,
      );
    });

    test(
      'refetches the room member list and repairs a bare sender account',
      () async {
        // A message whose persisted sender member carries an empty account
        // (the "lost chat member account" symptom): the UI would render a raw
        // id or hide the sender entirely.
        final bareAccount = SnAccount(
          id: 'account-1',
          name: '',
          nick: '',
          language: 'en',
          isSuperuser: false,
          automatedId: null,
          profile: SnAccountProfile(
            id: 'profile-1',
            experience: 0,
            level: 1,
            levelingProgress: 0,
            picture: null,
            background: null,
            verification: null,
            createdAt: DateTime.utc(2026),
            updatedAt: DateTime.utc(2026),
            deletedAt: null,
          ),
          perkSubscription: null,
          activatedAt: null,
          createdAt: DateTime.utc(2026),
          updatedAt: DateTime.utc(2026),
          deletedAt: null,
        );
        final bareSender = member('room-1').copyWith(account: bareAccount);
        final withBareSender = message('room-1').copyWith(sender: bareSender);
        await database.saveMessageWithSender(
          LocalChatMessage.fromRemoteMessage(
            withBareSender,
            MessageStatus.sent,
          ),
        );

        final adapter = _MembersRepairAdapter(
          members: [member('room-1').toJson()],
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        final notifier = container.read(messagesProvider('room-1').notifier);
        await notifier.loadInitial(forceRemoteRefresh: true);
        // The repair runs after the load flag clears; let the async repair
        // complete.
        for (var i = 0; i < 10; i++) {
          await pumpEventQueue();
        }

        final visible = container
            .read(messagesProvider('room-1'))
            .value!
            .firstWhere((item) => item.id == 'message-1');
        expect(visible.sender, isNotNull);
        expect(visible.sender!.account.name, 'test-user');
        expect(visible.sender!.account.nick, 'Test User');
      },
    );

    test(
      'referencedChatMessageCache repairs bare sender on resolve and re-normalizes on timeline repair',
      () async {
        final bareAccount = SnAccount(
          id: 'account-1',
          name: '',
          nick: '',
          language: 'en',
          isSuperuser: false,
          automatedId: null,
          profile: SnAccountProfile(
            id: 'profile-1',
            experience: 0,
            level: 1,
            levelingProgress: 0,
            picture: null,
            background: null,
            verification: null,
            createdAt: DateTime.utc(2026),
            updatedAt: DateTime.utc(2026),
            deletedAt: null,
          ),
          perkSubscription: null,
          activatedAt: null,
          createdAt: DateTime.utc(2026),
          updatedAt: DateTime.utc(2026),
          deletedAt: null,
        );
        final bareSender = member('room-1').copyWith(account: bareAccount);
        final withBareSender = LocalChatMessage.fromRemoteMessage(
          message('room-1').copyWith(sender: bareSender),
          MessageStatus.sent,
        );
        await database.saveMessageWithSender(withBareSender);

        final adapter = _MembersRepairAdapter(
          members: [member('room-1').toJson()],
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        // Ensure messagesProvider('room-1') is initialized.
        await container.read(messagesProvider('room-1').future);

        // Resolving the referenced message repairs its bare sender instead of
        // returning a fallback UUID nick.
        await container
            .read(referencedChatMessageCacheProvider('room-1').notifier)
            .resolve('message-1');

        final cached = container
            .read(referencedChatMessageCacheProvider('room-1'))['message-1']
            ?.value;
        expect(cached, isNotNull);
        expect(cached!.sender, isNotNull);
        expect(cached.sender!.account.nick, 'Test User');
      },
    );

    test('burst of concurrent ws arrivals keeps every message', () async {
      final notifier = container.read(messagesProvider('room-1').notifier);
      final now = DateTime.utc(2026, 1, 1, 12);

      // 30 messages, all fired concurrently without awaiting, exactly like
      // _handleWebSocketPacket does for a ws burst.
      final futures = <Future<void>>[];
      for (var i = 0; i < 30; i++) {
        final sender = member('room-1').copyWith(
          id: 'member-$i',
          accountId: 'account-$i',
          account: member('room-1').account.copyWith(id: 'account-$i'),
        );
        final msg = message('room-1').copyWith(
          id: 'm-$i',
          content: 'content-$i',
          senderId: sender.id,
          sender: sender,
          createdAt: now.subtract(Duration(seconds: i)),
          updatedAt: now.subtract(Duration(seconds: i)),
        );
        futures.add(notifier.receiveMessage(msg));
      }
      await Future.wait(futures);
      await pumpEventQueue();

      final ids = container
          .read(messagesProvider('room-1'))
          .value!
          .map((m) => m.id)
          .toSet();
      final expected = {for (var i = 0; i < 30; i++) 'm-$i'};
      expect(ids, expected, reason: 'missing: ${expected.difference(ids)}');
    });

    test(
      'burst state emission is coalesced instead of one emit per message',
      () async {
        final notifier = container.read(messagesProvider('room-1').notifier);
        final now = DateTime.utc(2026, 1, 1, 12);

        var emissionCount = 0;
        final countSub = container.listen(
          messagesProvider('room-1'),
          (_, _) => emissionCount++,
          fireImmediately: false,
        );

        final futures = <Future<void>>[];
        for (var i = 0; i < 50; i++) {
          final sender = member('room-1').copyWith(
            id: 'member-$i',
            accountId: 'account-$i',
            account: member('room-1').account.copyWith(id: 'account-$i'),
          );
          final msg = message('room-1').copyWith(
            id: 'm-$i',
            content: 'content-$i',
            senderId: sender.id,
            sender: sender,
            createdAt: now.subtract(Duration(seconds: i)),
            updatedAt: now.subtract(Duration(seconds: i)),
          );
          futures.add(notifier.receiveMessage(msg));
        }
        await Future.wait(futures);
        // Flush the coalesced emissions; each drain collapses the batch.
        for (var i = 0; i < 20; i++) {
          await pumpEventQueue();
        }

        expect(container.read(messagesProvider('room-1')).value, hasLength(50));
        // 50 messages must not cause 50 full-list emissions; the coalescer
        // collapses each microtask batch into a single state write.
        expect(
          emissionCount,
          lessThan(20),
          reason: 'expected coalesced emissions, got $emissionCount',
        );
        countSub.close();
      },
    );

    test('burst where the global handler pre-persisted every message still '
        'emits them all', () async {
      final notifier = container.read(messagesProvider('room-1').notifier);
      final now = DateTime.utc(2026, 1, 1, 12);

      // Simulate ChatGlobalSyncNotifier having persisted every packet
      // before the room handler reads it (the "existing row" branch).
      for (var i = 0; i < 30; i++) {
        final sender = member('room-1').copyWith(
          id: 'member-$i',
          accountId: 'account-$i',
          account: member('room-1').account.copyWith(id: 'account-$i'),
        );
        final msg = message('room-1').copyWith(
          id: 'm-$i',
          content: 'content-$i',
          senderId: sender.id,
          sender: sender,
          createdAt: now.subtract(Duration(seconds: i)),
          updatedAt: now.subtract(Duration(seconds: i)),
        );
        await database.saveMessageWithSender(
          LocalChatMessage.fromRemoteMessage(msg, MessageStatus.sent),
        );
      }

      final futures = <Future<void>>[];
      for (var i = 0; i < 30; i++) {
        final sender = member('room-1').copyWith(
          id: 'member-$i',
          accountId: 'account-$i',
          account: member('room-1').account.copyWith(id: 'account-$i'),
        );
        final msg = message('room-1').copyWith(
          id: 'm-$i',
          content: 'content-$i',
          senderId: sender.id,
          sender: sender,
          createdAt: now.subtract(Duration(seconds: i)),
          updatedAt: now.subtract(Duration(seconds: i)),
        );
        futures.add(notifier.receiveMessage(msg));
      }
      await Future.wait(futures);
      await pumpEventQueue();

      final ids = container
          .read(messagesProvider('room-1'))
          .value!
          .map((m) => m.id)
          .toSet();
      final expected = {for (var i = 0; i < 30; i++) 'm-$i'};
      expect(ids, expected, reason: 'missing: ${expected.difference(ids)}');
    });

    test('realtime message arriving during loadInitial is not clobbered by the '
        'stale reload snapshot', () async {
      final now = DateTime.utc(2026, 1, 1, 12);

      // Initial load resolves empty; then a slow reload is started while a
      // ws message arrives in between.
      final notifier = container.read(messagesProvider('room-1').notifier);
      await notifier.loadInitial(forceRemoteRefresh: false);

      final blocking = _BlockingResponseAdapter();
      container.read(apiClientProvider).httpClientAdapter = blocking;
      final load = notifier.loadInitial(forceRemoteRefresh: true);
      await pumpEventQueue();

      final sender = member('room-1');
      final live = message('room-1').copyWith(
        id: 'live-1',
        content: 'live',
        senderId: sender.id,
        sender: sender,
        createdAt: now,
        updatedAt: now,
      );
      await notifier.receiveMessage(live);
      // State emission is coalesced to a microtask; let it land.
      await pumpEventQueue();
      expect(
        container
            .read(messagesProvider('room-1'))
            .value!
            .map((item) => item.id),
        contains('live-1'),
      );

      // The in-flight reload completes with an empty page (stale snapshot).
      blocking.completer.complete(
        ResponseBody.fromString(
          '[]',
          200,
          headers: {
            Headers.contentTypeHeader: ['application/json'],
          },
        ),
      );
      await load;
      await pumpEventQueue();

      expect(
        container
            .read(messagesProvider('room-1'))
            .value!
            .map((item) => item.id),
        contains('live-1'),
        reason: 'realtime message must survive the reload snapshot',
      );
    });

    test(
      'a reload keeps the loaded timeline and merges the newest page in',
      () async {
        final now = DateTime.utc(2026, 1, 1, 12);
        await _seedLocalHistory(database, 300, newest: now);

        final notifier = container.read(messagesProvider('room-1').notifier);
        // Load the newest page, then page back through the local history the
        // way a user scrolling up does, so the reload below has a loaded
        // window to preserve.
        await notifier.loadInitial(forceRemoteRefresh: false);
        for (var i = 0; i < 15; i++) {
          await notifier.loadMore();
        }
        await pumpEventQueue();
        expect(
          container.read(messagesProvider('room-1')).value,
          hasLength(300),
        );

        final adapter = _CountingMessagesAdapter(
          newestMessages: List.generate(
            20,
            (index) => messageJson(
              'new-$index',
              now.subtract(Duration(minutes: index)),
            ),
          ),
          totalCount: 5000,
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        await notifier.loadInitial(forceRemoteRefresh: true);
        for (var i = 0; i < 10; i++) {
          await pumpEventQueue();
        }

        final ids = container
            .read(messagesProvider('room-1'))
            .value!
            .map((item) => item.id)
            .toSet();
        expect(
          adapter.pageZeroFetches,
          1,
          reason: 'the reload must not drop history and fetch page zero twice',
        );
        expect(
          ids,
          contains('local-299'),
          reason: 'the loaded window survives the reload',
        );
        expect(ids, contains('new-0'), reason: 'the newest page is merged in');
        expect(ids, hasLength(300));
        expect(await database.getTotalMessagesForRoom('room-1'), 300);
      },
    );

    test(
      'jumpToMessage loads the target and keeps the loaded window',
      () async {
        final now = DateTime.utc(2026, 1, 1, 12);
        await _seedLocalHistory(database, 60, newest: now);
        final adapter = _JumpTargetAdapter(
          target: messageJson(
            'old-target',
            now.subtract(const Duration(days: 30)),
          ),
          newestMessages: List.generate(
            20,
            (index) => messageJson(
              'new-$index',
              now.subtract(Duration(minutes: index)),
            ),
          ),
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        final notifier = container.read(messagesProvider('room-1').notifier);
        await notifier.loadInitial(forceRemoteRefresh: false);

        expect(await notifier.jumpToMessage('old-target'), isTrue);
        expect(
          adapter.targetFetches,
          1,
          reason: 'the unloaded target is fetched from the server',
        );
        final ids = container
            .read(messagesProvider('room-1'))
            .value!
            .map((item) => item.id)
            .toList();
        expect(ids, contains('old-target'));
        expect(
          ids,
          contains('new-0'),
          reason: 'the jump must not drop the loaded window',
        );
      },
    );

    test('an in-thread reply never shifts the loadMore offset', () async {
      final now = DateTime.utc(2026, 1, 1, 12);
      await _seedLocalHistory(database, 20, newest: now);

      final adapter = _OffsetRecordingAdapter(
        newestMessages: List.generate(
          20,
          (index) =>
              messageJson('new-$index', now.subtract(Duration(minutes: index))),
        ),
        totalCount: 500,
      );
      container.read(apiClientProvider).httpClientAdapter = adapter;

      final notifier = container.read(messagesProvider('room-1').notifier);
      await notifier.loadInitial(forceRemoteRefresh: false);
      // Drain the unawaited background prefetch, which pages from offset 20.
      for (var i = 0; i < 10; i++) {
        await pumpEventQueue();
      }
      adapter.requestedOffsets.clear();

      final reply = SnChatMessage.fromJson({
        ...messageJson('reply-1', now),
        'thread_id': 'thread-1',
      });
      await database.saveMessageWithSender(
        LocalChatMessage.fromRemoteMessage(reply, MessageStatus.sent),
      );
      await notifier.receiveMessageUpdate(reply);
      await pumpEventQueue();

      expect(
        container.read(messagesProvider('room-1')).value!.map((m) => m.id),
        isNot(contains('reply-1')),
        reason: 'in-thread replies must not enter the main timeline',
      );

      await notifier.loadMore();
      await pumpEventQueue();

      // The next page starts after the twenty top-level rows in memory; a
      // reply counted as a row would push the offset to 21 and skip a message.
      expect(adapter.requestedOffsets, contains(20));
      expect(adapter.requestedOffsets, isNot(contains(21)));
    });

    test('jumpToMessage marks an unbridged remote target as a gap', () async {
      final now = DateTime.utc(2026, 1, 1, 12);
      await _seedLocalHistory(database, 60, newest: now);
      final adapter = _JumpTargetAdapter(
        target: messageJson(
          'old-target',
          now.subtract(const Duration(days: 30)),
        ),
        newestMessages: List.generate(
          20,
          (index) =>
              messageJson('new-$index', now.subtract(Duration(minutes: index))),
        ),
      );
      container.read(apiClientProvider).httpClientAdapter = adapter;

      final notifier = container.read(messagesProvider('room-1').notifier);
      await notifier.loadInitial(forceRemoteRefresh: false);

      expect(await notifier.jumpToMessage('old-target'), isTrue);

      // Even before intermediate server pages are cached, the discontiguous
      // jump target must report a gap after the oldest contiguous message.
      expect(await notifier.hasMessagesBetween('new-19', 'old-target'), isTrue);
    });

    test(
      'jumpToMessage uses /messages/range in one request and loadMoreBeforeOldest uses cursor',
      () async {
        final now = DateTime.utc(2026, 1, 1, 12);
        await _seedLocalHistory(database, 20, newest: now);

        // Distant history: 40 old messages (old-0 newest .. old-39 oldest) far
        // behind the newest 20 messages.
        final distantHistory = List.generate(
          40,
          (index) => messageJson(
            'old-$index',
            now.subtract(Duration(days: 30, minutes: index)),
          ),
        );
        final adapter = _RangeApiAdapter(
          newestMessages: List.generate(
            20,
            (index) => messageJson(
              'new-$index',
              now.subtract(Duration(minutes: index)),
            ),
          ),
          distantHistory: distantHistory,
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        final notifier = container.read(messagesProvider('room-1').notifier);
        await notifier.loadInitial(forceRemoteRefresh: false);
        adapter.offsetRequests = 0;

        // Jump to old-15: should issue a single /messages/range?around=old-15
        // request and zero offset-based requests.
        expect(await notifier.jumpToMessage('old-15'), isTrue);
        expect(adapter.rangeRequests, hasLength(1));
        expect(adapter.rangeRequests.single['around'], 'old-15');
        expect(adapter.offsetRequests, 0);

        final afterJump = container.read(messagesProvider('room-1')).value!;
        final afterJumpIds = afterJump.map((m) => m.id).toList();
        expect(afterJumpIds, contains('new-0'));
        expect(afterJumpIds, contains('new-19'));
        expect(afterJumpIds, contains('old-15'));
        expect(afterJumpIds, contains('old-10'));
        expect(afterJumpIds, contains('old-20'));

        // The jumped chunk is discontiguous from new-19, so a gap is reported.
        expect(await notifier.hasMessagesBetween('new-19', 'old-10'), isTrue);

        // Scroll older from the oldest loaded message (old-20): must use
        // cursor pagination (?before=old-20) and NOT offset pagination.
        await notifier.loadMoreBeforeOldest();
        expect(adapter.offsetRequests, 0);
        expect(adapter.rangeRequests, hasLength(2));
        expect(adapter.rangeRequests.last['before'], 'old-20');
        expect(adapter.rangeRequests.last['direction'], 'older');

        final afterScroll = container.read(messagesProvider('room-1')).value!;
        final afterScrollIds = afterScroll.map((m) => m.id).toList();
        expect(afterScrollIds, contains('old-21'));
        expect(afterScrollIds, contains('old-25'));
        // Timeline remains strictly descending by createdAt.
        for (var i = 0; i < afterScroll.length - 1; i++) {
          expect(
            afterScroll[i].createdAt.isBefore(afterScroll[i + 1].createdAt),
            isFalse,
            reason: 'timeline must stay ordered newest-first',
          );
        }
      },
    );

    test(
      'loadMessagesBetween expands a discontiguous gap from older side and closes it via /messages/range',
      () async {
        final now = DateTime.utc(2026, 1, 1, 12);
        await _seedLocalHistory(database, 20, newest: now);

        final distantHistory = List.generate(
          25,
          (index) => messageJson(
            'old-$index',
            now.subtract(Duration(days: 30, minutes: index)),
          ),
        );
        final adapter = _RangeApiAdapter(
          newestMessages: List.generate(
            20,
            (index) => messageJson(
              'new-$index',
              now.subtract(Duration(minutes: index)),
            ),
          ),
          distantHistory: distantHistory,
          gapPageSize: 5,
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        final notifier = container.read(messagesProvider('room-1').notifier);
        await notifier.loadInitial(forceRemoteRefresh: false);
        expect(await notifier.jumpToMessage('old-15'), isTrue);

        // Initial gap is between new-19 and old-10 (old-0..old-9 remain in gap).
        var gap = const MessageLoadGap(
          newerMessageId: 'new-19',
          olderMessageId: 'old-10',
        );

        // First expand from older side loads old-5..old-9 and shrinks gap.
        final nextGap = await notifier.loadMessagesBetween(
          gap,
          fromOlderSide: true,
        );
        expect(nextGap, isNotNull);
        expect(nextGap!.newerMessageId, 'new-19');
        expect(nextGap.olderMessageId, 'old-5');
        expect(
          container.read(messagesProvider('room-1')).value!.map((m) => m.id),
          containsAll(['old-5', 'old-9']),
        );

        // Second expand from older side loads old-0..old-4 and closes the gap.
        final closedGap = await notifier.loadMessagesBetween(
          nextGap,
          fromOlderSide: true,
        );
        expect(closedGap, isNull);
        expect(
          container.read(messagesProvider('room-1')).value!.map((m) => m.id),
          containsAll(['old-0', 'old-4']),
        );
      },
    );

    test(
      'editing a message updates it in place without leaving a pending bubble',
      () async {
        final original = message(
          'room-1',
        ).copyWith(id: 'message-1', content: 'old text');
        await database.saveMessageWithSender(
          LocalChatMessage.fromRemoteMessage(original, MessageStatus.sent),
        );

        final completer = Completer<ResponseBody>();
        final adapter = _EditMessageAdapter(
          onPatch: (options) => completer.future,
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        await container
            .read(messagesProvider('room-1').notifier)
            .loadInitial(forceRemoteRefresh: false);

        final sawPendingBubble = <LocalChatMessage>[];
        final sub = container.listen(messagesProvider('room-1'), (_, next) {
          final items = next.value ?? const <LocalChatMessage>[];
          sawPendingBubble.addAll(
            items.where(
              (item) =>
                  item.status == MessageStatus.pending ||
                  item.id.startsWith('pending_'),
            ),
          );
        });

        final editFuture = container
            .read(chatOutboxProvider.notifier)
            .enqueueText(
              roomId: 'room-1',
              content: 'new text',
              attachments: const [],
              sender: member('room-1'),
              encryptionMode: 0,
              editingTo: original,
            );

        await pumpEventQueue();

        // While the edit request is in flight, no pending bubble should be
        // inserted into the timeline, pending cache, or local database.
        expect(sawPendingBubble, isEmpty);
        expect(
          container.read(chatPendingMessageCacheProvider).forRoom('room-1'),
          isEmpty,
        );
        final dbMessagesWhileInFlight = await database.getMessagesForRoom(
          'room-1',
        );
        expect(dbMessagesWhileInFlight.map((m) => m.id), equals(['message-1']));

        final editEventJson = {
          ...original.toJson(),
          'id': 'edit-event-1',
          'type': 'messages.update',
          'content': 'new text',
          'created_at': DateTime.utc(2026, 1, 1, 12, 5).toIso8601String(),
          'updated_at': DateTime.utc(2026, 1, 1, 12, 5).toIso8601String(),
          'meta': {'message_id': 'message-1', 'previous_content': 'old text'},
        };
        completer.complete(
          ResponseBody.fromBytes(
            Uint8List.fromList(utf8.encode(jsonEncode(editEventJson))),
            200,
            headers: {
              Headers.contentTypeHeader: [Headers.jsonContentType],
            },
          ),
        );

        final result = await editFuture;
        await pumpEventQueue();
        sub.close();

        expect(result.success, isTrue);
        expect(sawPendingBubble, isEmpty);

        final visible = container.read(messagesProvider('room-1')).value!;
        expect(
          visible.where((item) => item.status == MessageStatus.pending),
          isEmpty,
        );
        expect(visible.map((item) => item.id).toList(), equals(['message-1']));
        final edited = visible.firstWhere((item) => item.id == 'message-1');
        expect(edited.content, 'new text');
        expect(edited.editedAt, isNotNull);
        expect(container.read(chatOutboxProvider)['room-1'], isNull);
      },
    );

    test(
      'failed message edit does not leave a failed bubble or stuck outbox entry',
      () async {
        final original = message(
          'room-1',
        ).copyWith(id: 'message-1', content: 'old text');
        await database.saveMessageWithSender(
          LocalChatMessage.fromRemoteMessage(original, MessageStatus.sent),
        );

        final adapter = _EditMessageAdapter(
          onPatch: (options) async => ResponseBody.fromBytes(
            Uint8List.fromList(utf8.encode(jsonEncode({'message': 'boom'}))),
            500,
            headers: {
              Headers.contentTypeHeader: [Headers.jsonContentType],
            },
          ),
        );
        container.read(apiClientProvider).httpClientAdapter = adapter;

        await container
            .read(messagesProvider('room-1').notifier)
            .loadInitial(forceRemoteRefresh: false);

        final result = await container
            .read(chatOutboxProvider.notifier)
            .enqueueText(
              roomId: 'room-1',
              content: 'new text',
              attachments: const [],
              sender: member('room-1'),
              encryptionMode: 0,
              editingTo: original,
            );
        await pumpEventQueue();

        expect(result.success, isFalse);

        final visible = container.read(messagesProvider('room-1')).value!;
        expect(visible.map((item) => item.id), equals(['message-1']));
        expect(visible.single.content, 'old text');
        expect(visible.single.status, MessageStatus.sent);
        expect(container.read(chatOutboxProvider)['room-1'], isNull);
      },
    );
  });
}

class _EditMessageAdapter implements HttpClientAdapter {
  final Future<ResponseBody> Function(RequestOptions options) onPatch;

  _EditMessageAdapter({required this.onPatch});

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.method == 'PATCH' &&
        options.path.contains('/messager/chat/room-1/messages/')) {
      return onPatch(options);
    }
    return ResponseBody.fromBytes(
      Uint8List.fromList(utf8.encode(jsonEncode({'data': const []}))),
      200,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

class _RangeApiAdapter implements HttpClientAdapter {
  final List<Map<String, dynamic>> newestMessages;
  final List<Map<String, dynamic>> distantHistory;
  final int aroundHalfWindow;
  final int gapPageSize;

  final List<Map<String, dynamic>> rangeRequests = [];
  int offsetRequests = 0;

  _RangeApiAdapter({
    required this.newestMessages,
    required this.distantHistory,
    this.aroundHalfWindow = 5,
    this.gapPageSize = 20,
  });

  List<Map<String, dynamic>> get _all => [...newestMessages, ...distantHistory];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.path.endsWith('/members')) {
      return ResponseBody.fromString(
        '[]',
        200,
        headers: {
          Headers.contentTypeHeader: ['application/json'],
          'x-total': ['0'],
        },
      );
    }

    if (options.path.endsWith('/messages/range')) {
      final params = Map<String, dynamic>.from(options.queryParameters);
      rangeRequests.add(params);

      final all = _all;
      final around = params['around']?.toString();
      if (around != null) {
        final idx = all.indexWhere((m) => m['id'] == around);
        if (idx == -1) {
          return ResponseBody.fromString(
            '{"message":"not found"}',
            404,
            headers: {
              Headers.contentTypeHeader: ['application/json'],
            },
          );
        }
        final start = (idx - aroundHalfWindow).clamp(0, all.length);
        final end = (idx + aroundHalfWindow + 1).clamp(0, all.length);
        final slice = all.sublist(start, end);
        return ResponseBody.fromString(
          jsonEncode({
            'messages': slice,
            'has_newer': start > 0,
            'has_older': end < all.length,
          }),
          200,
          headers: {
            Headers.contentTypeHeader: ['application/json'],
          },
        );
      }

      final before = params['before']?.toString();
      final after = params['after']?.toString();
      final direction = params['direction']?.toString() ?? 'older';
      final requestedTake =
          int.tryParse(params['take']?.toString() ?? '') ?? gapPageSize;

      final startBound = before == null
          ? 0
          : all.indexWhere((m) => m['id'] == before) + 1;
      final endBound = after == null
          ? all.length
          : all.indexWhere((m) => m['id'] == after);

      if (startBound < 0 || endBound < 0 || startBound > endBound) {
        return ResponseBody.fromString(
          jsonEncode({'messages': [], 'has_older': false, 'has_newer': false}),
          200,
          headers: {
            Headers.contentTypeHeader: ['application/json'],
          },
        );
      }

      final window = all.sublist(startBound, endBound);
      final take = (before != null && after != null)
          ? gapPageSize.clamp(1, requestedTake)
          : requestedTake;

      if (direction == 'newer') {
        final hasNewer = window.length > take;
        final slice = hasNewer ? window.sublist(window.length - take) : window;
        return ResponseBody.fromString(
          jsonEncode({
            'messages': slice,
            'has_older': false,
            'has_newer': hasNewer,
          }),
          200,
          headers: {
            Headers.contentTypeHeader: ['application/json'],
          },
        );
      } else {
        final hasOlder = window.length > take;
        final slice = hasOlder ? window.sublist(0, take) : window;
        return ResponseBody.fromString(
          jsonEncode({
            'messages': slice,
            'has_older': hasOlder,
            'has_newer': false,
          }),
          200,
          headers: {
            Headers.contentTypeHeader: ['application/json'],
          },
        );
      }
    }

    offsetRequests += 1;
    final offset =
        int.tryParse(options.queryParameters['offset']?.toString() ?? '') ?? 0;
    final take =
        int.tryParse(options.queryParameters['take']?.toString() ?? '') ?? 20;
    final all = _all;
    final slice = offset >= all.length
        ? const <Map<String, dynamic>>[]
        : all.sublist(offset, (offset + take).clamp(0, all.length));
    return ResponseBody.fromString(
      jsonEncode(slice),
      200,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
        'x-total': ['${all.length}'],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}
