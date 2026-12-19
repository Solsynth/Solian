import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:island/chat/utils/chat_room_share_metadata.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class IosShareSuggestionTarget {
  final String roomId;

  const IosShareSuggestionTarget({required this.roomId});
}

class IosShareSuggestionsService {
  IosShareSuggestionsService._();

  static final instance = IosShareSuggestionsService._();
  static const _channel = MethodChannel(
    'dev.solsynth.solian/share_suggestions',
  );

  bool get _isSupported => !kIsWeb && Platform.isIOS;

  @visibleForTesting
  static Map<String, Object?> buildDonationPayload(
    SnChatRoom room, {
    required String? currentUserId,
    required String? currentAccountName,
    required String? currentAccountNick,
    required SnAccount? currentUser,
    required String serverUrl,
  }) {
    final displayName = getChatRoomSuggestionDisplayName(room, currentUserId);
    final roomPictureUrl = getChatRoomPictureUrl(room, serverUrl);
    final avatarFallbackText = getChatRoomSuggestionAvatarText(
      room,
      currentUserId,
    );
    final recipientAccountId = getDirectChatCounterpartAccountId(
      room,
      currentUserId,
    );
    final recipientAccountName = getDirectChatCounterpartAccountName(
      room,
      currentUserId,
    );
    final recipientNick = getDirectChatCounterpartNick(room, currentUserId);
    final recipientFirstName = getDirectChatCounterpartFirstName(
      room,
      currentUserId,
    );
    final recipientPictureUrl = getDirectChatCounterpartPictureUrl(
      room,
      currentUserId,
      serverUrl,
    );
    final senderPictureUrl = getAccountPictureUrl(currentUser, serverUrl);

    return {
      'roomId': room.id,
      'displayName': displayName,
      'isDirect': room.type == 1,
      'roomPictureUrl': roomPictureUrl,
      'avatarFallbackText': avatarFallbackText,
      'recipientAccountId': recipientAccountId,
      'recipientAccountName': recipientAccountName,
      'recipientNick': recipientNick,
      'recipientFirstName': recipientFirstName,
      'recipientPictureUrl': recipientPictureUrl,
      'senderName': currentAccountNick ?? currentAccountName,
      'senderPictureUrl': senderPictureUrl,
    };
  }

  Future<void> donateChatRoom(
    SnChatRoom room, {
    required String? currentUserId,
    required String? currentAccountName,
    required String? currentAccountNick,
    required SnAccount? currentUser,
    required String serverUrl,
  }) async {
    if (!_isSupported) return;

    final payload = buildDonationPayload(
      room,
      currentUserId: currentUserId,
      currentAccountName: currentAccountName,
      currentAccountNick: currentAccountNick,
      currentUser: currentUser,
      serverUrl: serverUrl,
    );

    try {
      await _channel.invokeMethod<void>('donateChatConversation', payload);
    } on PlatformException {
      // Best-effort integration.
    }
  }

  Future<IosShareSuggestionTarget?> consumePendingTarget() async {
    if (!_isSupported) return null;

    try {
      final result = await _channel.invokeMapMethod<String, dynamic>(
        'consumePendingShareTarget',
      );
      final roomId = result?['roomId']?.toString();
      if (roomId == null || roomId.isEmpty) return null;
      return IosShareSuggestionTarget(roomId: roomId);
    } on PlatformException {
      return null;
    }
  }
}
