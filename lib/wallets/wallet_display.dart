import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
import 'package:gap/gap.dart';
import 'package:island/core/theme.dart';
import 'package:island/payments/payment_overlay.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/wallets/invoice.dart';
import 'package:island/wallets/wallet.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final _uuidLikePattern = RegExp(
  r'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$',
);
final _opaqueHexPattern = RegExp(r'^[0-9a-fA-F]{16,}$');
final _opaqueTokenPattern = RegExp(r'^[a-zA-Z0-9]{20,}$');
final _opaquePrefixedIdPattern = RegExp(r'^[a-zA-Z]{2,8}[_-][0-9a-fA-F]{12,}$');

/// Returns `true` when [value] looks like an opaque machine identifier (UUID,
/// long hex/ULID token, or prefixed hash) that should not be displayed as
/// primary user-facing text.
bool isOpaqueWalletIdentifier(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) return true;
  if (_uuidLikePattern.hasMatch(trimmed)) return true;
  if (_opaqueHexPattern.hasMatch(trimmed)) return true;
  if (_opaquePrefixedIdPattern.hasMatch(trimmed)) return true;
  if (_opaqueTokenPattern.hasMatch(trimmed) &&
      RegExp(r'\d').hasMatch(trimmed) &&
      RegExp(r'[a-zA-Z]').hasMatch(trimmed)) {
    return true;
  }
  return false;
}

/// Turns a technical app/product/invoice identifier into a readable label,
/// returning `null` if the identifier is empty or looks like an opaque ID.
String? humanizeWalletIdentifier(String? raw) {
  if (raw == null) return null;
  var value = raw.trim();
  if (value.isEmpty) return null;

  final lower = value.toLowerCase();
  if (lower == 'internal' ||
      lower == 'system' ||
      lower == 'dev.solsynth.solian' ||
      lower == 'solian' ||
      lower == 'solar_network') {
    return 'walletInternalService'.tr();
  }

  // Strip namespace prefixes like `developer.app:abc` or `app:xyz`.
  if (value.contains(':')) {
    final colonParts = value.split(':');
    final tail = colonParts.last.trim();
    if (tail.isEmpty || isOpaqueWalletIdentifier(tail)) {
      return null;
    }
    value = tail;
  }

  // Strip reverse-domain / dotted namespace prefixes (e.g. dev.solsynth.solian.quota_pack).
  if (value.contains('.')) {
    final segments = value
        .split('.')
        .map((s) => s.trim())
        .where((s) => s.isNotEmpty)
        .toList();
    if (segments.isEmpty) return null;
    final last = segments.last;
    if (isOpaqueWalletIdentifier(last)) return null;
    value = last;
  }

  if (isOpaqueWalletIdentifier(value)) return null;

  // Insert spaces for camelCase, snake_case, and kebab-case.
  final spaced = value
      .replaceAllMapped(
        RegExp(r'([a-z0-9])([A-Z])'),
        (m) => '${m.group(1)} ${m.group(2)}',
      )
      .replaceAll(RegExp(r'[_-]+'), ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();

  if (spaced.isEmpty) return null;

  final words = spaced.split(' ').map((word) {
    if (word.isEmpty) return word;
    if (word.length <= 3 && word == word.toUpperCase()) return word;
    return '${word[0].toUpperCase()}${word.substring(1)}';
  });

  return words.join(' ');
}

/// Resolves a wallet ID against the user's loaded wallets to show a friendly
/// wallet name instead of a raw UUID.
String? resolveWalletDisplayName(
  String? walletId,
  List<SnWallet>? wallets, {
  String? fallback,
}) {
  final id = walletId?.trim();
  if (id == null || id.isEmpty) return fallback;

  if (wallets != null) {
    for (final wallet in wallets) {
      if (wallet.id == id) {
        if (wallet.name.trim().isNotEmpty) return wallet.name.trim();
        return wallet.isPrimary ? 'personalWallet'.tr() : 'wallet'.tr();
      }
    }
  }
  return fallback;
}

/// Human-readable status text for [SnWalletOrder.status].
String walletOrderStatusText(int status) {
  return switch (status) {
    0 => 'pending'.tr(),
    1 => 'walletInvoiceStatusPaid'.tr(),
    2 => 'cancelled'.tr(),
    3 => 'completed'.tr(),
    4 => 'expired'.tr(),
    _ => 'walletOrder'.tr(),
  };
}

/// Semantic color for [SnWalletOrder.status].
Color walletOrderStatusColor(BuildContext context, int status) {
  return switch (status) {
    0 => pendingColor(context),
    1 => incomeColor(context),
    2 => cancelledColor(context),
    3 => frozenColor(context),
    4 => expenseColor(context),
    _ => Theme.of(context).colorScheme.onSurfaceVariant,
  };
}

/// Resolves a user-friendly title and secondary label for a wallet order,
/// avoiding raw UUIDs and machine identifiers.
({String title, String? merchant, String? itemLabel}) describeWalletOrder(
  SnWalletOrder order, {
  PaymentOverlayOrderApp? app,
  String? productIdentifier,
  String? developerName,
}) {
  final appName = app?.name.trim();
  final resolvedAppName = (appName != null && appName.isNotEmpty)
      ? appName
      : humanizeWalletIdentifier(order.appIdentifier);

  final rawProduct =
      productIdentifier ??
      order.meta['product_identifier']?.toString() ??
      order.meta['productIdentifier']?.toString();
  final formattedProduct = humanizeWalletIdentifier(rawProduct);
  final remarks = order.remarks?.trim();

  final primaryItem = (formattedProduct != null && formattedProduct.isNotEmpty)
      ? formattedProduct
      : (remarks != null && remarks.isNotEmpty ? remarks : null);

  final merchant =
      resolvedAppName ??
      (developerName != null && developerName.trim().isNotEmpty
          ? developerName.trim()
          : null);

  final String title;
  if (primaryItem != null && merchant != null && primaryItem != merchant) {
    title = primaryItem;
  } else if (primaryItem != null) {
    title = primaryItem;
  } else if (merchant != null) {
    title = merchant;
  } else {
    title = 'walletOrder'.tr();
  }

  return (
    title: title,
    merchant: merchant != title ? merchant : null,
    itemLabel: primaryItem,
  );
}

/// Returns a clean user-facing title for an invoice.
String formatInvoiceDisplayTitle(WalletInvoice invoice) {
  final desc = invoice.description?.trim();
  if (desc != null && desc.isNotEmpty) return desc;

  final humanizedRef = humanizeWalletIdentifier(invoice.reference);
  if (humanizedRef != null && humanizedRef.isNotEmpty) return humanizedRef;

  final issuer = formatInvoiceIssuer(invoice);
  if (issuer != null && issuer.isNotEmpty) return issuer;

  return 'walletInvoice'.tr();
}

/// Returns a human-readable issuer label for an invoice, or `null` if only an
/// opaque identifier is present.
String? formatInvoiceIssuer(WalletInvoice invoice) {
  return humanizeWalletIdentifier(invoice.appIdentifier);
}

/// Converts a backend invoice `payment_error` code into user-friendly text.
String? formatInvoicePaymentError(String? rawError) {
  final trimmed = rawError?.trim();
  if (trimmed == null || trimmed.isEmpty) return null;

  return switch (trimmed.toLowerCase()) {
    'insufficient_funds' => 'walletInvoiceInsufficientFunds'.tr(),
    'wallet_not_found' => 'walletNotFound'.tr(),
    _ => humanizeWalletIdentifier(trimmed) ?? trimmed,
  };
}

/// Builds a concise, ID-free subtitle for an invoice list tile.
String formatInvoiceListSubtitle(WalletInvoice invoice) {
  final parts = <String>[];

  if (invoice.items.isNotEmpty) {
    parts.add(
      invoice.items.length == 1
          ? 'walletInvoiceItemCountOne'.tr()
          : 'walletInvoiceItemCount'.tr(
              namedArgs: {'count': '${invoice.items.length}'},
            ),
    );
  }

  if (invoice.isOverdue) {
    parts.add('walletInvoiceOverdue'.tr());
  } else if (invoice.isOpen && invoice.dueAt != null) {
    parts.add(
      '${'walletInvoiceDueAt'.tr()} ${DateFormat.MMMd().format(invoice.dueAt!)}',
    );
  } else if (invoice.createdAt != null) {
    parts.add(DateFormat.yMMMd().format(invoice.createdAt!));
  }

  if (invoice.autoCharge && invoice.isOpen) {
    parts.add('walletInvoiceAutoCharge'.tr());
  }

  if (parts.isEmpty && invoice.dueAt != null) {
    parts.add(DateFormat.yMMMd().format(invoice.dueAt!));
  }

  return parts.join(' · ');
}

/// Compact status pill with a leading indicator dot.
class WalletStatusPill extends StatelessWidget {
  final String text;
  final Color color;
  final bool dense;

  const WalletStatusPill({
    super.key,
    required this.text,
    required this.color,
    this.dense = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      padding: EdgeInsets.symmetric(
        horizontal: dense ? SolSpace.sm : SolSpace.md,
        vertical: dense ? SolSpace.xxs + 1 : 5,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.14),
        borderRadius: SolRadius.pillRadius,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 6,
            height: 6,
            decoration: BoxDecoration(color: color, shape: BoxShape.circle),
          ),
          const Gap(5),
          Text(
            text,
            style: theme.textTheme.labelSmall?.copyWith(
              color: color,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.2,
            ),
          ),
        ],
      ),
    );
  }
}

/// Tonal surface card shared by order, invoice, and transaction details.
class WalletDetailSectionCard extends StatelessWidget {
  final String? title;
  final Widget? trailing;
  final List<Widget> children;
  final EdgeInsetsGeometry padding;

  const WalletDetailSectionCard({
    super.key,
    this.title,
    this.trailing,
    required this.children,
    this.padding = const EdgeInsets.all(SolSpace.lg),
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      width: double.infinity,
      padding: padding,
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (title != null) ...[
            Row(
              children: [
                Expanded(
                  child: Text(
                    title!,
                    style: theme.textTheme.labelLarge?.copyWith(
                      color: scheme.onSurfaceVariant,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                ?trailing,
              ],
            ),
            const Gap(SolSpace.md),
          ],
          ...children,
        ],
      ),
    );
  }
}

/// Key-value row for wallet detail cards.
class WalletDetailInfoRow extends StatelessWidget {
  final String label;
  final String value;
  final bool copyable;
  final bool monospace;
  final Color? valueColor;

  const WalletDetailInfoRow({
    super.key,
    required this.label,
    required this.value,
    this.copyable = false,
    this.monospace = false,
    this.valueColor,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final textStyle = theme.textTheme.bodyMedium?.copyWith(
      color: valueColor ?? (copyable ? scheme.primary : scheme.onSurface),
      fontWeight: valueColor != null ? FontWeight.w600 : FontWeight.w500,
      fontFamily: monospace ? 'monospace' : null,
      fontSize: monospace ? 12.5 : null,
    );

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: SolSpace.xs + 1),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 116,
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
                      mainAxisAlignment: MainAxisAlignment.end,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Flexible(
                          child: Text(
                            value,
                            textAlign: TextAlign.end,
                            style: textStyle,
                            maxLines: 1,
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
                : Text(value, textAlign: TextAlign.end, style: textStyle),
          ),
        ],
      ),
    );
  }
}

/// Entry shown inside [WalletReferenceDisclosure].
class WalletReferenceEntry {
  final String label;
  final String value;

  const WalletReferenceEntry({required this.label, required this.value});
}

/// Collapsed-by-default disclosure card that keeps technical IDs (order ID,
/// invoice ID, transaction ID, etc.) out of the user's way while still making
/// them easy to inspect and copy when needed for support.
class WalletReferenceDisclosure extends StatefulWidget {
  final List<WalletReferenceEntry> entries;
  final String? title;

  const WalletReferenceDisclosure({
    super.key,
    required this.entries,
    this.title,
  });

  @override
  State<WalletReferenceDisclosure> createState() =>
      _WalletReferenceDisclosureState();
}

class _WalletReferenceDisclosureState extends State<WalletReferenceDisclosure> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final validEntries = widget.entries
        .where((e) => e.value.trim().isNotEmpty)
        .toList();
    if (validEntries.isEmpty) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Material(
      color: scheme.surfaceContainerLow,
      borderRadius: SolRadius.cardRadius,
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            onTap: () => setState(() => _expanded = !_expanded),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: SolSpace.lg,
                vertical: SolSpace.md,
              ),
              child: Row(
                children: [
                  Icon(Symbols.tag, size: 16, color: scheme.onSurfaceVariant),
                  const Gap(SolSpace.sm),
                  Expanded(
                    child: Text(
                      widget.title ?? 'walletReferenceIds'.tr(),
                      style: theme.textTheme.labelLarge?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                  AnimatedRotation(
                    turns: _expanded ? 0.5 : 0.0,
                    duration: const Duration(milliseconds: 180),
                    child: Icon(
                      Symbols.keyboard_arrow_down,
                      size: 18,
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          ),
          AnimatedCrossFade(
            firstChild: const SizedBox.shrink(),
            secondChild: Padding(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.lg,
                0,
                SolSpace.lg,
                SolSpace.md,
              ),
              child: Column(
                children: [
                  Divider(
                    height: 1,
                    color: scheme.outlineVariant.withValues(alpha: 0.5),
                  ),
                  const Gap(SolSpace.sm),
                  for (final entry in validEntries)
                    WalletDetailInfoRow(
                      label: entry.label,
                      value: entry.value,
                      copyable: true,
                      monospace: true,
                    ),
                ],
              ),
            ),
            crossFadeState: _expanded
                ? CrossFadeState.showSecond
                : CrossFadeState.showFirst,
            duration: const Duration(milliseconds: 180),
          ),
        ],
      ),
    );
  }
}
