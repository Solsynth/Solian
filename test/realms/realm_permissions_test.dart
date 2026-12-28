import 'package:flutter_test/flutter_test.dart';
import 'package:island/realms/models/realm_permissions.dart';

void main() {
  group('RealmEffectivePermissions', () {
    test('parses LightHouse effective permissions payload', () {
      final perms = RealmEffectivePermissions.fromJson({
        'realm_id': 'r-1',
        'account_id': 'a-1',
        'permissions': {
          'chat.send': false,
          'post.create': false,
          'post.comment': true,
          'media.upload': true,
          'members.invite': true,
          'realm.manage': false,
        },
      });

      expect(perms.realmId, 'r-1');
      expect(perms.accountId, 'a-1');
      expect(perms.canChatSend, isFalse);
      expect(perms.canPostCreate, isFalse);
      expect(perms.canPostComment, isTrue);
      expect(perms.canMediaUpload, isTrue);
      expect(perms.canInviteMembers, isTrue);
      expect(perms.canManageRealm, isFalse);
      expect(perms.hasManagementAccess, isTrue);
    });

    test('role defaults match LightHouse tier templates', () {
      final member = RealmEffectivePermissions.fromRoleDefaults(
        realmId: 'r-1',
        accountId: 'a-1',
        roleLevel: 0,
      );
      expect(member.canChatSend, isTrue);
      expect(member.canPostCreate, isTrue);
      expect(member.canModeratePosts, isFalse);
      expect(member.canManageRealm, isFalse);
      expect(member.hasManagementAccess, isFalse);

      final moderator = RealmEffectivePermissions.fromRoleDefaults(
        realmId: 'r-1',
        accountId: 'a-1',
        roleLevel: 50,
      );
      expect(moderator.canChatSend, isTrue);
      expect(moderator.canModeratePosts, isTrue);
      expect(moderator.canManageMembers, isTrue);
      expect(moderator.canManageRealm, isFalse);
      expect(moderator.hasManagementAccess, isTrue);

      final owner = RealmEffectivePermissions.fromRoleDefaults(
        realmId: 'r-1',
        accountId: 'a-1',
        roleLevel: 100,
      );
      expect(owner.canManageRealm, isTrue);
      expect(owner.hasManagementAccess, isTrue);
    });
  });

  group('RealmRoleGrants & RealmGroup', () {
    test('parses role grants response', () {
      final roleGrants = RealmRoleGrants.fromJson({
        'role_level': 0,
        'grants': [
          {'key': 'post.create', 'effect': 'deny'},
          {'key': 'members.invite', 'effect': 'allow'},
        ],
      });

      expect(roleGrants.roleLevel, 0);
      expect(roleGrants.toEffectMap(), {
        'post.create': 'deny',
        'members.invite': 'allow',
      });
    });

    test('parses realm group response', () {
      final group = RealmGroup.fromJson({
        'id': 'g-1',
        'realm_id': 'r-1',
        'name': 'Contributors',
        'description': 'Trusted writers',
        'parent_id': 'g-0',
        'member_count': 4,
      });

      expect(group.id, 'g-1');
      expect(group.name, 'Contributors');
      expect(group.parentId, 'g-0');
      expect(group.memberCount, 4);
    });
  });
}
