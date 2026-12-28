import 'dart:async';
import 'package:flutter/foundation.dart';
import 'package:island/chat/data/message_cache.dart';
import 'package:island/chat/data/message_repository.dart';
import 'package:island/chat/e2ee_message_service.dart';
import 'package:island/chat/models/chat_view_state.dart';
import 'package:island/data/message.dart';
import 'package:logging/logging.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Service responsible for message synchronization and pagination.
/// Handles the complex logic of loading, caching, and merging messages.
class MessageSyncService {
  final String _roomId;
  final MessageRepository _repository;
  final MessageCache _cache;
  final PendingMessageCache _pendingCache;
  final E2eeMessageService? _e2eeService;
  final _logger = Logger('MessageSyncService');

  // Pagination state
  int _lastApiOffset = 0;
  int? _totalRemoteCount;
  bool _allRemoteFetched = false;
  DateTime? _oldestContiguousRemoteTimestamp;
  final Set<String> _discontiguousMessageIds = {};

  static const int _kMaxJumpBridgeBatches = 10;

  MessageSyncService(
    this._roomId,
    this._repository,
    this._cache,
    this._pendingCache, {
    E2eeMessageService? e2eeService,
  }) : _e2eeService = e2eeService;

  // ── State Getters ────────────────────────────────────────────────────────

  bool get allRemoteFetched => _allRemoteFetched;
  int? get totalRemoteCount => _totalRemoteCount;
  int get lastApiOffset => _lastApiOffset;
  bool get hasDiscontiguousMessages => _discontiguousMessageIds.isNotEmpty;
  bool isDiscontiguous(String messageId) =>
      _discontiguousMessageIds.contains(messageId);

  /// Marks [message] as fetched out-of-order if it is older than the
  /// contiguously-paged remote frontier.
  void markDiscontiguousIfOlderThanContiguous(LocalChatMessage message) {
    if (_allRemoteFetched) return;
    final frontier = _oldestContiguousRemoteTimestamp;
    if (frontier == null || message.createdAt.isBefore(frontier)) {
      _discontiguousMessageIds.add(message.id);
    }
  }

  // ── Initial Load ─────────────────────────────────────────────────────────

  /// Loads initial messages with smart caching strategy.
  Future<List<LocalChatMessage>> loadInitial({
    required bool forceRemote,
    required MessageFilter filter,
  }) async {
    _logger.info('Loading initial messages (forceRemote: $forceRemote)');

    // Reset pagination state
    _lastApiOffset = 0;
    _allRemoteFetched = false;
    _totalRemoteCount = null;
    _oldestContiguousRemoteTimestamp = null;

    // Try cache first
    final cached = await _loadFromCache(
      offset: 0,
      limit: PaginationConfig.pageSize,
      filter: filter,
    );

    final shouldFetchRemote =
        forceRemote ||
        cached.isEmpty ||
        (cached.length < PaginationConfig.pageSize && !filter.hasSearch);

    if (!shouldFetchRemote) {
      _logger.info('Using cached messages (${cached.length})');
      if (cached.isNotEmpty) {
        _oldestContiguousRemoteTimestamp = cached.last.createdAt;
      }
      return cached;
    }

    try {
      // Fetch from remote
      final remoteMessages = await _fetchAndCacheRemote(
        offset: 0,
        limit: PaginationConfig.pageSize,
      );

      if (kIsWeb) {
        // On web, return remote directly without DB roundtrip
        return _applyFilters(remoteMessages, filter);
      }

      // Re-fetch from cache to get merged result
      final merged = await _loadFromCache(
        offset: 0,
        limit: PaginationConfig.pageSize,
        filter: filter,
      );

      _logger.info(
        'Initial load complete: ${merged.length} messages, hasMore: ${_computeHasMore(merged.length)}',
      );
      return merged;
    } catch (e) {
      _logger.warning('Remote fetch failed, using cache: $e');
      return cached;
    }
  }

  // ── Pagination ───────────────────────────────────────────────────────────

  /// Loads more messages for pagination.
  ///
  /// [fetchLimit] lets the initial background prefetch avoid processing a
  /// larger cache batch before the first older messages are rendered.
  Future<List<LocalChatMessage>> loadMore({
    required int currentCount,
    required int take,
    required MessageFilter filter,
    int? fetchLimit,
  }) async {
    _logger.info('Loading more messages: offset=$currentCount, take=$take');

    // Try local cache first
    final localMessages = await _loadFromCache(
      offset: currentCount,
      limit: take,
      filter: filter,
    );

    // If we have enough local messages and no search filter, return them
    if (localMessages.length >= take || filter.hasSearch) {
      return localMessages;
    }

    // If all remote messages are fetched, return what we have
    if (_allRemoteFetched) {
      return localMessages;
    }

    // Fetch more from remote
    if (currentCount > _lastApiOffset) _lastApiOffset = currentCount;
    final remoteMessages = await _fetchAndCacheRemote(
      offset: _lastApiOffset,
      limit: fetchLimit ?? PaginationConfig.batchSize,
    );

    if (remoteMessages.isEmpty) {
      return localMessages;
    }

    // Re-fetch from cache to get merged result
    return _loadFromCache(offset: currentCount, limit: take, filter: filter);
  }

  /// Loads messages strictly older than [beforeMessageId] using cursor-based
  /// range pagination when supported, falling back to offset pagination on
  /// older servers.
  Future<CursorLoadResult> loadBeforeMessage({
    required String beforeMessageId,
    required int take,
    required MessageFilter filter,
  }) async {
    _logger.info('Loading messages before $beforeMessageId (take=$take)');
    try {
      final range = await _repository.fetchRemoteMessageRange(
        before: beforeMessageId,
        take: take,
        direction: 'older',
      );
      if (range != null) {
        final processed = _mergeAndDedupe(
          await processRemoteMessages(range.messages),
        );
        final extendingDiscontiguous = _discontiguousMessageIds.contains(
          beforeMessageId,
        );
        if (extendingDiscontiguous) {
          for (final msg in processed) {
            _discontiguousMessageIds.add(msg.id);
          }
        } else if (processed.isNotEmpty) {
          final oldest = processed.last.createdAt;
          if (_oldestContiguousRemoteTimestamp == null ||
              oldest.isBefore(_oldestContiguousRemoteTimestamp!)) {
            _oldestContiguousRemoteTimestamp = oldest;
          }
          for (final msg in processed) {
            _discontiguousMessageIds.remove(msg.id);
          }
          if (!range.hasOlder) {
            _allRemoteFetched = true;
            _discontiguousMessageIds.clear();
          }
        } else if (!range.hasOlder && !extendingDiscontiguous) {
          _allRemoteFetched = true;
          _discontiguousMessageIds.clear();
        }
        return CursorLoadResult(
          messages: _applyFilters(processed, filter),
          hasMore: range.hasOlder,
        );
      }
    } catch (e) {
      _logger.warning(
        'Range cursor loadBeforeMessage failed for $beforeMessageId: $e',
      );
      rethrow;
    }

    // Legacy offset fallback for servers without /messages/range.
    final anchor = await _repository.getLocalMessage(beforeMessageId);
    if (anchor == null) {
      return const CursorLoadResult(messages: [], hasMore: false);
    }
    final offset =
        await _repository.countMessagesNewerThan(anchor.createdAt) + 1;
    final page = await loadMore(
      currentCount: offset,
      take: take,
      filter: filter,
    );
    return CursorLoadResult(messages: page, hasMore: !_allRemoteFetched);
  }

  /// Loads one chunk strictly between [olderMessageId] and [newerMessageId]
  /// using the server's range endpoint.
  ///
  /// Returns `null` when the server does not support `/messages/range`,
  /// allowing the caller to fall back to offset-based gap loading.
  Future<BetweenLoadResult?> loadBetweenMessages({
    required String newerMessageId,
    required String olderMessageId,
    required int take,
    required bool fromOlderSide,
  }) async {
    final range = await _repository.fetchRemoteMessageRange(
      before: newerMessageId,
      after: olderMessageId,
      take: take,
      direction: fromOlderSide ? 'newer' : 'older',
    );
    if (range == null) return null;

    final processed = _mergeAndDedupe(
      await processRemoteMessages(range.messages),
    );
    final hasMoreInGap = fromOlderSide ? range.hasNewer : range.hasOlder;

    if (!hasMoreInGap) {
      // Gap is closed: the older section is now contiguous with the newer side.
      _discontiguousMessageIds.clear();
    } else if (fromOlderSide) {
      if (_discontiguousMessageIds.contains(olderMessageId)) {
        for (final msg in processed) {
          _discontiguousMessageIds.add(msg.id);
        }
      }
    } else if (processed.isNotEmpty) {
      final oldest = processed.last.createdAt;
      if (_oldestContiguousRemoteTimestamp == null ||
          oldest.isBefore(_oldestContiguousRemoteTimestamp!)) {
        _oldestContiguousRemoteTimestamp = oldest;
      }
      for (final msg in processed) {
        _discontiguousMessageIds.remove(msg.id);
      }
    }

    return BetweenLoadResult(messages: processed, hasMoreInGap: hasMoreInGap);
  }

  // ── Jump to Message ──────────────────────────────────────────────────────

  /// Loads messages around a specific message for jump-to functionality.
  Future<JumpResult> loadAroundMessage(
    String messageId, {
    required int chunkSize,
  }) async {
    _logger.info('Loading messages around $messageId');

    // Fast local path: if the message is already in the contiguous local cache
    // with surrounding older messages, return the cached window immediately.
    var message = await _repository.getLocalMessage(messageId);
    final wasInLocalDb = message != null;
    if (message != null && !_discontiguousMessageIds.contains(message.id)) {
      final newerCount = await _repository.countMessagesNewerThan(
        message.createdAt,
      );
      final olderCached = await _loadFromCache(
        offset: newerCount + 1,
        limit: chunkSize ~/ 2,
        filter: const MessageFilter(),
      );
      if (_allRemoteFetched || olderCached.length >= chunkSize ~/ 4) {
        final offset = (newerCount - chunkSize ~/ 2)
            .clamp(0, double.infinity)
            .toInt();
        final surroundingMessages = await _loadFromCache(
          offset: offset,
          limit: chunkSize,
          filter: const MessageFilter(),
        );
        final hasTarget = surroundingMessages.any((m) => m.id == messageId);
        final allMessages = hasTarget
            ? surroundingMessages
            : _mergeAndDedupe([message, ...surroundingMessages]);
        final targetIndex = allMessages.indexWhere((m) => m.id == messageId);
        return JumpResult(
          messages: allMessages,
          targetIndex: targetIndex,
          targetMessage: message,
          hasOlder: !_allRemoteFetched,
          hasNewer: offset > 0,
        );
      }
    }

    // Fast single-request remote path via GET /messages/range?around=<id>.
    final half = (chunkSize ~/ 2).clamp(1, 100);
    try {
      final range = await _repository.fetchRemoteMessageRange(
        around: messageId,
        beforeCount: half,
        afterCount: half,
      );
      if (range != null && range.messages.isNotEmpty) {
        final processed = _mergeAndDedupe(
          await processRemoteMessages(range.messages),
        );
        final targetIndex = processed.indexWhere((m) => m.id == messageId);
        if (targetIndex != -1) {
          final targetMessage = processed[targetIndex];
          final frontier = _oldestContiguousRemoteTimestamp;
          final isContiguous =
              _allRemoteFetched ||
              !range.hasNewer ||
              (frontier != null &&
                  !processed.first.createdAt.isBefore(frontier));
          if (isContiguous) {
            for (final msg in processed) {
              _discontiguousMessageIds.remove(msg.id);
            }
            if (frontier == null ||
                processed.last.createdAt.isBefore(frontier)) {
              _oldestContiguousRemoteTimestamp = processed.last.createdAt;
            }
            if (!range.hasOlder) {
              _allRemoteFetched = true;
              _discontiguousMessageIds.clear();
            }
          } else {
            for (final msg in processed) {
              _discontiguousMessageIds.add(msg.id);
            }
          }
          return JumpResult(
            messages: processed,
            targetIndex: targetIndex,
            targetMessage: targetMessage,
            hasOlder: range.hasOlder,
            hasNewer: range.hasNewer,
            isDiscontiguous: !isContiguous,
          );
        }
      }
    } catch (e) {
      _logger.warning(
        'Range loadAroundMessage failed for $messageId, falling back: $e',
      );
    }

    // Legacy fallback for servers that do not support /messages/range.
    int? contiguousNewerBeforeFetch;

    // If not in local DB, fetch from remote
    if (message == null) {
      final remoteMessage = await _repository.fetchRemoteMessage(messageId);
      if (remoteMessage == null) {
        return JumpResult.notFound();
      }

      // Decrypt if needed
      final decrypted = await _decryptIfNeeded(remoteMessage);
      if (decrypted == null) {
        return JumpResult.notFound();
      }

      message = LocalChatMessage.fromRemoteMessage(
        decrypted,
        MessageStatus.sent,
      );
      contiguousNewerBeforeFetch = await _repository.countMessagesNewerThan(
        message.createdAt,
      );
      await _repository.saveMessage(message);
      _discontiguousMessageIds.add(message.id);
    }

    // If the target was fetched out-of-order or sits near/beyond the edge of
    // our contiguously-synced history, page from remote towards the target so
    // it has a real surrounding window (including older messages above it) and
    // an accurate offset for subsequent pagination.
    if (!_allRemoteFetched) {
      final targetMessage = message;
      final newerNow =
          contiguousNewerBeforeFetch ??
          await _repository.countMessagesNewerThan(targetMessage.createdAt);
      final olderCached = await _loadFromCache(
        offset: newerNow + 1,
        limit: chunkSize ~/ 2,
        filter: const MessageFilter(),
      );
      final needsRemoteBridge =
          !wasInLocalDb ||
          _discontiguousMessageIds.contains(targetMessage.id) ||
          olderCached.length < chunkSize ~/ 4;

      if (needsRemoteBridge) {
        if (newerNow > _lastApiOffset) {
          _lastApiOffset = newerNow;
        }
        try {
          var batches = 0;
          while (!_allRemoteFetched && batches < _kMaxJumpBridgeBatches) {
            final batch = await _fetchAndCacheRemote(
              offset: _lastApiOffset,
              limit: PaginationConfig.batchSize,
            );
            batches += 1;
            if (batch.isEmpty) break;

            final oldestInBatch = batch.last.createdAt;
            final reachedTarget =
                batch.any((m) => m.id == targetMessage.id) ||
                oldestInBatch.isBefore(targetMessage.createdAt) ||
                oldestInBatch.isAtSameMomentAs(targetMessage.createdAt);
            if (reachedTarget) {
              _discontiguousMessageIds.remove(targetMessage.id);
              final olderInBatch = batch
                  .where((m) => m.createdAt.isBefore(targetMessage.createdAt))
                  .length;
              if (olderInBatch < chunkSize ~/ 4 && !_allRemoteFetched) {
                await _fetchAndCacheRemote(
                  offset: _lastApiOffset,
                  limit: PaginationConfig.batchSize,
                );
              }
              break;
            }
          }
        } catch (e) {
          _logger.warning('Remote bridge around $messageId stopped early: $e');
        }
      }
    }

    // If the target is still discontiguous from the local cache prefix, do not
    // attach unrelated newer cache rows to the target window (doing so would
    // hide the gap boundary between the newest section and the target).
    if (_discontiguousMessageIds.contains(message.id)) {
      return JumpResult(
        messages: [message],
        targetIndex: 0,
        targetMessage: message,
        isDiscontiguous: true,
      );
    }

    // Calculate offset to center the target message
    final newerCount = await _repository.countMessagesNewerThan(
      message.createdAt,
    );
    final offset = (newerCount - chunkSize ~/ 2)
        .clamp(0, double.infinity)
        .toInt();

    // Load messages around the target
    final surroundingMessages = await _loadFromCache(
      offset: offset,
      limit: chunkSize,
      filter: const MessageFilter(),
    );

    // Ensure target message is included
    final hasTarget = surroundingMessages.any((m) => m.id == messageId);
    final allMessages = hasTarget
        ? surroundingMessages
        : _mergeAndDedupe([message, ...surroundingMessages]);

    // Find the index of the target message in the result
    final targetIndex = allMessages.indexWhere((m) => m.id == messageId);

    return JumpResult(
      messages: allMessages,
      targetIndex: targetIndex,
      targetMessage: message,
    );
  }

  // ── Message Processing ───────────────────────────────────────────────────

  /// Processes incoming remote messages: decrypt, cache, save to DB.
  Future<List<LocalChatMessage>> processRemoteMessages(
    List<SnChatMessage> remoteMessages,
  ) async {
    if (remoteMessages.isEmpty) return const <LocalChatMessage>[];
    final localMessages = <LocalChatMessage>[];
    final toBatchSave = <LocalChatMessage>[];
    final existingById = await _repository.getLocalMessagesByIds(
      remoteMessages.map((remote) => remote.id),
    );

    for (final remote in remoteMessages) {
      // Check for existing
      final existing = existingById[remote.id];
      if (existing != null &&
          existing.content?.isNotEmpty == true &&
          !_needsAttachmentRefresh(existing, remote)) {
        final mergedExisting = _mergeRemoteReactionSnapshots(existing, remote);
        localMessages.add(mergedExisting);
        if (!identical(mergedExisting, existing)) {
          toBatchSave.add(mergedExisting);
        }
        continue;
      }

      // Decrypt if needed
      final decrypted = await _decryptIfNeeded(remote);
      if (decrypted == null) continue;

      // Preserve plaintext for own messages
      final pending = _pendingCache.getByClientId(remote.clientMessageId);
      final withPlaintext = E2eeMessageService.preserveSenderPlaintext(
        decrypted,
        existingDbContent: existing?.content,
        pendingContent: pending?.content,
      );

      var local = LocalChatMessage.fromRemoteMessage(
        withPlaintext,
        MessageStatus.sent,
      );

      // Merge with existing data if available
      if (existing != null) {
        local = _mergeMessageData(local, existing);
      }

      localMessages.add(local);
      toBatchSave.add(local);

      // Prefetch voice media
      if (remote.type == 'voice') {
        final voiceUrl = _resolveVoiceUrl(remote.meta);
        if (voiceUrl != null) {
          unawaited(_repository.prefetchVoiceMedia(voiceUrl));
        }
      }
    }

    // Batch save to database
    if (toBatchSave.isNotEmpty) {
      await _repository.saveMessages(toBatchSave);
    }

    // Remove processed pending messages
    for (final msg in remoteMessages) {
      if (msg.clientMessageId != null) {
        _pendingCache.removeByClientId(msg.clientMessageId);
      }
    }

    return localMessages;
  }

  // ── Private Helpers ──────────────────────────────────────────────────────

  Future<List<LocalChatMessage>> _loadFromCache({
    required int offset,
    required int limit,
    required MessageFilter filter,
  }) async {
    // Get from local DB
    var messages = await _repository.getLocalMessages(
      offset: offset,
      limit: limit,
    );
    if (_discontiguousMessageIds.isNotEmpty) {
      messages = messages
          .where((m) => !_discontiguousMessageIds.contains(m.id))
          .toList();
    }

    if (_e2eeService?.isE2eeRoom == true && messages.isNotEmpty) {
      final updatedCached = <LocalChatMessage>[];
      final decryptedToSave = <LocalChatMessage>[];
      for (final msg in messages) {
        if ((msg.content == null || msg.content!.isEmpty) &&
            msg.meta['e2ee_is_encrypted'] == true &&
            msg.deletedAt == null) {
          final decryptedRemote = await _decryptIfNeeded(msg.toRemoteMessage());
          if (decryptedRemote != null &&
              decryptedRemote.content != null &&
              decryptedRemote.content!.isNotEmpty) {
            final updatedLocal = _mergeMessageData(
              LocalChatMessage.fromRemoteMessage(decryptedRemote, msg.status),
              msg,
            );
            updatedCached.add(updatedLocal);
            decryptedToSave.add(updatedLocal);
            continue;
          }
        }
        updatedCached.add(msg);
      }
      messages = updatedCached;
      if (decryptedToSave.isNotEmpty) {
        await _repository.saveMessages(decryptedToSave);
      }
    }

    _cache.putAll(messages);

    // Merge with pending messages if at the top
    if (offset == 0) {
      final pending = _pendingCache.forRoom(_roomId);
      messages = _mergeAndDedupe([...pending, ...messages]);
    }

    // Apply filters
    return _applyFilters(messages, filter);
  }

  Future<List<LocalChatMessage>> _fetchAndCacheRemote({
    required int offset,
    required int limit,
  }) async {
    final result = await _repository.fetchRemoteMessages(
      offset: offset,
      limit: limit,
      e2eeService: _e2eeService,
    );

    _totalRemoteCount = result.totalCount;
    _allRemoteFetched = !result.hasMore;
    _lastApiOffset = offset + result.messages.length;

    // Process and cache messages
    final processed = await processRemoteMessages(result.messages);
    if (_allRemoteFetched) {
      _discontiguousMessageIds.clear();
    } else if (processed.isNotEmpty) {
      final oldestInBatch = processed.last.createdAt;
      if (_oldestContiguousRemoteTimestamp == null ||
          oldestInBatch.isBefore(_oldestContiguousRemoteTimestamp!)) {
        _oldestContiguousRemoteTimestamp = oldestInBatch;
      }
      for (final msg in processed) {
        _discontiguousMessageIds.remove(msg.id);
      }
    }
    return processed;
  }

  List<LocalChatMessage> _applyFilters(
    List<LocalChatMessage> messages,
    MessageFilter filter,
  ) {
    var result = messages;

    // Apply search filter
    if (filter.searchQuery?.isNotEmpty == true) {
      // Search is handled by repository for local DB
      // This is for in-memory filtering
    }

    // Apply link filter
    if (filter.withLinks == true) {
      result = result.where(_hasLink).toList();
    }

    // Apply attachment filter
    if (filter.withAttachments == true) {
      result = result.where((m) => m.attachments.isNotEmpty).toList();
    }

    return result;
  }

  List<LocalChatMessage> _mergeAndDedupe(List<LocalChatMessage> messages) {
    // Sort by createdAt descending
    messages.sort((a, b) => b.createdAt.compareTo(a.createdAt));

    // Remove duplicates (keep first occurrence)
    final seen = <String>{};
    return messages.where((m) => seen.add(m.id)).toList();
  }

  LocalChatMessage _mergeMessageData(
    LocalChatMessage incoming,
    LocalChatMessage existing,
  ) {
    // Preserve certain fields from existing message
    final mergedData = Map<String, dynamic>.from(incoming.data);
    for (final key in const [
      'sender',
      'reactions_count',
      'reactions_made',
      'is_thread_root',
      'thread_replies_count',
    ]) {
      if (!mergedData.containsKey(key) && existing.data.containsKey(key)) {
        mergedData[key] = existing.data[key];
      }
    }

    final mergedMeta = Map<String, dynamic>.from(existing.meta)
      ..addAll(incoming.meta);
    if (mergedMeta['e2ee_decrypted_content'] == null &&
        existing.meta['e2ee_decrypted_content'] != null) {
      mergedMeta['e2ee_decrypted_content'] =
          existing.meta['e2ee_decrypted_content'];
    }

    // Rebuild with merged data
    return LocalChatMessage(
      id: incoming.id,
      roomId: incoming.roomId,
      senderId: incoming.senderId,
      sender: incoming.sender ?? existing.sender,
      data: mergedData,
      createdAt: incoming.createdAt,
      status: incoming.status,
      clientMessageId: incoming.clientMessageId,
      nonce: incoming.nonce,
      // A deleted message has no body: stop the local row's pre-deletion
      // content from being restored when a sync page returns the tombstone.
      content: incoming.deletedAt != null
          ? incoming.content
          : (incoming.content ?? existing.content),
      isDeleted: incoming.isDeleted ?? existing.isDeleted,
      updatedAt: incoming.updatedAt ?? existing.updatedAt,
      deletedAt: incoming.deletedAt ?? existing.deletedAt,
      type: incoming.type,
      meta: mergedMeta,
      membersMentioned: incoming.membersMentioned,
      editedAt: incoming.editedAt ?? existing.editedAt,
      attachments:
          incoming.attachments.isEmpty && existing.attachments.isNotEmpty
          ? existing.attachments
          : incoming.attachments,
      reactions: incoming.reactions,
      repliedMessageId: incoming.repliedMessageId ?? existing.repliedMessageId,
      threadId: incoming.threadId ?? existing.threadId,
      forwardedMessageId:
          incoming.forwardedMessageId ?? existing.forwardedMessageId,
      localAttachments: incoming.localAttachments ?? existing.localAttachments,
    );
  }

  LocalChatMessage _mergeRemoteReactionSnapshots(
    LocalChatMessage existing,
    SnChatMessage remote,
  ) {
    if (remote.reactionsCount.isEmpty && remote.reactionsMade.isEmpty) {
      return existing;
    }

    final mergedData = Map<String, dynamic>.from(existing.data);
    if (remote.reactionsCount.isNotEmpty) {
      mergedData['reactions_count'] = Map<String, int>.from(
        remote.reactionsCount,
      );
    }
    if (remote.reactionsMade.isNotEmpty) {
      mergedData['reactions_made'] = Map<String, bool>.from(
        remote.reactionsMade,
      );
    }
    return _copyWithData(existing, mergedData);
  }

  LocalChatMessage _copyWithData(
    LocalChatMessage message,
    Map<String, dynamic> data,
  ) {
    return LocalChatMessage(
      id: message.id,
      roomId: message.roomId,
      senderId: message.senderId,
      sender: message.sender,
      data: data,
      createdAt: message.createdAt,
      status: message.status,
      clientMessageId: message.clientMessageId,
      nonce: message.nonce,
      content: message.content,
      isDeleted: message.isDeleted,
      updatedAt: message.updatedAt,
      deletedAt: message.deletedAt,
      type: message.type,
      meta: message.meta,
      membersMentioned: message.membersMentioned,
      editedAt: message.editedAt,
      attachments: message.attachments,
      reactions: message.reactions,
      repliedMessageId: message.repliedMessageId,
      forwardedMessageId: message.forwardedMessageId,
      localAttachments: message.localAttachments,
    );
  }

  Future<SnChatMessage?> _decryptIfNeeded(SnChatMessage message) async {
    final e2ee = _e2eeService;
    if (e2ee == null || !e2ee.isE2eeRoom) return message;
    final isEncrypted =
        message.meta['e2ee_is_encrypted'] == true ||
        (message.meta['e2ee_ciphertext']?.toString().isNotEmpty == true);
    if (!isEncrypted) return message;
    final existing = await _repository.getLocalMessage(message.id);
    final pending = _pendingCache.getByClientId(message.clientMessageId);
    return e2ee.decryptMessageAndApply(
      message,
      existingDbContent: existing?.content,
      pendingContent: pending?.content,
    );
  }

  bool _needsAttachmentRefresh(
    LocalChatMessage existing,
    SnChatMessage remote,
  ) {
    return existing.attachments.isEmpty && remote.attachments.isNotEmpty;
  }

  bool _hasLink(LocalChatMessage message) {
    final content = message.content;
    if (content == null) return false;
    return RegExp(r'https?://[^\s/$.?#].[^\s]*').hasMatch(content);
  }

  String? _resolveVoiceUrl(Map<String, dynamic> meta) {
    final rawUrl = meta['voice_url']?.toString();
    if (rawUrl == null || rawUrl.isEmpty) return null;
    if (rawUrl.startsWith('http')) return rawUrl;
    // Relative URL - would need server URL from ref
    return null;
  }

  bool _computeHasMore(int loadedCount) {
    if (_allRemoteFetched) return false;
    if (_totalRemoteCount != null) {
      return loadedCount < _totalRemoteCount!;
    }
    return true;
  }
}

/// Result of a jump-to-message operation.
class JumpResult {
  final List<LocalChatMessage> messages;
  final int targetIndex;
  final LocalChatMessage? targetMessage;
  final bool found;
  final bool? hasOlder;
  final bool? hasNewer;
  final bool isDiscontiguous;

  const JumpResult({
    required this.messages,
    required this.targetIndex,
    this.targetMessage,
    this.found = true,
    this.hasOlder,
    this.hasNewer,
    this.isDiscontiguous = false,
  });

  factory JumpResult.notFound() =>
      const JumpResult(messages: [], targetIndex: -1, found: false);
}

/// Result of a cursor-based older-message page load.
class CursorLoadResult {
  final List<LocalChatMessage> messages;
  final bool hasMore;

  const CursorLoadResult({required this.messages, required this.hasMore});
}

/// Result of loading a chunk inside a message gap.
class BetweenLoadResult {
  final List<LocalChatMessage> messages;
  final bool hasMoreInGap;

  const BetweenLoadResult({required this.messages, required this.hasMoreInGap});
}
