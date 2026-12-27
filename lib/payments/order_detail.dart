import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/utils/currency.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/payments/payment_overlay.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:island/wallets/wallet.dart';
import 'package:island/wallets/wallet_display.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

@RoutePage()
class WalletOrderDetailScreen extends ConsumerStatefulWidget {
  final String orderId;

  const WalletOrderDetailScreen({
    super.key,
    @PathParam('id') required this.orderId,
  });

  @override
  ConsumerState<WalletOrderDetailScreen> createState() =>
      _WalletOrderDetailScreenState();
}

class _WalletOrderDetailScreenState
    extends ConsumerState<WalletOrderDetailScreen> {
  @override
  Widget build(BuildContext context) {
    final statusTop = MediaQuery.paddingOf(context).top;
    return AppScaffold(
      appBarOverContent: true,
      appBar: PillAppBar(
        statusTop: statusTop,
        child: Row(
          children: [
            const AutoLeadingButton(),
            const Gap(SolSpace.xs),
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'walletOrder'.tr(),
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ),
              ),
            ),
          ],
        ),
      ),
      body: WalletOrderDetailView(
        orderId: widget.orderId,
        topInset: statusTop + kPillAppBarHeight,
      ),
    );
  }
}

/// Order detail content shared by the full-screen route and the wallet's
/// wide-screen detail pane.
class WalletOrderDetailView extends ConsumerStatefulWidget {
  final String orderId;

  /// Band reserved for chrome floating over this view — the route's pill. It
  /// is applied inside the list, so the order starts below the capsule and
  /// then scrolls under the glass. Pane hosts pass nothing.
  final double topInset;

  const WalletOrderDetailView({
    super.key,
    required this.orderId,
    this.topInset = 0,
  });

  @override
  ConsumerState<WalletOrderDetailView> createState() =>
      _WalletOrderDetailViewState();
}

class _WalletOrderDetailViewState extends ConsumerState<WalletOrderDetailView> {
  SnWalletOrder? _order;
  PaymentOverlayOrderInfo? _orderInfo;
  Object? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(WalletOrderDetailView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.orderId != widget.orderId) {
      _load();
    }
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final client = ref.read(solarNetworkClientProvider);
      final response = await client.dio.get(
        '/stargate/orders/mine/${widget.orderId}',
      );
      final data = Map<String, dynamic>.from(response.data as Map);
      if (!mounted) return;
      setState(() {
        _order = SnWalletOrder.fromJson(data);
        _orderInfo = PaymentOverlayOrderInfo.fromJson(data);
        _loading = false;
      });
    } catch (err) {
      if (!mounted) return;
      setState(() {
        _error = err;
        _loading = false;
      });
    }
  }

  bool get _isPayable {
    final order = _order;
    if (order == null || order.status != 0) return false;
    return order.expiredAt == null || order.expiredAt!.isAfter(DateTime.now());
  }

  Future<void> _pay() async {
    final order = _order;
    final orderInfo = _orderInfo;
    if (order == null) return;
    try {
      final paidOrder = await PaymentOverlay.show(
        context: context,
        order: order,
        orderInfo: orderInfo,
        payerWalletId: order.payerWalletId,
        enableBiometric: true,
      );
      if (paidOrder != null) {
        ref.invalidate(walletMyOrdersProvider);
        ref.invalidate(walletCurrentProvider);
        ref.invalidate(walletListProvider);
        ref.invalidate(walletStatsProvider);
        if (mounted) {
          showSnackBar('paymentSuccess'.tr());
          _load();
        }
      }
    } catch (err) {
      if (mounted) showErrorAlert(err);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    final error = _error;
    if (error != null) {
      return ResponseErrorWidget(error: error, onRetry: _load);
    }
    final order = _order;
    if (order == null) {
      return const Center(child: CircularProgressIndicator());
    }
    return _buildDetail(context, order);
  }

  Widget _buildDetail(BuildContext context, SnWalletOrder order) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final wallets = ref.watch(walletListProvider).value;
    final info = _orderInfo;
    final app = info?.app;
    final developerName = info?.developer?.publisherName.trim();
    final statusText = walletOrderStatusText(order.status);
    final statusColor = walletOrderStatusColor(context, order.status);
    final summary = describeWalletOrder(
      order,
      app: app,
      productIdentifier: info?.productIdentifier,
      developerName: developerName,
    );

    final appSlug = (app?.slug ?? order.appIdentifier).trim().toLowerCase();
    final isInternalApp = appSlug == 'internal' || (info?.isSystemApp ?? false);
    final Widget appIcon;
    if (app?.picture != null) {
      appIcon = ProfilePictureWidget(
        file: app!.picture,
        radius: 22,
        fallbackIcon: Symbols.apps,
      );
    } else if (isInternalApp) {
      appIcon = ClipRRect(
        borderRadius: BorderRadius.circular(SolRadius.sm),
        child: Image.asset(
          'assets/icons/icon.webp',
          width: 44,
          height: 44,
          fit: BoxFit.cover,
        ),
      );
    } else {
      appIcon = Container(
        width: 44,
        height: 44,
        decoration: BoxDecoration(
          color: scheme.onPrimaryContainer.withValues(alpha: 0.12),
          shape: BoxShape.circle,
        ),
        child: Icon(
          Symbols.shopping_bag,
          color: scheme.onPrimaryContainer,
          size: 22,
        ),
      );
    }

    final payerWalletName = resolveWalletDisplayName(
      order.payerWalletId,
      wallets,
    );
    final isExpired =
        order.expiredAt != null && order.expiredAt!.isBefore(DateTime.now());
    final showRemarks =
        order.remarks != null &&
        order.remarks!.trim().isNotEmpty &&
        order.remarks!.trim() != summary.title;

    return ListView(
      padding: EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.lg + widget.topInset,
        SolSpace.lg,
        SolSpace.xxxl + MediaQuery.paddingOf(context).bottom,
      ),
      children: [
        WalletGlow(
          color: scheme.primary,
          intensity: 0.14,
          breathing: !MediaQuery.of(context).disableAnimations,
          borderRadius: BorderRadius.circular(SolRadius.xl),
          child: Material(
            color: scheme.primaryContainer,
            elevation: 0,
            borderRadius: BorderRadius.circular(SolRadius.xl),
            clipBehavior: Clip.antiAlias,
            child: Padding(
              padding: const EdgeInsets.all(SolSpace.xl),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.center,
                    children: [
                      appIcon,
                      const Gap(SolSpace.md),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              summary.title,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.titleMedium?.copyWith(
                                color: scheme.onPrimaryContainer,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                            if (summary.merchant != null) ...[
                              const Gap(2),
                              Text(
                                summary.merchant!,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.bodySmall?.copyWith(
                                  color: scheme.onPrimaryContainer.withValues(
                                    alpha: 0.78,
                                  ),
                                ),
                              ),
                            ],
                          ],
                        ),
                      ),
                      const Gap(SolSpace.sm),
                      WalletStatusPill(text: statusText, color: statusColor),
                    ],
                  ),
                  const Gap(SolSpace.lg),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    children: [
                      Expanded(
                        child: Text(
                          formatAmountWithSuffix(order.amount),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.headlineMedium?.copyWith(
                            color: scheme.onPrimaryContainer,
                            fontWeight: FontWeight.w800,
                            letterSpacing: -1.0,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ),
                      const Gap(SolSpace.sm),
                      Text(
                        walletCurrencyShort(order.currency),
                        style: theme.textTheme.titleMedium?.copyWith(
                          color: scheme.onPrimaryContainer,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ],
                  ),
                  if (order.expiredAt != null && order.status == 0) ...[
                    const Gap(SolSpace.md),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: SolSpace.md,
                        vertical: SolSpace.xs + 1,
                      ),
                      decoration: BoxDecoration(
                        color: isExpired
                            ? scheme.errorContainer.withValues(alpha: 0.85)
                            : scheme.onPrimaryContainer.withValues(alpha: 0.1),
                        borderRadius: SolRadius.pillRadius,
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Symbols.schedule,
                            size: 13,
                            color: isExpired
                                ? scheme.onErrorContainer
                                : scheme.onPrimaryContainer,
                          ),
                          const Gap(SolSpace.xs),
                          Text(
                            '${'expiresAt'.tr()}: ${DateFormat.yMMMd().add_Hm().format(order.expiredAt!)}',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: isExpired
                                  ? scheme.onErrorContainer
                                  : scheme.onPrimaryContainer,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
        if (info != null && info.items.isNotEmpty) ...[
          const Gap(SolSpace.lg),
          WalletDetailSectionCard(
            title: 'paymentSummary'.tr(),
            children: [
              Column(
                spacing: SolSpace.sm,
                children: [
                  for (final item in info.items) _buildItemRow(context, item),
                ],
              ),
            ],
          ),
        ],
        const Gap(SolSpace.lg),
        WalletDetailSectionCard(
          title: 'details'.tr(),
          children: [
            WalletDetailInfoRow(
              label: 'status'.tr(),
              value: statusText,
              valueColor: statusColor,
            ),
            if (summary.merchant != null)
              WalletDetailInfoRow(
                label: 'walletMerchant'.tr(),
                value: summary.merchant!,
              ),
            if (developerName != null &&
                developerName.isNotEmpty &&
                developerName != summary.merchant)
              WalletDetailInfoRow(
                label: 'developerBadgeName'.tr(),
                value: developerName,
              ),
            if (payerWalletName != null)
              WalletDetailInfoRow(
                label: 'walletPaymentSource'.tr(),
                value: payerWalletName,
              ),
            WalletDetailInfoRow(
              label: 'date'.tr(),
              value: DateFormat.yMMMd().add_Hm().format(order.createdAt),
            ),
            if (order.expiredAt != null)
              WalletDetailInfoRow(
                label: 'expiresAt'.tr(),
                value: DateFormat.yMMMd().add_Hm().format(order.expiredAt!),
                valueColor: isExpired && order.status == 0
                    ? expenseColor(context)
                    : null,
              ),
            if (showRemarks)
              WalletDetailInfoRow(
                label: 'remarks'.tr(),
                value: order.remarks!.trim(),
              ),
          ],
        ),
        const Gap(SolSpace.md),
        WalletReferenceDisclosure(
          entries: [
            WalletReferenceEntry(label: 'orderId'.tr(), value: order.id),
            if (order.transactionId != null && order.transactionId!.isNotEmpty)
              WalletReferenceEntry(
                label: 'transactionId'.tr(),
                value: order.transactionId!,
              ),
          ],
        ),
        if (_isPayable) ...[
          const Gap(SolSpace.xl),
          FilledButton.icon(
            onPressed: _pay,
            icon: const Icon(Symbols.payments),
            label: Text('walletOrderPayNow'.tr()),
            style: FilledButton.styleFrom(
              minimumSize: const Size(double.infinity, 52),
            ),
          ),
        ],
      ],
    );
  }

  Widget _buildItemRow(BuildContext context, PaymentOverlayOrderItem item) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final currency = item.currency.isEmpty
        ? (_order?.currency ?? item.currency)
        : item.currency;
    final itemTitle =
        humanizeWalletIdentifier(item.productIdentifier) ??
        item.productIdentifier;
    final lineTotal = item.quantity * item.unitPrice;

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.md,
        vertical: SolSpace.md,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLowest,
        borderRadius: BorderRadius.circular(SolRadius.md),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  itemTitle,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const Gap(2),
                Text(
                  '${item.quantity} × ${item.unitPrice} ${walletCurrencyShort(currency)}',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
          ),
          const Gap(SolSpace.md),
          Text(
            '$lineTotal ${walletCurrencyShort(currency)}',
            style: theme.textTheme.bodyMedium?.copyWith(
              fontWeight: FontWeight.w700,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }
}
