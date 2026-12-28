import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/realms/widgets/realm_form_content.dart';
import 'package:island/realms/widgets/realm_group_widgets.dart';
import 'package:island/realms/widgets/realm_label_widgets.dart';
import 'package:island/realms/widgets/realm_member_sheets.dart';
import 'package:island/realms/widgets/realm_permission_widgets.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/empty_state.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

typedef _ManageTab = ({
  String id,
  IconData icon,
  String labelKey,
  Widget Function() builder,
});

@RoutePage()
class RealmManageScreen extends HookConsumerWidget {
  final String slug;

  const RealmManageScreen({super.key, @PathParam('slug') required this.slug});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final realmAsync = ref.watch(realmOverviewProvider(slug));
    final identityAsync = ref.watch(realmIdentityProvider(slug));
    final effectivePermsAsync = ref.watch(
      realmEffectivePermissionsProvider(slug),
    );

    final realm = realmAsync.asData?.value;
    final identity = identityAsync.asData?.value;
    final effectivePerms =
        effectivePermsAsync.asData?.value.permissions.isNotEmpty == true
        ? effectivePermsAsync.asData!.value
        : (realm != null && identity != null)
        ? RealmEffectivePermissions.fromRoleDefaults(
            realmId: realm.id,
            accountId: identity.accountId,
            roleLevel: identity.role,
          )
        : const RealmEffectivePermissions.empty();

    final isOwner = (identity?.role ?? 0) >= 100;

    final tabs = <_ManageTab>[
      if (effectivePerms.canManageRealm || isOwner)
        (
          id: 'settings',
          icon: Symbols.settings,
          labelKey: 'realmManageSettings',
          builder: () => _RealmSettingsTab(
            slug: slug,
            canEdit: effectivePerms.canManageRealm,
            isOwner: isOwner,
          ),
        ),
      if (effectivePerms.canManageMembers ||
          effectivePerms.canInviteMembers ||
          effectivePerms.canRemoveMembers ||
          effectivePerms.canChangeMemberRole ||
          effectivePerms.canManageLabels ||
          effectivePerms.canManageRealm)
        (
          id: 'members',
          icon: Symbols.group,
          labelKey: 'realmManageMembers',
          builder: () =>
              RealmMembersBrowser(realmSlug: slug, showManagementActions: true),
        ),
      if (effectivePerms.canManageMembers || effectivePerms.canManageRealm)
        (
          id: 'groups',
          icon: Symbols.groups,
          labelKey: 'realmGroups',
          builder: () =>
              RealmGroupsTab(realmSlug: slug, permissions: effectivePerms),
        ),
      if (effectivePerms.canManageRealm)
        (
          id: 'permissions',
          icon: Symbols.shield,
          labelKey: 'permissions',
          builder: () => RealmRolePermissionsTab(
            realmSlug: slug,
            canEdit: effectivePerms.canManageRealm,
          ),
        ),
      if (effectivePerms.canManageLabels)
        (
          id: 'labels',
          icon: Symbols.label,
          labelKey: 'realmLabels',
          builder: () => RealmLabelsTab(realmSlug: slug),
        ),
    ];

    final isLoading =
        realmAsync.isLoading ||
        identityAsync.isLoading ||
        effectivePermsAsync.isLoading;

    if (isLoading && realm == null) {
      return AppScaffold(
        appBar: AppBar(
          leading: AutoLeadingButton(),
          title: Text('realmManage'.tr()),
        ),
        body: const Center(child: CircularProgressIndicator()),
      );
    }

    if (tabs.isEmpty) {
      return AppScaffold(
        appBar: AppBar(
          leading: AutoLeadingButton(),
          title: Text(realm?.name ?? 'realmManage'.tr()),
        ),
        body: Center(
          child: EmptyState(
            compact: true,
            icon: Symbols.lock,
            title: 'realmNoManagementPermission'.tr(),
          ),
        ),
      );
    }

    return _RealmManageTabsShell(
      title: realm != null
          ? '${realm.name} · ${'realmManage'.tr()}'
          : 'realmManage'.tr(),
      tabs: tabs,
    );
  }
}

class _RealmManageTabsShell extends StatelessWidget {
  final String title;
  final List<_ManageTab> tabs;

  const _RealmManageTabsShell({required this.title, required this.tabs});

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: tabs.length,
      child: AppScaffold(
        appBar: AppBar(
          leading: AutoLeadingButton(),
          title: Text(title),
          bottom: TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            tabs: [
              for (final tab in tabs)
                Tab(
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    spacing: 6,
                    children: [
                      Icon(tab.icon, size: 18),
                      Text(tab.labelKey.tr()),
                    ],
                  ),
                ),
            ],
          ),
        ),
        body: TabBarView(children: [for (final tab in tabs) tab.builder()]),
      ),
    );
  }
}

class _RealmSettingsTab extends ConsumerWidget {
  final String slug;
  final bool canEdit;
  final bool isOwner;

  const _RealmSettingsTab({
    required this.slug,
    required this.canEdit,
    required this.isOwner,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        if (canEdit)
          Card(
            margin: EdgeInsets.zero,
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: RealmFormContent(
                slug: slug,
                isInSheet: false,
                onSubmit: () {
                  ref.invalidate(realmOverviewProvider(slug));
                  ref.invalidate(realmsJoinedProvider);
                },
              ),
            ),
          ),
        if (isOwner) ...[
          const Gap(16),
          Card(
            margin: EdgeInsets.zero,
            color: colorScheme.errorContainer.withValues(alpha: 0.25),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'deleteRealm'.tr(),
                          style: theme.textTheme.titleSmall?.copyWith(
                            color: colorScheme.error,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const Gap(4),
                        Text(
                          'deleteRealmHint'.tr(),
                          style: theme.textTheme.bodySmall,
                        ),
                      ],
                    ),
                  ),
                  const Gap(12),
                  FilledButton.icon(
                    style: FilledButton.styleFrom(
                      backgroundColor: colorScheme.error,
                      foregroundColor: colorScheme.onError,
                    ),
                    onPressed: () async {
                      final confirm = await showConfirmAlert(
                        'deleteRealmHint'.tr(),
                        'deleteRealm'.tr(),
                        isDanger: true,
                      );
                      if (confirm != true) return;
                      try {
                        final client = ref.read(solarNetworkClientProvider);
                        await client.realms.deleteRealm(slug);
                        ref.invalidate(realmsJoinedProvider);
                        ref.invalidate(realmOverviewProvider(slug));
                        ref.invalidate(myRealmEffectivePermissionsProvider);
                        if (context.mounted) {
                          context.router.popUntil(
                            (route) =>
                                route.settings.name != 'RealmManageRoute' &&
                                route.settings.name != 'RealmDetailRoute',
                          );
                        }
                      } catch (err) {
                        if (context.mounted) showErrorAlert(err);
                      }
                    },
                    icon: const Icon(Symbols.delete),
                    label: Text('deleteRealm'.tr()),
                  ),
                ],
              ),
            ),
          ),
        ],
      ],
    );
  }
}
