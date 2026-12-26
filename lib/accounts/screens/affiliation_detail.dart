import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/screens/affiliations.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final affiliationSpellProvider = FutureProvider.autoDispose
    .family<SnAffiliationSpell, String>((ref, id) async {
      final client = ref.watch(solarNetworkClientProvider);
      return client.accounts.getAffiliationSpell(id);
    });

enum _DetailSpellStatus { active, used, expired }

_DetailSpellStatus _resolveDetailSpellStatus(SnAffiliationSpell spell) {
  if (spell.affectedAt != null) return _DetailSpellStatus.used;
  if (spell.expiresAt != null && !spell.expiresAt!.isAfter(DateTime.now())) {
    return _DetailSpellStatus.expired;
  }
  return _DetailSpellStatus.active;
}

@RoutePage()
class AffiliationDetailScreen extends HookConsumerWidget {
  final String id;

  const AffiliationDetailScreen({super.key, @PathParam('id') required this.id});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final spellAsync = ref.watch(affiliationSpellProvider(id));
    // DELETE requires `affiliations.manage`; superuser is the client-side
    // proxy (server bypasses permission checks for superusers).
    final canManage = ref.watch(userInfoProvider).value?.isSuperuser == true;
    final statusTop = MediaQuery.paddingOf(context).top;
    final statusBottom = MediaQuery.paddingOf(context).bottom;
    final pagePadding = solPagePadding(context);
    final fade = useValueNotifier(0.0);

    Future<void> copySpell(SnAffiliationSpell spell) async {
      await Clipboard.setData(ClipboardData(text: spell.spell));
      if (context.mounted) {
        showSnackBar('affiliationCopied'.tr());
      }
    }

    return AppScaffold(
      appBarOverContent: true,
      appBar: PillAppBar(
        fade: fade,
        statusTop: statusTop,
        child: Row(
          children: [
            if (StackRouterScope.of(context) != null) ...[
              const AutoLeadingButton(),
              const Gap(SolSpace.sm),
            ],
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'affiliationDetail'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.appBarTheme.titleTextStyle,
                ),
              ),
            ),
            spellAsync.whenOrNull(
                  data: (spell) => Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      IconButton(
                        icon: const Icon(Symbols.content_copy),
                        tooltip: 'affiliationCopyWord'.tr(),
                        onPressed: () => copySpell(spell),
                      ),
                      if (canManage)
                        PopupMenuButton<String>(
                          itemBuilder: (context) => [
                            PopupMenuItem(
                              value: 'delete',
                              child: ListTile(
                                leading: Icon(
                                  Symbols.delete,
                                  color: colorScheme.error,
                                ),
                                title: Text(
                                  'affiliationDelete'.tr(),
                                  style: TextStyle(color: colorScheme.error),
                                ),
                                dense: true,
                                contentPadding: EdgeInsets.zero,
                              ),
                            ),
                          ],
                          onSelected: (value) {
                            if (value == 'delete') {
                              _confirmDelete(context, ref, spell);
                            }
                          },
                        ),
                    ],
                  ),
                ) ??
                const SizedBox.shrink(),
          ],
        ),
      ),
      body: spellAsync.when(
        loading: () => Padding(
          padding: EdgeInsets.only(top: statusTop + kPillAppBarHeight),
          child: const Center(child: CircularProgressIndicator()),
        ),
        error: (error, stack) => Padding(
          padding: EdgeInsets.only(top: statusTop + kPillAppBarHeight),
          child: EmptyState(
            icon: Symbols.error,
            title: 'error'.tr(),
            iconColor: colorScheme.error,
            action: OutlinedButton(
              onPressed: () => ref.invalidate(affiliationSpellProvider(id)),
              child: Text('retry').tr(),
            ),
          ),
        ),
        data: (spell) => NotificationListener<ScrollNotification>(
          onNotification: (notification) => updatePillFade(notification, fade),
          child: CustomScrollView(
            slivers: [
              SliverPadding(
                padding: EdgeInsets.fromLTRB(
                  pagePadding.left,
                  statusTop + kPillAppBarHeight + SolSpace.sm,
                  pagePadding.right,
                  SolSpace.lg,
                ),
                sliver: SliverList.list(
                  children: [
                    _SpellHeroCard(
                      spell: spell,
                      onCopy: () => copySpell(spell),
                    ),
                    const Gap(SolSpace.xl),
                    Padding(
                      padding: const EdgeInsets.only(
                        left: SolSpace.xs,
                        bottom: SolSpace.sm,
                      ),
                      child: Text(
                        'affiliationDetails'.tr(),
                        style: theme.textTheme.titleSmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    _SpellDetailsSection(spell: spell),
                    if (spell.isRegistrationInvite) ...[
                      const Gap(SolSpace.lg),
                      _DetailInviteNoticeCard(
                        colorScheme: colorScheme,
                        theme: theme,
                      ),
                    ] else ...[
                      const Gap(SolSpace.xl),
                      Padding(
                        padding: const EdgeInsets.only(
                          left: SolSpace.xs,
                          bottom: SolSpace.xs,
                        ),
                        child: Text(
                          'affiliationResults'.tr(),
                          style: theme.textTheme.titleSmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              if (!spell.isRegistrationInvite)
                _ResultsSliverList(
                  spellId: id,
                  horizontalPadding: pagePadding.left,
                  bottomPadding: statusBottom + SolSpace.xxl,
                )
              else
                SliverPadding(
                  padding: EdgeInsets.only(bottom: statusBottom + SolSpace.xxl),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _confirmDelete(
    BuildContext context,
    WidgetRef ref,
    SnAffiliationSpell spell,
  ) async {
    final confirmed = await showConfirmAlert(
      'affiliationDeleteConfirm'.tr(),
      'affiliationDelete'.tr(),
      isDanger: true,
    );
    if (!confirmed) return;
    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.accounts.deleteAffiliationSpell(spell.id);
      ref.invalidate(affiliationsNotifierProvider);
      if (context.mounted) {
        await StackRouterScope.of(context)?.controller.maybePop();
      }
    } catch (e) {
      if (context.mounted) showErrorAlert(e);
    }
  }
}

class _SpellHeroCard extends StatelessWidget {
  final SnAffiliationSpell spell;
  final VoidCallback onCopy;

  const _SpellHeroCard({required this.spell, required this.onCopy});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final status = _resolveDetailSpellStatus(spell);

    final (statusLabel, statusBg, statusFg) = switch (status) {
      _DetailSpellStatus.active => (
        'affiliationStatusActive'.tr(),
        colorScheme.primaryContainer,
        colorScheme.onPrimaryContainer,
      ),
      _DetailSpellStatus.used => (
        'affiliationStatusUsed'.tr(),
        colorScheme.surfaceContainerHigh,
        colorScheme.onSurfaceVariant,
      ),
      _DetailSpellStatus.expired => (
        'affiliationStatusExpired'.tr(),
        colorScheme.errorContainer,
        colorScheme.onErrorContainer,
      ),
    };

    return Card(
      margin: EdgeInsets.zero,
      elevation: 0,
      color: colorScheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      child: Padding(
        padding: SolInsets.card,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Wrap(
              spacing: SolSpace.sm,
              runSpacing: SolSpace.xs,
              children: [
                _BadgePill(
                  icon: spell.isRegistrationInvite
                      ? Symbols.card_giftcard
                      : Symbols.auto_fix_high,
                  label: spell.isRegistrationInvite
                      ? 'affiliationTypeInvite'.tr()
                      : 'affiliationKindTracking'.tr(),
                  backgroundColor: colorScheme.secondaryContainer,
                  foregroundColor: colorScheme.onSecondaryContainer,
                ),
                _BadgePill(
                  label: statusLabel,
                  backgroundColor: statusBg,
                  foregroundColor: statusFg,
                ),
              ],
            ),
            const Gap(SolSpace.lg),
            Material(
              color: colorScheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(SolRadius.md),
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: onCopy,
                borderRadius: BorderRadius.circular(SolRadius.md),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: SolSpace.lg,
                    vertical: SolSpace.md,
                  ),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          spell.spell,
                          style: theme.textTheme.headlineSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ),
                      const Gap(SolSpace.md),
                      Icon(
                        Symbols.content_copy,
                        size: 20,
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ],
                  ),
                ),
              ),
            ),
            const Gap(SolSpace.sm),
            Text(
              'affiliationTapToCopy'.tr(),
              style: theme.textTheme.labelSmall?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _BadgePill extends StatelessWidget {
  final IconData? icon;
  final String label;
  final Color backgroundColor;
  final Color foregroundColor;

  const _BadgePill({
    this.icon,
    required this.label,
    required this.backgroundColor,
    required this.foregroundColor,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.md,
        vertical: SolSpace.xs,
      ),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: SolRadius.pillRadius,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 14, color: foregroundColor),
            const Gap(SolSpace.xs),
          ],
          Text(
            label,
            style: Theme.of(context).textTheme.labelSmall?.copyWith(
              color: foregroundColor,
              fontWeight: FontWeight.w600,
            ),
          ),
        ],
      ),
    );
  }
}

class _SpellDetailsSection extends StatelessWidget {
  final SnAffiliationSpell spell;

  const _SpellDetailsSection({required this.spell});

  @override
  Widget build(BuildContext context) {
    final maxUsages = spell.maxUsages;
    final usageText = switch (maxUsages) {
      null => 'affiliationUsageUnlimited'.tr(),
      1 => 'affiliationUsageSingle'.tr(),
      final n => 'affiliationUsageLimit'.tr(namedArgs: {'count': '$n'}),
    };

    return SegmentedListSection(
      children: [
        ListTile(
          leading: const Icon(Symbols.schedule, size: 20),
          title: Text('affiliationCreatedAt').tr(),
          trailing: Text(spell.createdAt.toLocal().formatSystem()),
        ),
        if (spell.affectedAt != null)
          ListTile(
            leading: const Icon(Symbols.check_circle, size: 20),
            title: Text('affiliationUsedAt').tr(),
            trailing: Text(spell.affectedAt!.toLocal().formatSystem()),
          ),
        if (spell.expiresAt != null)
          ListTile(
            leading: const Icon(Symbols.timer_off, size: 20),
            title: Text('affiliationExpiresAt').tr(),
            trailing: Text(spell.expiresAt!.toLocal().formatSystem()),
          ),
        ListTile(
          leading: const Icon(Symbols.pin, size: 20),
          title: Text('affiliationMaxUsages').tr(),
          trailing: Text(usageText),
        ),
        ListTile(
          leading: const Icon(Symbols.quiz, size: 20),
          title: Text('affiliationOnboardingTests').tr(),
          trailing: Text(
            spell.skipTests
                ? 'affiliationOnboardingTestsSkipped'.tr()
                : 'affiliationOnboardingTestsRequired'.tr(),
          ),
        ),
      ],
    );
  }
}

class _DetailInviteNoticeCard extends StatelessWidget {
  final ColorScheme colorScheme;
  final ThemeData theme;

  const _DetailInviteNoticeCard({
    required this.colorScheme,
    required this.theme,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(SolSpace.lg),
      decoration: BoxDecoration(
        color: colorScheme.errorContainer.withValues(alpha: 0.4),
        borderRadius: SolRadius.cardRadius,
        border: Border.all(color: colorScheme.error.withValues(alpha: 0.22)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Symbols.warning, size: 18, color: colorScheme.error),
              const Gap(SolSpace.sm),
              Expanded(
                child: Text(
                  'affiliationInviteNoticeTitle'.tr(),
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: colorScheme.onErrorContainer,
                  ),
                ),
              ),
            ],
          ),
          const Gap(SolSpace.sm),
          Text(
            'affiliationInviteNoticeBody'.tr(),
            style: theme.textTheme.bodySmall?.copyWith(
              color: colorScheme.onErrorContainer,
              height: 1.45,
            ),
          ),
        ],
      ),
    );
  }
}

class _ResultsSliverList extends StatefulWidget {
  final String spellId;
  final double horizontalPadding;
  final double bottomPadding;

  const _ResultsSliverList({
    required this.spellId,
    required this.horizontalPadding,
    required this.bottomPadding,
  });

  @override
  State<_ResultsSliverList> createState() => _ResultsSliverListState();
}

class _ResultsSliverListState extends State<_ResultsSliverList> {
  final List<SnAffiliationResult> _items = [];
  bool _isLoading = false;
  bool _hasMore = true;
  int _totalCount = 0;
  bool _isInitialLoading = true;
  Object? _error;

  @override
  void initState() {
    super.initState();
    _fetchMore();
  }

  Future<void> _fetchMore() async {
    if (_isLoading || !_hasMore) return;
    setState(() => _isLoading = true);

    try {
      final client = ProviderScope.containerOf(
        context,
      ).read(solarNetworkClientProvider);
      final result = await client.accounts.listAffiliationResults(
        widget.spellId,
        desc: true,
        offset: _items.length,
        take: 20,
      );
      if (!mounted) return;
      setState(() {
        _items.addAll(result.items);
        _totalCount = result.totalCount;
        _hasMore = _items.length < _totalCount;
        _isLoading = false;
        _isInitialLoading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e;
        _isLoading = false;
        _isInitialLoading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    if (_isInitialLoading) {
      return const SliverToBoxAdapter(
        child: Padding(
          padding: EdgeInsets.all(SolSpace.xxl),
          child: Center(child: CircularProgressIndicator()),
        ),
      );
    }

    if (_error != null) {
      return SliverToBoxAdapter(
        child: EmptyState(
          compact: true,
          icon: Symbols.error,
          title: 'error'.tr(),
          iconColor: colorScheme.error,
          action: OutlinedButton(
            onPressed: () {
              setState(() {
                _error = null;
                _isInitialLoading = true;
              });
              _fetchMore();
            },
            child: Text('retry').tr(),
          ),
        ),
      );
    }

    if (_items.isEmpty) {
      return SliverToBoxAdapter(
        child: EmptyState(
          compact: true,
          icon: Symbols.inbox,
          title: 'affiliationEmpty'.tr(),
        ),
      );
    }

    return SliverPadding(
      padding: EdgeInsets.fromLTRB(
        widget.horizontalPadding,
        0,
        widget.horizontalPadding,
        widget.bottomPadding,
      ),
      sliver: SliverList.builder(
        itemCount: _items.length + (_hasMore ? 1 : 0),
        itemBuilder: (context, idx) {
          if (idx == _items.length) {
            if (!_isLoading) _fetchMore();
            return _isLoading
                ? const Padding(
                    padding: EdgeInsets.all(SolSpace.lg),
                    child: Center(
                      child: SizedBox(
                        width: 24,
                        height: 24,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                    ),
                  )
                : const SizedBox.shrink();
          }

          final result = _items[idx];
          return Card(
            margin: const EdgeInsets.only(bottom: SolSpace.sm),
            elevation: 0,
            color: colorScheme.surfaceContainerLow,
            shape: const RoundedRectangleBorder(
              borderRadius: SolRadius.cardRadius,
            ),
            child: ListTile(
              leading: Container(
                width: 40,
                height: 40,
                decoration: BoxDecoration(
                  color: colorScheme.secondaryContainer,
                  borderRadius: BorderRadius.circular(SolRadius.sm),
                ),
                child: Icon(
                  Symbols.person,
                  color: colorScheme.onSecondaryContainer,
                  size: 20,
                ),
              ),
              title: Text(
                result.resourceIdentifier,
                style: theme.textTheme.bodyMedium?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
              subtitle: Text(
                result.createdAt.toLocal().formatSystem(),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              contentPadding: const EdgeInsets.symmetric(
                horizontal: SolSpace.lg,
                vertical: SolSpace.xs,
              ),
            ),
          );
        },
      ),
    );
  }
}
