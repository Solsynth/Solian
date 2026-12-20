import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/utils/currency.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:island/wallets/wallet.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

double _parseInvoiceAmount(dynamic value) {
  if (value is num) return value.toDouble();
  if (value is String) return double.tryParse(value) ?? 0.0;
  return 0.0;
}

DateTime? _parseInvoiceDate(dynamic value) {
  if (value == null) return null;
  final raw = value.toString().trim();
  if (raw.isEmpty) return null;
  return DateTime.tryParse(raw)?.toLocal();
}

class WalletInvoiceItem {
  final String description;
  final double amount;

  const WalletInvoiceItem({required this.description, required this.amount});

  factory WalletInvoiceItem.fromJson(Map<String, dynamic> json) {
    return WalletInvoiceItem(
      description: json['description']?.toString() ?? '',
      amount: _parseInvoiceAmount(json['amount']),
    );
  }
}

class WalletInvoice {
  final String id;
  final String reference;
  final String status;
  final String currency;
  final double amount;
  final String? description;
  final List<WalletInvoiceItem> items;
  final String appId;
  final String appIdentifier;
  final String payerWalletId;
  final String payeeWalletId;
  final String? transactionId;
  final bool autoCharge;
  final DateTime? dueAt;
  final DateTime? createdAt;
  final DateTime? updatedAt;
  final String? paymentError;

  const WalletInvoice({
    required this.id,
    required this.reference,
    required this.status,
    required this.currency,
    required this.amount,
    this.description,
    this.items = const [],
    this.appId = '',
    this.appIdentifier = '',
    this.payerWalletId = '',
    this.payeeWalletId = '',
    this.transactionId,
    this.autoCharge = false,
    this.dueAt,
    this.createdAt,
    this.updatedAt,
    this.paymentError,
  });

  bool get isOpen => status == 'open';

  bool get isOverdue =>
      isOpen && dueAt != null && dueAt!.isBefore(DateTime.now());

  String get displayTitle {
    final desc = description?.trim();
    if (desc != null && desc.isNotEmpty) return desc;
    final ref = reference.trim();
    if (ref.isNotEmpty) return ref;
    return 'walletInvoice'.tr();
  }

  factory WalletInvoice.fromJson(Map<String, dynamic> json) {
    final rawItems = json['items'];
    final parsedItems = rawItems is List
        ? rawItems
              .whereType<Map>()
              .map(
                (item) =>
                    WalletInvoiceItem.fromJson(Map<String, dynamic>.from(item)),
              )
              .toList()
        : const <WalletInvoiceItem>[];

    return WalletInvoice(
      id: json['id']?.toString() ?? '',
      reference: json['reference']?.toString() ?? '',
      status: json['status']?.toString().toLowerCase() ?? 'void',
      currency: json['currency']?.toString() ?? '',
      amount: _parseInvoiceAmount(json['amount']),
      description: json['description']?.toString(),
      items: parsedItems,
      appId: json['app_id']?.toString() ?? '',
      appIdentifier: json['app_identifier']?.toString() ?? '',
      payerWalletId: json['payer_wallet_id']?.toString() ?? '',
      payeeWalletId: json['payee_wallet_id']?.toString() ?? '',
      transactionId: json['transaction_id']?.toString(),
      autoCharge: json['auto_charge'] as bool? ?? false,
      dueAt: _parseInvoiceDate(json['due_at']),
      createdAt: _parseInvoiceDate(json['created_at']),
      updatedAt: _parseInvoiceDate(json['updated_at']),
      paymentError: json['payment_error']?.toString(),
    );
  }
}

final walletMyInvoicesProvider = AsyncNotifierProvider.autoDispose.family(
  WalletMyInvoicesNotifier.new,
);

class WalletMyInvoicesNotifier
    extends AsyncNotifier<PaginationState<WalletInvoice>>
    with AsyncPaginationController<WalletInvoice> {
  static const int pageSize = 20;

  final ({String? status}) arg;
  WalletMyInvoicesNotifier(this.arg);

  @override
  Future<List<WalletInvoice>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);
    final offset = fetchedCount;
    final response = await client.dio.get<List<dynamic>>(
      '/stargate/invoices/mine',
      queryParameters: {
        'offset': offset,
        'take': pageSize,
        if (arg.status != null && arg.status!.isNotEmpty) 'status': arg.status,
      },
    );

    final totalHeader = response.headers.value('x-total');
    final parsedTotal = totalHeader != null ? int.tryParse(totalHeader) : null;
    final rawList = response.data ?? const <dynamic>[];
    final items = rawList
        .whereType<Map>()
        .map((e) => WalletInvoice.fromJson(Map<String, dynamic>.from(e)))
        .toList();

    if (parsedTotal != null) {
      totalCount = parsedTotal;
    } else if (items.length < pageSize) {
      totalCount = offset + items.length;
    }

    return items;
  }
}

String walletInvoiceStatusText(String status) {
  return switch (status) {
    'open' => 'walletInvoiceStatusOpen'.tr(),
    'paid' => 'walletInvoiceStatusPaid'.tr(),
    'void' => 'walletInvoiceStatusVoid'.tr(),
    'refunded' => 'walletInvoiceStatusRefunded'.tr(),
    _ => status,
  };
}

Color walletInvoiceStatusColor(BuildContext context, String status) {
  return switch (status) {
    'open' => pendingColor(context),
    'paid' => incomeColor(context),
    'void' => cancelledColor(context),
    'refunded' => expenseColor(context),
    _ => Theme.of(context).colorScheme.onSurfaceVariant,
  };
}

class WalletInvoiceDetailScreen extends StatelessWidget {
  final String invoiceId;

  const WalletInvoiceDetailScreen({super.key, required this.invoiceId});

  @override
  Widget build(BuildContext context) {
    final statusTop = MediaQuery.paddingOf(context).top;
    return AppScaffold(
      appBarOverContent: true,
      appBar: PillAppBar(
        statusTop: statusTop,
        child: Row(
          children: [
            IconButton(
              icon: const Icon(Symbols.arrow_back),
              onPressed: () => Navigator.of(context).pop(),
            ),
            const Gap(SolSpace.xs),
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'walletInvoice'.tr(),
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ),
              ),
            ),
          ],
        ),
      ),
      body: WalletInvoiceDetailView(
        invoiceId: invoiceId,
        topInset: statusTop + kPillAppBarHeight,
      ),
    );
  }
}

class WalletInvoiceDetailView extends ConsumerStatefulWidget {
  final String invoiceId;
  final double topInset;
  final VoidCallback? onPaid;

  const WalletInvoiceDetailView({
    super.key,
    required this.invoiceId,
    this.topInset = 0,
    this.onPaid,
  });

  @override
  ConsumerState<WalletInvoiceDetailView> createState() =>
      _WalletInvoiceDetailViewState();
}

class _WalletInvoiceDetailViewState
    extends ConsumerState<WalletInvoiceDetailView> {
  WalletInvoice? _invoice;
  Object? _error;
  bool _loading = true;
  bool _paying = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(WalletInvoiceDetailView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.invoiceId != widget.invoiceId) {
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
      final response = await client.dio.get<Map<String, dynamic>>(
        '/stargate/invoices/mine/${widget.invoiceId}',
      );
      if (!mounted) return;
      setState(() {
        _invoice = WalletInvoice.fromJson(
          Map<String, dynamic>.from(response.data ?? const {}),
        );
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

  Future<void> _pay() async {
    final invoice = _invoice;
    if (invoice == null || !invoice.isOpen || _paying) return;
    setState(() => _paying = true);
    try {
      final client = ref.read(solarNetworkClientProvider);
      final response = await client.dio.post<Map<String, dynamic>>(
        '/stargate/invoices/mine/${invoice.id}/pay',
      );
      final updated = WalletInvoice.fromJson(
        Map<String, dynamic>.from(response.data ?? const {}),
      );
      ref.invalidate(walletMyInvoicesProvider);
      ref.invalidate(walletCurrentProvider);
      ref.invalidate(walletListProvider);
      ref.invalidate(walletStatsProvider);
      widget.onPaid?.call();
      if (!mounted) return;
      setState(() {
        _invoice = updated;
        _paying = false;
      });
      showSnackBar('paymentSuccess'.tr());
    } on DioException catch (err) {
      if (!mounted) return;
      setState(() => _paying = false);
      if (err.response?.statusCode == 402) {
        showErrorAlert('walletInvoiceInsufficientFunds'.tr());
      } else {
        showErrorAlert(err);
      }
    } catch (err) {
      if (!mounted) return;
      setState(() => _paying = false);
      showErrorAlert(err);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null) {
      return ResponseErrorWidget(error: _error!, onRetry: _load);
    }
    final invoice = _invoice;
    if (invoice == null) {
      return const Center(child: CircularProgressIndicator());
    }

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final statusText = walletInvoiceStatusText(invoice.status);
    final statusColor = walletInvoiceStatusColor(context, invoice.status);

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
                      Container(
                        width: 44,
                        height: 44,
                        decoration: BoxDecoration(
                          color: scheme.onPrimaryContainer.withValues(
                            alpha: 0.12,
                          ),
                          shape: BoxShape.circle,
                        ),
                        child: Icon(
                          Symbols.request_quote,
                          color: scheme.onPrimaryContainer,
                          size: 22,
                        ),
                      ),
                      const Gap(SolSpace.md),
                      Expanded(
                        child: Text(
                          invoice.displayTitle,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.titleMedium?.copyWith(
                            color: scheme.onPrimaryContainer,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      const Gap(SolSpace.sm),
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.md,
                          vertical: 5,
                        ),
                        decoration: BoxDecoration(
                          color: statusColor.withValues(alpha: 0.18),
                          borderRadius: SolRadius.pillRadius,
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 6,
                              height: 6,
                              decoration: BoxDecoration(
                                color: statusColor,
                                shape: BoxShape.circle,
                              ),
                            ),
                            const Gap(5),
                            Text(
                              statusText,
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: statusColor,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  const Gap(SolSpace.lg),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    children: [
                      Expanded(
                        child: Text(
                          formatAmountWithSuffix(invoice.amount),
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
                        walletCurrencyShort(invoice.currency),
                        style: theme.textTheme.titleMedium?.copyWith(
                          color: scheme.onPrimaryContainer,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ],
                  ),
                  if (invoice.dueAt != null || invoice.autoCharge) ...[
                    const Gap(SolSpace.md),
                    Wrap(
                      spacing: SolSpace.sm,
                      runSpacing: SolSpace.xs,
                      children: [
                        if (invoice.dueAt != null)
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: SolSpace.md,
                              vertical: SolSpace.xs + 1,
                            ),
                            decoration: BoxDecoration(
                              color: invoice.isOverdue
                                  ? scheme.errorContainer.withValues(
                                      alpha: 0.85,
                                    )
                                  : scheme.onPrimaryContainer.withValues(
                                      alpha: 0.1,
                                    ),
                              borderRadius: SolRadius.pillRadius,
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(
                                  Symbols.schedule,
                                  size: 13,
                                  color: invoice.isOverdue
                                      ? scheme.onErrorContainer
                                      : scheme.onPrimaryContainer,
                                ),
                                const Gap(SolSpace.xs),
                                Text(
                                  '${'walletInvoiceDueAt'.tr()}: ${DateFormat.yMMMd().add_Hm().format(invoice.dueAt!)}',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: invoice.isOverdue
                                        ? scheme.onErrorContainer
                                        : scheme.onPrimaryContainer,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        if (invoice.autoCharge)
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: SolSpace.md,
                              vertical: SolSpace.xs + 1,
                            ),
                            decoration: BoxDecoration(
                              color: scheme.onPrimaryContainer.withValues(
                                alpha: 0.1,
                              ),
                              borderRadius: SolRadius.pillRadius,
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(
                                  Symbols.autorenew,
                                  size: 13,
                                  color: scheme.onPrimaryContainer,
                                ),
                                const Gap(SolSpace.xs),
                                Text(
                                  'walletInvoiceAutoCharge'.tr(),
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: scheme.onPrimaryContainer,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                              ],
                            ),
                          ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
        if (invoice.items.isNotEmpty) ...[
          const Gap(SolSpace.lg),
          Container(
            padding: const EdgeInsets.all(SolSpace.lg),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerLow,
              borderRadius: SolRadius.cardRadius,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  'walletInvoiceItems'.tr(),
                  style: theme.textTheme.labelLarge?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const Gap(SolSpace.md),
                Column(
                  spacing: SolSpace.sm,
                  children: [
                    for (final item in invoice.items)
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.md,
                          vertical: SolSpace.md,
                        ),
                        decoration: BoxDecoration(
                          color: scheme.surfaceContainerLowest,
                          borderRadius: BorderRadius.circular(SolRadius.md),
                        ),
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Expanded(
                              child: Text(
                                item.description,
                                style: theme.textTheme.bodyMedium?.copyWith(
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                            const Gap(SolSpace.md),
                            Text(
                              '${formatAmountWithSuffix(item.amount)} ${walletCurrencyShort(invoice.currency)}',
                              style: theme.textTheme.bodyMedium?.copyWith(
                                fontWeight: FontWeight.w700,
                                fontFeatures: const [
                                  FontFeature.tabularFigures(),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ),
                  ],
                ),
              ],
            ),
          ),
        ],
        const Gap(SolSpace.lg),
        Container(
          padding: const EdgeInsets.all(SolSpace.lg),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerLow,
            borderRadius: SolRadius.cardRadius,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'details'.tr(),
                style: theme.textTheme.labelLarge?.copyWith(
                  color: scheme.onSurfaceVariant,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const Gap(SolSpace.md),
              _InvoiceDetailRow(
                label: 'status'.tr(),
                value: statusText,
                color: statusColor,
              ),
              if (invoice.reference.isNotEmpty)
                _InvoiceDetailRow(
                  label: 'walletInvoiceReference'.tr(),
                  value: invoice.reference,
                  copyable: true,
                ),
              _InvoiceDetailRow(
                label: 'walletInvoiceId'.tr(),
                value: invoice.id,
                copyable: true,
              ),
              if (invoice.transactionId != null &&
                  invoice.transactionId!.isNotEmpty)
                _InvoiceDetailRow(
                  label: 'transactionId'.tr(),
                  value: invoice.transactionId!,
                  copyable: true,
                ),
              if (invoice.createdAt != null)
                _InvoiceDetailRow(
                  label: 'date'.tr(),
                  value: DateFormat.yMMMd().add_Hm().format(invoice.createdAt!),
                ),
              if (invoice.dueAt != null)
                _InvoiceDetailRow(
                  label: 'walletInvoiceDueAt'.tr(),
                  value: DateFormat.yMMMd().add_Hm().format(invoice.dueAt!),
                  color: invoice.isOverdue ? expenseColor(context) : null,
                ),
              _InvoiceDetailRow(
                label: 'walletInvoiceAutoCharge'.tr(),
                value: invoice.autoCharge ? 'yes'.tr() : 'no'.tr(),
              ),
              if (invoice.payerWalletId.isNotEmpty)
                _InvoiceDetailRow(
                  label: 'payerWalletId'.tr(),
                  value: invoice.payerWalletId,
                  copyable: true,
                ),
              if (invoice.payeeWalletId.isNotEmpty)
                _InvoiceDetailRow(
                  label: 'payeeWalletId'.tr(),
                  value: invoice.payeeWalletId,
                  copyable: true,
                ),
            ],
          ),
        ),
        if (invoice.isOpen) ...[
          const Gap(SolSpace.xl),
          FilledButton.icon(
            onPressed: _paying ? null : _pay,
            icon: _paying
                ? const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Symbols.payments),
            label: Text('walletInvoicePay'.tr()),
            style: FilledButton.styleFrom(
              minimumSize: const Size(double.infinity, 52),
            ),
          ),
        ],
      ],
    );
  }
}

class _InvoiceDetailRow extends StatelessWidget {
  final String label;
  final String value;
  final bool copyable;
  final Color? color;

  const _InvoiceDetailRow({
    required this.label,
    required this.value,
    this.copyable = false,
    this.color,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: SolSpace.xs),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 120,
            child: Text(
              label,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          const Gap(SolSpace.sm),
          Expanded(
            child: copyable
                ? InkWell(
                    onTap: () {
                      Clipboard.setData(ClipboardData(text: value));
                      showSnackBar('copiedToClipboard'.tr());
                    },
                    borderRadius: BorderRadius.circular(SolRadius.xs),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Flexible(
                          child: Text(
                            value,
                            style: theme.textTheme.bodyMedium?.copyWith(
                              color: scheme.primary,
                            ),
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        const Gap(SolSpace.xs),
                        Icon(
                          Symbols.content_copy,
                          size: 13,
                          color: scheme.onSurfaceVariant,
                        ),
                      ],
                    ),
                  )
                : Text(
                    value,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: color,
                      fontWeight: color != null ? FontWeight.w600 : null,
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}
