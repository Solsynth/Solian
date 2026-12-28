import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:developer' as developer;
import 'package:island/data/database_logic.dart' as memory;
import 'package:island/data/drift_store.dart';
import 'package:island/data/legacy_database_cleanup.dart';
import 'package:island/data/message.dart';
import 'package:island/data/snapshot_exporter.dart';
import 'package:island/stickers/models/sticker.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// App database implementation backed by Drift on every supported platform.
///
/// The app continues to use the established [AppDatabase] API while Drift owns
/// durable storage. This deliberately starts from an empty store; legacy data
/// can be removed through the existing Storage Settings reset action and then
/// rebuilt by normal sync.
class AppDatabase {
  // Snapshotting serializes the complete in-memory database, so do it after a
  // burst settles rather than at a fixed cadence while a paginated list is
  // actively loading. Lifecycle operations and durable writes still bypass
  // this delay through [_flushAllPersistence].
  static const _persistenceDebounce = Duration(seconds: 1);
  // Keep only the most recently accessed rooms' messages in RAM instead of
  // mirroring the entire SQLite chat_messages table at startup.
  static const _kMaxCachedMessageRooms = 3;

  AppDatabase.native(
    Future<String?> directoryPath, {
    Future<String?>? legacyDirectoryPath,
  }) : _legacyDirectoryPath = legacyDirectoryPath ?? Future.value(null),
       _store = directoryPath.then(DriftStore.new);

  AppDatabase.web()
    : _legacyDirectoryPath = Future<String?>.value(null),
      _store = Future.value(DriftStore(null));

  final Future<String?> _legacyDirectoryPath;
  final Future<DriftStore> _store;
  final memory.AppDatabase _memory = memory.AppDatabase.web();
  final LinkedHashSet<String> _loadedMessageRooms = LinkedHashSet<String>();
  Future<void>? _restoreOperation;
  Future<void> _persistenceTail = Future.value();
  Timer? _persistenceTimer;
  bool _persistenceNeeded = false;
  int _transactionDepth = 0;

  Future<void> _ensureReady() {
    return _restoreOperation ??= () async {
      final store = await _store;
      final state = await store.readSnapshot();
      if (state != null) _memory.restoreState(state);
      // One-time migration from the old all-in-one JSON snapshot if chat_messages
      // is empty and legacy snapshot still had embedded messages.
      if (state?['messages'] is Map && await store.countMessages() == 0) {
        final legacyMessages = Map<String, dynamic>.from(
          state!['messages'] as Map,
        );
        for (final entry in legacyMessages.entries) {
          final payload = entry.value;
          if (payload is! Map) continue;
          final message = Map<String, dynamic>.from(payload);
          final roomId = message['roomId']?.toString();
          if (roomId == null) continue;
          await store.writeMessagePayload(
            entry.key,
            roomId,
            jsonEncode(message),
          );
        }
        _memory.restoreState({...state, 'messages': const <String, dynamic>{}});
      }
    }();
  }

  Future<void> _ensureRoomMessagesLoaded(String roomId) async {
    await _ensureReady();
    if (_loadedMessageRooms.contains(roomId)) {
      _loadedMessageRooms.remove(roomId);
      _loadedMessageRooms.add(roomId);
      return;
    }
    final payloads = await (await _store).readMessagePayloadsForRoom(roomId);
    if (payloads.isNotEmpty) {
      _memory.restoreMessagePayloads(payloads);
    }
    _loadedMessageRooms.add(roomId);
    while (_loadedMessageRooms.length > _kMaxCachedMessageRooms) {
      final oldestRoomId = _loadedMessageRooms.first;
      _loadedMessageRooms.remove(oldestRoomId);
      _memory.evictRoomMessages(oldestRoomId);
    }
  }

  Future<T> _read<T>(Future<T> Function() action) async {
    await _ensureReady();
    return action();
  }

  Future<T> _write<T>(
    Future<T> Function() action, {
    bool durable = false,
  }) async {
    await _ensureReady();
    final result = await action();
    if (_transactionDepth > 0) return result;
    _schedulePersistence();
    if (durable) await _flushAllPersistence();
    return result;
  }

  /// Coalesce bursty edits and message syncs into one snapshot write. The
  /// in-memory state remains immediately visible to callers; [close] and
  /// [reset] flush this queue before releasing the store.
  void _schedulePersistence() {
    _persistenceNeeded = true;
    // This must be a trailing debounce. Leaving the existing timer in place
    // turns a sustained stream of writes (for example, fast chat scrolling)
    // into a full snapshot write every debounce interval.
    _persistenceTimer?.cancel();
    _persistenceTimer = Timer(_persistenceDebounce, () {
      _persistenceTimer = null;
      // Timer callbacks cannot await errors. A later write will enqueue a
      // fresh snapshot, while close still awaits the currently queued write.
      unawaited(_flushPersistence().catchError((_) {}));
    });
  }

  Future<void> _flushPersistence() async {
    _persistenceTimer?.cancel();
    _persistenceTimer = null;
    if (!_persistenceNeeded) return;

    _persistenceNeeded = false;
    final previous = _persistenceTail.catchError((_) {});
    final operation = previous.then((_) async {
      // Queue capture, encoding, and writing together. Capturing before the
      // queue would let a slow older encoder overwrite a newer snapshot.
      // Encoding still runs in a worker isolate on native platforms.
      final payload = await encodeDatabaseSnapshot(_memory);
      await (await _store).writeSnapshotPayload(payload);
    });
    _persistenceTail = operation;
    await operation;
  }

  Future<void> _flushAllPersistence() async {
    await _flushPersistence();
    await _persistenceTail;
  }

  Future<void> close() async {
    await _flushAllPersistence();
    await (await _store).close();
  }

  Future<void> reset() async {
    await _ensureReady();
    await _flushAllPersistence();
    await _memory.reset();
    _loadedMessageRooms.clear();
    await (await _store).clear();

    // Reset is the explicit opt-in cleanup path for the retired database
    // directory. Drift is reopened through a new provider after resetDatabase
    // invalidates this instance.
    await (await _store).close();
    await removeLegacyDatabaseFiles(await _legacyDirectoryPath);
  }

  Future<Map<String, int>> getDatabaseStats() async {
    await _ensureReady();
    final store = await _store;
    final stats = await _memory.getDatabaseStats();
    stats['messages'] = await store.countMessages();
    stats['accounts'] = (await store.readEntities('accounts')).length;
    return stats;
  }

  /// Runs a best-effort atomic mutation of the in-memory cache and persists
  /// the resulting state before returning. Callers must not start unrelated
  /// writes while [action] is awaiting external work.
  Future<T> transaction<T>(Future<T> Function() action) async {
    if (_transactionDepth > 0) return action();

    await _ensureReady();
    final rollbackState = _memory.exportState();
    _transactionDepth += 1;
    try {
      final result = await action();
      _transactionDepth -= 1;
      _schedulePersistence();
      await _flushAllPersistence();
      return result;
    } catch (_) {
      _transactionDepth -= 1;
      _memory.restoreState(rollbackState);
      _schedulePersistence();
      await _flushAllPersistence();
      rethrow;
    }
  }

  Future<int> getLatestMessageTimestamp() async {
    await _ensureReady();
    return (await _store).readLatestMessageTimestamp();
  }

  Future<int> countMessagesNewerThan(String roomId, DateTime createdAt) async {
    await _ensureRoomMessagesLoaded(roomId);
    return _memory.countMessagesNewerThan(roomId, createdAt);
  }

  Future<List<LocalChatMessage>> getMessagesForRoom(
    String roomId, {
    int offset = 0,
    int limit = 20,
  }) async {
    await _ensureRoomMessagesLoaded(roomId);
    return _memory.getMessagesForRoom(roomId, offset: offset, limit: limit);
  }

  Future<LocalChatMessage?> getMessageById(String id) async {
    await _ensureReady();
    final cached = await _memory.getMessageById(id);
    if (cached != null) return cached;
    final payload = await (await _store).readMessagePayloadById(id);
    if (payload == null) return null;
    return _memory.parseMessagePayload(payload);
  }

  Future<Set<String>> getExistingMessageIds(Iterable<String> ids) async {
    await _ensureReady();
    final found = <String>{};
    final missing = <String>[];
    for (final id in ids) {
      if (_memory.hasMessage(id)) {
        found.add(id);
      } else {
        missing.add(id);
      }
    }
    if (missing.isNotEmpty) {
      found.addAll(await (await _store).readExistingMessageIds(missing));
    }
    return found;
  }

  Future<Map<String, LocalChatMessage>> getMessagesByIds(
    Iterable<String> ids,
  ) async {
    await _ensureReady();
    final result = <String, LocalChatMessage>{};
    final missing = <String>[];
    for (final id in ids) {
      final cached = await _memory.getMessageById(id);
      if (cached != null) {
        result[id] = cached;
      } else {
        missing.add(id);
      }
    }
    if (missing.isNotEmpty) {
      final payloads = await (await _store).readMessagePayloadsByIds(missing);
      for (final entry in payloads.entries) {
        final parsed = _memory.parseMessagePayload(entry.value);
        if (parsed != null) {
          result[entry.key] = parsed;
        }
      }
    }
    return result;
  }

  Future<int> saveMessage(LocalChatMessage message) async {
    await _ensureReady();
    final store = await _store;
    final senderId = message.sender?.id;
    final previousMemberPayload = senderId == null
        ? null
        : _memory.getMemberPayload(senderId);

    if (_loadedMessageRooms.contains(message.roomId)) {
      final result = await _memory.saveMessage(message);
      await _writeMessage(message.id);
      if (senderId != null) {
        final nextMemberPayload = _memory.getMemberPayload(senderId);
        if (nextMemberPayload != null &&
            !identical(previousMemberPayload, nextMemberPayload)) {
          await store.writeEntity('chat_members', senderId, nextMemberPayload);
        }
      }
      return result;
    }

    // Room is not loaded into RAM: merge against only this message's existing
    // row in SQLite instead of loading the entire room history and evicting
    // another active room from the LRU cache.
    final existingPayload = await store.readMessagePayloadById(message.id);
    final existing = existingPayload == null
        ? null
        : _memory.parseMessagePayload(existingPayload);
    final toSave = _memory.mergeMessageForSave(message, existing: existing);
    final sender = toSave.sender;
    if (sender != null) {
      _memory.upsertCachedMember(sender);
    }
    final payloadMap = _memory.serializeMessagePayload(toSave);
    await store.writeMessagePayload(
      toSave.id,
      toSave.roomId,
      jsonEncode(payloadMap),
    );
    if (senderId != null) {
      final nextMemberPayload = _memory.getMemberPayload(senderId);
      if (nextMemberPayload != null &&
          !identical(previousMemberPayload, nextMemberPayload)) {
        await store.writeEntity('chat_members', senderId, nextMemberPayload);
      }
    }
    return 1;
  }

  Future<int> updateMessageStatus(String id, MessageStatus status) async {
    await _ensureReady();
    if (!_memory.hasMessage(id)) {
      final payload = await (await _store).readMessagePayloadById(id);
      final roomId = payload?['roomId']?.toString();
      if (roomId == null) return 0;
      await _ensureRoomMessagesLoaded(roomId);
    }
    final result = await _memory.updateMessageStatus(id, status);
    if (result > 0) await _writeMessage(id);
    return result;
  }

  Future<int> deleteMessage(String id) async {
    await _ensureReady();
    final memResult = await _memory.deleteMessage(id);
    final store = await _store;
    final existedInStore =
        memResult > 0 || (await store.readMessagePayloadById(id)) != null;
    if (existedInStore) {
      await store.deleteMessage(id);
      return 1;
    }
    return 0;
  }

  Future<int> deleteMessagesForRoom(String roomId) async {
    await _ensureReady();
    final store = await _store;
    final count = _loadedMessageRooms.contains(roomId)
        ? await _memory.deleteMessagesForRoom(roomId)
        : await store.countMessagesForRoom(roomId);
    _loadedMessageRooms.remove(roomId);
    if (count > 0) await store.deleteMessagesForRoom(roomId);
    return count;
  }

  Future<void> deleteChatRoomLocalData(String roomId) async {
    await transaction(() async {
      await _memory.deleteChatRoomLocalData(roomId);
      _loadedMessageRooms.remove(roomId);
      await (await _store).deleteMessagesForRoom(roomId);
    });
  }

  Future<int> getTotalMessagesForRoom(String roomId) async {
    await _ensureReady();
    if (_loadedMessageRooms.contains(roomId)) {
      return _memory.getTotalMessagesForRoom(roomId);
    }
    return (await _store).countMessagesForRoom(roomId);
  }

  Future<Map<String, int>> getChatRoomMessageStats() async {
    await _ensureReady();
    return (await _store).countMessagesByRoom();
  }

  Future<List<LocalChatMessage>> searchMessages(
    String roomId,
    String query, {
    bool? withAttachments,
    Future<SnAccount?> Function(String accountId)? fetchAccount,
  }) async {
    await _ensureRoomMessagesLoaded(roomId);
    return _memory.searchMessages(
      roomId,
      query,
      withAttachments: withAttachments,
      fetchAccount: fetchAccount,
    );
  }

  Future<List<LocalChatMessage>> searchMessagesAcrossRooms(
    String query, {
    bool? withAttachments,
  }) async {
    await _ensureReady();
    final payloads = await (await _store).searchMessagePayloads(query);
    if (payloads.isEmpty) return const [];
    final lower = query.toLowerCase();
    final messages = <LocalChatMessage>[];
    for (final raw in payloads.values) {
      if (raw is! Map) continue;
      final parsed = _memory.parseMessagePayload(
        Map<String, dynamic>.from(raw),
      );
      if (parsed == null) continue;
      if (withAttachments == true && parsed.attachments.isEmpty) continue;
      if (query.isEmpty ||
          (parsed.content ?? '').toLowerCase().contains(lower) ||
          parsed.type.toLowerCase().contains(lower) ||
          jsonEncode(parsed.meta).toLowerCase().contains(lower)) {
        messages.add(parsed);
      }
    }
    messages.sort((a, b) => b.createdAt.compareTo(a.createdAt));
    return messages;
  }

  Future<int> saveMessageWithSender(LocalChatMessage message) =>
      saveMessage(message);

  Future<int> saveMessagesWithSenders(List<LocalChatMessage> messages) async {
    if (messages.isEmpty) return 0;
    await _ensureReady();
    final store = await _store;

    final previousMemberPayloads = <String, Map<String, dynamic>?>{};
    final unloadedIds = <String>[];
    for (final message in messages) {
      final senderId = message.sender?.id;
      if (senderId != null && !previousMemberPayloads.containsKey(senderId)) {
        previousMemberPayloads[senderId] = _memory.getMemberPayload(senderId);
      }
      if (!_loadedMessageRooms.contains(message.roomId)) {
        unloadedIds.add(message.id);
      }
    }

    // For rooms not currently loaded into RAM, batch-fetch only the existing
    // rows for IDs in this batch instead of loading full room histories and
    // thrashing the 3-room LRU cache.
    final existingUnloadedById = unloadedIds.isEmpty
        ? const <String, Map<String, dynamic>>{}
        : await store.readMessagePayloadsByIds(unloadedIds);

    final batchToWrite = <({String id, String roomId, String payload})>[];
    final latestPayloadById = <String, ({String roomId, String payload})>{};

    for (final message in messages) {
      if (_loadedMessageRooms.contains(message.roomId)) {
        await _memory.saveMessage(message);
        final payload = _memory.getMessagePayload(message.id);
        if (payload != null) {
          latestPayloadById[message.id] = (
            roomId: message.roomId,
            payload: jsonEncode(payload),
          );
        }
      } else {
        final existingRaw = existingUnloadedById[message.id];
        final existing = existingRaw == null
            ? null
            : _memory.parseMessagePayload(existingRaw);
        final toSave = _memory.mergeMessageForSave(message, existing: existing);
        final sender = toSave.sender;
        if (sender != null) {
          _memory.upsertCachedMember(sender);
        }
        final payloadMap = _memory.serializeMessagePayload(toSave);
        latestPayloadById[toSave.id] = (
          roomId: toSave.roomId,
          payload: jsonEncode(payloadMap),
        );
      }
    }

    for (final entry in latestPayloadById.entries) {
      batchToWrite.add((
        id: entry.key,
        roomId: entry.value.roomId,
        payload: entry.value.payload,
      ));
    }

    await store.writeMessagePayloadsBatch(batchToWrite);

    if (previousMemberPayloads.isNotEmpty) {
      final changedMembers = <String, Object>{};
      for (final entry in previousMemberPayloads.entries) {
        final nextMemberPayload = _memory.getMemberPayload(entry.key);
        if (nextMemberPayload != null &&
            !identical(entry.value, nextMemberPayload)) {
          changedMembers[entry.key] = nextMemberPayload;
        }
      }
      if (changedMembers.isNotEmpty) {
        await store.writeEntitiesBatch('chat_members', changedMembers);
      }
    }
    return messages.length;
  }

  Future<void> _writeMessage(String id) async {
    final payload = _memory.getMessagePayload(id);
    if (payload == null) return;
    final roomId = payload['roomId']?.toString();
    if (roomId == null) return;
    await (await _store).writeMessagePayload(id, roomId, jsonEncode(payload));
  }

  Future<List<SnChatRoom>> getAllChatRooms() => _read(_memory.getAllChatRooms);
  Future<List<SnChatRoom>> getAllChatRoomsWithDetails() =>
      _read(_memory.getAllChatRoomsWithDetails);
  Future<SnChatRoom?> getChatRoomById(String id) =>
      _read(() => _memory.getChatRoomById(id));
  Future<void> saveChatRooms(List<SnChatRoom> rooms, {bool override = false}) =>
      _write(() => _memory.saveChatRooms(rooms, override: override));
  Future<void> toggleChatRoomPinned(String roomId) =>
      _write(() => _memory.toggleChatRoomPinned(roomId));
  Future<List<SnChatGroup>> getChatGroups(String accountId) =>
      _read(() => _memory.getChatGroups(accountId));
  Future<void> saveChatGroups(String accountId, List<SnChatGroup> groups) =>
      _write(() => _memory.saveChatGroups(accountId, groups));
  Future<void> assignChatRoomToGroup(
    String accountId,
    String roomId, {
    String? groupId,
  }) => _write(
    () => _memory.assignChatRoomToGroup(accountId, roomId, groupId: groupId),
  );
  Future<List<SnChatMember>> getMembersByRoomId(String roomId) =>
      _read(() => _memory.getMembersByRoomId(roomId));
  Future<SnChatMember?> getMemberByRoomAndAccount(
    String roomId,
    String accountId,
  ) => _read(() => _memory.getMemberByRoomAndAccount(roomId, accountId));
  Future<SnChatMember?> getMemberById(String id) =>
      _read(() => _memory.getMemberById(id));
  Future<void> saveMember(SnChatMember member) =>
      _write(() => _memory.saveMember(member));
  Future<void> saveMembers(List<SnChatMember> members) =>
      _write(() => _memory.saveMembers(members));

  /// True when the account carries a server-fabricated profile shell. The
  /// server always assigns a real profile UUID id to a DB-backed account; a
  /// fabricated fallback shell has none. Empty content fields (first/last
  /// name, bio, picture) are legitimate — a real account may simply carry no
  /// profile data — so only the missing id marks a shell.
  static bool _isBareProfile(SnAccount account) {
    return account.profile.id.trim().isEmpty ||
        LocalChatMessage.isFallbackAccount(account);
  }

  Future<void> saveAccount(
    SnAccount account, {
    String source = 'unknown account endpoint',
  }) async {
    await _ensureReady();
    // A server-side fallback can fabricate a profile shell (random id, only
    // account_id set) when the profile row is missing; real accounts always
    // carry a name. Refuse to cache such shells so a transient empty profile
    // never overwrites a good cached copy.
    if (_isBareProfile(account)) {
      final error = StateError(
        'Refusing to cache account ${account.id}: empty profile from $source',
      );
      final stackTrace = StackTrace.current;
      developer.log(
        error.toString(),
        name: 'AppDatabase.accountCache',
        error: error,
        stackTrace: stackTrace,
      );
      Error.throwWithStackTrace(error, stackTrace);
    }
    await (await _store).writeEntity('accounts', account.id, account.toJson());
  }

  Future<SnAccount?> getAccountById(String id) async {
    await _ensureReady();
    final rows = await (await _store).readEntities('accounts');
    for (final row in rows) {
      if (row['id']?.toString() != id) continue;
      final payload = row['payload'];
      if (payload is! Map) return null;
      try {
        final account = SnAccount.fromJson(Map<String, dynamic>.from(payload));
        if (_isBareProfile(account)) return null;
        return account;
      } catch (_) {
        return null;
      }
    }
    return null;
  }

  Future<SnAccount?> getAccountByUsername(String username) async {
    await _ensureReady();
    final rows = await (await _store).readEntities('accounts');
    for (final row in rows) {
      final payload = row['payload'];
      if (payload is! Map) continue;
      final map = Map<String, dynamic>.from(payload);
      if (map['name']?.toString() != username &&
          map['nick']?.toString() != username) {
        continue;
      }
      try {
        final account = SnAccount.fromJson(map);
        if (_isBareProfile(account)) continue;
        return account;
      } catch (_) {
        return null;
      }
    }
    return null;
  }

  Future<List<SnRealm>> getAllRealms() => _read(_memory.getAllRealms);
  Future<SnRealm?> getRealmById(String id) =>
      _read(() => _memory.getRealmById(id));

  Future<List<SnPost>> getAllPostDrafts() => _read(_memory.getAllPostDrafts);
  Future<List<SnPost>> searchPostDrafts(String query) =>
      _read(() => _memory.searchPostDrafts(query));
  Future<void> addPostDraftFromPost(SnPost post) =>
      _write(() => _memory.addPostDraftFromPost(post));
  Future<void> deletePostDraft(String id) =>
      _write(() => _memory.deletePostDraft(id));
  Future<void> clearAllPostDrafts() => _write(_memory.clearAllPostDrafts);
  Future<SnPost?> getPostDraftById(String id) =>
      _read(() => _memory.getPostDraftById(id));

  Future<SnSticker?> getStickerLookup(String identifier) =>
      _read(() => _memory.getStickerLookup(identifier));
  Future<void> setStickerLookup(String identifier, SnSticker sticker) =>
      _write(() => _memory.setStickerLookup(identifier, sticker));
  Future<void> clearStickerLookups() => _write(_memory.clearStickerLookups);

  Future<String?> getSecret(String key) => _read(() => _memory.getSecret(key));
  Future<void> setSecret(String key, String value) =>
      _write(() => _memory.setSecret(key, value), durable: true);
  Future<void> removeSecret(String key) =>
      _write(() => _memory.removeSecret(key), durable: true);
  Future<Map<String, String>> getAllSecrets() => _read(_memory.getAllSecrets);

  Future<List<SnRelationship>> getAllRelationships() =>
      _read(_memory.getAllRelationships);
  Future<SnRelationship?> getRelationshipById(String id) =>
      _read(() => _memory.getRelationshipById(id));
  Future<SnRelationship?> getRelationshipByAccounts(
    String accountId,
    String relatedId,
  ) => _read(() => _memory.getRelationshipByAccounts(accountId, relatedId));
  Future<void> saveRelationships(List<SnRelationship> relationships) =>
      _write(() => _memory.saveRelationships(relationships));
  Future<void> deleteRelationship(String accountId, String relatedId) =>
      _write(() => _memory.deleteRelationship(accountId, relatedId));
  Future<List<String>> getBlockedAccountIds(String accountId) =>
      _read(() => _memory.getBlockedAccountIds(accountId));
  Future<List<String>> getMutedAccountIds(String accountId) =>
      _read(() => _memory.getMutedAccountIds(accountId));
  Future<List<String>> getCloseFriendAccountIds(String accountId) =>
      _read(() => _memory.getCloseFriendAccountIds(accountId));
  Future<Map<String, int>> getRelationshipStats() =>
      _read(_memory.getRelationshipStats);
}
