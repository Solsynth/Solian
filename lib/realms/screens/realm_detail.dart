import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/widgets/chat_room_list_tile.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/posts/pods/post_list.dart';
import 'package:island/posts/widgets/compose/post_list.dart';
import 'package:island/realms/models/realm_overview.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/realms/widgets/realm_boost_widgets.dart';
import 'package:island/realms/widgets/realm_identity_widgets.dart';
import 'package:island/realms/widgets/realm_member_sheets.dart';
import 'package:island/realms/widgets/realm_unjoined_preview.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:styled_widget/styled_widget.dart';

export 'package:island/realms/pods/realm_detail_pods.dart';

@RoutePage()
class RealmDetailScreen extends HookConsumerWidget {
  final String slug;

  const RealmDetailScreen({super.key, @PathParam('slug') required this.slug});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final realmState = ref.watch(realmOverviewProvider(slug));
    final overviewOrNull = realmState.asData?.value;

    final realmIdentity = ref.watch(realmIdentityProvider(slug));
    final effectivePermsAsync = ref.watch(
      realmEffectivePermissionsProvider(slug),
    );
    final realmChatRooms = ref.watch(realmChatRoomsProvider(slug));
    final realmBoostStatus = ref.watch(realmBoostStatusProvider(slug));
    final boostFallback = RealmBoostStatus(
      boostPoints: overviewOrNull?.boostPoints ?? 0,
      boostLevel: overviewOrNull?.boostLevel ?? 0,
      labelCap: 0,
      expiresAfterDays: 30,
      supportedCurrencies: const ['golds', 'points'],
      defaultCurrency: 'golds',
    );

    final identity = realmIdentity.asData?.value;
    final isUnjoined =
        overviewOrNull != null && !realmIdentity.isLoading && identity == null;

    final effectivePerms =
        effectivePermsAsync.asData?.value.permissions.isNotEmpty == true
        ? effectivePermsAsync.asData!.value
        : (overviewOrNull != null && identity != null)
        ? RealmEffectivePermissions.fromRoleDefaults(
            realmId: overviewOrNull.id,
            accountId: identity.accountId,
            roleLevel: identity.role,
          )
        : const RealmEffectivePermissions.empty();

    void openManage() {
      context.router.push(RealmManageRoute(slug: slug));
    }

    void openMembersSheet() {
      showModalBottomSheet(
        isScrollControlled: true,
        context: context,
        builder: (context) => RealmMemberListSheet(realmSlug: slug),
      );
    }

    List<Widget> buildAppBarActions() => [
      IconButton(
        tooltip: 'members'.plural(2),
        icon: const Icon(Symbols.group),
        onPressed: openMembersSheet,
      ),
      if (effectivePerms.hasManagementAccess)
        IconButton(
          tooltip: 'realmManage'.tr(),
          icon: const Icon(Symbols.tune),
          onPressed: openManage,
        ),
      _RealmActionMenu(
        realmSlug: slug,
        hasManagementAccess: effectivePerms.hasManagementAccess,
        onOpenManage: openManage,
      ),
      const Gap(8),
    ];

    Widget realmChatRoomListWidget() => Card(
      margin: EdgeInsets.zero,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Text(
            'chatTabGroup',
          ).tr().bold().padding(horizontal: 24, top: 12, bottom: 4),
          realmChatRooms.when(
            loading: () => const Center(child: CircularProgressIndicator()),
            error: (error, _) => Center(child: Text('Error: $error')),
            data: (rooms) {
              if (rooms.isEmpty) {
                return const Text(
                  'dataEmpty',
                ).tr().padding(horizontal: 24, bottom: 12);
              }
              return Column(
                children: [
                  for (final room in rooms)
                    ChatRoomListTile(
                      room: room,
                      showPublicBadge: true,
                      onTap: () {
                        context.router.navigate(ChatRoomRoute(id: room.id));
                      },
                    ),
                ],
              );
            },
          ),
        ],
      ),
    );

    final wide = isWideScreen(context);
    final showTopAppBar =
        wide ||
        (isUnjoined && !overviewOrNull.isPublic) ||
        realmState.isLoading ||
        realmState.hasError;

    return AppScaffold(
      isNoBackground: false,
      appBar: showTopAppBar
          ? realmState.when(
              data: (overview) => AppBar(
                leading: AutoLeadingButton(),
                title: Text(overview.name),
                actions: isUnjoined ? const [] : buildAppBarActions(),
              ),
              error: (_, _) => AppBar(leading: AutoLeadingButton()),
              loading: () => AppBar(leading: AutoLeadingButton()),
            )
          : null,
      body: realmState.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text('Error: $error')),
        data: (overview) {
          if (isUnjoined) {
            return RealmUnjoinedPreview(realm: overview, slug: slug);
          }

          if (wide) {
            return Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const SizedBox(width: 12),
                Flexible(
                  flex: 3,
                  child: Card(
                    shape: const RoundedRectangleBorder(
                      borderRadius: BorderRadius.only(
                        topLeft: Radius.circular(8),
                        topRight: Radius.circular(8),
                      ),
                    ),
                    margin: const EdgeInsets.fromLTRB(0, 8, 0, 0),
                    child: CustomScrollView(
                      slivers: [
                        const SliverGap(12),
                        SliverToBoxAdapter(
                          child: RealmPinnedPostsCard(
                            realmSlug: slug,
                          ).padding(horizontal: 8),
                        ),
                        SliverPostList(
                          query: PostListQuery(realm: slug, pinned: false),
                          flush: true,
                        ),
                      ],
                    ),
                  ),
                ),
                const Gap(8),
                Flexible(
                  flex: 2,
                  child: ListView(
                    padding: const EdgeInsets.only(top: 8),
                    children: [
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        spacing: 8,
                        children: [
                          RealmBasisCard(
                            data: overview,
                            slug: slug,
                            onOpenManage: effectivePerms.hasManagementAccess
                                ? openManage
                                : null,
                          ),
                          realmBoostStatus.when(
                            data: (boost) => RealmBoostCard(
                              realmSlug: slug,
                              realm: overview,
                              boost: boost,
                            ),
                            loading: () => RealmBoostCard(
                              realmSlug: slug,
                              realm: overview,
                              boost: boostFallback,
                            ),
                            error: (_, _) => RealmBoostCard(
                              realmSlug: slug,
                              realm: overview,
                              boost: boostFallback,
                            ),
                          ),
                          if (identity != null)
                            RealmIdentityCard(
                              realmSlug: slug,
                              realm: overview,
                              identity: identity,
                            ),
                          realmChatRoomListWidget(),
                        ],
                      ),
                      const Gap(8),
                    ],
                  ),
                ),
                const SizedBox(width: 12),
              ],
            );
          }

          return CustomScrollView(
            slivers: [
              SliverAppBar(
                pinned: true,
                leading: AutoLeadingButton(),
                title: Text(overview.name),
                actions: buildAppBarActions(),
              ),
              const SliverGap(12),
              SliverToBoxAdapter(
                child: RealmBasisCard(
                  data: overview,
                  slug: slug,
                  onOpenManage: effectivePerms.hasManagementAccess
                      ? openManage
                      : null,
                ).padding(horizontal: 12),
              ),
              const SliverGap(12),
              SliverToBoxAdapter(
                child: Column(
                  spacing: 12,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    realmBoostStatus.when(
                      data: (boost) => RealmBoostCard(
                        realmSlug: slug,
                        realm: overview,
                        boost: boost,
                      ),
                      loading: () => RealmBoostCard(
                        realmSlug: slug,
                        realm: overview,
                        boost: boostFallback,
                      ),
                      error: (_, _) => RealmBoostCard(
                        realmSlug: slug,
                        realm: overview,
                        boost: boostFallback,
                      ),
                    ),
                    if (identity != null)
                      RealmIdentityCard(
                        realmSlug: slug,
                        realm: overview,
                        identity: identity,
                      ),
                  ],
                ).padding(horizontal: 12),
              ),
              SliverToBoxAdapter(
                child: realmChatRoomListWidget().padding(
                  horizontal: 12,
                  vertical: 12,
                ),
              ),
              SliverToBoxAdapter(child: RealmPinnedPostsCard(realmSlug: slug)),
              SliverPostList(query: PostListQuery(realm: slug, pinned: false)),
            ],
          );
        },
      ),
    );
  }
}

class _RealmActionMenu extends HookConsumerWidget {
  final String realmSlug;
  final bool hasManagementAccess;
  final VoidCallback onOpenManage;

  const _RealmActionMenu({
    required this.realmSlug,
    required this.hasManagementAccess,
    required this.onOpenManage,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final realmIdentity = ref.watch(realmIdentityProvider(realmSlug));

    Future<void> leaveRealm() async {
      final confirm = await showConfirmAlert(
        'leaveRealmHint'.tr(),
        'leaveRealm'.tr(),
      );
      if (confirm != true) return;
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.leaveRealm(realmSlug);
        ref.invalidate(realmsJoinedProvider);
        ref.invalidate(realmIdentityProvider(realmSlug));
        ref.invalidate(realmEffectivePermissionsProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
        ref.invalidate(realmOverviewProvider(realmSlug));
        if (context.mounted) {
          context.router.pop(true);
        }
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      }
    }

    Future<void> deleteRealm() async {
      final confirm = await showConfirmAlert(
        'deleteRealmHint'.tr(),
        'deleteRealm'.tr(),
        isDanger: true,
      );
      if (confirm != true) return;
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.deleteRealm(realmSlug);
        ref.invalidate(realmsJoinedProvider);
        ref.invalidate(realmOverviewProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
        if (context.mounted) {
          context.router.pop(true);
        }
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      }
    }

    return PopupMenuButton(
      icon: const Icon(Symbols.more_vert),
      itemBuilder: (context) => [
        if (hasManagementAccess)
          PopupMenuItem(
            onTap: onOpenManage,
            child: Row(
              children: [
                Icon(
                  Symbols.tune,
                  color: Theme.of(context).colorScheme.onSecondaryContainer,
                ),
                const Gap(12),
                const Text('realmManage').tr(),
              ],
            ),
          ),
        realmIdentity.when(
          data: (identity) => (identity?.role ?? 0) >= 100
              ? PopupMenuItem(
                  onTap: deleteRealm,
                  child: Row(
                    children: [
                      const Icon(Symbols.delete, color: Colors.red),
                      const Gap(12),
                      const Text(
                        'deleteRealm',
                        style: TextStyle(color: Colors.red),
                      ).tr(),
                    ],
                  ),
                )
              : PopupMenuItem(
                  onTap: leaveRealm,
                  child: Row(
                    children: [
                      Icon(
                        Symbols.logout,
                        color: Theme.of(context).colorScheme.error,
                      ),
                      const Gap(12),
                      Text(
                        'leaveRealm',
                        style: TextStyle(
                          color: Theme.of(context).colorScheme.error,
                        ),
                      ).tr(),
                    ],
                  ),
                ),
          loading: () => const PopupMenuItem(
            enabled: false,
            child: Center(child: CircularProgressIndicator()),
          ),
          error: (_, _) => PopupMenuItem(
            onTap: leaveRealm,
            child: Row(
              children: [
                Icon(
                  Symbols.logout,
                  color: Theme.of(context).colorScheme.error,
                ),
                const Gap(12),
                Text(
                  'leaveRealm',
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ).tr(),
              ],
            ),
          ),
        ),
      ],
    );
  }
}
