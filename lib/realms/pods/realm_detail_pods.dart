import 'package:dio/dio.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/realms/models/realm_overview.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final realmOverviewProvider = FutureProvider.autoDispose
    .family<SnRealm, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      return await client.realms.getRealm(realmSlug);
    });

final realmBoostStatusProvider = FutureProvider.autoDispose
    .family<RealmBoostStatus, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.realms.getBoostStatus(realmSlug);
      return RealmBoostStatus.fromJson(response);
    });

final realmBoostLeaderboardProvider = FutureProvider.autoDispose
    .family<List<RealmBoostLeaderboardEntry>, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      final data = await client.realms.getBoostLeaderboard(
        slug: realmSlug,
        take: 20,
      );
      return data
          .map(
            (e) => RealmBoostLeaderboardEntry.fromJson(
              Map<String, dynamic>.from(e),
            ),
          )
          .toList();
    });

final realmLabelsProvider = FutureProvider.autoDispose
    .family<List<RealmLabel>, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      final labels = await client.realms.getLabels(realmSlug);
      return labels.map((e) => RealmLabel.fromJson(e.toJson())).toList();
    });

final realmIdentityProvider = FutureProvider.autoDispose
    .family<SnRealmMember?, String>((ref, realmSlug) async {
      try {
        final client = ref.watch(solarNetworkClientProvider);
        return await client.realms.getMyMembership(realmSlug);
      } catch (err) {
        if (err is DioException && err.response?.statusCode == 404) {
          return null;
        }
        rethrow;
      }
    });

final realmChatRoomsProvider = FutureProvider.autoDispose
    .family<List<SnChatRoom>, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      return await client.realms.getRealmChat(realmSlug);
    });

/// Effective permissions for the current user in a single realm (by slug).
final realmEffectivePermissionsProvider = FutureProvider.autoDispose
    .family<RealmEffectivePermissions, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      try {
        final response = await client.realms.dio.get<Map<String, dynamic>>(
          '/stargate/realms/$realmSlug/permissions/effective',
        );
        final data = response.data;
        if (data == null) return const RealmEffectivePermissions.empty();
        return RealmEffectivePermissions.fromJson(data);
      } on DioException catch (err) {
        if (err.response?.statusCode == 404 ||
            err.response?.statusCode == 401) {
          return const RealmEffectivePermissions.empty();
        }
        rethrow;
      }
    });

/// Effective permissions across all joined realms, keyed by `realmId`.
///
/// Backed by LightHouse's `GET /stargate/realms/permissions/effective`.
/// Degrades cleanly to an empty map on older servers that do not expose the
/// batch endpoint.
final myRealmEffectivePermissionsProvider =
    FutureProvider<Map<String, RealmEffectivePermissions>>((ref) async {
      final client = ref.watch(solarNetworkClientProvider);
      try {
        final response = await client.realms.dio.get<List<dynamic>>(
          '/stargate/realms/permissions/effective',
        );
        final list = response.data ?? const [];
        final out = <String, RealmEffectivePermissions>{};
        for (final item in list) {
          if (item is Map<String, dynamic>) {
            final parsed = RealmEffectivePermissions.fromJson(item);
            if (parsed.realmId.isNotEmpty) {
              out[parsed.realmId] = parsed;
            }
          }
        }
        return out;
      } on DioException catch (err) {
        final code = err.response?.statusCode;
        if (code == 404 || code == 401 || code == 405) {
          return const {};
        }
        rethrow;
      }
    });

/// Role-tier grants (`GET /stargate/realms/:slug/permissions/grants/roles`).
final realmRoleGrantsProvider = FutureProvider.autoDispose
    .family<List<RealmRoleGrants>, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.realms.dio.get<List<dynamic>>(
        '/stargate/realms/$realmSlug/permissions/grants/roles',
      );
      final list = response.data ?? const [];
      return list
          .whereType<Map<String, dynamic>>()
          .map(RealmRoleGrants.fromJson)
          .toList();
    });

/// User-specific permission grants (`GET /stargate/realms/:slug/permissions/grants/users/:accountId`).
final realmUserGrantsProvider = FutureProvider.autoDispose
    .family<List<RealmPermissionGrant>, ({String slug, String accountId})>((
      ref,
      params,
    ) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.realms.dio.get<Map<String, dynamic>>(
        '/stargate/realms/${params.slug}/permissions/grants/users/${params.accountId}',
      );
      final raw = response.data?['grants'] as List<dynamic>? ?? const [];
      return raw
          .whereType<Map<String, dynamic>>()
          .map(RealmPermissionGrant.fromJson)
          .toList();
    });

/// Group-specific permission grants (`GET /stargate/realms/:slug/permissions/grants/groups/:groupId`).
final realmGroupGrantsProvider = FutureProvider.autoDispose
    .family<List<RealmPermissionGrant>, ({String slug, String groupId})>((
      ref,
      params,
    ) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.realms.dio.get<Map<String, dynamic>>(
        '/stargate/realms/${params.slug}/permissions/grants/groups/${params.groupId}',
      );
      final raw = response.data?['grants'] as List<dynamic>? ?? const [];
      return raw
          .whereType<Map<String, dynamic>>()
          .map(RealmPermissionGrant.fromJson)
          .toList();
    });

/// Realm member groups (`GET /stargate/realms/:slug/groups`).
final realmGroupsProvider = FutureProvider.autoDispose
    .family<List<RealmGroup>, String>((ref, realmSlug) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.realms.dio.get<List<dynamic>>(
        '/stargate/realms/$realmSlug/groups',
      );
      final list = response.data ?? const [];
      return list
          .whereType<Map<String, dynamic>>()
          .map(RealmGroup.fromJson)
          .toList();
    });

/// Members of one realm group (`GET /stargate/realms/:slug/groups/:groupId/members`).
final realmGroupMembersProvider = FutureProvider.autoDispose
    .family<List<RealmGroupMember>, ({String slug, String groupId})>((
      ref,
      params,
    ) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.realms.dio.get<List<dynamic>>(
        '/stargate/realms/${params.slug}/groups/${params.groupId}/members',
      );
      final list = response.data ?? const [];
      return list
          .whereType<Map<String, dynamic>>()
          .map(RealmGroupMember.fromJson)
          .toList();
    });

final realmMemberListNotifierProvider = AsyncNotifierProvider.autoDispose
    .family(RealmMemberListNotifier.new);

class RealmMemberListFilter {
  final String? accountName;
  final String? labelId;

  const RealmMemberListFilter({this.accountName, this.labelId});

  RealmMemberListFilter copyWith({String? accountName, String? labelId}) {
    return RealmMemberListFilter(accountName: accountName, labelId: labelId);
  }

  bool get hasFilters =>
      (accountName != null && accountName!.isNotEmpty) ||
      (labelId != null && labelId!.isNotEmpty);

  RealmMemberListFilter normalized() {
    final normalizedName = accountName?.trim();
    final normalizedLabelId = labelId?.trim();
    return RealmMemberListFilter(
      accountName: normalizedName?.isEmpty == true ? null : normalizedName,
      labelId: normalizedLabelId?.isEmpty == true ? null : normalizedLabelId,
    );
  }

  @override
  bool operator ==(Object other) {
    return other is RealmMemberListFilter &&
        other.accountName == accountName &&
        other.labelId == labelId;
  }

  @override
  int get hashCode => Object.hash(accountName, labelId);
}

class RealmMemberListNotifier
    extends AsyncNotifier<PaginationState<SnRealmMember>>
    with
        AsyncPaginationController<SnRealmMember>,
        AsyncPaginationFilter<RealmMemberListFilter, SnRealmMember> {
  String arg;
  RealmMemberListNotifier(this.arg);

  static const int pageSize = 20;
  @override
  RealmMemberListFilter currentFilter = const RealmMemberListFilter();

  @override
  Future<List<SnRealmMember>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);
    final filter = currentFilter.normalized();

    final result = await client.realms.getMembers(
      slug: arg,
      offset: fetchedCount,
      take: pageSize,
      withStatus: true,
      accountName: filter.accountName,
      labelId: filter.labelId,
    );

    totalCount = result.totalCount;
    return result.items;
  }
}
