import 'package:flutter_test/flutter_test.dart';
import 'package:island/chat/utils/chat_room_share_metadata.dart';
import 'package:island/core/services/ios_share_suggestions.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

SnAccount _makeAccount({
  required String id,
  required String name,
  required String nick,
  String firstName = '',
  SnCloudFileReference? picture,
}) {
  final now = DateTime.utc(2026);
  return SnAccount(
    id: id,
    name: name,
    nick: nick,
    language: 'en',
    isSuperuser: false,
    automatedId: null,
    profile: SnAccountProfile(
      id: 'profile-$id',
      firstName: firstName,
      experience: 0,
      level: 1,
      levelingProgress: 0,
      picture: picture,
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

SnChatMember _makeMember(SnAccount account, {String roomId = 'room-1'}) {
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
    nick: account.nick,
    status: null,
    notify: 0,
    joinedAt: now,
    lastReadAt: null,
    breakUntil: null,
    timeoutUntil: null,
    realmNick: null,
    realmBio: null,
    realmLabel: null,
    realmExperience: 0,
    realmLevel: 0,
    realmLevelingProgress: 0,
  );
}

SnChatRoom _makeRoom({
  String id = 'room-1',
  String? name,
  int type = 0,
  SnCloudFileReference? picture,
  List<SnChatMember>? members,
}) {
  final now = DateTime.utc(2026);
  return SnChatRoom(
    id: id,
    name: name,
    description: null,
    type: type,
    picture: picture,
    background: null,
    realmId: null,
    accountId: null,
    realm: null,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    members: members,
  );
}

void main() {
  const serverUrl = 'https://api.solian.app';

  group('chat room share suggestion metadata', () {
    test('group chat includes room picture URL and word avatar fallback', () {
      final room = _makeRoom(
        id: 'group-1',
        name: 'Solar Team',
        type: 0,
        picture: const SnCloudFileReference(
          id: 'pic-group-1',
          name: 'group.png',
          mimeType: 'image/png',
        ),
      );

      final payload = IosShareSuggestionsService.buildDonationPayload(
        room,
        currentUserId: 'me',
        currentAccountName: 'me',
        currentAccountNick: 'Me',
        currentUser: null,
        serverUrl: serverUrl,
      );

      expect(payload['roomId'], 'group-1');
      expect(payload['displayName'], 'Solar Team');
      expect(payload['isDirect'], isFalse);
      expect(payload['roomPictureUrl'], '$serverUrl/drive/files/pic-group-1');
      expect(payload['avatarFallbackText'], 'ST');
      expect(payload['recipientPictureUrl'], isNull);
    });

    test('group chat without picture falls back to word avatar text', () {
      final latinMultiWord = _makeRoom(name: 'Design Guild', type: 0);
      final latinSingleWord = _makeRoom(name: 'Solian', type: 0);
      final cjkGroup = _makeRoom(name: '太阳网络', type: 0);
      final unnamedGroup = _makeRoom(name: '   ', type: 0);

      expect(getChatRoomPictureUrl(latinMultiWord, serverUrl), isNull);
      expect(getChatRoomSuggestionAvatarText(latinMultiWord, 'me'), 'DG');
      expect(getChatRoomSuggestionAvatarText(latinSingleWord, 'me'), 'SO');
      expect(getChatRoomSuggestionAvatarText(cjkGroup, 'me'), '太');
      expect(getChatRoomSuggestionAvatarText(unnamedGroup, 'me'), 'CH');
    });

    test('group chat prefers external storageUrl when present', () {
      final room = _makeRoom(
        name: 'Remote Room',
        type: 0,
        picture: const SnCloudFileReference(
          id: '',
          name: 'avatar.png',
          mimeType: 'image/png',
          storageUrl: 'https://cdn.example.com/group-avatar.png',
        ),
      );

      expect(
        getChatRoomPictureUrl(room, serverUrl),
        'https://cdn.example.com/group-avatar.png',
      );
    });

    test('direct chat includes counterpart picture and fallback text', () {
      final me = _makeAccount(id: 'me', name: 'me', nick: 'Me');
      final alice = _makeAccount(
        id: 'alice',
        name: 'alice',
        nick: 'Alice Zhang',
        firstName: 'Alice',
        picture: const SnCloudFileReference(
          id: 'pic-alice',
          name: 'alice.png',
          mimeType: 'image/png',
        ),
      );
      final room = _makeRoom(
        id: 'dm-1',
        name: null,
        type: 1,
        members: [
          _makeMember(me, roomId: 'dm-1'),
          _makeMember(alice, roomId: 'dm-1'),
        ],
      );

      final payload = IosShareSuggestionsService.buildDonationPayload(
        room,
        currentUserId: 'me',
        currentAccountName: 'me',
        currentAccountNick: 'Me',
        currentUser: me,
        serverUrl: serverUrl,
      );

      expect(payload['isDirect'], isTrue);
      expect(payload['displayName'], 'Alice Zhang');
      expect(payload['roomPictureUrl'], isNull);
      expect(
        payload['recipientPictureUrl'],
        '$serverUrl/drive/files/pic-alice',
      );
      expect(payload['avatarFallbackText'], 'AZ');
    });
  });
}
