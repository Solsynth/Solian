import 'dart:async';

import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/server_compatibility.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/payments/payment_overlay.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/pagination_list.dart';
import 'package:island/wallets/wallet.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final affiliationsNotifierProvider = AsyncNotifierProvider.autoDispose(
  AffiliationsNotifier.new,
);

class AffiliationsNotifier
    extends AsyncNotifier<PaginationState<SnAffiliationSpell>>
    with
        AsyncPaginationController<SnAffiliationSpell>,
        AsyncPaginationFilter<String, SnAffiliationSpell> {
  static const int pageSize = 20;

  @override
  String currentFilter = 'date';

  @override
  FutureOr<PaginationState<SnAffiliationSpell>> build() async {
    final items = await fetch();
    return PaginationState(
      items: items,
      isLoading: false,
      isReloading: false,
      totalCount: totalCount,
      hasMore: hasMore,
      cursor: cursor,
    );
  }

  @override
  Future<List<SnAffiliationSpell>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);

    final result = await client.accounts.listAffiliationSpells(
      order: currentFilter,
      desc: true,
      offset: fetchedCount,
      take: pageSize,
    );

    totalCount = result.totalCount;
    return result.items;
  }
}

enum _SpellStatus { active, used, expired }

_SpellStatus _resolveSpellStatus(SnAffiliationSpell spell) {
  if (spell.affectedAt != null) return _SpellStatus.used;
  if (spell.expiresAt != null && !spell.expiresAt!.isAfter(DateTime.now())) {
    return _SpellStatus.expired;
  }
  return _SpellStatus.active;
}

@RoutePage()
class AffiliationScreen extends HookConsumerWidget {
  const AffiliationScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final colorScheme = Theme.of(context).colorScheme;
    final notifier = ref.watch(affiliationsNotifierProvider.notifier);
    final capabilities = ref.watch(serverCapabilitiesProvider).value;
    // DELETE /api/affiliations/{id} (and create) require the
    // `affiliations.manage` permission. The client has no permission listing,
    // so superuser is the proxy: the server bypasses permission checks for
    // superusers.
    final canManage = ref.watch(userInfoProvider).value?.isSuperuser == true;
    final statusTop = MediaQuery.paddingOf(context).top;
    final statusBottom = MediaQuery.paddingOf(context).bottom;
    final pagePadding = solPagePadding(context);
    // The spell list sliding under the pill drives its glass; at rest the
    // capsule is invisible and the page is just its cards.
    final fade = useValueNotifier(0.0);
    final sortOrder = useState(notifier.currentFilter);

    if (!serverFeatureEnabled(capabilities, 'affiliations')) {
      return AppScaffold(
        appBarOverContent: true,
        appBar: PillAppBar(
          statusTop: statusTop,
          child: Row(
            children: [
              if (StackRouterScope.of(context) != null) ...[
                const AutoLeadingButton(),
                const Gap(SolSpace.sm),
              ],
              Expanded(
                child: Text(
                  'affiliations'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ),
              ),
            ],
          ),
        ),
        body: Padding(
          padding: EdgeInsets.only(top: statusTop + kPillAppBarHeight),
          child: EmptyState(
            icon: Symbols.block,
            title: 'affiliationFeatureUnavailable'.tr(),
          ),
        ),
      );
    }

    return AppScaffold(
      // The spell list runs the full height of the pane and the pill floats
      // its glass over the top of it.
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
                  'affiliations'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ),
              ),
            ),
            PopupMenuButton<String>(
              icon: const Icon(Symbols.sort),
              tooltip: 'affiliationSortByDate'.tr(),
              onSelected: (value) {
                sortOrder.value = value;
                notifier.applyFilter(value);
              },
              itemBuilder: (context) => [
                PopupMenuItem(
                  value: 'date',
                  child: Row(
                    children: [
                      Icon(
                        Symbols.check,
                        size: 18,
                        color: sortOrder.value == 'date'
                            ? colorScheme.primary
                            : Colors.transparent,
                      ),
                      const Gap(SolSpace.md),
                      Text('affiliationSortByDate').tr(),
                    ],
                  ),
                ),
                PopupMenuItem(
                  value: 'usage',
                  child: Row(
                    children: [
                      Icon(
                        Symbols.check,
                        size: 18,
                        color: sortOrder.value == 'usage'
                            ? colorScheme.primary
                            : Colors.transparent,
                      ),
                      const Gap(SolSpace.md),
                      Text('affiliationSortByUsage').tr(),
                    ],
                  ),
                ),
              ],
            ),
            const Gap(SolSpace.xs),
          ],
        ),
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () =>
            _showCreateSpellSheet(context, ref, canManage: canManage),
        icon: Icon(canManage ? Symbols.add : Symbols.card_giftcard),
        label: Text(
          canManage ? 'affiliationCreate'.tr() : 'affiliationPurchase'.tr(),
        ),
      ),
      body: NotificationListener<ScrollNotification>(
        onNotification: (notification) => updatePillFade(notification, fade),
        child: PaginationList(
          // The pill's band, so the first card starts below the capsule,
          // with extra bottom clearance for the extended FAB.
          padding: EdgeInsets.fromLTRB(
            pagePadding.left,
            statusTop + kPillAppBarHeight + SolSpace.sm,
            pagePadding.right,
            statusBottom + 88,
          ),
          provider: affiliationsNotifierProvider,
          notifier: affiliationsNotifierProvider.notifier,
          itemBuilder: (context, idx, spell) {
            return _AffiliationSpellCard(
              spell: spell,
              canManage: canManage,
              onTap: () {
                StackRouterScope.of(
                  context,
                )?.controller.push(AffiliationDetailRoute(id: spell.id));
              },
              onCopy: () async {
                await Clipboard.setData(ClipboardData(text: spell.spell));
                if (context.mounted) {
                  showSnackBar('affiliationCopied'.tr());
                }
              },
              onDelete: canManage
                  ? () => _confirmDelete(context, ref, spell)
                  : null,
            );
          },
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
    } catch (e) {
      if (context.mounted) showErrorAlert(e);
    }
  }

  void _showCreateSpellSheet(
    BuildContext context,
    WidgetRef ref, {
    required bool canManage,
  }) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      useRootNavigator: true,
      builder: (context) => CreateSpellSheet(canManage: canManage),
    );
  }
}

class _AffiliationSpellCard extends StatelessWidget {
  final SnAffiliationSpell spell;
  final bool canManage;
  final VoidCallback onTap;
  final VoidCallback onCopy;
  final VoidCallback? onDelete;

  const _AffiliationSpellCard({
    required this.spell,
    required this.canManage,
    required this.onTap,
    required this.onCopy,
    this.onDelete,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final status = _resolveSpellStatus(spell);
    final isActive = status == _SpellStatus.active;

    final (statusLabel, statusBg, statusFg) = switch (status) {
      _SpellStatus.active => (
        'affiliationStatusActive'.tr(),
        colorScheme.primaryContainer,
        colorScheme.onPrimaryContainer,
      ),
      _SpellStatus.used => (
        'affiliationStatusUsed'.tr(),
        colorScheme.surfaceContainerHigh,
        colorScheme.onSurfaceVariant,
      ),
      _SpellStatus.expired => (
        'affiliationStatusExpired'.tr(),
        colorScheme.errorContainer,
        colorScheme.onErrorContainer,
      ),
    };

    final typeLabel = spell.isRegistrationInvite
        ? 'affiliationTypeInvite'.tr()
        : 'affiliationKindTracking'.tr();

    return Card(
      margin: const EdgeInsets.only(bottom: SolSpace.md),
      elevation: 0,
      color: colorScheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        borderRadius: SolRadius.cardRadius,
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(SolSpace.lg),
          child: Row(
            children: [
              Container(
                width: 48,
                height: 48,
                decoration: BoxDecoration(
                  color: isActive
                      ? colorScheme.primaryContainer
                      : colorScheme.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(SolRadius.sm),
                ),
                child: Icon(
                  spell.isRegistrationInvite
                      ? Symbols.card_giftcard
                      : Symbols.auto_fix_high,
                  color: isActive
                      ? colorScheme.onPrimaryContainer
                      : colorScheme.onSurfaceVariant,
                  size: 24,
                ),
              ),
              const Gap(SolSpace.lg),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Flexible(
                          child: Text(
                            spell.spell,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleMedium?.copyWith(
                              fontWeight: FontWeight.w700,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                              color: isActive
                                  ? colorScheme.onSurface
                                  : colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                        const Gap(SolSpace.sm),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: SolSpace.sm,
                            vertical: SolSpace.xxs,
                          ),
                          decoration: BoxDecoration(
                            color: statusBg,
                            borderRadius: SolRadius.pillRadius,
                          ),
                          child: Text(
                            statusLabel,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: statusFg,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                      ],
                    ),
                    const Gap(SolSpace.xs),
                    Text(
                      typeLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const Gap(SolSpace.xxs),
                    Row(
                      children: [
                        Icon(
                          Symbols.schedule,
                          size: 14,
                          color: colorScheme.onSurfaceVariant,
                        ),
                        const Gap(SolSpace.xs),
                        Flexible(
                          child: Text(
                            spell.createdAt.toLocal().formatSystem(),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
              IconButton(
                icon: const Icon(Symbols.content_copy, size: 20),
                tooltip: 'affiliationCopy'.tr(),
                color: colorScheme.onSurfaceVariant,
                visualDensity: VisualDensity.compact,
                onPressed: onCopy,
              ),
              if (onDelete != null)
                PopupMenuButton<String>(
                  icon: Icon(
                    Symbols.more_vert,
                    color: colorScheme.onSurfaceVariant,
                  ),
                  itemBuilder: (context) => [
                    PopupMenuItem(
                      value: 'delete',
                      child: ListTile(
                        leading: Icon(Symbols.delete, color: colorScheme.error),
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
                    if (value == 'delete') onDelete?.call();
                  },
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The kind of spell the create sheet produces. Tracking spells are
/// conversion-tracking codes created by admins; registration invites are
/// purchased and consumed during signup.
enum _SpellKind { tracking, invite }

class CreateSpellSheet extends StatefulWidget {
  /// Whether the current user holds `affiliations.manage` (superuser proxy).
  final bool canManage;

  const CreateSpellSheet({super.key, required this.canManage});

  @override
  State<CreateSpellSheet> createState() => _CreateSpellSheetState();
}

class _CreateSpellSheetState extends State<CreateSpellSheet> {
  final _controller = TextEditingController();
  final _maxUsagesController = TextEditingController();
  _SpellKind _kind = _SpellKind.tracking;
  bool _skipTests = true;
  bool _isLoading = false;

  /// True when the max-usages field is empty (unlimited) or a value >= 1.
  bool get _maxUsagesValid {
    final text = _maxUsagesController.text.trim();
    if (text.isEmpty) return true;
    final parsed = int.tryParse(text);
    return parsed != null && parsed >= 1;
  }

  @override
  void initState() {
    super.initState();
    if (!widget.canManage) {
      _kind = _SpellKind.invite;
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    _maxUsagesController.dispose();
    super.dispose();
  }

  Future<void> _createSpell() async {
    // Tracking-spell creation requires `affiliations.manage` (superuser
    // proxy); the invite flow is the only option for regular users.
    if (!widget.canManage) return;

    final maxUsagesText = _maxUsagesController.text.trim();
    final maxUsages = maxUsagesText.isEmpty
        ? null
        : int.tryParse(maxUsagesText);
    if (maxUsagesText.isNotEmpty && (maxUsages == null || maxUsages < 1)) {
      return;
    }

    setState(() => _isLoading = true);
    try {
      final container = ProviderScope.containerOf(context);
      final client = container.read(solarNetworkClientProvider);
      await client.accounts.createAffiliationSpell(
        spell: _controller.text.isNotEmpty ? _controller.text : null,
        maxUsages: maxUsages,
        skipTests: _skipTests,
      );
      container.invalidate(affiliationsNotifierProvider);
      if (!mounted) return;
      Navigator.pop(context);
    } catch (e) {
      if (context.mounted) showErrorAlert(e);
    } finally {
      if (mounted) setState(() => _isLoading = false);
    }
  }

  Future<void> _purchaseInvite() async {
    final confirmed = await showConfirmAlert(
      'affiliationPurchaseConfirm'.tr(),
      'affiliationPurchase'.tr(),
      icon: Symbols.card_giftcard,
    );
    if (!confirmed || !mounted) return;

    setState(() => _isLoading = true);
    try {
      final container = ProviderScope.containerOf(context);
      final client = container.read(solarNetworkClientProvider);
      // Creates the Wallet order (paid in points); the single-use invite
      // spell appears once the order is fulfilled.
      final purchase = await client.accounts.purchaseAffiliationSpell();
      final order = await client.wallet.getOrder(purchase.orderId);
      if (!mounted) return;

      final paidOrder = await PaymentOverlay.show(
        context: context,
        order: order,
        payerWalletId: order.payerWalletId,
        enableBiometric: true,
      );
      if (paidOrder == null) {
        // Cancelled or failed — keep the sheet open so the user can retry.
        if (mounted) setState(() => _isLoading = false);
        return;
      }

      container.invalidate(affiliationsNotifierProvider);
      container.invalidate(walletCurrentProvider);
      container.invalidate(walletListProvider);
      container.invalidate(walletStatsProvider);
      if (!mounted) return;
      Navigator.pop(context);
      showInfoAlert(
        'affiliationPurchaseSuccess'.tr(
          namedArgs: {'amount': _formatAmount(order.amount.toDouble())},
        ),
        'affiliationPurchase'.tr(),
        icon: Symbols.check_circle,
      );
    } catch (e) {
      if (mounted) setState(() => _isLoading = false);
      if (mounted) showErrorAlert(e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return SheetScaffold(
      titleText: widget.canManage
          ? 'affiliationCreate'.tr()
          : 'affiliationPurchase'.tr(),
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.xl,
          SolSpace.sm,
          SolSpace.xl,
          SolSpace.xxl,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (widget.canManage) ...[
              SegmentedButton<_SpellKind>(
                segments: [
                  ButtonSegment(
                    value: _SpellKind.tracking,
                    icon: const Icon(Symbols.auto_fix_high),
                    label: Text('affiliationKindTracking').tr(),
                  ),
                  ButtonSegment(
                    value: _SpellKind.invite,
                    icon: const Icon(Symbols.card_giftcard),
                    label: Text('affiliationTypeInvite').tr(),
                  ),
                ],
                selected: {_kind},
                onSelectionChanged: (selection) {
                  setState(() => _kind = selection.first);
                },
              ),
              const Gap(SolSpace.lg),
            ],
            if (_kind == _SpellKind.tracking) ...[
              TextField(
                controller: _controller,
                decoration: InputDecoration(
                  labelText: 'affiliationCustomWord'.tr(),
                  hintText: 'affiliationCustomWordHint'.tr(),
                ),
              ),
              const Gap(SolSpace.sm),
              Text(
                'affiliationCustomWordDescription',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ).tr(),
              const Gap(SolSpace.lg),
              TextField(
                controller: _maxUsagesController,
                keyboardType: TextInputType.number,
                inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                onChanged: (_) => setState(() {}),
                decoration: InputDecoration(
                  labelText: 'affiliationMaxUsages'.tr(),
                  hintText: 'affiliationMaxUsagesHint'.tr(),
                ),
              ),
              const Gap(SolSpace.lg),
              Material(
                color: colorScheme.surfaceContainerLow,
                shape: const RoundedRectangleBorder(
                  borderRadius: SolRadius.cardRadius,
                ),
                clipBehavior: Clip.antiAlias,
                child: SwitchListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: SolSpace.lg,
                    vertical: SolSpace.xs,
                  ),
                  title: Text('affiliationSkipTests').tr(),
                  subtitle: Text('affiliationSkipTestsDescription').tr(),
                  value: _skipTests,
                  onChanged: (value) => setState(() => _skipTests = value),
                ),
              ),
              const Gap(SolSpace.xl),
              FilledButton(
                onPressed: _isLoading || !_maxUsagesValid ? null : _createSpell,
                child: _isLoading
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : Text('create').tr(),
              ),
            ] else ...[
              _InvitePurchaseHeaderCard(colorScheme: colorScheme, theme: theme),
              const Gap(SolSpace.md),
              SegmentedListSection(
                children: [
                  ListTile(
                    leading: const Icon(Symbols.payments, size: 20),
                    title: Text('affiliationPurchaseCost').tr(),
                    subtitle: Text('affiliationPurchaseCostValue').tr(),
                  ),
                  ListTile(
                    leading: const Icon(Symbols.event_repeat, size: 20),
                    title: Text('affiliationPurchaseLimit').tr(),
                    subtitle: Text('affiliationPurchaseLimitValue').tr(),
                  ),
                  ListTile(
                    leading: const Icon(Symbols.verified_user, size: 20),
                    title: Text('affiliationPurchaseUsage').tr(),
                    subtitle: Text('affiliationPurchaseUsageValue').tr(),
                  ),
                ],
              ),
              const Gap(SolSpace.md),
              _InviteResponsibilityBanner(
                colorScheme: colorScheme,
                theme: theme,
              ),
              const Gap(SolSpace.xl),
              FilledButton.icon(
                onPressed: _isLoading ? null : _purchaseInvite,
                icon: _isLoading
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.card_giftcard),
                label: Text('affiliationPurchase').tr(),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _InvitePurchaseHeaderCard extends StatelessWidget {
  final ColorScheme colorScheme;
  final ThemeData theme;

  const _InvitePurchaseHeaderCard({
    required this.colorScheme,
    required this.theme,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(SolSpace.lg),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 44,
            decoration: BoxDecoration(
              color: colorScheme.primaryContainer,
              borderRadius: BorderRadius.circular(SolRadius.sm),
            ),
            child: Icon(
              Symbols.card_giftcard,
              color: colorScheme.onPrimaryContainer,
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'affiliationTypeInvite'.tr(),
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const Gap(SolSpace.xxs),
                Text(
                  'affiliationPurchaseLimitValue'.tr(),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          const Gap(SolSpace.sm),
          Container(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md,
              vertical: SolSpace.xs,
            ),
            decoration: BoxDecoration(
              color: colorScheme.secondaryContainer,
              borderRadius: SolRadius.pillRadius,
            ),
            child: Text(
              'affiliationPurchasePrice'.tr(),
              style: theme.textTheme.labelMedium?.copyWith(
                color: colorScheme.onSecondaryContainer,
                fontWeight: FontWeight.w700,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _InviteResponsibilityBanner extends StatelessWidget {
  final ColorScheme colorScheme;
  final ThemeData theme;

  const _InviteResponsibilityBanner({
    required this.colorScheme,
    required this.theme,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(SolSpace.lg),
      decoration: BoxDecoration(
        color: colorScheme.errorContainer.withValues(alpha: 0.45),
        borderRadius: SolRadius.cardRadius,
        border: Border.all(color: colorScheme.error.withValues(alpha: 0.25)),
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

/// Formats a decimal points amount without trailing zeros
/// (e.g. 100.0 -> "100", 99.5 -> "99.5").
String _formatAmount(double amount) => amount == amount.roundToDouble()
    ? amount.toStringAsFixed(0)
    : amount.toString();
