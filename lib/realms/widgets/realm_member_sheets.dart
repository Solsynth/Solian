import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_pfc.dart';
import 'package:island/accounts/widgets/account/account_picker.dart';
import 'package:island/accounts/widgets/account/status.dart';
import 'package:island/core/network.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/widgets/realm_identity_widgets.dart';
import 'package:island/realms/widgets/realm_label.dart';
import 'package:island/realms/widgets/realm_permission_widgets.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/pagination_list.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:styled_widget/styled_widget.dart';

/// Shared member list body used both in the quick bottom sheet from
/// `RealmDetailScreen` and in the Members tab of `RealmManageScreen`.
class RealmMembersBrowser extends HookConsumerWidget {
  final String realmSlug;
  final bool showManagementActions;
  final bool showCloseButton;

  const RealmMembersBrowser({
    super.key,
    required this.realmSlug,
    this.showManagementActions = true,
    this.showCloseButton = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final memberListProvider = realmMemberListNotifierProvider(realmSlug);
    final memberListState = ref.watch(memberListProvider);
    final memberListNotifier = ref.read(memberListProvider.notifier);
    final realmIdentity = ref.watch(realmIdentityProvider(realmSlug));
    final effectivePermsAsync = ref.watch(
      realmEffectivePermissionsProvider(realmSlug),
    );
    final realmLabels = ref.watch(realmLabelsProvider(realmSlug));

    final searchController = useTextEditingController(
      text: memberListNotifier.currentFilter.accountName ?? '',
    );
    useListenable(searchController);
    final selectedLabelId = useState<String?>(
      memberListNotifier.currentFilter.labelId,
    );
    final currentFilter = memberListNotifier.currentFilter.normalized();

    final identity = realmIdentity.asData?.value;
    final effectivePerms =
        effectivePermsAsync.asData?.value.permissions.isNotEmpty == true
        ? effectivePermsAsync.asData!.value
        : identity != null
        ? RealmEffectivePermissions.fromRoleDefaults(
            realmId: identity.realmId,
            accountId: identity.accountId,
            roleLevel: identity.role,
          )
        : const RealmEffectivePermissions.empty();

    String? selectedLabelName() {
      return realmLabels.maybeWhen(
        data: (labels) {
          for (final label in labels) {
            if (label.id == currentFilter.labelId) return label.name;
          }
          return null;
        },
        orElse: () => null,
      );
    }

    Future<void> applyMemberFilter() async {
      final nextFilter = RealmMemberListFilter(
        accountName: searchController.text,
        labelId: selectedLabelId.value,
      ).normalized();
      await memberListNotifier.applyFilter(nextFilter);
    }

    Future<void> refreshMemberList({bool refreshIdentity = false}) async {
      await memberListNotifier.refresh();
      if (refreshIdentity) {
        ref.invalidate(realmIdentityProvider(realmSlug));
      }
    }

    Future<void> clearMemberFilters() async {
      searchController.clear();
      selectedLabelId.value = null;
      await memberListNotifier.applyFilter(const RealmMemberListFilter());
    }

    Future<void> invitePerson() async {
      final result = await showModalBottomSheet(
        isScrollControlled: true,
        useRootNavigator: true,
        context: context,
        builder: (context) => const AccountPickerSheet(),
      );
      if (result == null) return;
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.dio.post(
          '/stargate/realms/invites/$realmSlug',
          data: {'related_user_id': result.id, 'role': 0},
        );
        await refreshMemberList(refreshIdentity: true);
      } catch (err) {
        showErrorAlert(err);
      }
    }

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.only(
            top: 16,
            left: 16,
            right: 16,
            bottom: 12,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Text(
                    'members'.plural(memberListState.value?.totalCount ?? 0),
                    style: Theme.of(context).textTheme.titleLarge?.copyWith(
                      fontWeight: FontWeight.w600,
                      letterSpacing: -0.3,
                    ),
                  ),
                  const Spacer(),
                  if (effectivePerms.canInviteMembers)
                    IconButton(
                      tooltip: 'invite'.tr(),
                      icon: const Icon(Symbols.person_add),
                      onPressed: invitePerson,
                      style: IconButton.styleFrom(
                        minimumSize: const Size(36, 36),
                      ),
                    ),
                  IconButton(
                    icon: const Icon(Symbols.refresh),
                    onPressed: refreshMemberList,
                  ),
                  if (showCloseButton)
                    IconButton(
                      icon: const Icon(Symbols.close),
                      onPressed: () => Navigator.pop(context),
                      style: IconButton.styleFrom(
                        minimumSize: const Size(36, 36),
                      ),
                    ),
                ],
              ),
              const Gap(12),
              SearchBar(
                controller: searchController,
                hintText: 'Search member account',
                leading: const Icon(Symbols.search),
                padding: WidgetStateProperty.all(
                  const EdgeInsets.symmetric(horizontal: 16, vertical: 0),
                ),
                trailing: [
                  realmLabels.when(
                    loading: () => const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                    error: (_, _) => IconButton(
                      tooltip: 'Retry labels',
                      icon: const Icon(Symbols.sync_problem),
                      onPressed: () =>
                          ref.invalidate(realmLabelsProvider(realmSlug)),
                    ),
                    data: (labels) => PopupMenuButton<String?>(
                      tooltip: 'Filter by label',
                      initialValue: selectedLabelId.value,
                      onSelected: (value) async {
                        selectedLabelId.value = value;
                        await applyMemberFilter();
                      },
                      itemBuilder: (context) => [
                        const PopupMenuItem<String?>(
                          value: null,
                          child: Text('All labels'),
                        ),
                        ...labels.map(
                          (label) => PopupMenuItem<String?>(
                            value: label.id,
                            child: Row(
                              children: [
                                if (selectedLabelId.value == label.id)
                                  const Icon(Symbols.check, size: 18)
                                else
                                  const SizedBox(width: 18),
                                const Gap(8),
                                Expanded(child: Text(label.name)),
                              ],
                            ),
                          ),
                        ),
                      ],
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 8),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              Symbols.label,
                              size: 20,
                              color: currentFilter.labelId != null
                                  ? Theme.of(context).colorScheme.primary
                                  : Theme.of(
                                      context,
                                    ).colorScheme.onSurfaceVariant,
                            ),
                            if (currentFilter.labelId != null) ...[
                              const Gap(6),
                              Text(
                                selectedLabelName() ?? 'Label',
                                style: Theme.of(context).textTheme.labelLarge
                                    ?.copyWith(
                                      color: Theme.of(
                                        context,
                                      ).colorScheme.primary,
                                    ),
                              ),
                            ],
                          ],
                        ),
                      ),
                    ),
                  ),
                  if (searchController.text.isNotEmpty)
                    IconButton(
                      icon: const Icon(Symbols.close),
                      onPressed: () async {
                        searchController.clear();
                        await applyMemberFilter();
                      },
                    ),
                  if (currentFilter.hasFilters)
                    IconButton(
                      tooltip: 'Clear filters',
                      icon: const Icon(Symbols.filter_alt_off),
                      onPressed: clearMemberFilters,
                    ),
                ],
                onSubmitted: (_) => applyMemberFilter(),
              ),
              if (currentFilter.hasFilters) ...[
                const Gap(10),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    if (currentFilter.accountName != null)
                      InputChip(
                        label: Text('Name: ${currentFilter.accountName}'),
                        onDeleted: () async {
                          searchController.clear();
                          await applyMemberFilter();
                        },
                      ),
                    if (currentFilter.labelId != null)
                      InputChip(
                        label: Text(selectedLabelName() ?? 'Label'),
                        avatar: const Icon(Symbols.label, size: 18),
                        onDeleted: () async {
                          selectedLabelId.value = null;
                          await applyMemberFilter();
                        },
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
        Expanded(
          child: PaginationList(
            provider: memberListProvider,
            notifier: memberListProvider.notifier,
            itemBuilder: (context, index, member) {
              final isOwnerTarget = member.role >= 100;
              return ListTile(
                contentPadding: const EdgeInsets.only(left: 16, right: 12),
                leading: AccountPfcRegion(
                  uname: member.account!.name,
                  child: ProfilePictureWidget(
                    file: member.account!.profile.picture,
                    fallbackName: member.account!.nick,
                  ),
                ),
                title: Row(
                  spacing: 6,
                  children: [
                    Flexible(
                      child: Text(
                        member.account!.nick,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                    if (member.status != null)
                      Flexible(
                        child: AccountStatusLabel(status: member.status!),
                      ),
                    if (member.label != null)
                      RealmLabelWidget(label: member.label!, fontSize: 10),
                    if (member.joinedAt == null)
                      const Icon(Symbols.pending_actions, size: 20),
                  ],
                ),
                subtitle: Row(
                  children: [
                    Text(realmRoleLabel(member.role)),
                    const Text('·').bold().padding(horizontal: 6),
                    Expanded(child: Text('@${member.account!.name}')),
                  ],
                ),
                trailing: showManagementActions && !isOwnerTarget
                    ? Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          if (effectivePerms.canManageLabels)
                            IconButton(
                              tooltip: 'Assign Label',
                              icon: const Icon(Symbols.label),
                              onPressed: () {
                                showModalBottomSheet(
                                  isScrollControlled: true,
                                  useRootNavigator: true,
                                  context: context,
                                  builder: (context) => RealmMemberLabelSheet(
                                    realmSlug: realmSlug,
                                    member: member,
                                  ),
                                ).then((value) {
                                  if (value != null) {
                                    refreshMemberList(refreshIdentity: true);
                                  }
                                });
                              },
                            ),
                          if (effectivePerms.canManageRealm)
                            IconButton(
                              icon: const Icon(Symbols.shield),
                              tooltip: 'permissions'.tr(),
                              onPressed: () {
                                showModalBottomSheet(
                                  isScrollControlled: true,
                                  useRootNavigator: true,
                                  context: context,
                                  builder: (context) =>
                                      RealmGrantEditorSheet.user(
                                        realmSlug: realmSlug,
                                        subjectTitle:
                                            member.account?.nick ??
                                            member.accountId,
                                        accountId: member.accountId,
                                      ),
                                ).then((value) {
                                  if (value != null) refreshMemberList();
                                });
                              },
                            ),
                          if (effectivePerms.canChangeMemberRole)
                            IconButton(
                              tooltip: 'changeRole'.tr(),
                              icon: const Icon(Symbols.edit),
                              onPressed: () {
                                showModalBottomSheet(
                                  isScrollControlled: true,
                                  useRootNavigator: true,
                                  context: context,
                                  builder: (context) => RealmMemberRoleSheet(
                                    realmSlug: realmSlug,
                                    member: member,
                                  ),
                                ).then((value) {
                                  if (value != null) refreshMemberList();
                                });
                              },
                            ),
                          if (effectivePerms.canRemoveMembers)
                            IconButton(
                              tooltip: 'removeRealmMember'.tr(),
                              icon: const Icon(Symbols.delete),
                              onPressed: () {
                                showConfirmAlert(
                                  'removeRealmMemberHint'.tr(),
                                  'removeRealmMember'.tr(),
                                  isDanger: true,
                                ).then((confirm) async {
                                  if (confirm != true) return;
                                  try {
                                    final client = ref.read(
                                      solarNetworkClientProvider,
                                    );
                                    await client.realms.kickMember(
                                      slug: realmSlug,
                                      accountId: member.accountId,
                                    );
                                    await refreshMemberList(
                                      refreshIdentity: true,
                                    );
                                  } catch (err) {
                                    showErrorAlert(err);
                                  }
                                });
                              },
                            ),
                        ],
                      )
                    : null,
              );
            },
          ),
        ),
      ],
    );
  }
}

class RealmMemberListSheet extends StatelessWidget {
  final String realmSlug;
  const RealmMemberListSheet({super.key, required this.realmSlug});

  @override
  Widget build(BuildContext context) {
    return Container(
      constraints: BoxConstraints(
        maxHeight: MediaQuery.of(context).size.height * 0.8,
      ),
      child: RealmMembersBrowser(
        realmSlug: realmSlug,
        showManagementActions: false,
        showCloseButton: true,
      ),
    );
  }
}

class RealmMemberRoleSheet extends HookConsumerWidget {
  final String realmSlug;
  final SnRealmMember member;

  const RealmMemberRoleSheet({
    super.key,
    required this.realmSlug,
    required this.member,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final roleController = useTextEditingController(
      text: member.role.toString(),
    );
    final theme = Theme.of(context);

    return Container(
      padding: EdgeInsets.only(
        bottom: MediaQuery.of(context).viewInsets.bottom,
      ),
      child: SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.only(
                top: 16,
                left: 20,
                right: 16,
                bottom: 12,
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      'memberRoleEdit'.tr(args: [member.account!.name]),
                      style: theme.textTheme.headlineSmall?.copyWith(
                        fontWeight: FontWeight.w600,
                        letterSpacing: -0.5,
                      ),
                    ),
                  ),
                  IconButton(
                    icon: const Icon(Symbols.close),
                    onPressed: () => Navigator.pop(context),
                    style: IconButton.styleFrom(
                      minimumSize: const Size(36, 36),
                    ),
                  ),
                ],
              ),
            ),
            const Divider(height: 1),
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 16, horizontal: 24),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  SegmentedButton<int>(
                    segments: [
                      ButtonSegment<int>(
                        value: 0,
                        label: Text('permissionMember'.tr()),
                      ),
                      ButtonSegment<int>(
                        value: 50,
                        label: Text('permissionModerator'.tr()),
                      ),
                    ],
                    selected: {
                      int.tryParse(roleController.text) == 50 ? 50 : 0,
                    },
                    onSelectionChanged: (sel) {
                      if (sel.isNotEmpty) {
                        roleController.text = sel.first.toString();
                      }
                    },
                  ),
                  const Gap(14),
                  TextField(
                    controller: roleController,
                    keyboardType: TextInputType.number,
                    decoration: InputDecoration(
                      labelText: 'memberRole'.tr(),
                      helperText: 'memberRoleHint'.tr(),
                    ),
                    onTapOutside: (_) => FocusScope.of(context).unfocus(),
                  ),
                  const Gap(16),
                  FilledButton.icon(
                    onPressed: () async {
                      try {
                        final newRole = int.parse(roleController.text.trim());
                        if (newRole < 0 || newRole > 100) {
                          throw 'Role must be between 0 and 100';
                        }

                        final client = ref.read(solarNetworkClientProvider);
                        await client.realms.updateMemberRole(
                          slug: realmSlug,
                          accountId: member.accountId,
                          role: newRole,
                        );

                        if (context.mounted) Navigator.pop(context, true);
                      } catch (err) {
                        showErrorAlert(err);
                      }
                    },
                    icon: const Icon(Symbols.save),
                    label: const Text('saveChanges').tr(),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class RealmMemberLabelSheet extends HookConsumerWidget {
  const RealmMemberLabelSheet({
    super.key,
    required this.realmSlug,
    required this.member,
  });

  final String realmSlug;
  final SnRealmMember member;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final labels = ref.watch(realmLabelsProvider(realmSlug));
    final selectedLabelId = useState<String?>(member.label?.id);

    return SheetScaffold(
      titleText: 'Assign Label',
      heightFactor: 0.5,
      child: labels.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text('Error: $error')),
        data: (items) => Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                member.account?.nick ?? member.accountId,
                style: Theme.of(context).textTheme.titleMedium,
              ),
              const Gap(12),
              DropdownButtonFormField<String?>(
                value: items.any((l) => l.id == selectedLabelId.value)
                    ? selectedLabelId.value
                    : null,
                decoration: const InputDecoration(labelText: 'Label'),
                items: [
                  const DropdownMenuItem<String?>(
                    value: null,
                    child: Text('No label'),
                  ),
                  ...items.map(
                    (label) => DropdownMenuItem<String?>(
                      value: label.id,
                      child: Text(label.name),
                    ),
                  ),
                ],
                onChanged: (value) => selectedLabelId.value = value,
              ),
              const Gap(16),
              FilledButton.icon(
                onPressed: () async {
                  try {
                    final client = ref.read(solarNetworkClientProvider);
                    await client.realms.assignLabel(
                      slug: realmSlug,
                      accountId: member.accountId,
                      labelId: selectedLabelId.value,
                    );
                    if (context.mounted) Navigator.pop(context, true);
                  } catch (err) {
                    showErrorAlert(err);
                  }
                },
                icon: const Icon(Symbols.save),
                label: const Text('saveChanges').tr(),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
