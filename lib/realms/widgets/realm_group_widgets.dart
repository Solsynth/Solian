import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_picker.dart';
import 'package:island/core/network.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/widgets/realm_permission_widgets.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

/// Groups management tab aligned with LightHouse's realm groups & inheritance
/// (`GET/POST/PATCH/DELETE /stargate/realms/:slug/groups`).
class RealmGroupsTab extends HookConsumerWidget {
  final String realmSlug;
  final RealmEffectivePermissions permissions;

  const RealmGroupsTab({
    super.key,
    required this.realmSlug,
    required this.permissions,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final groupsAsync = ref.watch(realmGroupsProvider(realmSlug));
    final expandedGroupId = useState<String?>(null);

    final canManageGroups = permissions.canManageMembers;
    final canManageGrants = permissions.canManageRealm;

    return groupsAsync.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (err, _) => Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text('Error: $err'),
              const Gap(12),
              FilledButton.tonal(
                onPressed: () => ref.invalidate(realmGroupsProvider(realmSlug)),
                child: Text('retry'.tr()),
              ),
            ],
          ),
        ),
      ),
      data: (groups) {
        final byId = {for (final g in groups) g.id: g};

        return ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    'realmGroups'.tr(),
                    style: theme.textTheme.titleMedium,
                  ),
                ),
                IconButton(
                  tooltip: 'refresh'.tr(),
                  onPressed: () =>
                      ref.invalidate(realmGroupsProvider(realmSlug)),
                  icon: const Icon(Symbols.refresh),
                ),
                if (canManageGroups)
                  FilledButton.tonalIcon(
                    onPressed: () {
                      showModalBottomSheet(
                        context: context,
                        isScrollControlled: true,
                        useRootNavigator: true,
                        builder: (_) => _RealmGroupEditorSheet(
                          realmSlug: realmSlug,
                          existingGroups: groups,
                        ),
                      );
                    },
                    icon: const Icon(Symbols.add),
                    label: Text('realmGroupCreate'.tr()),
                  ),
              ],
            ),
            const Gap(12),
            if (groups.isEmpty)
              EmptyState(
                compact: true,
                icon: Symbols.groups,
                title: 'realmGroupsEmpty'.tr(),
                description: 'realmGroupsHint'.tr(),
              )
            else
              for (final group in groups)
                _RealmGroupCard(
                  realmSlug: realmSlug,
                  group: group,
                  parentGroup: group.parentId != null
                      ? byId[group.parentId]
                      : null,
                  allGroups: groups,
                  isExpanded: expandedGroupId.value == group.id,
                  canManageGroups: canManageGroups,
                  canManageGrants: canManageGrants,
                  onToggleExpand: () {
                    expandedGroupId.value = expandedGroupId.value == group.id
                        ? null
                        : group.id;
                  },
                ),
          ],
        );
      },
    );
  }
}

class _RealmGroupCard extends ConsumerWidget {
  final String realmSlug;
  final RealmGroup group;
  final RealmGroup? parentGroup;
  final List<RealmGroup> allGroups;
  final bool isExpanded;
  final bool canManageGroups;
  final bool canManageGrants;
  final VoidCallback onToggleExpand;

  const _RealmGroupCard({
    required this.realmSlug,
    required this.group,
    required this.parentGroup,
    required this.allGroups,
    required this.isExpanded,
    required this.canManageGroups,
    required this.canManageGrants,
    required this.onToggleExpand,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final membersAsync = isExpanded
        ? ref.watch(
            realmGroupMembersProvider((slug: realmSlug, groupId: group.id)),
          )
        : null;

    Future<void> addMember() async {
      final picked = await showModalBottomSheet(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (_) => const AccountPickerSheet(),
      );
      if (picked == null) return;
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.dio.post(
          '/stargate/realms/$realmSlug/groups/${group.id}/members',
          data: {'account_id': picked.id},
        );
        ref.invalidate(
          realmGroupMembersProvider((slug: realmSlug, groupId: group.id)),
        );
        ref.invalidate(realmGroupsProvider(realmSlug));
        ref.invalidate(realmEffectivePermissionsProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      }
    }

    Future<void> removeMember(String accountId) async {
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.dio.delete(
          '/stargate/realms/$realmSlug/groups/${group.id}/members/$accountId',
        );
        ref.invalidate(
          realmGroupMembersProvider((slug: realmSlug, groupId: group.id)),
        );
        ref.invalidate(realmGroupsProvider(realmSlug));
        ref.invalidate(realmEffectivePermissionsProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      }
    }

    Future<void> deleteGroup() async {
      final confirm = await showConfirmAlert(
        'realmGroupDeleteHint'.tr(),
        group.name,
        isDanger: true,
      );
      if (confirm != true) return;
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.dio.delete(
          '/stargate/realms/$realmSlug/groups/${group.id}',
        );
        ref.invalidate(realmGroupsProvider(realmSlug));
        ref.invalidate(realmEffectivePermissionsProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      }
    }

    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: onToggleExpand,
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          spacing: 8,
                          children: [
                            Flexible(
                              child: Text(
                                group.name,
                                style: theme.textTheme.titleSmall?.copyWith(
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 2,
                              ),
                              decoration: BoxDecoration(
                                color: colorScheme.secondaryContainer,
                                borderRadius: BorderRadius.circular(999),
                              ),
                              child: Text(
                                'members'.plural(group.memberCount),
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.onSecondaryContainer,
                                ),
                              ),
                            ),
                          ],
                        ),
                        if (group.description?.isNotEmpty == true) ...[
                          const Gap(4),
                          Text(
                            group.description!,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                        if (parentGroup != null) ...[
                          const Gap(4),
                          Row(
                            spacing: 4,
                            children: [
                              Icon(
                                Symbols.subdirectory_arrow_right,
                                size: 14,
                                color: colorScheme.primary,
                              ),
                              Text(
                                'realmGroupExtends'.tr(
                                  namedArgs: {'parent': parentGroup!.name},
                                ),
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.primary,
                                ),
                              ),
                            ],
                          ),
                        ],
                      ],
                    ),
                  ),
                  if (canManageGrants)
                    IconButton(
                      tooltip: 'permissions'.tr(),
                      icon: const Icon(Symbols.shield, size: 20),
                      onPressed: () {
                        showModalBottomSheet(
                          context: context,
                          isScrollControlled: true,
                          useRootNavigator: true,
                          builder: (_) => RealmGrantEditorSheet.group(
                            realmSlug: realmSlug,
                            subjectTitle: group.name,
                            groupId: group.id,
                          ),
                        );
                      },
                    ),
                  if (canManageGroups) ...[
                    IconButton(
                      tooltip: 'edit'.tr(),
                      icon: const Icon(Symbols.edit, size: 20),
                      onPressed: () {
                        showModalBottomSheet(
                          context: context,
                          isScrollControlled: true,
                          useRootNavigator: true,
                          builder: (_) => _RealmGroupEditorSheet(
                            realmSlug: realmSlug,
                            existingGroups: allGroups,
                            group: group,
                          ),
                        );
                      },
                    ),
                    IconButton(
                      tooltip: 'delete'.tr(),
                      icon: Icon(
                        Symbols.delete,
                        size: 20,
                        color: colorScheme.error,
                      ),
                      onPressed: deleteGroup,
                    ),
                  ],
                  Icon(
                    isExpanded ? Symbols.expand_less : Symbols.expand_more,
                    size: 20,
                  ),
                ],
              ),
            ),
          ),
          if (isExpanded && membersAsync != null) ...[
            const Divider(height: 1),
            Padding(
              padding: const EdgeInsets.all(14),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          'realmGroupMembers'.tr(),
                          style: theme.textTheme.labelLarge,
                        ),
                      ),
                      if (canManageGroups)
                        TextButton.icon(
                          onPressed: addMember,
                          icon: const Icon(Symbols.person_add, size: 18),
                          label: Text('add'.tr()),
                        ),
                    ],
                  ),
                  const Gap(8),
                  membersAsync.when(
                    loading: () => const Center(
                      child: Padding(
                        padding: EdgeInsets.all(8),
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                    ),
                    error: (err, _) => Text('Error: $err'),
                    data: (members) {
                      if (members.isEmpty) {
                        return Text(
                          'realmGroupNoMembers'.tr(),
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                        );
                      }
                      return Column(
                        children: [
                          for (final m in members)
                            ListTile(
                              dense: true,
                              contentPadding: EdgeInsets.zero,
                              leading: ProfilePictureWidget(
                                file: m.account?.profile.picture,
                                fallbackName: m.account?.nick ?? m.accountId,
                                radius: 16,
                              ),
                              title: Text(m.account?.nick ?? m.accountId),
                              subtitle: m.account != null
                                  ? Text('@${m.account!.name}')
                                  : null,
                              trailing: canManageGroups
                                  ? IconButton(
                                      tooltip: 'remove'.tr(),
                                      icon: const Icon(Symbols.close, size: 18),
                                      onPressed: () =>
                                          removeMember(m.accountId),
                                    )
                                  : null,
                            ),
                        ],
                      );
                    },
                  ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _RealmGroupEditorSheet extends HookConsumerWidget {
  final String realmSlug;
  final List<RealmGroup> existingGroups;
  final RealmGroup? group;

  const _RealmGroupEditorSheet({
    required this.realmSlug,
    required this.existingGroups,
    this.group,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isEditing = group != null;
    final nameController = useTextEditingController(text: group?.name ?? '');
    final descController = useTextEditingController(
      text: group?.description ?? '',
    );
    final selectedParentId = useState<String?>(group?.parentId);
    final isSaving = useState(false);

    final availableParents = existingGroups
        .where((g) => g.id != group?.id)
        .toList();

    return SheetScaffold(
      titleText: isEditing ? 'realmGroupEdit'.tr() : 'realmGroupCreate'.tr(),
      heightFactor: 0.65,
      child: SingleChildScrollView(
        padding: EdgeInsets.only(
          left: 16,
          right: 16,
          top: 16,
          bottom: MediaQuery.of(context).viewInsets.bottom + 16,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            TextField(
              controller: nameController,
              decoration: InputDecoration(labelText: 'name'.tr()),
            ),
            const Gap(12),
            TextField(
              controller: descController,
              maxLines: 3,
              decoration: InputDecoration(labelText: 'description'.tr()),
            ),
            const Gap(12),
            DropdownButtonFormField<String?>(
              value: availableParents.any((g) => g.id == selectedParentId.value)
                  ? selectedParentId.value
                  : null,
              decoration: InputDecoration(labelText: 'realmGroupParent'.tr()),
              items: [
                DropdownMenuItem<String?>(
                  value: null,
                  child: Text('none'.tr()),
                ),
                ...availableParents.map(
                  (g) => DropdownMenuItem<String?>(
                    value: g.id,
                    child: Text(g.name),
                  ),
                ),
              ],
              onChanged: (value) => selectedParentId.value = value,
            ),
            const Gap(16),
            FilledButton.icon(
              onPressed: isSaving.value
                  ? null
                  : () async {
                      final name = nameController.text.trim();
                      if (name.isEmpty) {
                        showSnackBar('Name is required.');
                        return;
                      }
                      isSaving.value = true;
                      try {
                        final client = ref.read(solarNetworkClientProvider);
                        final payload = <String, dynamic>{
                          'name': name,
                          'description': descController.text.trim().isEmpty
                              ? null
                              : descController.text.trim(),
                          'parent_id': selectedParentId.value,
                        };
                        if (isEditing) {
                          await client.realms.dio.patch(
                            '/stargate/realms/$realmSlug/groups/${group!.id}',
                            data: payload,
                          );
                        } else {
                          await client.realms.dio.post(
                            '/stargate/realms/$realmSlug/groups',
                            data: payload,
                          );
                        }
                        ref.invalidate(realmGroupsProvider(realmSlug));
                        if (context.mounted) Navigator.pop(context, true);
                      } catch (err) {
                        if (context.mounted) showErrorAlert(err);
                      } finally {
                        if (context.mounted) isSaving.value = false;
                      }
                    },
              icon: const Icon(Symbols.save),
              label: Text(isEditing ? 'saveChanges'.tr() : 'create'.tr()),
            ),
          ],
        ),
      ),
    );
  }
}
