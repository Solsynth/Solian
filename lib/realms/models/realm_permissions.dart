import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// LightHouse realm permission keys (mirrors `internal/stargate/realm/access.go`).
abstract final class RealmPermissionKey {
  static const chatSend = 'chat.send';
  static const postCreate = 'post.create';
  static const postComment = 'post.comment';
  static const mediaUpload = 'media.upload';

  static const postModerate = 'post.moderate';
  static const chatModerate = 'chat.moderate';

  static const membersInvite = 'members.invite';
  static const membersRemove = 'members.remove';
  static const membersRole = 'members.role';
  static const membersLabel = 'members.label';
  static const membersManage = 'members.manage';
  static const realmManage = 'realm.manage';

  static const List<String> all = [
    chatSend,
    postCreate,
    postComment,
    mediaUpload,
    postModerate,
    chatModerate,
    membersInvite,
    membersRemove,
    membersRole,
    membersLabel,
    membersManage,
    realmManage,
  ];
}

enum RealmPermissionCategory { content, moderation, administration }

class RealmPermissionDescriptor {
  final String key;
  final String labelKey;
  final IconData icon;
  final RealmPermissionCategory category;

  const RealmPermissionDescriptor({
    required this.key,
    required this.labelKey,
    required this.icon,
    required this.category,
  });

  /// Matches LightHouse's built-in tier template in `realm/service.go`.
  bool defaultForRole(int roleLevel) {
    if (roleLevel >= 100) return true;
    if (roleLevel >= 50) return key != RealmPermissionKey.realmManage;
    if (roleLevel == 0) {
      return key == RealmPermissionKey.chatSend ||
          key == RealmPermissionKey.postCreate ||
          key == RealmPermissionKey.postComment ||
          key == RealmPermissionKey.mediaUpload;
    }
    return false;
  }
}

const List<RealmPermissionDescriptor> kRealmPermissionDescriptors = [
  RealmPermissionDescriptor(
    key: RealmPermissionKey.chatSend,
    labelKey: 'permissionCanChat',
    icon: Symbols.chat,
    category: RealmPermissionCategory.content,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.postCreate,
    labelKey: 'permissionCanPost',
    icon: Symbols.article,
    category: RealmPermissionCategory.content,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.postComment,
    labelKey: 'permissionCanComment',
    icon: Symbols.comment,
    category: RealmPermissionCategory.content,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.mediaUpload,
    labelKey: 'permissionCanUploadMedia',
    icon: Symbols.perm_media,
    category: RealmPermissionCategory.content,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.postModerate,
    labelKey: 'permissionCanModeratePosts',
    icon: Symbols.flag,
    category: RealmPermissionCategory.moderation,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.chatModerate,
    labelKey: 'permissionCanModerateChat',
    icon: Symbols.gavel,
    category: RealmPermissionCategory.moderation,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.membersInvite,
    labelKey: 'permissionCanInviteMembers',
    icon: Symbols.person_add,
    category: RealmPermissionCategory.administration,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.membersRemove,
    labelKey: 'permissionCanRemoveMembers',
    icon: Symbols.person_remove,
    category: RealmPermissionCategory.administration,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.membersRole,
    labelKey: 'permissionCanManageMemberRoles',
    icon: Symbols.badge,
    category: RealmPermissionCategory.administration,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.membersLabel,
    labelKey: 'permissionCanManageLabels',
    icon: Symbols.label,
    category: RealmPermissionCategory.administration,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.membersManage,
    labelKey: 'permissionCanManageMembers',
    icon: Symbols.manage_accounts,
    category: RealmPermissionCategory.administration,
  ),
  RealmPermissionDescriptor(
    key: RealmPermissionKey.realmManage,
    labelKey: 'permissionCanManageRealm',
    icon: Symbols.admin_panel_settings,
    category: RealmPermissionCategory.administration,
  ),
];

/// Grant effect values accepted by LightHouse's grant API.
abstract final class RealmGrantEffect {
  static const allow = 'allow';
  static const deny = 'deny';
}

/// One (key, effect) permission grant row.
class RealmPermissionGrant {
  final String key;
  final String effect;

  const RealmPermissionGrant({required this.key, required this.effect});

  bool get isAllow => effect == RealmGrantEffect.allow;
  bool get isDeny => effect == RealmGrantEffect.deny;

  factory RealmPermissionGrant.fromJson(Map<String, dynamic> json) {
    return RealmPermissionGrant(
      key: json['key'] as String? ?? '',
      effect: json['effect'] as String? ?? RealmGrantEffect.deny,
    );
  }

  Map<String, dynamic> toJson() => {'key': key, 'effect': effect};
}

/// Grants attached to a base role tier (0, 50, 100).
class RealmRoleGrants {
  final int roleLevel;
  final List<RealmPermissionGrant> grants;

  const RealmRoleGrants({required this.roleLevel, required this.grants});

  factory RealmRoleGrants.fromJson(Map<String, dynamic> json) {
    final raw = json['grants'] as List<dynamic>? ?? const [];
    return RealmRoleGrants(
      roleLevel: (json['role_level'] as num?)?.toInt() ?? 0,
      grants: raw
          .whereType<Map<String, dynamic>>()
          .map(RealmPermissionGrant.fromJson)
          .toList(),
    );
  }

  Map<String, String> toEffectMap() => {
    for (final g in grants) g.key: g.effect,
  };
}

/// Resolved effective permissions for a member in a realm.
class RealmEffectivePermissions {
  final String realmId;
  final String accountId;
  final Map<String, bool> permissions;

  const RealmEffectivePermissions({
    required this.realmId,
    required this.accountId,
    required this.permissions,
  });

  const RealmEffectivePermissions.empty()
    : realmId = '',
      accountId = '',
      permissions = const {};

  factory RealmEffectivePermissions.fromJson(Map<String, dynamic> json) {
    final raw = json['permissions'];
    final map = <String, bool>{};
    if (raw is Map) {
      raw.forEach((k, v) {
        if (k is String && v is bool) {
          map[k] = v;
        }
      });
    }
    return RealmEffectivePermissions(
      realmId: json['realm_id'] as String? ?? '',
      accountId: json['account_id'] as String? ?? '',
      permissions: map,
    );
  }

  /// Fallback resolved purely from a role level when the server response is
  /// unavailable.
  factory RealmEffectivePermissions.fromRoleDefaults({
    required String realmId,
    required String accountId,
    required int roleLevel,
  }) {
    return RealmEffectivePermissions(
      realmId: realmId,
      accountId: accountId,
      permissions: {
        for (final desc in kRealmPermissionDescriptors)
          desc.key: desc.defaultForRole(roleLevel),
      },
    );
  }

  bool can(String key, {bool fallback = false}) => permissions[key] ?? fallback;

  bool get canChatSend => can(RealmPermissionKey.chatSend, fallback: true);
  bool get canPostCreate => can(RealmPermissionKey.postCreate, fallback: true);
  bool get canPostComment =>
      can(RealmPermissionKey.postComment, fallback: true);
  bool get canMediaUpload =>
      can(RealmPermissionKey.mediaUpload, fallback: true);

  bool get canModeratePosts => can(RealmPermissionKey.postModerate);
  bool get canModerateChat => can(RealmPermissionKey.chatModerate);

  bool get canInviteMembers =>
      can(RealmPermissionKey.membersInvite) || canManageMembers;
  bool get canRemoveMembers =>
      can(RealmPermissionKey.membersRemove) || canManageMembers;
  bool get canChangeMemberRole =>
      can(RealmPermissionKey.membersRole) || canManageMembers;
  bool get canManageLabels =>
      can(RealmPermissionKey.membersLabel) ||
      canManageMembers ||
      canManageRealm;
  bool get canManageMembers =>
      can(RealmPermissionKey.membersManage) || canManageRealm;
  bool get canManageRealm => can(RealmPermissionKey.realmManage);

  bool get hasManagementAccess =>
      canManageRealm ||
      canManageMembers ||
      canInviteMembers ||
      canRemoveMembers ||
      canChangeMemberRole ||
      canManageLabels ||
      canModeratePosts ||
      canModerateChat;
}

/// Realm member group (mirrors `realm.Group` in LightHouse).
class RealmGroup {
  final String id;
  final String realmId;
  final String name;
  final String? description;
  final String? parentId;
  final int memberCount;

  const RealmGroup({
    required this.id,
    required this.realmId,
    required this.name,
    this.description,
    this.parentId,
    this.memberCount = 0,
  });

  factory RealmGroup.fromJson(Map<String, dynamic> json) {
    return RealmGroup(
      id: json['id'] as String? ?? '',
      realmId: json['realm_id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      description: json['description'] as String?,
      parentId: json['parent_id'] as String?,
      memberCount: (json['member_count'] as num?)?.toInt() ?? 0,
    );
  }
}

/// One member inside a realm group.
class RealmGroupMember {
  final String groupId;
  final String accountId;
  final SnAccount? account;

  const RealmGroupMember({
    required this.groupId,
    required this.accountId,
    this.account,
  });

  factory RealmGroupMember.fromJson(Map<String, dynamic> json) {
    final rawAccount = json['account'];
    return RealmGroupMember(
      groupId: json['group_id'] as String? ?? '',
      accountId: json['account_id'] as String? ?? '',
      account: rawAccount is Map<String, dynamic>
          ? SnAccount.fromJson(rawAccount)
          : null,
    );
  }
}
