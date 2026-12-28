import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/posts/pods/post_list.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:island/posts/widgets/compose/post_shared.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/realms/widgets/realm_label.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:styled_widget/styled_widget.dart';

String realmRoleLabel(int role) {
  if (role >= 100) return 'permissionOwner'.tr();
  if (role >= 50) return 'permissionModerator'.tr();
  if (role > 0) return '${'roleCustomRole'.tr()} ($role)';
  return 'permissionMember'.tr();
}

/// Overview header card for a realm (banner, avatar, name, visibility badges,
/// expandable description, and effective permissions summary for members).
class RealmBasisCard extends HookConsumerWidget {
  final SnRealm data;
  final String slug;
  final bool showJoinButton;
  final VoidCallback? onOpenManage;

  const RealmBasisCard({
    super.key,
    required this.data,
    required this.slug,
    this.showJoinButton = true,
    this.onOpenManage,
  });

  String _getFirstLine(String text) {
    final lines = text.split('\n');
    if (lines.isEmpty) return '';
    return lines.first.trim();
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isDescExpanded = useState(false);
    final theme = Theme.of(context);
    final realmIdentity = ref.watch(realmIdentityProvider(slug));
    final effectivePermsAsync = ref.watch(
      realmEffectivePermissionsProvider(slug),
    );

    return Card(
      margin: EdgeInsets.zero,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Stack(
            clipBehavior: Clip.none,
            children: [
              ClipRRect(
                borderRadius: const BorderRadius.vertical(
                  top: Radius.circular(12),
                ),
                child: AspectRatio(
                  aspectRatio: 16 / 7,
                  child: data.background != null
                      ? CloudImageWidget(
                          file: data.background!,
                          fit: BoxFit.cover,
                        )
                      : Container(color: theme.colorScheme.primaryContainer),
                ),
              ),
              Positioned(
                bottom: -24,
                left: 16,
                child: Container(
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: theme.colorScheme.surface,
                      width: 3,
                    ),
                  ),
                  child: ProfilePictureWidget(
                    file: data.picture,
                    radius: 32,
                    fallbackIcon: Symbols.group,
                  ),
                ),
              ),
            ],
          ),
          Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Gap(16),
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        data.name,
                        style: theme.textTheme.titleLarge?.copyWith(
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                    ),
                    if (!data.isPublic)
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 2,
                        ),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.secondaryContainer,
                          borderRadius: BorderRadius.circular(999),
                        ),
                        child: Text(
                          'private',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: theme.colorScheme.onSecondaryContainer,
                            fontWeight: FontWeight.w600,
                          ),
                        ).tr(),
                      ),
                  ],
                ),
                const Gap(4),
                if (data.description.isNotEmpty) ...[
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: AnimatedSwitcher(
                          duration: const Duration(milliseconds: 200),
                          child: isDescExpanded.value
                              ? MarkdownTextContent(
                                  content: data.description,
                                  key: const ValueKey('expanded'),
                                )
                              : Text(
                                  _getFirstLine(data.description),
                                  key: const ValueKey('collapsed'),
                                ),
                        ),
                      ),
                      if (data.description.contains('\n'))
                        InkWell(
                          onTap: () =>
                              isDescExpanded.value = !isDescExpanded.value,
                          child: Padding(
                            padding: const EdgeInsets.symmetric(horizontal: 4),
                            child: Text(
                              isDescExpanded.value
                                  ? 'collapse'.tr()
                                  : 'expand'.tr(),
                              style: theme.textTheme.labelMedium?.copyWith(
                                color: theme.colorScheme.primary,
                              ),
                            ),
                          ),
                        ),
                    ],
                  ),
                ],
                realmIdentity.when(
                  data: (identity) {
                    if (identity == null) {
                      if (!showJoinButton || !data.isCommunity) {
                        return const SizedBox.shrink();
                      }
                      return FilledButton.icon(
                        onPressed: () async {
                          try {
                            final client = ref.read(solarNetworkClientProvider);
                            await client.realms.joinRealm(slug);
                            ref.invalidate(realmIdentityProvider(slug));
                            ref.invalidate(
                              realmEffectivePermissionsProvider(slug),
                            );
                            ref.invalidate(myRealmEffectivePermissionsProvider);
                            ref.invalidate(realmOverviewProvider(slug));
                            ref.invalidate(realmsJoinedProvider);
                            showSnackBar('realmJoinSuccess'.tr());
                          } catch (err) {
                            showErrorAlert(err);
                          }
                        },
                        icon: const Icon(Symbols.add),
                        label: const Text('realmJoin').tr(),
                        style: const ButtonStyle(
                          visualDensity: VisualDensity(vertical: -2),
                        ),
                      ).padding(top: 12);
                    }

                    final effective =
                        effectivePermsAsync
                                .asData
                                ?.value
                                .permissions
                                .isNotEmpty ==
                            true
                        ? effectivePermsAsync.asData!.value
                        : RealmEffectivePermissions.fromRoleDefaults(
                            realmId: data.id,
                            accountId: identity.accountId,
                            roleLevel: identity.role,
                          );

                    return Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        RealmEffectivePermissionsWrap(
                          permissions: effective,
                        ).padding(top: 10),
                        if (onOpenManage != null &&
                            effective.hasManagementAccess) ...[
                          const Gap(12),
                          FilledButton.tonalIcon(
                            onPressed: onOpenManage,
                            icon: const Icon(Symbols.tune, size: 18),
                            label: Text('realmManage'.tr()),
                            style: const ButtonStyle(
                              visualDensity: VisualDensity(vertical: -2),
                            ),
                          ),
                        ],
                      ],
                    );
                  },
                  loading: () => const SizedBox(
                    height: 36,
                    child: Center(
                      child: SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                    ),
                  ).padding(top: 12),
                  error: (_, _) => const SizedBox.shrink(),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Renders permission state chips for the current user's resolved permissions
/// from LightHouse.
class RealmEffectivePermissionsWrap extends StatelessWidget {
  final RealmEffectivePermissions permissions;

  const RealmEffectivePermissionsWrap({super.key, required this.permissions});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final chips = <Widget>[];

    for (final desc in kRealmPermissionDescriptors) {
      final allowed = permissions.can(desc.key);
      // Always show content permissions (allowed or denied) so users clearly
      // see restrictions like disabled chat/posting; show mod/admin chips only
      // when granted.
      if (desc.category != RealmPermissionCategory.content && !allowed) {
        continue;
      }

      Color? accent;
      if (desc.key == RealmPermissionKey.realmManage) {
        accent = theme.colorScheme.error;
      } else if (desc.category == RealmPermissionCategory.moderation) {
        accent = theme.colorScheme.tertiary;
      } else if (desc.category == RealmPermissionCategory.administration) {
        accent = theme.colorScheme.primary;
      }

      chips.add(
        _PermissionChip(
          icon: desc.icon,
          label: desc.labelKey,
          allowed: allowed,
          accentColor: allowed ? accent : theme.colorScheme.outline,
        ),
      );
    }

    return Wrap(spacing: 6, runSpacing: 6, children: chips);
  }
}

class _PermissionChip extends StatelessWidget {
  final IconData icon;
  final String label;
  final bool allowed;
  final Color? accentColor;

  const _PermissionChip({
    required this.icon,
    required this.label,
    required this.allowed,
    this.accentColor,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color =
        accentColor ??
        (allowed ? theme.colorScheme.primary : theme.colorScheme.outline);

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: allowed ? 0.10 : 0.05),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(
          color: color.withValues(alpha: allowed ? 0.24 : 0.18),
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 4,
        children: [
          Icon(allowed ? icon : Symbols.block, size: 13, fill: 1, color: color),
          Text(
            label.tr(),
            style: TextStyle(
              fontSize: 10,
              color: color,
              fontWeight: FontWeight.w600,
              decoration: allowed ? null : TextDecoration.lineThrough,
            ),
          ),
        ],
      ),
    );
  }
}

class RealmExperienceCard extends StatelessWidget {
  const RealmExperienceCard({super.key, required this.identity});

  final SnRealmMember identity;

  @override
  Widget build(BuildContext context) {
    final progress = identity.levelingProgress.clamp(0.0, 1.0);
    final progressPercent = (progress * 100).toStringAsFixed(1);
    final accent = Theme.of(context).colorScheme.tertiary;

    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(16),
        gradient: LinearGradient(
          colors: [
            accent.withValues(alpha: 0.14),
            Theme.of(context).colorScheme.surfaceContainerLow,
          ],
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 10,
                  vertical: 4,
                ),
                decoration: BoxDecoration(
                  color: accent.withValues(alpha: 0.14),
                  borderRadius: BorderRadius.circular(999),
                ),
                child: Text(
                  'Lv ${identity.level}',
                  style: TextStyle(
                    color: accent,
                    fontWeight: FontWeight.w700,
                    fontSize: 13,
                  ),
                ),
              ),
              const Spacer(),
              Text(
                '$progressPercent%',
                style: Theme.of(context).textTheme.labelLarge?.copyWith(
                  color: accent,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ],
          ),
          const Gap(10),
          LinearProgressIndicator(
            value: progress,
            backgroundColor: Theme.of(
              context,
            ).colorScheme.surfaceContainerHighest,
            minHeight: 4,
            stopIndicatorColor: accent,
            color: accent,
          ).padding(horizontal: 2),
        ],
      ),
    );
  }
}

class RealmIdentityCard extends ConsumerWidget {
  final String realmSlug;
  final SnRealm realm;
  final SnRealmMember identity;

  const RealmIdentityCard({
    super.key,
    required this.realmSlug,
    required this.realm,
    required this.identity,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final account = ref.watch(userInfoProvider).value;

    return Card(
      margin: EdgeInsets.zero,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  'realmIdentity'.tr(),
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              IconButton(
                tooltip: 'actionEditRealmIdentity'.tr(),
                visualDensity: const VisualDensity(vertical: -3),
                onPressed: () {
                  showModalBottomSheet(
                    context: context,
                    isScrollControlled: true,
                    useRootNavigator: true,
                    builder: (_) => RealmIdentityEditorSheet(
                      realmSlug: realmSlug,
                      identity: identity,
                    ),
                  );
                },
                icon: const Icon(Symbols.edit),
              ),
              Container(
                decoration: BoxDecoration(
                  color: Theme.of(context).colorScheme.primaryContainer,
                  borderRadius: BorderRadius.circular(12),
                ),
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                child: Text(realmRoleLabel(identity.role))
                    .fontSize(10)
                    .textColor(
                      Theme.of(context).colorScheme.onPrimaryContainer,
                    ),
              ),
            ],
          ),
          const Gap(12),
          if (identity.nick?.isNotEmpty ?? false)
            account != null
                ? AccountName(
                    textOverride: identity.nick,
                    account: account,
                    style: Theme.of(context).textTheme.bodyLarge,
                  )
                : Text(
                    identity.nick ?? '',
                    style: Theme.of(context).textTheme.bodyLarge,
                  ),
          if (identity.bio?.isNotEmpty ?? false)
            Text(identity.bio!, style: Theme.of(context).textTheme.bodyMedium),
          if ((identity.bio?.isEmpty ?? true) &&
              (identity.nick?.isEmpty ?? true))
            Text(
              realm.boostLevel >= 1
                  ? 'noRealmSpecSet'.tr()
                  : 'realmBoostFunction'.tr(),
              style: Theme.of(context).textTheme.bodySmall,
            ),
          if (identity.label case final label?) ...[
            const Gap(12),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
              decoration: BoxDecoration(
                border: Border.all(
                  color: Theme.of(context).colorScheme.secondaryFixedDim,
                ),
                color: Theme.of(context).colorScheme.secondaryContainer,
                borderRadius: BorderRadius.circular(12),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 4,
                children: [
                  Row(
                    spacing: 4,
                    children: [
                      Icon(
                        Symbols.label,
                        size: 16,
                        fill: 1,
                        color: Theme.of(
                          context,
                        ).colorScheme.onSecondaryContainer,
                      ),
                      Text('realmLabel'.tr())
                          .fontSize(12)
                          .textColor(
                            Theme.of(context).colorScheme.onSecondaryContainer,
                          ),
                    ],
                  ),
                  Row(
                    spacing: 8,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (label.icon?.isNotEmpty ?? false) Text(label.icon!),
                      RealmLabelWidget(label: label, fontSize: 11),
                      if (label.description.isNotEmpty)
                        Expanded(
                          child: Text(
                            label.description,
                            style: Theme.of(context).textTheme.bodySmall,
                          ).padding(top: 2),
                        ),
                    ],
                  ),
                ],
              ),
            ),
          ],
          const Gap(12),
          RealmExperienceCard(identity: identity),
        ],
      ).padding(all: 16),
    );
  }
}

class RealmIdentityEditorSheet extends HookConsumerWidget {
  const RealmIdentityEditorSheet({
    super.key,
    required this.realmSlug,
    required this.identity,
  });

  final String realmSlug;
  final SnRealmMember identity;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final nickController = useTextEditingController(text: identity.nick ?? '');
    final bioController = useTextEditingController(text: identity.bio ?? '');

    return SheetScaffold(
      heightFactor: 0.6,
      titleText: 'Edit Realm Identity',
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
              controller: nickController,
              maxLength: 1024,
              decoration: InputDecoration(labelText: 'nickname'.tr()),
            ),
            const Gap(12),
            TextField(
              controller: bioController,
              maxLines: 4,
              maxLength: 4096,
              decoration: InputDecoration(labelText: 'bio'.tr()),
            ),
            const Gap(16),
            Row(
              spacing: 12,
              children: [
                Expanded(
                  child: FilledButton.icon(
                    onPressed: () async {
                      try {
                        final client = ref.read(solarNetworkClientProvider);
                        await client.realms.updateMyMembership(
                          slug: realmSlug,
                          data: {
                            'nick': nickController.text.trim().isEmpty
                                ? null
                                : nickController.text.trim(),
                            'bio': bioController.text.trim().isEmpty
                                ? null
                                : bioController.text.trim(),
                          },
                        );
                        ref.invalidate(realmIdentityProvider(realmSlug));
                        ref.invalidate(
                          realmMemberListNotifierProvider(realmSlug),
                        );
                        if (context.mounted) {
                          showSnackBar('saveChanges'.tr());
                          Navigator.pop(context, true);
                        }
                      } catch (err) {
                        showErrorAlert(err);
                      }
                    },
                    icon: const Icon(Symbols.save),
                    label: const Text('saveChanges').tr(),
                  ),
                ),
                OutlinedButton.icon(
                  onPressed:
                      identity.nick?.isNotEmpty != true &&
                          identity.bio?.isNotEmpty != true
                      ? null
                      : () async {
                          final confirm = await showConfirmAlert(
                            'clearRealmIdentityHint'.tr(),
                            'clearRealmIdentity'.tr(),
                            isDanger: true,
                          );
                          if (confirm != true) return;
                          try {
                            final client = ref.read(solarNetworkClientProvider);
                            await client.realms.dio.delete(
                              '/stargate/realms/$realmSlug/members/me/profile',
                            );
                            ref.invalidate(realmIdentityProvider(realmSlug));
                            ref.invalidate(
                              realmMemberListNotifierProvider(realmSlug),
                            );
                            if (context.mounted) {
                              showSnackBar('cleared'.tr());
                              Navigator.pop(context, true);
                            }
                          } catch (err) {
                            showErrorAlert(err);
                          }
                        },
                  icon: const Icon(Symbols.delete_forever),
                  label: const Text('clear').tr(),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class RealmPinnedPostsCard extends HookConsumerWidget {
  final String realmSlug;

  const RealmPinnedPostsCard({super.key, required this.realmSlug});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final provider = postListProvider(
      PostListQueryConfig(
        id: 'realm-$realmSlug-pinned',
        initialFilter: PostListQuery(realm: realmSlug, pinned: true),
      ),
    );
    final pinnedPosts = ref.watch(provider);
    final pageController = usePageController();
    final currentPage = useState(0);

    useEffect(() {
      void listener() {
        currentPage.value = pageController.page?.round() ?? 0;
      }

      pageController.addListener(listener);
      return () => pageController.removeListener(listener);
    }, [pageController]);

    return pinnedPosts.when(
      data: (data) {
        if (data.items.isEmpty) {
          return const SizedBox.shrink();
        }

        final contentWidget = Theme(
          data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
          child: ExpansionTile(
            initiallyExpanded: true,
            leading: const Icon(Symbols.push_pin),
            title: Text('pinnedPosts'.tr()),
            shape: const RoundedRectangleBorder(
              borderRadius: BorderRadius.all(Radius.circular(8)),
            ),
            collapsedShape: const RoundedRectangleBorder(
              borderRadius: BorderRadius.all(Radius.circular(8)),
            ),
            children: [
              SizedBox(
                height: 400,
                child: Stack(
                  children: [
                    PageView.builder(
                      controller: pageController,
                      itemCount: data.items.length,
                      itemBuilder: (context, index) {
                        return Padding(
                          padding: const EdgeInsets.all(8),
                          child: SingleChildScrollView(
                            child: PostRowSurface(
                              child: PostActionableItem(
                                item: data.items[index],
                              ),
                            ),
                          ),
                        );
                      },
                    ),
                    Positioned(
                      bottom: 16,
                      left: 0,
                      right: 0,
                      child: Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: List.generate(
                          data.items.length,
                          (index) => AnimatedContainer(
                            duration: const Duration(milliseconds: 200),
                            margin: const EdgeInsets.symmetric(horizontal: 4),
                            width: 8,
                            height: 8,
                            decoration: BoxDecoration(
                              shape: BoxShape.circle,
                              color: index == currentPage.value
                                  ? Theme.of(context).colorScheme.primary
                                  : Theme.of(context).colorScheme.primary
                                        .withValues(alpha: 0.5),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        );

        if (!isWideScreen(context)) {
          return Card(
            margin: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
            child: contentWidget,
          );
        }

        return Card.outlined(
          margin: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
          color: Theme.of(context).colorScheme.surfaceContainerLow,
          child: contentWidget,
        );
      },
      loading: () => const SizedBox.shrink(),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}
