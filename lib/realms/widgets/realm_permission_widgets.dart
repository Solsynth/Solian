import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

/// Role-tier grant management tab aligned with LightHouse's grant API
/// (`GET/PUT /stargate/realms/:slug/permissions/grants/roles`).
class RealmRolePermissionsTab extends HookConsumerWidget {
  final String realmSlug;
  final bool canEdit;

  const RealmRolePermissionsTab({
    super.key,
    required this.realmSlug,
    required this.canEdit,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final roleGrantsAsync = ref.watch(realmRoleGrantsProvider(realmSlug));
    final selectedRole = useState<int>(0);
    final isSaving = useState(false);

    // Local editable draft map: roleLevel -> (permissionKey -> 'allow' | 'deny' | null)
    final drafts = useState<Map<int, Map<String, String?>>>({});
    final dirty = useState(false);

    useEffect(() {
      final list = roleGrantsAsync.asData?.value;
      if (list == null) return null;
      final next = <int, Map<String, String?>>{0: {}, 50: {}, 100: {}};
      for (final entry in list) {
        next[entry.roleLevel] = {
          for (final grant in entry.grants) grant.key: grant.effect,
        };
      }
      drafts.value = next;
      dirty.value = false;
      return null;
    }, [roleGrantsAsync.asData?.value]);

    void setEffect(int roleLevel, String key, String? effect) {
      final updated = <int, Map<String, String?>>{
        for (final entry in drafts.value.entries)
          entry.key: Map<String, String?>.from(entry.value),
      };
      final roleMap = updated.putIfAbsent(roleLevel, () => {});
      if (effect == null) {
        roleMap.remove(key);
      } else {
        roleMap[key] = effect;
      }
      drafts.value = updated;
      dirty.value = true;
    }

    Future<void> saveCurrentRole() async {
      final level = selectedRole.value;
      if (level >= 100 || isSaving.value) return;
      isSaving.value = true;
      try {
        final client = ref.read(solarNetworkClientProvider);
        final roleMap = drafts.value[level] ?? const <String, String?>{};
        final grants = [
          for (final entry in roleMap.entries)
            if (entry.value != null) {'key': entry.key, 'effect': entry.value},
        ];
        await client.realms.dio.put(
          '/stargate/realms/$realmSlug/permissions/grants/roles/$level',
          data: {'grants': grants},
        );
        ref.invalidate(realmRoleGrantsProvider(realmSlug));
        ref.invalidate(realmEffectivePermissionsProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
        dirty.value = false;
        if (context.mounted) showSnackBar('saveChanges'.tr());
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      } finally {
        if (context.mounted) isSaving.value = false;
      }
    }

    return roleGrantsAsync.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (err, _) => Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text('Error: $err', style: theme.textTheme.bodyMedium),
              const Gap(12),
              FilledButton.tonal(
                onPressed: () =>
                    ref.invalidate(realmRoleGrantsProvider(realmSlug)),
                child: Text('retry'.tr()),
              ),
            ],
          ),
        ),
      ),
      data: (_) {
        final roleLevel = selectedRole.value;
        final isOwnerTier = roleLevel >= 100;
        final roleMap = drafts.value[roleLevel] ?? const <String, String?>{};

        Widget buildCategorySection(
          String titleKey,
          RealmPermissionCategory category,
          Color accent,
        ) {
          final items = kRealmPermissionDescriptors
              .where((d) => d.category == category)
              .toList();
          return Card(
            margin: const EdgeInsets.only(bottom: 12),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    titleKey.tr(),
                    style: theme.textTheme.titleSmall?.copyWith(
                      color: accent,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const Gap(8),
                  for (final desc in items)
                    _GrantTriStateRow(
                      descriptor: desc,
                      effect: roleMap[desc.key],
                      defaultAllowed: desc.defaultForRole(roleLevel),
                      lockedAllow: isOwnerTier,
                      enabled: canEdit && !isOwnerTier,
                      onChanged: (next) => setEffect(roleLevel, desc.key, next),
                    ),
                ],
              ),
            ),
          );
        }

        return ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: colorScheme.primaryContainer.withValues(alpha: 0.3),
                borderRadius: BorderRadius.circular(12),
              ),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Icon(Symbols.shield, size: 18, color: colorScheme.primary),
                  const Gap(10),
                  Expanded(
                    child: Text(
                      'realmPermissionsHierarchyHint'.tr(),
                      style: theme.textTheme.bodySmall,
                    ),
                  ),
                ],
              ),
            ),
            const Gap(14),
            SegmentedButton<int>(
              segments: [
                ButtonSegment<int>(
                  value: 0,
                  icon: const Icon(Symbols.person, size: 18),
                  label: Text('permissionMember'.tr()),
                ),
                ButtonSegment<int>(
                  value: 50,
                  icon: const Icon(Symbols.shield_person, size: 18),
                  label: Text('permissionModerator'.tr()),
                ),
                ButtonSegment<int>(
                  value: 100,
                  icon: const Icon(Symbols.crown, size: 18),
                  label: Text('permissionOwner'.tr()),
                ),
              ],
              selected: {roleLevel},
              onSelectionChanged: (selection) {
                if (selection.isNotEmpty) {
                  selectedRole.value = selection.first;
                }
              },
            ),
            const Gap(14),
            if (isOwnerTier)
              Container(
                margin: const EdgeInsets.only(bottom: 12),
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: colorScheme.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Text(
                  'realmOwnerPermissionsLockedHint'.tr(),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            buildCategorySection(
              'realmPermCategoryContent',
              RealmPermissionCategory.content,
              colorScheme.primary,
            ),
            buildCategorySection(
              'realmPermCategoryModeration',
              RealmPermissionCategory.moderation,
              colorScheme.tertiary,
            ),
            buildCategorySection(
              'realmPermCategoryAdministration',
              RealmPermissionCategory.administration,
              colorScheme.error,
            ),
            if (canEdit && !isOwnerTier) ...[
              const Gap(4),
              Row(
                spacing: 12,
                children: [
                  Expanded(
                    child: FilledButton.icon(
                      onPressed: isSaving.value ? null : saveCurrentRole,
                      icon: isSaving.value
                          ? SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                color: colorScheme.onPrimary,
                              ),
                            )
                          : const Icon(Symbols.save),
                      label: Text('saveChanges'.tr()),
                    ),
                  ),
                  OutlinedButton.icon(
                    onPressed: isSaving.value
                        ? null
                        : () {
                            final updated = <int, Map<String, String?>>{
                              for (final entry in drafts.value.entries)
                                entry.key: Map<String, String?>.from(
                                  entry.value,
                                ),
                            };
                            updated[roleLevel] = {};
                            drafts.value = updated;
                            dirty.value = true;
                          },
                    icon: const Icon(Symbols.restart_alt),
                    label: Text('resetToDefault'.tr()),
                  ),
                ],
              ),
            ],
            const Gap(24),
          ],
        );
      },
    );
  }
}

/// Reusable bottom sheet for editing permission grants on either a user or a
/// group (`PUT /stargate/realms/:slug/permissions/grants/users/:accountId` or
/// `PUT /stargate/realms/:slug/permissions/grants/groups/:groupId`).
class RealmGrantEditorSheet extends HookConsumerWidget {
  final String realmSlug;
  final String subjectTitle;
  final String? accountId;
  final String? groupId;

  const RealmGrantEditorSheet.user({
    super.key,
    required this.realmSlug,
    required this.subjectTitle,
    required String this.accountId,
  }) : groupId = null;

  const RealmGrantEditorSheet.group({
    super.key,
    required this.realmSlug,
    required this.subjectTitle,
    required String this.groupId,
  }) : accountId = null;

  bool get _isUser => accountId != null;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final grantsAsync = _isUser
        ? ref.watch(
            realmUserGrantsProvider((slug: realmSlug, accountId: accountId!)),
          )
        : ref.watch(
            realmGroupGrantsProvider((slug: realmSlug, groupId: groupId!)),
          );

    final draft = useState<Map<String, String?>>({});
    final initialized = useState(false);
    final isSaving = useState(false);

    useEffect(() {
      final list = grantsAsync.asData?.value;
      if (list == null || initialized.value) return null;
      draft.value = {for (final g in list) g.key: g.effect};
      initialized.value = true;
      return null;
    }, [grantsAsync.asData?.value]);

    Future<void> save(Map<String, String?> map) async {
      if (isSaving.value) return;
      isSaving.value = true;
      try {
        final client = ref.read(solarNetworkClientProvider);
        final grants = [
          for (final entry in map.entries)
            if (entry.value != null) {'key': entry.key, 'effect': entry.value},
        ];
        final path = _isUser
            ? '/stargate/realms/$realmSlug/permissions/grants/users/$accountId'
            : '/stargate/realms/$realmSlug/permissions/grants/groups/$groupId';
        await client.realms.dio.put(path, data: {'grants': grants});
        if (_isUser) {
          ref.invalidate(
            realmUserGrantsProvider((slug: realmSlug, accountId: accountId!)),
          );
        } else {
          ref.invalidate(
            realmGroupGrantsProvider((slug: realmSlug, groupId: groupId!)),
          );
        }
        ref.invalidate(realmEffectivePermissionsProvider(realmSlug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
        if (context.mounted) {
          showSnackBar('saveChanges'.tr());
          Navigator.pop(context, true);
        }
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      } finally {
        if (context.mounted) isSaving.value = false;
      }
    }

    return SheetScaffold(
      titleText: '${'permissions'.tr()} · $subjectTitle',
      heightFactor: 0.85,
      child: grantsAsync.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (err, _) => Center(child: Text('Error: $err')),
        data: (_) => Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: colorScheme.primaryContainer.withValues(alpha: 0.3),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Text(
                  'permissionOverrideHint'.tr(),
                  style: theme.textTheme.bodySmall,
                ),
              ),
              const Gap(12),
              Expanded(
                child: ListView(
                  children: [
                    for (final desc in kRealmPermissionDescriptors)
                      _GrantTriStateRow(
                        descriptor: desc,
                        effect: draft.value[desc.key],
                        defaultAllowed: null,
                        lockedAllow: false,
                        enabled: !isSaving.value,
                        onChanged: (next) {
                          final nextMap = Map<String, String?>.from(
                            draft.value,
                          );
                          if (next == null) {
                            nextMap.remove(desc.key);
                          } else {
                            nextMap[desc.key] = next;
                          }
                          draft.value = nextMap;
                        },
                      ),
                  ],
                ),
              ),
              const Gap(12),
              Row(
                spacing: 12,
                children: [
                  Expanded(
                    child: FilledButton.icon(
                      onPressed: isSaving.value
                          ? null
                          : () => save(draft.value),
                      icon: const Icon(Symbols.save),
                      label: Text('saveChanges'.tr()),
                    ),
                  ),
                  OutlinedButton.icon(
                    onPressed: isSaving.value ? null : () => save(const {}),
                    icon: const Icon(Symbols.clear_all),
                    label: Text('clear'.tr()),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _GrantTriStateRow extends StatelessWidget {
  final RealmPermissionDescriptor descriptor;
  final String? effect; // null = inherit, 'allow', 'deny'
  final bool? defaultAllowed;
  final bool lockedAllow;
  final bool enabled;
  final ValueChanged<String?> onChanged;

  const _GrantTriStateRow({
    required this.descriptor,
    required this.effect,
    required this.defaultAllowed,
    required this.lockedAllow,
    required this.enabled,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final effectiveChoice = lockedAllow
        ? RealmGrantEffect.allow
        : (effect ?? 'inherit');

    String subtitle() {
      if (lockedAllow) return 'allowed'.tr();
      if (effect == RealmGrantEffect.allow) return 'allowed'.tr();
      if (effect == RealmGrantEffect.deny) return 'denied'.tr();
      if (defaultAllowed != null) {
        return '${'default'.tr()} (${defaultAllowed! ? 'allowed'.tr() : 'denied'.tr()})';
      }
      return 'default'.tr();
    }

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        children: [
          Icon(descriptor.icon, size: 19, fill: 1, color: colorScheme.primary),
          const Gap(10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  descriptor.labelKey.tr(),
                  style: theme.textTheme.bodyMedium,
                ),
                Text(
                  subtitle(),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: effectiveChoice == RealmGrantEffect.allow
                        ? Colors.green
                        : effectiveChoice == RealmGrantEffect.deny
                        ? colorScheme.error
                        : colorScheme.onSurfaceVariant,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ],
            ),
          ),
          const Gap(8),
          SegmentedButton<String>(
            showSelectedIcon: false,
            style: const ButtonStyle(
              visualDensity: VisualDensity(horizontal: -3, vertical: -3),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            ),
            segments: [
              ButtonSegment<String>(
                value: 'inherit',
                tooltip: 'default'.tr(),
                icon: const Icon(Symbols.horizontal_rule, size: 16),
              ),
              ButtonSegment<String>(
                value: RealmGrantEffect.allow,
                tooltip: 'allowed'.tr(),
                icon: const Icon(Symbols.check, size: 16),
              ),
              ButtonSegment<String>(
                value: RealmGrantEffect.deny,
                tooltip: 'denied'.tr(),
                icon: const Icon(Symbols.close, size: 16),
              ),
            ],
            selected: {effectiveChoice},
            onSelectionChanged: enabled
                ? (selection) {
                    if (selection.isEmpty) return;
                    final value = selection.first;
                    onChanged(value == 'inherit' ? null : value);
                  }
                : null,
          ),
        ],
      ),
    );
  }
}
