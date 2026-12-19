import 'package:dio/dio.dart';
import 'package:dropdown_button2/dropdown_button2.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:island/shared/hooks/material_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_picker.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/core/services/event_bus.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/page_app_bar.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/payments/order_detail.dart';
import 'package:island/payments/payment_overlay.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:pinput/pinput.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:island/shared/widgets/pagination_list.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/core/utils/text.dart';
import 'package:island/wallets/invoice.dart';
import 'package:island/wallets/pin_status.dart';
import 'package:island/wallets/realtime_wallet.dart';
import 'package:island/wallets/transaction_detail.dart';
import 'package:island/route.gr.dart';

part 'wallet.g.dart';

PinTheme buildOutlinedPinTheme(BuildContext context) {
  final colorScheme = Theme.of(context).colorScheme;
  return PinTheme(
    width: 48,
    height: 56,
    textStyle: Theme.of(context).textTheme.titleMedium?.copyWith(
      fontWeight: FontWeight.w700,
      fontFeatures: const [FontFeature.tabularFigures()],
    ),
    decoration: BoxDecoration(
      color: colorScheme.surfaceContainerHigh,
      borderRadius: BorderRadius.circular(SolRadius.md),
    ),
  );
}

InputDecoration _walletInputDecoration(
  BuildContext context, {
  String? labelText,
  String? hintText,
  String? suffixText,
  bool alignLabelWithHint = false,
  Color? fillColor,
  EdgeInsetsGeometry? contentPadding,
}) {
  final colorScheme = Theme.of(context).colorScheme;
  final border = OutlineInputBorder(
    borderRadius: SolRadius.inputRadius,
    borderSide: BorderSide.none,
  );
  return InputDecoration(
    labelText: labelText,
    hintText: hintText,
    suffixText: suffixText,
    alignLabelWithHint: alignLabelWithHint,
    filled: true,
    fillColor: fillColor ?? colorScheme.surfaceContainerLow,
    contentPadding: contentPadding ?? SolInsets.input,
    border: border,
    enabledBorder: border,
    focusedBorder: border,
    disabledBorder: border,
  );
}

class _WalletSectionCard extends StatelessWidget {
  final String? title;
  final List<Widget> children;
  final EdgeInsetsGeometry padding;

  const _WalletSectionCard({
    this.title,
    required this.children,
    this.padding = const EdgeInsets.all(SolSpace.lg),
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    return Container(
      padding: padding,
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (title != null) ...[
            Text(
              title!,
              style: theme.textTheme.labelLarge?.copyWith(
                color: colorScheme.onSurfaceVariant,
                fontWeight: FontWeight.w700,
              ),
            ),
            const Gap(SolSpace.md),
          ],
          ...children,
        ],
      ),
    );
  }
}

class _WalletTonalSegment<T> {
  final T value;
  final String label;
  final IconData? icon;

  const _WalletTonalSegment({
    required this.value,
    required this.label,
    this.icon,
  });
}

class _WalletTonalSegmentBar<T> extends StatelessWidget {
  final List<_WalletTonalSegment<T>> segments;
  final T selected;
  final ValueChanged<T>? onChanged;
  final Color? trackColor;
  final Color? activeColor;
  final Color? activeForegroundColor;

  const _WalletTonalSegmentBar({
    required this.segments,
    required this.selected,
    required this.onChanged,
    this.trackColor,
    this.activeColor,
    this.activeForegroundColor,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final resolvedTrack = trackColor ?? colorScheme.surfaceContainerLow;
    final resolvedActive = activeColor ?? colorScheme.primaryContainer;
    final resolvedActiveFg =
        activeForegroundColor ?? colorScheme.onPrimaryContainer;

    return Container(
      padding: const EdgeInsets.all(SolSpace.xs),
      decoration: BoxDecoration(
        color: resolvedTrack,
        borderRadius: SolRadius.menuRadius,
      ),
      child: Row(
        children: [
          for (var i = 0; i < segments.length; i++) ...[
            if (i > 0) const Gap(SolSpace.xs),
            Expanded(
              child: _buildSegmentItem(
                context,
                theme,
                colorScheme,
                segments[i],
                segments[i].value == selected,
                resolvedActive,
                resolvedActiveFg,
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildSegmentItem(
    BuildContext context,
    ThemeData theme,
    ColorScheme colorScheme,
    _WalletTonalSegment<T> segment,
    bool isSelected,
    Color resolvedActive,
    Color resolvedActiveFg,
  ) {
    final enabled = onChanged != null;
    final fg = isSelected
        ? resolvedActiveFg
        : colorScheme.onSurfaceVariant.withValues(alpha: enabled ? 1.0 : 0.5);

    return Material(
      color: Colors.transparent,
      borderRadius: BorderRadius.circular(SolRadius.md),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: enabled ? () => onChanged!(segment.value) : null,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          padding: const EdgeInsets.symmetric(
            horizontal: SolSpace.md,
            vertical: 10,
          ),
          decoration: BoxDecoration(
            color: isSelected ? resolvedActive : Colors.transparent,
            borderRadius: BorderRadius.circular(SolRadius.md),
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            mainAxisSize: MainAxisSize.min,
            children: [
              if (segment.icon != null) ...[
                Icon(segment.icon, size: 16, color: fg),
                const Gap(SolSpace.xs + 2),
              ],
              Flexible(
                child: Text(
                  segment.label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelLarge?.copyWith(
                    color: fg,
                    fontWeight: isSelected ? FontWeight.w700 : FontWeight.w500,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _WalletSheetFooter extends StatelessWidget {
  final VoidCallback? onCancel;
  final VoidCallback? onSubmit;
  final String submitLabel;
  final Widget? submitIcon;
  final bool isSubmitting;

  const _WalletSheetFooter({
    required this.onCancel,
    required this.onSubmit,
    required this.submitLabel,
    this.submitIcon,
    this.isSubmitting = false,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return ColoredBox(
      color: colorScheme.surfaceContainerLow,
      child: Padding(
        padding: EdgeInsets.fromLTRB(
          SolSpace.xl,
          SolSpace.md,
          SolSpace.xl,
          SolSpace.md + MediaQuery.viewPaddingOf(context).bottom,
        ),
        child: Row(
          children: [
            Expanded(
              child: FilledButton.tonal(
                onPressed: isSubmitting ? null : onCancel,
                child: Text('cancel'.tr()),
              ),
            ),
            const Gap(SolSpace.md),
            Expanded(
              flex: 2,
              child: submitIcon != null
                  ? FilledButton.icon(
                      onPressed: isSubmitting ? null : onSubmit,
                      icon: submitIcon!,
                      label: Text(submitLabel),
                    )
                  : FilledButton(
                      onPressed: isSubmitting ? null : onSubmit,
                      child: Text(submitLabel),
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

Future<String?> _showWalletPinVerificationSheet(
  BuildContext context, {
  required String subtitle,
}) async {
  String enteredPin = '';

  return await showModalBottomSheet<String>(
    context: context,
    isScrollControlled: true,
    backgroundColor: Colors.transparent,
    useSafeArea: true,
    builder: (context) => StatefulBuilder(
      builder: (context, setModalState) {
        final theme = Theme.of(context);
        final colorScheme = theme.colorScheme;
        final defaultPinTheme = buildOutlinedPinTheme(context);

        return Container(
          decoration: BoxDecoration(
            color: colorScheme.surface,
            borderRadius: SolRadius.sheetRadius,
          ),
          child: Padding(
            padding: EdgeInsets.only(
              bottom: MediaQuery.of(context).viewInsets.bottom,
            ),
            child: SheetScaffold(
              titleText: 'enterPin'.tr(),
              heightFactor: 0.5,
              child: Column(
                children: [
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.all(SolSpace.xl),
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Container(
                            width: 48,
                            height: 48,
                            decoration: BoxDecoration(
                              color: colorScheme.primaryContainer,
                              shape: BoxShape.circle,
                            ),
                            child: Icon(
                              Symbols.lock,
                              color: colorScheme.onPrimaryContainer,
                              size: 24,
                            ),
                          ),
                          const Gap(SolSpace.lg),
                          Text(
                            subtitle,
                            style: theme.textTheme.titleMedium?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                            textAlign: TextAlign.center,
                          ),
                          const Gap(SolSpace.xxl),
                          Pinput(
                            length: 6,
                            obscureText: true,
                            keyboardType: TextInputType.number,
                            defaultPinTheme: defaultPinTheme,
                            focusedPinTheme: defaultPinTheme.copyDecorationWith(
                              color: colorScheme.primaryContainer,
                              borderRadius: BorderRadius.circular(SolRadius.md),
                            ),
                            submittedPinTheme: defaultPinTheme
                                .copyDecorationWith(
                                  color: colorScheme.surfaceContainerHighest,
                                  borderRadius: BorderRadius.circular(
                                    SolRadius.md,
                                  ),
                                ),
                            onSubmitted: (pin) {
                              Navigator.of(context).pop(pin);
                            },
                            onChanged: (String code) {
                              setModalState(() {
                                enteredPin = code;
                              });
                            },
                          ),
                        ],
                      ),
                    ),
                  ),
                  _WalletSheetFooter(
                    onCancel: () => Navigator.of(context).pop(),
                    onSubmit: enteredPin.length == 6
                        ? () => Navigator.of(context).pop(enteredPin)
                        : null,
                    submitLabel: 'confirm'.tr(),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    ),
  );
}

@riverpod
Future<SnWallet?> walletCurrent(Ref ref) async {
  try {
    final client = ref.watch(solarNetworkClientProvider);
    return await client.wallet.getWallet();
  } catch (err) {
    if (err is DioException && err.response?.statusCode == 404) {
      return null;
    }
    rethrow;
  }
}

@riverpod
Future<List<SnWallet>> walletList(Ref ref) async {
  final client = ref.watch(solarNetworkClientProvider);
  final wallets = await client.wallet.getWallets();
  // Deduplicate by ID in case server returns duplicates
  final uniqueWallets = <String, SnWallet>{};
  for (final wallet in wallets) {
    uniqueWallets.putIfAbsent(wallet.id, () => wallet);
  }
  return uniqueWallets.values.toList();
}

@riverpod
Future<SnWallet> walletById(Ref ref, String id) async {
  final client = ref.watch(solarNetworkClientProvider);
  return await client.wallet.getWalletById(id);
}

@riverpod
Future<SnWalletStats> walletStats(Ref ref) async {
  final client = ref.watch(solarNetworkClientProvider);
  return await client.wallet.getWalletStats();
}

@riverpod
Future<List<SnWalletExchangeOption>> walletExchangeOptions(Ref ref) async {
  final client = ref.watch(solarNetworkClientProvider);
  return client.wallet.getCurrencyExchanges();
}

class ExchangeCurrencySheet extends ConsumerStatefulWidget {
  final String? walletId;

  const ExchangeCurrencySheet({super.key, this.walletId});

  @override
  ConsumerState<ExchangeCurrencySheet> createState() =>
      _ExchangeCurrencySheetState();
}

class _ExchangeCurrencySheetState extends ConsumerState<ExchangeCurrencySheet> {
  final amountController = TextEditingController();
  late final ValueNotifier<String?> selectedSourceCurrencyNotifier;
  String? selectedSourceCurrency;
  bool isSubmitting = false;

  @override
  void initState() {
    super.initState();
    selectedSourceCurrencyNotifier = ValueNotifier(null);
  }

  @override
  void dispose() {
    amountController.dispose();
    selectedSourceCurrencyNotifier.dispose();
    super.dispose();
  }

  double? _parseAmount() {
    final amount = double.tryParse(amountController.text.trim());
    if (amount == null || amount <= 0) return null;
    return amount;
  }

  double _calculateTargetAmount(double amount, SnWalletExchangeOption option) {
    final targetAmount = amount * option.targetAmount / option.sourceAmount;
    return (targetAmount * 1000).truncateToDouble() / 1000;
  }

  String _formatAmount(double amount) => amount.toStringAsFixed(3);

  Widget _buildCurrencyBadge({
    required BuildContext context,
    required String currency,
    required String amount,
    required bool emphasize,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final foregroundColor = emphasize
        ? colorScheme.onPrimaryContainer
        : colorScheme.onSurface;

    return Container(
      padding: const EdgeInsets.all(SolSpace.md),
      decoration: BoxDecoration(
        color: emphasize
            ? colorScheme.primaryContainer
            : colorScheme.surfaceContainerLowest,
        borderRadius: BorderRadius.circular(SolRadius.md),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          WalletCurrencyMedallion(
            currency: currency,
            size: 38,
            iconSize: 20,
            emphasized: emphasize,
          ),
          const Gap(SolSpace.md),
          Text(
            walletCurrencyShort(currency),
            style: theme.textTheme.labelMedium?.copyWith(
              color: emphasize
                  ? colorScheme.onPrimaryContainer.withValues(alpha: 0.78)
                  : colorScheme.onSurfaceVariant,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.5,
            ),
          ),
          const Gap(SolSpace.xxs),
          Text(
            amount,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.titleMedium?.copyWith(
              color: foregroundColor,
              fontWeight: FontWeight.w700,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildRateSelector({
    required ThemeData theme,
    required List<SnWalletExchangeOption> options,
    required String effectiveSourceCurrency,
  }) {
    final colorScheme = theme.colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'walletExchangeRate'.tr(),
          style: theme.textTheme.labelMedium?.copyWith(
            color: colorScheme.onSurfaceVariant,
            fontWeight: FontWeight.w600,
          ),
        ),
        const Gap(SolSpace.sm),
        DropdownButtonHideUnderline(
          child: DropdownButton2<String>(
            underline: const SizedBox.shrink(),
            valueListenable: selectedSourceCurrencyNotifier,
            items: options.map((option) {
              return DropdownItem(
                value: option.sourceCurrency,
                child: Text(
                  '${option.sourceAmount} ${walletCurrencyShort(option.sourceCurrency)} → '
                  '${option.targetAmount} ${walletCurrencyShort(option.targetCurrency)}',
                ).padding(left: SolSpace.lg, right: SolSpace.sm),
              );
            }).toList(),
            onChanged: (value) {
              if (value != null) {
                setState(() => selectedSourceCurrency = value);
              }
            },
            selectedItemBuilder: (context) {
              return options.map((option) {
                return Text(
                  '${option.sourceAmount} ${walletCurrencyShort(option.sourceCurrency)} → '
                  '${option.targetAmount} ${walletCurrencyShort(option.targetCurrency)}',
                  overflow: TextOverflow.ellipsis,
                );
              }).toList();
            },
            buttonStyleData: ButtonStyleData(
              padding: const EdgeInsets.only(
                left: SolSpace.lg,
                right: SolSpace.sm,
              ),
              height: SolSpace.control + 4,
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainerLowest,
                borderRadius: BorderRadius.circular(SolRadius.md),
              ),
            ),
            iconStyleData: IconStyleData(
              icon: Icon(
                Symbols.keyboard_arrow_down,
                color: colorScheme.onSurfaceVariant,
              ),
            ),
            dropdownStyleData: DropdownStyleData(
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainerHigh,
                borderRadius: SolRadius.menuRadius,
              ),
            ),
            menuItemStyleData: const MenuItemStyleData(
              padding: EdgeInsets.zero,
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildPreview({
    required ThemeData theme,
    required SnWalletExchangeOption option,
    required double? amount,
    required double? targetAmount,
  }) {
    final colorScheme = theme.colorScheme;
    final hasAmount = amount != null && targetAmount != null;

    return Container(
      padding: const EdgeInsets.all(SolSpace.xl),
      decoration: BoxDecoration(
        color: colorScheme.primaryContainer,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(
                Symbols.swap_horiz,
                size: 20,
                color: colorScheme.onPrimaryContainer,
              ),
              const Gap(SolSpace.sm),
              Expanded(
                child: Text(
                  'walletExchangePreview'.tr(),
                  style: theme.textTheme.labelLarge?.copyWith(
                    color: colorScheme.onPrimaryContainer,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: SolSpace.sm,
                  vertical: SolSpace.xs,
                ),
                decoration: BoxDecoration(
                  color: colorScheme.onPrimaryContainer.withValues(alpha: 0.1),
                  borderRadius: SolRadius.pillRadius,
                ),
                child: Text(
                  '${option.sourceAmount} ${walletCurrencyShort(option.sourceCurrency)} = '
                  '${option.targetAmount} ${walletCurrencyShort(option.targetCurrency)}',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: colorScheme.onPrimaryContainer,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ],
          ),
          const Gap(SolSpace.lg),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(
                child: Text(
                  hasAmount ? _formatAmount(targetAmount) : '—',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.headlineMedium?.copyWith(
                    color: colorScheme.onPrimaryContainer,
                    fontWeight: FontWeight.w800,
                    letterSpacing: -0.8,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ),
              const Gap(SolSpace.sm),
              Text(
                walletCurrencyShort(option.targetCurrency),
                style: theme.textTheme.titleMedium?.copyWith(
                  color: colorScheme.onPrimaryContainer,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ],
          ),
          const Gap(SolSpace.xs),
          Text(
            hasAmount
                ? '${_formatAmount(amount)} ${walletCurrencyShort(option.sourceCurrency)}'
                : 'amount'.tr(),
            style: theme.textTheme.bodySmall?.copyWith(
              color: colorScheme.onPrimaryContainer.withValues(alpha: 0.72),
            ),
          ),
        ],
      ),
    );
  }

  Future<void> _submitExchange(SnWalletExchangeOption option) async {
    final amount = _parseAmount();
    if (amount == null) {
      showSnackBar('invalidAmount'.tr());
      return;
    }

    setState(() => isSubmitting = true);
    try {
      final client = ref.read(solarNetworkClientProvider);
      final result = await client.wallet.exchangeCurrency(
        amount: amount,
        currency: option.sourceCurrency,
        walletId: widget.walletId,
      );
      ref.invalidate(walletListProvider);
      ref.invalidate(walletCurrentProvider);
      ref.invalidate(walletStatsProvider);
      if (mounted) Navigator.of(context).pop(result);
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (mounted) setState(() => isSubmitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final exchanges = ref.watch(walletExchangeOptionsProvider);

    return SheetScaffold(
      titleText: 'walletExchangeTitle'.tr(),
      child: exchanges.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: Padding(
            padding: const EdgeInsets.all(SolSpace.xxl),
            child: Text(error.toString(), textAlign: TextAlign.center),
          ),
        ),
        data: (options) {
          if (options.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(SolSpace.xxl),
                child: Text(
                  'walletExchangeUnavailable'.tr(),
                  textAlign: TextAlign.center,
                ),
              ),
            );
          }

          final effectiveSourceCurrency =
              options.any(
                (option) => option.sourceCurrency == selectedSourceCurrency,
              )
              ? selectedSourceCurrency!
              : options.first.sourceCurrency;
          final selectedOption = options.firstWhere(
            (option) => option.sourceCurrency == effectiveSourceCurrency,
          );
          final amount = _parseAmount();
          final targetAmount = amount == null
              ? null
              : _calculateTargetAmount(amount, selectedOption);
          final canSubmit = amount != null && !isSubmitting;
          if (selectedSourceCurrencyNotifier.value != effectiveSourceCurrency) {
            selectedSourceCurrencyNotifier.value = effectiveSourceCurrency;
          }

          return Column(
            children: [
              Expanded(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(
                    SolSpace.xl,
                    SolSpace.xs,
                    SolSpace.xl,
                    SolSpace.xl,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: SolSpace.lg,
                    children: [
                      _WalletSectionCard(
                        children: [
                          Row(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Expanded(
                                child: _buildCurrencyBadge(
                                  context: context,
                                  currency: selectedOption.sourceCurrency,
                                  amount:
                                      '${selectedOption.sourceAmount} ${walletCurrencyShort(selectedOption.sourceCurrency)}',
                                  emphasize: false,
                                ),
                              ),
                              const Gap(SolSpace.md),
                              Expanded(
                                child: _buildCurrencyBadge(
                                  context: context,
                                  currency: selectedOption.targetCurrency,
                                  amount:
                                      '${selectedOption.targetAmount} ${walletCurrencyShort(selectedOption.targetCurrency)}',
                                  emphasize: true,
                                ),
                              ),
                            ],
                          ),
                          const Gap(SolSpace.lg),
                          _buildRateSelector(
                            theme: theme,
                            options: options,
                            effectiveSourceCurrency: effectiveSourceCurrency,
                          ),
                        ],
                      ),
                      TextField(
                        controller: amountController,
                        keyboardType: const TextInputType.numberWithOptions(
                          decimal: true,
                        ),
                        textInputAction: TextInputAction.done,
                        inputFormatters: [
                          FilteringTextInputFormatter.allow(
                            RegExp(r'^\d+\.?\d{0,3}'),
                          ),
                        ],
                        style: theme.textTheme.headlineSmall?.copyWith(
                          fontWeight: FontWeight.w700,
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                        decoration: _walletInputDecoration(
                          context,
                          labelText: 'amount'.tr(),
                          hintText: '0.000',
                          suffixText: walletCurrencyShort(
                            selectedOption.sourceCurrency,
                          ),
                        ),
                        onChanged: (_) => setState(() {}),
                        onSubmitted: (_) {
                          if (canSubmit) _submitExchange(selectedOption);
                        },
                        onTapOutside: (_) =>
                            FocusManager.instance.primaryFocus?.unfocus(),
                      ),
                      _buildPreview(
                        theme: theme,
                        option: selectedOption,
                        amount: amount,
                        targetAmount: targetAmount,
                      ),
                    ],
                  ),
                ),
              ),
              _WalletSheetFooter(
                isSubmitting: isSubmitting,
                onCancel: () => Navigator.of(context).pop(),
                onSubmit: canSubmit
                    ? () => _submitExchange(selectedOption)
                    : null,
                submitIcon: isSubmitting
                    ? const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.swap_horiz),
                submitLabel: 'walletExchangeSubmit'.tr(),
              ),
            ],
          );
        },
      ),
    );
  }
}

final walletStatsFilteredProvider = FutureProvider.autoDispose
    .family<SnWalletStats, ({String walletId, String currency, int period})>((
      ref,
      filter,
    ) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.dio.get<Map<String, dynamic>>(
        '/stargate/wallets/stats',
        options: Options(listFormat: ListFormat.multi),
        queryParameters: {
          'period': filter.period,
          'wallets': [filter.walletId],
          'currencies': [filter.currency],
        },
      );

      return SnWalletStats.fromJson(response.data!);
    });

class WalletTransferQrPayload {
  final String publicId;
  final String? displayName;
  final String? currency;
  final double? amount;
  final String? remark;

  const WalletTransferQrPayload({
    required this.publicId,
    this.displayName,
    this.currency,
    this.amount,
    this.remark,
  });
}

class WalletTransferRequestData {
  final String id;
  final String currency;
  final double amount;
  final String? remark;
  final bool freeze;
  final bool requireConfirmation;
  final DateTime expiresAt;
  final String payeeWalletId;
  final String? payeePublicId;
  final String? transactionId;

  const WalletTransferRequestData({
    required this.id,
    required this.currency,
    required this.amount,
    required this.freeze,
    required this.requireConfirmation,
    required this.expiresAt,
    required this.payeeWalletId,
    this.remark,
    this.payeePublicId,
    this.transactionId,
  });

  factory WalletTransferRequestData.fromJson(Map<String, dynamic> json) {
    return WalletTransferRequestData(
      id: json['id'].toString(),
      currency: json['currency'].toString(),
      amount: (json['amount'] as num).toDouble(),
      remark: json['remark']?.toString(),
      freeze: json['freeze'] as bool? ?? false,
      requireConfirmation:
          json['require_confirmation'] as bool? ??
          json['requireConfirmation'] as bool? ??
          false,
      expiresAt: DateTime.parse(json['expires_at'].toString()).toLocal(),
      payeeWalletId: json['payee_wallet_id'].toString(),
      payeePublicId: json['payee_public_id']?.toString(),
      transactionId: json['transaction_id']?.toString(),
    );
  }
}

String buildWalletTransferQrData({
  required String publicId,
  String? displayName,
  String? currency,
  double? amount,
  String? remark,
}) {
  final query = <String, String>{
    'publicId': publicId,
    if (displayName != null && displayName.trim().isNotEmpty)
      'name': displayName.trim(),
    if (currency != null && currency.trim().isNotEmpty) 'currency': currency,
    if (amount != null && amount > 0) 'amount': amount.toString(),
    if (remark != null && remark.trim().isNotEmpty) 'remark': remark.trim(),
  };

  return Uri(
    scheme: 'solian',
    host: 'wallet',
    path: '/transfer',
    queryParameters: query,
  ).toString();
}

String buildWalletTransferRequestDeepLink(String id) {
  return Uri(
    scheme: 'solian',
    host: 'wallet',
    path: '/transfer/requests/$id',
  ).toString();
}

String buildWalletTransferRequestShareUrl(String id) {
  return Uri(
    scheme: 'https',
    host: 'solian.app',
    path: '/wallet/transfer/requests/$id',
  ).toString();
}

WalletTransferQrPayload? parseWalletTransferQrPayload(String rawValue) {
  final value = rawValue.trim();
  if (value.isEmpty) return null;

  final uri = Uri.tryParse(value);
  if (uri == null) return null;

  final pathSegments = uri.pathSegments;
  final isCustomWalletTransfer =
      uri.scheme == 'solian' &&
      uri.host == 'wallet' &&
      pathSegments.length == 1 &&
      pathSegments.first == 'transfer';
  final isWebWalletTransfer =
      (uri.host == 'solian.app' || uri.host.endsWith('.solian.app')) &&
      pathSegments.length >= 2 &&
      pathSegments[0] == 'wallet' &&
      pathSegments[1] == 'transfer';

  if (!isCustomWalletTransfer && !isWebWalletTransfer) return null;

  final publicId = (uri.queryParameters['publicId'] ?? '').trim().toUpperCase();
  if (publicId.isEmpty) return null;

  final currency = uri.queryParameters['currency']?.trim();
  final normalizedCurrency = (currency != null && currency.isNotEmpty)
      ? currency
      : null;
  final amount = double.tryParse(uri.queryParameters['amount'] ?? '');
  final remark = uri.queryParameters['remark']?.trim();
  final name = uri.queryParameters['name']?.trim();

  return WalletTransferQrPayload(
    publicId: publicId,
    displayName: name?.isNotEmpty == true ? name : null,
    currency: normalizedCurrency,
    amount: amount != null && amount > 0 ? amount : null,
    remark: remark?.isNotEmpty == true ? remark : null,
  );
}

Future<WalletTransferRequestData> createWalletTransferRequest(
  WidgetRef ref, {
  required double amount,
  required String currency,
  String? walletId,
  String? remark,
  int expirationHours = 24,
  bool freeze = false,
  bool requireConfirmation = false,
}) async {
  final client = ref.read(solarNetworkClientProvider);
  final response = await client.dio.post<Map<String, dynamic>>(
    '/stargate/wallets/transfer/requests',
    data: {
      'amount': amount,
      'currency': currency,
      'wallet_id': walletId,
      'remark': remark,
      'expiration_hours': expirationHours,
      'freeze': freeze,
      'require_confirmation': requireConfirmation,
    },
  );
  return WalletTransferRequestData.fromJson(response.data!);
}

Future<WalletTransferRequestData> getWalletTransferRequest(
  WidgetRef ref,
  String id,
) async {
  final client = ref.read(solarNetworkClientProvider);
  final response = await client.dio.get<Map<String, dynamic>>(
    '/stargate/wallets/transfer/requests/$id',
  );
  return WalletTransferRequestData.fromJson(response.data!);
}

Future<void> submitWalletTransfer(
  BuildContext context,
  WidgetRef ref,
  Map<String, dynamic> transferData,
) async {
  final client = ref.read(solarNetworkClientProvider);
  try {
    showLoadingModal(context);
    await client.dio.post('/stargate/wallets/transfer', data: transferData);

    if (context.mounted) hideLoadingModal(context);

    ref.invalidate(transactionListProvider);
    ref.invalidate(walletCurrentProvider);
    ref.invalidate(walletListProvider);

    if (context.mounted) {
      showSnackBar('transferCreatedSuccessfully'.tr());
    }
  } catch (err) {
    showErrorAlert(err);
  } finally {
    if (context.mounted) hideLoadingModal(context);
  }
}

class CreateFundSheet extends ConsumerStatefulWidget {
  final String? payerWalletId;

  const CreateFundSheet({super.key, this.payerWalletId});

  @override
  ConsumerState<CreateFundSheet> createState() => _CreateFundSheetState();
}

class _CreateFundSheetState extends ConsumerState<CreateFundSheet> {
  final amountController = TextEditingController();
  final splitsController = TextEditingController(text: '1');
  final messageController = TextEditingController();
  final targetAmountController = TextEditingController();
  final contributionAmountController = TextEditingController();
  String selectedCurrency = 'golds';
  int selectedSplitType = 0; // 0: even, 1: random
  List<SnAccount> selectedRecipients = [];
  // Raising mode
  bool isRaising = false;
  int contributionType = 0; // 0: free, 1: fixed
  bool isOpen = true;
  DateTime? deadlineAt;

  @override
  void dispose() {
    amountController.dispose();
    messageController.dispose();
    splitsController.dispose();
    targetAmountController.dispose();
    contributionAmountController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return SheetScaffold(
      titleText: 'createFund'.tr(),
      child: Column(
        children: [
          Expanded(
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.xl,
                SolSpace.xs,
                SolSpace.xl,
                SolSpace.xl,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                spacing: SolSpace.lg,
                children: [
                  _WalletSectionCard(
                    children: [
                      TextField(
                        controller: amountController,
                        keyboardType: const TextInputType.numberWithOptions(
                          decimal: true,
                        ),
                        inputFormatters: [
                          FilteringTextInputFormatter.allow(
                            RegExp(r'^\d+\.?\d{0,2}'),
                          ),
                        ],
                        style: theme.textTheme.headlineSmall?.copyWith(
                          fontWeight: FontWeight.w700,
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                        decoration: _walletInputDecoration(
                          context,
                          labelText: 'fundAmount'.tr(),
                          hintText: '0.00',
                          suffixText: walletCurrencyShort(selectedCurrency),
                          fillColor: colorScheme.surfaceContainerLowest,
                        ),
                        onTapOutside: (_) =>
                            FocusManager.instance.primaryFocus?.unfocus(),
                      ),
                      const Gap(SolSpace.md),
                      _WalletTonalSegmentBar<String>(
                        trackColor: colorScheme.surfaceContainerLowest,
                        selected: selectedCurrency,
                        onChanged: (value) =>
                            setState(() => selectedCurrency = value),
                        segments: [
                          for (final entry in kCurrencyIconData.entries)
                            _WalletTonalSegment(
                              value: entry.key,
                              label: walletCurrencyShort(entry.key),
                              icon: entry.value,
                            ),
                        ],
                      ),
                      const Gap(SolSpace.md),
                      TextField(
                        controller: splitsController,
                        keyboardType: TextInputType.number,
                        inputFormatters: [
                          FilteringTextInputFormatter.digitsOnly,
                        ],
                        decoration: _walletInputDecoration(
                          context,
                          labelText: 'amountOfSplits'.tr(),
                          hintText: '1',
                          fillColor: colorScheme.surfaceContainerLowest,
                        ),
                        onTapOutside: (_) =>
                            FocusManager.instance.primaryFocus?.unfocus(),
                        onChanged: (value) {
                          if (value.isEmpty && selectedRecipients.isNotEmpty) {
                            splitsController.text = selectedRecipients.length
                                .toString();
                          }
                        },
                      ),
                      const Gap(SolSpace.md),
                      _WalletTonalSegmentBar<int>(
                        trackColor: colorScheme.surfaceContainerLowest,
                        selected: selectedSplitType,
                        onChanged: (value) =>
                            setState(() => selectedSplitType = value),
                        segments: [
                          _WalletTonalSegment(
                            value: 0,
                            label: 'evenSplit'.tr(),
                            icon: Symbols.balance,
                          ),
                          _WalletTonalSegment(
                            value: 1,
                            label: 'randomSplit'.tr(),
                            icon: Symbols.shuffle,
                          ),
                        ],
                      ),
                    ],
                  ),
                  _WalletSectionCard(
                    children: [
                      SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        title: Text(
                          'raisingMode'.tr(),
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        subtitle: Text('raisingModeHint'.tr()),
                        value: isRaising,
                        onChanged: (value) {
                          setState(() => isRaising = value);
                        },
                      ),
                      if (isRaising) ...[
                        const Gap(SolSpace.md),
                        TextField(
                          controller: targetAmountController,
                          keyboardType: const TextInputType.numberWithOptions(
                            decimal: true,
                          ),
                          inputFormatters: [
                            FilteringTextInputFormatter.allow(
                              RegExp(r'^\d+\.?\d{0,2}'),
                            ),
                          ],
                          decoration: _walletInputDecoration(
                            context,
                            labelText: 'targetAmount'.tr(),
                            hintText: '0.00 (unlimited)',
                            fillColor: colorScheme.surfaceContainerLowest,
                          ),
                          onTapOutside: (_) =>
                              FocusManager.instance.primaryFocus?.unfocus(),
                        ),
                        const Gap(SolSpace.md),
                        _WalletTonalSegmentBar<int>(
                          trackColor: colorScheme.surfaceContainerLowest,
                          selected: contributionType,
                          onChanged: (value) =>
                              setState(() => contributionType = value),
                          segments: [
                            _WalletTonalSegment(
                              value: 0,
                              label: 'freeContribution'.tr(),
                            ),
                            _WalletTonalSegment(
                              value: 1,
                              label: 'fixedContribution'.tr(),
                            ),
                          ],
                        ),
                        if (contributionType == 1) ...[
                          const Gap(SolSpace.md),
                          TextField(
                            controller: contributionAmountController,
                            keyboardType: const TextInputType.numberWithOptions(
                              decimal: true,
                            ),
                            inputFormatters: [
                              FilteringTextInputFormatter.allow(
                                RegExp(r'^\d+\.?\d{0,2}'),
                              ),
                            ],
                            decoration: _walletInputDecoration(
                              context,
                              labelText: 'contributionAmount'.tr(),
                              hintText: '0.00',
                              fillColor: colorScheme.surfaceContainerLowest,
                            ),
                            onTapOutside: (_) =>
                                FocusManager.instance.primaryFocus?.unfocus(),
                          ),
                        ],
                        const Gap(SolSpace.sm),
                        SwitchListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text('openToAll'.tr()),
                          subtitle: Text('openToAllHint'.tr()),
                          value: isOpen,
                          onChanged: (value) {
                            setState(() => isOpen = value);
                          },
                        ),
                        const Gap(SolSpace.xs),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: SolSpace.md,
                            vertical: SolSpace.sm,
                          ),
                          decoration: BoxDecoration(
                            color: colorScheme.surfaceContainerLowest,
                            borderRadius: BorderRadius.circular(SolRadius.md),
                          ),
                          child: Row(
                            children: [
                              Icon(
                                Symbols.calendar_today,
                                size: 20,
                                color: colorScheme.onSurfaceVariant,
                              ),
                              const Gap(SolSpace.md),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      'deadline'.tr(),
                                      style: theme.textTheme.labelMedium
                                          ?.copyWith(
                                            color: colorScheme.onSurfaceVariant,
                                          ),
                                    ),
                                    Text(
                                      deadlineAt != null
                                          ? DateFormat.yMMMd().add_Hm().format(
                                              deadlineAt!,
                                            )
                                          : 'noDeadline'.tr(),
                                      style: theme.textTheme.bodyMedium
                                          ?.copyWith(
                                            fontWeight: FontWeight.w600,
                                          ),
                                    ),
                                  ],
                                ),
                              ),
                              if (deadlineAt != null)
                                IconButton(
                                  icon: const Icon(Symbols.close),
                                  onPressed: () {
                                    setState(() => deadlineAt = null);
                                  },
                                ),
                              IconButton.filledTonal(
                                icon: const Icon(Symbols.edit_calendar),
                                onPressed: () async {
                                  final date = await showDatePicker(
                                    context: context,
                                    initialDate:
                                        deadlineAt ??
                                        DateTime.now().add(
                                          const Duration(days: 7),
                                        ),
                                    firstDate: DateTime.now(),
                                    lastDate: DateTime.now().add(
                                      const Duration(days: 365),
                                    ),
                                  );
                                  if (date != null && context.mounted) {
                                    final time = await showTimePicker(
                                      context: context,
                                      initialTime: TimeOfDay.fromDateTime(
                                        deadlineAt ??
                                            DateTime.now().add(
                                              const Duration(hours: 1),
                                            ),
                                      ),
                                    );
                                    if (time != null && mounted) {
                                      setState(() {
                                        deadlineAt = DateTime(
                                          date.year,
                                          date.month,
                                          date.day,
                                          time.hour,
                                          time.minute,
                                        );
                                      });
                                    }
                                  }
                                },
                              ),
                            ],
                          ),
                        ),
                      ],
                    ],
                  ),
                  _WalletSectionCard(
                    title: isRaising && isOpen
                        ? 'contributors'.tr()
                        : 'recipients'.tr(),
                    children: [
                      if (selectedRecipients.isNotEmpty) ...[
                        Column(
                          spacing: SolSpace.sm,
                          children: [
                            for (final recipient in selectedRecipients)
                              Container(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: SolSpace.md,
                                  vertical: SolSpace.sm,
                                ),
                                decoration: BoxDecoration(
                                  color: colorScheme.surfaceContainerLowest,
                                  borderRadius: BorderRadius.circular(
                                    SolRadius.md,
                                  ),
                                ),
                                child: Row(
                                  children: [
                                    ProfilePictureWidget(
                                      file: recipient.profile.picture,
                                      fallbackName: recipient.nick,
                                      radius: 18,
                                    ),
                                    const Gap(SolSpace.md),
                                    Expanded(
                                      child: Text(
                                        recipient.nick,
                                        style: theme.textTheme.titleSmall
                                            ?.copyWith(
                                              fontWeight: FontWeight.w600,
                                            ),
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                      ),
                                    ),
                                    IconButton(
                                      icon: Icon(
                                        Symbols.close,
                                        size: 18,
                                        color: colorScheme.error,
                                      ),
                                      onPressed: () => setState(
                                        () => selectedRecipients.remove(
                                          recipient,
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                          ],
                        ),
                        const Gap(SolSpace.md),
                      ] else ...[
                        EmptyState(
                          icon: Symbols.group,
                          title: 'noRecipientsSelected'.tr(),
                          description: 'selectRecipientsToSendFund'.tr(),
                          compact: true,
                        ),
                        const Gap(SolSpace.md),
                      ],
                      FilledButton.tonalIcon(
                        onPressed: () async {
                          final recipient =
                              await showModalBottomSheet<SnAccount>(
                                context: context,
                                useRootNavigator: true,
                                isScrollControlled: true,
                                builder: (context) =>
                                    const AccountPickerSheet(),
                              );
                          if (recipient != null &&
                              !selectedRecipients.contains(recipient)) {
                            setState(() => selectedRecipients.add(recipient));
                          }
                        },
                        icon: const Icon(Symbols.person_add),
                        label: Text(
                          selectedRecipients.isNotEmpty
                              ? 'addMoreRecipients'.tr()
                              : 'selectRecipients'.tr(),
                        ),
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(
                            double.infinity,
                            SolSpace.control,
                          ),
                        ),
                      ),
                    ],
                  ),
                  TextField(
                    controller: messageController,
                    decoration: _walletInputDecoration(
                      context,
                      labelText: 'personalMessage'.tr(),
                      hintText: 'addPersonalMessageForRecipients'.tr(),
                      alignLabelWithHint: true,
                    ),
                    maxLines: 3,
                    onTapOutside: (_) =>
                        FocusManager.instance.primaryFocus?.unfocus(),
                  ),
                ],
              ),
            ),
          ),
          _WalletSheetFooter(
            onCancel: () => Navigator.of(context).pop(),
            onSubmit: _createFund,
            submitLabel: 'createFund'.tr(),
          ),
        ],
      ),
    );
  }

  Future<void> _createFund() async {
    try {
      final amount = double.tryParse(amountController.text);
      final splits = int.tryParse(splitsController.text);

      if (amount == null || amount <= 0) {
        showErrorAlert('invalidAmount'.tr());
        return;
      }

      if (splits == null || splits <= 0) {
        showErrorAlert('invalidNumberOfSplits'.tr());
        return;
      }

      final data = {
        'currency': selectedCurrency,
        'total_amount': isRaising ? 0 : amount,
        'split_type': selectedSplitType,
        'amount_of_splits': splits,
        'recipient_account_ids': selectedRecipients.map((r) => r.id).toList(),
        'message': messageController.text.trim().isEmpty
            ? null
            : messageController.text.trim(),
        'pin_code': null,
        'is_raising': isRaising,
        'is_open': isOpen,
        if (widget.payerWalletId != null)
          'payer_wallet_id': widget.payerWalletId,
        if (isRaising) ...{
          'target_amount': double.tryParse(targetAmountController.text) ?? 0,
          'contribution_type': contributionType,
          if (contributionType == 1)
            'contribution_amount':
                double.tryParse(contributionAmountController.text) ?? 0,
          if (deadlineAt != null)
            'deadline_at': deadlineAt!.toUtc().toIso8601String(),
        },
      };

      final pinStatus = await fetchWalletPinStatus(ref);
      if (pinStatus.validationRequired) {
        if (!mounted) return;
        final enteredPin = await _showWalletPinVerificationSheet(
          context,
          subtitle: 'enterPinToConfirmPayment'.tr(),
        );
        if (enteredPin == null || enteredPin.isEmpty) return;
        data['pin_code'] = enteredPin;
      }

      if (mounted) Navigator.of(context).pop(data);
    } catch (err) {
      showErrorAlert(err);
    }
  }
}

class CreateTransferSheet extends ConsumerStatefulWidget {
  final String? payerWalletId;
  final String? initialTransferRequestId;
  final String? initialPayeePublicId;
  final String? initialPayeeName;
  final String? initialCurrency;
  final double? initialAmount;
  final String? initialRemark;
  final bool lockPayee;
  final bool lockAmount;
  final bool lockCurrency;
  final bool lockRemark;
  final bool initialFreezeTransfer;
  final bool initialRequireConfirmation;
  final bool hideTransferOptions;

  const CreateTransferSheet({
    super.key,
    this.payerWalletId,
    this.initialTransferRequestId,
    this.initialPayeePublicId,
    this.initialPayeeName,
    this.initialCurrency,
    this.initialAmount,
    this.initialRemark,
    this.lockPayee = false,
    this.lockAmount = false,
    this.lockCurrency = false,
    this.lockRemark = false,
    this.initialFreezeTransfer = false,
    this.initialRequireConfirmation = false,
    this.hideTransferOptions = false,
  });

  @override
  ConsumerState<CreateTransferSheet> createState() =>
      _CreateTransferSheetState();
}

class _CreateTransferSheetState extends ConsumerState<CreateTransferSheet> {
  final amountController = TextEditingController();
  final remarkController = TextEditingController();
  final publicIdController = TextEditingController();
  String selectedCurrency = 'golds';
  SnAccount? selectedPayee;
  int payeeType = 0;
  bool freezeTransfer = false;
  bool requireConfirmation = false;

  bool get hasLockedPublicId =>
      widget.lockPayee &&
      widget.initialPayeePublicId != null &&
      widget.initialPayeePublicId!.trim().isNotEmpty;

  bool get hasLockedAmount => widget.lockAmount && widget.initialAmount != null;

  bool get hasLockedCurrency =>
      widget.lockCurrency &&
      widget.initialCurrency != null &&
      widget.initialCurrency!.trim().isNotEmpty;

  bool get hasLockedRemark =>
      widget.lockRemark &&
      widget.initialRemark != null &&
      widget.initialRemark!.trim().isNotEmpty;

  @override
  void initState() {
    super.initState();
    final initialPublicId = widget.initialPayeePublicId?.trim();
    if (initialPublicId != null && initialPublicId.isNotEmpty) {
      payeeType = 1;
      publicIdController.text = initialPublicId.toUpperCase();
    }

    final initialCurrency = widget.initialCurrency?.trim();
    if (initialCurrency != null &&
        kCurrencyIconData.containsKey(initialCurrency)) {
      selectedCurrency = initialCurrency;
    }

    if (widget.initialAmount != null && widget.initialAmount! > 0) {
      amountController.text = widget.initialAmount!.toString();
    }

    final initialRemark = widget.initialRemark?.trim();
    if (initialRemark != null && initialRemark.isNotEmpty) {
      remarkController.text = initialRemark;
    }

    freezeTransfer = widget.initialFreezeTransfer;
    requireConfirmation = widget.initialRequireConfirmation;
  }

  @override
  void dispose() {
    amountController.dispose();
    remarkController.dispose();
    publicIdController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return SheetScaffold(
      titleText: 'createTransfer'.tr(),
      child: Column(
        children: [
          Expanded(
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.xl,
                SolSpace.xs,
                SolSpace.xl,
                SolSpace.xl,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                spacing: SolSpace.lg,
                children: [
                  _WalletSectionCard(
                    children: [
                      TextField(
                        controller: amountController,
                        readOnly: hasLockedAmount,
                        keyboardType: const TextInputType.numberWithOptions(
                          decimal: true,
                        ),
                        inputFormatters: [
                          FilteringTextInputFormatter.allow(
                            RegExp(r'^\d+\.?\d{0,2}'),
                          ),
                        ],
                        style: theme.textTheme.headlineSmall?.copyWith(
                          fontWeight: FontWeight.w700,
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                        decoration: _walletInputDecoration(
                          context,
                          labelText: 'transferAmount'.tr(),
                          hintText: '0.00',
                          suffixText: walletCurrencyShort(selectedCurrency),
                          fillColor: colorScheme.surfaceContainerLowest,
                        ),
                        onTapOutside: (_) =>
                            FocusManager.instance.primaryFocus?.unfocus(),
                      ),
                      const Gap(SolSpace.md),
                      _WalletTonalSegmentBar<String>(
                        trackColor: colorScheme.surfaceContainerLowest,
                        selected: selectedCurrency,
                        onChanged: hasLockedCurrency
                            ? null
                            : (value) =>
                                  setState(() => selectedCurrency = value),
                        segments: [
                          for (final entry in kCurrencyIconData.entries)
                            _WalletTonalSegment(
                              value: entry.key,
                              label: walletCurrencyShort(entry.key),
                              icon: entry.value,
                            ),
                        ],
                      ),
                    ],
                  ),
                  _WalletSectionCard(
                    title: 'payee'.tr(),
                    children: [
                      _WalletTonalSegmentBar<int>(
                        trackColor: colorScheme.surfaceContainerLowest,
                        selected: payeeType,
                        onChanged: hasLockedPublicId
                            ? null
                            : (value) => setState(() => payeeType = value),
                        segments: [
                          _WalletTonalSegment(
                            value: 0,
                            label: 'account'.tr(),
                            icon: Symbols.person,
                          ),
                          _WalletTonalSegment(
                            value: 1,
                            label: 'walletPublicId'.tr(),
                            icon: Symbols.tag,
                          ),
                        ],
                      ),
                      const Gap(SolSpace.md),
                      if (payeeType == 0) ...[
                        if (selectedPayee != null) ...[
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: SolSpace.md,
                              vertical: SolSpace.sm,
                            ),
                            decoration: BoxDecoration(
                              color: colorScheme.surfaceContainerLowest,
                              borderRadius: BorderRadius.circular(SolRadius.md),
                            ),
                            child: Row(
                              children: [
                                ProfilePictureWidget(
                                  file: selectedPayee!.profile.picture,
                                  fallbackName: selectedPayee!.nick,
                                  radius: 20,
                                ),
                                const Gap(SolSpace.md),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        selectedPayee!.nick,
                                        style: theme.textTheme.titleSmall
                                            ?.copyWith(
                                              fontWeight: FontWeight.w600,
                                            ),
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                      ),
                                      Text(
                                        'selectedPayee'.tr(),
                                        style: theme.textTheme.bodySmall
                                            ?.copyWith(
                                              color:
                                                  colorScheme.onSurfaceVariant,
                                            ),
                                      ),
                                    ],
                                  ),
                                ),
                                IconButton(
                                  icon: Icon(
                                    Symbols.close,
                                    size: 18,
                                    color: colorScheme.error,
                                  ),
                                  onPressed: () =>
                                      setState(() => selectedPayee = null),
                                ),
                              ],
                            ),
                          ),
                          const Gap(SolSpace.md),
                        ] else ...[
                          EmptyState(
                            icon: Symbols.person_add,
                            title: 'noPayeeSelected'.tr(),
                            description: 'selectPayeeToTransfer'.tr(),
                            compact: true,
                          ),
                          const Gap(SolSpace.md),
                        ],
                        FilledButton.tonalIcon(
                          onPressed: () async {
                            final payee = await showModalBottomSheet<SnAccount>(
                              context: context,
                              useRootNavigator: true,
                              isScrollControlled: true,
                              builder: (context) => const AccountPickerSheet(),
                            );
                            if (payee != null) {
                              setState(() => selectedPayee = payee);
                            }
                          },
                          icon: const Icon(Symbols.person_search),
                          label: Text('selectPayee'.tr()),
                          style: FilledButton.styleFrom(
                            minimumSize: const Size(
                              double.infinity,
                              SolSpace.control,
                            ),
                          ),
                        ),
                      ],
                      if (payeeType == 1)
                        Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          spacing: SolSpace.sm,
                          children: [
                            TextField(
                              controller: publicIdController,
                              decoration: _walletInputDecoration(
                                context,
                                labelText: 'walletPublicId'.tr(),
                                hintText: 'DNW-XXXX-XXXX-XXXX',
                                fillColor: colorScheme.surfaceContainerLowest,
                              ),
                              readOnly: hasLockedPublicId,
                              textCapitalization: TextCapitalization.characters,
                              onTapOutside: (_) =>
                                  FocusManager.instance.primaryFocus?.unfocus(),
                            ),
                            if (widget.initialPayeeName != null &&
                                widget.initialPayeeName!.trim().isNotEmpty)
                              Padding(
                                padding: const EdgeInsets.only(
                                  left: SolSpace.xs,
                                ),
                                child: Text(
                                  widget.initialPayeeName!,
                                  style: theme.textTheme.bodySmall?.copyWith(
                                    color: colorScheme.onSurfaceVariant,
                                  ),
                                ),
                              ),
                          ],
                        ),
                    ],
                  ),
                  TextField(
                    controller: remarkController,
                    readOnly: hasLockedRemark,
                    decoration: _walletInputDecoration(
                      context,
                      labelText: 'transferRemark'.tr(),
                      hintText: 'addRemarkForTransfer'.tr(),
                      alignLabelWithHint: true,
                    ),
                    maxLines: 3,
                    onTapOutside: (_) =>
                        FocusManager.instance.primaryFocus?.unfocus(),
                  ),
                  if (!widget.hideTransferOptions)
                    _WalletSectionCard(
                      title: 'transferOptions'.tr(),
                      children: [
                        SwitchListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text('freezeTransfer'.tr()),
                          subtitle: Text('freezeTransferHint'.tr()),
                          value: freezeTransfer,
                          onChanged: (value) {
                            setState(() => freezeTransfer = value);
                          },
                        ),
                        SwitchListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text('requireConfirmation'.tr()),
                          subtitle: Text('requireConfirmationHint'.tr()),
                          value: requireConfirmation,
                          onChanged: (value) {
                            setState(() => requireConfirmation = value);
                          },
                        ),
                      ],
                    ),
                ],
              ),
            ),
          ),
          _WalletSheetFooter(
            onCancel: () => Navigator.of(context).pop(),
            onSubmit: _createTransfer,
            submitLabel: 'createTransfer'.tr(),
          ),
        ],
      ),
    );
  }

  Future<void> _createTransfer() async {
    try {
      final amount = double.tryParse(amountController.text);

      if (amount == null || amount <= 0) {
        showErrorAlert('invalidAmount'.tr());
        return;
      }

      if (payeeType == 0 && selectedPayee == null) {
        showErrorAlert('noPayeeSelected'.tr());
        return;
      }

      if (payeeType == 1 && publicIdController.text.trim().isEmpty) {
        showErrorAlert('enterPublicId'.tr());
        return;
      }

      final data = <String, dynamic>{
        'amount': amount,
        'currency': selectedCurrency,
        'pin_code': null,
        'remark': remarkController.text.trim().isEmpty
            ? null
            : remarkController.text.trim(),
        'freeze': freezeTransfer,
        'require_confirmation': requireConfirmation,
      };

      if (widget.initialTransferRequestId != null) {
        data['transfer_request_id'] = widget.initialTransferRequestId;
      }

      if (widget.payerWalletId != null) {
        data['payer_wallet_id'] = widget.payerWalletId;
      }

      if (payeeType == 0) {
        data['payee_account_id'] = selectedPayee!.id;
      } else {
        data['payee_public_id'] = publicIdController.text.trim().toUpperCase();
      }

      final pinStatus = await fetchWalletPinStatus(ref);
      if (pinStatus.validationRequired) {
        if (!mounted) return;
        final enteredPin = await _showWalletPinVerificationSheet(
          context,
          subtitle: 'enterPinToConfirmTransfer'.tr(),
        );
        if (enteredPin == null || enteredPin.isEmpty) return;
        data['pin_code'] = enteredPin;
      }

      if (mounted) Navigator.of(context).pop(data);
    } catch (err) {
      showErrorAlert(err);
    }
  }
}

final transactionListProvider = AsyncNotifierProvider.autoDispose.family(
  TransactionListNotifier.new,
);

class TransactionListNotifier
    extends AsyncNotifier<PaginationState<SnTransaction>>
    with AsyncPaginationController<SnTransaction> {
  static const int pageSize = 20;

  final ({String? walletId, String? direction, String? type}) arg;
  TransactionListNotifier(this.arg);

  @override
  Future<List<SnTransaction>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);
    final offset = fetchedCount;

    final result = await client.wallet.getTransactions(
      offset: offset,
      take: pageSize,
      wallet: arg.walletId,
      direction: arg.direction,
      type: arg.type,
    );
    totalCount = result.totalCount;
    return result.items;
  }
}

final walletMyOrdersProvider = AsyncNotifierProvider.autoDispose(
  WalletMyOrdersNotifier.new,
);

class WalletMyOrdersNotifier
    extends AsyncNotifier<PaginationState<SnWalletOrder>>
    with AsyncPaginationController<SnWalletOrder> {
  static const int pageSize = 20;

  @override
  Future<List<SnWalletOrder>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);
    final result = await client.wallet.getMyOrders(
      offset: fetchedCount,
      take: pageSize,
    );
    totalCount = result.totalCount;
    return result.items;
  }
}

final walletFundsProvider = AsyncNotifierProvider.autoDispose(
  WalletFundsNotifier.new,
);

class WalletFundsNotifier extends AsyncNotifier<PaginationState<SnWalletFund>>
    with AsyncPaginationController<SnWalletFund> {
  static const int pageSize = 20;

  @override
  Future<List<SnWalletFund>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);
    final offset = fetchedCount;

    final result = await client.wallet.getFunds(offset: offset, take: pageSize);
    totalCount = result.totalCount;
    return result.items;
  }
}

final walletFundRecipientsProvider = AsyncNotifierProvider.autoDispose(
  WalletFundRecipientsNotifier.new,
);

class WalletFundRecipientsNotifier
    extends AsyncNotifier<PaginationState<SnWalletFundRecipient>>
    with AsyncPaginationController<SnWalletFundRecipient> {
  static const int _pageSize = 20;

  @override
  Future<List<SnWalletFundRecipient>> fetch() async {
    final client = ref.read(solarNetworkClientProvider);
    final offset = fetchedCount;

    final response = await client.dio.get(
      '/stargate/wallets/funds/recipients',
      queryParameters: {'offset': offset, 'take': _pageSize},
    );
    final list = (response.data as List)
        .map((e) => SnWalletFundRecipient.fromJson(e))
        .toList();

    if (list.length < _pageSize) {
      totalCount = fetchedCount + list.length;
    }
    return list;
  }
}

@riverpod
Future<SnWalletFund> walletFund(Ref ref, String fundId) async {
  final client = ref.watch(solarNetworkClientProvider);
  return await client.wallet.getFund(fundId);
}

class TransactionDetailSheet extends ConsumerWidget {
  final SnTransaction transaction;
  final String? currentWalletId;
  final VoidCallback? onStatusChanged;

  const TransactionDetailSheet({
    super.key,
    required this.transaction,
    this.currentWalletId,
    this.onStatusChanged,
  });

  String _getStatusText(int status) {
    switch (status) {
      case 0:
        return 'transactionStatusPending'.tr();
      case 1:
        return 'transactionStatusFrozen'.tr();
      case 2:
        return 'transactionStatusConfirmed'.tr();
      case 3:
        return 'transactionStatusRefunded'.tr();
      case 4:
        return 'transactionStatusCancelled'.tr();
      default:
        return 'unknown'.tr();
    }
  }

  Color _getStatusColor(BuildContext context, int status) {
    switch (status) {
      case 0:
        return pendingColor(context);
      case 1:
        return frozenColor(context);
      case 2:
        return incomeColor(context);
      case 3:
        return expenseColor(context);
      default:
        return cancelledColor(context);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final isIncome = currentWalletId == transaction.payeeWalletId;
    final amountColor = isIncome ? incomeColor(context) : expenseColor(context);
    final statusColor = _getStatusColor(context, transaction.status);
    final isPending = transaction.status == 0 || transaction.status == 1;
    final isPayee = currentWalletId == transaction.payeeWalletId;

    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(
        SolSpace.xl,
        SolSpace.lg,
        SolSpace.xl,
        SolSpace.xxl + MediaQuery.viewPaddingOf(context).bottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: SolSpace.md,
        children: [
          _WalletSectionCard(
            padding: const EdgeInsets.all(SolSpace.xl),
            children: [
              Row(
                children: [
                  Container(
                    width: 48,
                    height: 48,
                    decoration: BoxDecoration(
                      color: amountColor.withValues(alpha: 0.14),
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      isIncome
                          ? Symbols.arrow_downward_alt
                          : Symbols.arrow_upward_alt,
                      color: amountColor,
                      size: 24,
                    ),
                  ),
                  const Gap(SolSpace.lg),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          isIncome ? 'income'.tr() : 'expense'.tr(),
                          style: theme.textTheme.labelMedium?.copyWith(
                            color: amountColor,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const Gap(SolSpace.xxs),
                        Text(
                          '${isIncome ? '+' : '-'}${formatAmountWithSuffix(transaction.amount)} ${walletCurrencyShort(transaction.currency)}',
                          style: theme.textTheme.headlineSmall?.copyWith(
                            fontWeight: FontWeight.w800,
                            color: amountColor,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const Gap(SolSpace.lg),
              Align(
                alignment: Alignment.centerLeft,
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: SolSpace.md,
                    vertical: 6,
                  ),
                  decoration: BoxDecoration(
                    color: statusColor.withValues(alpha: 0.14),
                    borderRadius: SolRadius.pillRadius,
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        transaction.status == 0
                            ? Symbols.hourglass_empty
                            : transaction.status == 1
                            ? Symbols.ac_unit
                            : transaction.status == 2
                            ? Symbols.check_circle
                            : transaction.status == 3
                            ? Symbols.undo
                            : Symbols.cancel,
                        size: 16,
                        color: statusColor,
                      ),
                      const Gap(6),
                      Text(
                        _getStatusText(transaction.status),
                        style: theme.textTheme.labelMedium?.copyWith(
                          color: statusColor,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
          _WalletSectionCard(
            children: [
              _DetailRow(
                label: 'date'.tr(),
                value: DateFormat.yMMMd().add_Hm().format(
                  transaction.createdAt,
                ),
                theme: theme,
              ),
              const Gap(SolSpace.md),
              _DetailRow(
                label: 'transactionType'.tr(),
                value: _getTransactionTypeText(transaction.type),
                theme: theme,
              ),
              if (transaction.isFrozen) ...[
                const Gap(SolSpace.md),
                _DetailRow(
                  label: 'frozenTransfer'.tr(),
                  value: 'yes'.tr(),
                  theme: theme,
                ),
              ],
              if (transaction.requireConfirmation) ...[
                const Gap(SolSpace.md),
                _DetailRow(
                  label: 'confirmationRequired'.tr(),
                  value: 'yes'.tr(),
                  theme: theme,
                ),
              ],
              if (transaction.frozenAt != null) ...[
                const Gap(SolSpace.md),
                _DetailRow(
                  label: 'frozenAt'.tr(),
                  value: DateFormat.yMMMd().add_Hm().format(
                    transaction.frozenAt!,
                  ),
                  theme: theme,
                ),
              ],
              if (transaction.expiresAt != null) ...[
                const Gap(SolSpace.md),
                _DetailRow(
                  label: 'expiresAt'.tr(),
                  value: DateFormat.yMMMd().add_Hm().format(
                    transaction.expiresAt!,
                  ),
                  theme: theme,
                ),
              ],
              if (transaction.confirmedAt != null) ...[
                const Gap(SolSpace.md),
                _DetailRow(
                  label: 'confirmedAt'.tr(),
                  value: DateFormat.yMMMd().add_Hm().format(
                    transaction.confirmedAt!,
                  ),
                  theme: theme,
                ),
              ],
            ],
          ),
          _WalletSectionCard(
            title: 'participants'.tr(),
            children: [
              _ParticipantRow(
                label: 'from'.tr(),
                account: transaction.payerWallet?.account,
                icon: Symbols.arrow_outward,
                theme: theme,
              ),
              const Gap(SolSpace.sm),
              _ParticipantRow(
                label: 'to'.tr(),
                account: transaction.payeeWallet?.account,
                icon: Symbols.call_received,
                theme: theme,
              ),
            ],
          ),
          if (transaction.remarks != null && transaction.remarks!.isNotEmpty)
            _WalletSectionCard(
              title: 'remarks'.tr(),
              children: [
                Text(transaction.remarks!, style: theme.textTheme.bodyMedium),
              ],
            ),
          if (isPending && isPayee)
            Row(
              children: [
                Expanded(
                  child: FilledButton.tonalIcon(
                    onPressed: () async {
                      final client = ref.read(solarNetworkClientProvider);
                      try {
                        showLoadingModal(context);
                        await client.wallet.rejectTransaction(transaction.id);
                        if (context.mounted) {
                          hideLoadingModal(context);
                          Navigator.of(context).pop();
                          onStatusChanged?.call();
                          showSnackBar('transactionRejected'.tr());
                        }
                      } catch (err) {
                        if (context.mounted) hideLoadingModal(context);
                        showErrorAlert(err);
                      }
                    },
                    icon: const Icon(Symbols.close),
                    label: Text('reject'.tr()),
                    style: FilledButton.styleFrom(
                      backgroundColor: colorScheme.errorContainer,
                      foregroundColor: colorScheme.onErrorContainer,
                    ),
                  ),
                ),
                const Gap(SolSpace.md),
                Expanded(
                  child: FilledButton.icon(
                    onPressed: () async {
                      final client = ref.read(solarNetworkClientProvider);
                      try {
                        showLoadingModal(context);
                        await client.wallet.confirmTransaction(transaction.id);
                        if (context.mounted) {
                          hideLoadingModal(context);
                          Navigator.of(context).pop();
                          onStatusChanged?.call();
                          showSnackBar('transactionConfirmed'.tr());
                        }
                      } catch (err) {
                        if (context.mounted) hideLoadingModal(context);
                        showErrorAlert(err);
                      }
                    },
                    icon: const Icon(Symbols.check),
                    label: Text('confirm'.tr()),
                  ),
                ),
              ],
            ),
          _WalletSectionCard(
            title: 'technicalDetails'.tr(),
            children: [
              _DetailRow(
                label: 'transactionId'.tr(),
                value: transaction.id,
                theme: theme,
                copyable: true,
              ),
              const Gap(SolSpace.sm),
              _DetailRow(
                label: 'payerWalletId'.tr(),
                value: transaction.payerWalletId ?? '-',
                theme: theme,
                copyable: true,
              ),
              const Gap(SolSpace.sm),
              _DetailRow(
                label: 'payeeWalletId'.tr(),
                value: transaction.payeeWalletId ?? '-',
                theme: theme,
                copyable: true,
              ),
            ],
          ),
        ],
      ),
    );
  }

  String _getTransactionTypeText(int type) {
    switch (type) {
      case 0:
        return 'transfer'.tr();
      case 1:
        return 'payment'.tr();
      default:
        return 'unknown'.tr();
    }
  }
}

class _ParticipantRow extends StatelessWidget {
  final String label;
  final SnAccount? account;
  final IconData icon;
  final ThemeData theme;

  const _ParticipantRow({
    required this.label,
    required this.account,
    required this.icon,
    required this.theme,
  });

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(icon, size: 16, color: theme.colorScheme.onSurfaceVariant),
        const Gap(8),
        Text(
          label,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        const Gap(8),
        if (account != null) ...[
          ProfilePictureWidget(
            file: account!.profile.picture,
            fallbackName: account!.nick,
            radius: 12,
          ),
          const Gap(8),
          Expanded(
            child: Text(
              account!.nick,
              style: theme.textTheme.bodyMedium?.copyWith(
                fontWeight: FontWeight.w500,
              ),
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ] else
          Expanded(
            child: Text(
              'systemWallet'.tr(),
              style: theme.textTheme.bodyMedium?.copyWith(
                fontStyle: FontStyle.italic,
              ),
            ),
          ),
      ],
    );
  }
}

class _DetailRow extends StatelessWidget {
  final String label;
  final String value;
  final ThemeData theme;
  final bool copyable;

  const _DetailRow({
    required this.label,
    required this.value,
    required this.theme,
    this.copyable = false,
  });

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: 100,
          child: Text(
            label,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        Expanded(
          child: copyable && value != '-'
              ? InkWell(
                  onTap: () {
                    Clipboard.setData(ClipboardData(text: value));
                    showSnackBar('copiedToClipboard'.tr());
                  },
                  borderRadius: BorderRadius.circular(4),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Flexible(
                        child: Text(
                          value,
                          style: theme.textTheme.bodyMedium?.copyWith(
                            color: theme.colorScheme.primary,
                          ),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                      const Gap(4),
                      Icon(
                        Symbols.content_copy,
                        size: 14,
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ],
                  ),
                )
              : Text(value, style: theme.textTheme.bodyMedium),
        ),
      ],
    );
  }
}

@RoutePage()
class WalletScreen extends HookConsumerWidget {
  const WalletScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final wallets = ref.watch(walletListProvider);
    final realmsAsync = ref.watch(realmsJoinedProvider);
    final tabController = useMaterialTabController(initialLength: 3);
    final currentTabIndex = useState(0);
    final selectedCurrency = useState<String>('points');
    final isBalanceVisible = useState<bool>(true);
    final isFullAmountVisible = useState<bool>(false);
    final transactionFilter = useState<int>(0);
    final selectedWalletId = useState<String?>(null);
    final selectedTransactionId = useState<String?>(null);
    final selectedOrderId = useState<String?>(null);
    final selectedInvoiceId = useState<String?>(null);
    final ordersMode = useState<int>(0);
    final invoiceStatusFilter = useState<String?>(null);

    final balanceAnimationController = useAnimationController(
      duration: const Duration(milliseconds: 1500),
    );
    final animatedBalance = useState<double>(0.0);

    // Start listening to real-time wallet events
    useEffect(() {
      final realtimeHandler = ref.read(realtimeWalletProvider);
      realtimeHandler.startListening();
      return () => realtimeHandler.stopListening();
    }, []);

    // Listen for wallet events and show notifications
    useEffect(() {
      void handleTransactionConfirmed(WalletTransactionConfirmedEvent event) {
        if (context.mounted) {
          showSnackBar(
            'transactionConfirmedNotification'.tr(
              namedArgs: {
                'amount': formatAmountWithSuffix(event.transaction.amount),
                'currency': event.transaction.currency,
              },
            ),
          );
        }
      }

      void handleTransactionRefunded(WalletTransactionRefundedEvent event) {
        if (context.mounted) {
          showSnackBar(
            'transactionRefundedNotification'.tr(
              namedArgs: {
                'amount': formatAmountWithSuffix(event.transaction.amount),
                'currency': event.transaction.currency,
              },
            ),
          );
        }
      }

      void handleFundContributed(WalletFundContributedEvent event) {
        if (context.mounted) {
          showSnackBar(
            'fundContributedNotification'.tr(
              namedArgs: {
                'amount': formatAmountWithSuffix(event.amount),
                'currency': event.currency,
              },
            ),
          );
        }
      }

      void handleFundCompleted(WalletFundCompletedEvent event) {
        if (context.mounted) {
          showSnackBar('fundCompletedNotification'.tr());
        }
      }

      final subscriptions = [
        eventBus.on<WalletTransactionConfirmedEvent>().listen(
          handleTransactionConfirmed,
        ),
        eventBus.on<WalletTransactionRefundedEvent>().listen(
          handleTransactionRefunded,
        ),
        eventBus.on<WalletFundContributedEvent>().listen(handleFundContributed),
        eventBus.on<WalletFundCompletedEvent>().listen(handleFundCompleted),
      ];

      return () {
        for (final sub in subscriptions) {
          sub.cancel();
        }
      };
    }, []);

    useEffect(() {
      void listener() {
        currentTabIndex.value = tabController.index;
      }

      tabController.addListener(listener);
      return () => tabController.removeListener(listener);
    }, [tabController]);

    useEffect(() {
      wallets.whenData((data) {
        if (data.isNotEmpty && selectedWalletId.value == null) {
          final primaryWallet = data.firstWhere(
            (w) => w.isPrimary,
            orElse: () => data.first,
          );
          selectedWalletId.value = primaryWallet.id;
        }
      });
      return null;
    }, [wallets]);

    final selectedWallet = useMemoized(() {
      if (!wallets.hasValue || wallets.value == null) return null;
      final walletList = wallets.value!;
      if (selectedWalletId.value == null) return null;
      return walletList
          .where((w) => w.id == selectedWalletId.value)
          .firstOrNull;
    }, [wallets, selectedWalletId.value]);

    useEffect(() {
      if (selectedWallet != null) {
        final pocket = selectedWallet.pockets.firstWhere(
          (p) => p.currency == selectedCurrency.value,
          orElse: () => SnWalletPocket(
            id: '',
            currency: selectedCurrency.value,
            amount: 0.0,
            walletId: '',
            createdAt: DateTime.now(),
            updatedAt: DateTime.now(),
            deletedAt: null,
          ),
        );
        animatedBalance.value = pocket.amount;
        balanceAnimationController.forward(from: 0);
      }
      return null;
    }, [selectedWallet]);

    useEffect(() {
      if (selectedWallet != null) {
        final pocket = selectedWallet.pockets.firstWhere(
          (p) => p.currency == selectedCurrency.value,
          orElse: () => SnWalletPocket(
            id: '',
            currency: selectedCurrency.value,
            amount: 0.0,
            walletId: '',
            createdAt: DateTime.now(),
            updatedAt: DateTime.now(),
            deletedAt: null,
          ),
        );
        animatedBalance.value = pocket.amount;
      }
      return null;
    }, [selectedCurrency.value]);

    Future<void> createWallet() async {
      final nameController = TextEditingController();
      final realms = realmsAsync.value ?? [];

      final result = await showModalBottomSheet<Map<String, dynamic>>(
        context: context,
        useRootNavigator: true,
        isScrollControlled: true,
        builder: (context) => HookBuilder(
          builder: (context) {
            final selected = useState<SnRealm?>(null);
            final theme = Theme.of(context);
            final colorScheme = theme.colorScheme;

            return SheetScaffold(
              heightFactor: 0.7,
              titleText: 'walletCreateNew'.tr(),
              child: Column(
                children: [
                  Expanded(
                    child: SingleChildScrollView(
                      padding: const EdgeInsets.fromLTRB(
                        SolSpace.xl,
                        SolSpace.xs,
                        SolSpace.xl,
                        SolSpace.xl,
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        spacing: SolSpace.lg,
                        children: [
                          _WalletSectionCard(
                            children: [
                              TextField(
                                controller: nameController,
                                decoration: _walletInputDecoration(
                                  context,
                                  labelText: 'walletName'.tr(),
                                  hintText: 'walletNameHint'.tr(),
                                  fillColor: colorScheme.surfaceContainerLowest,
                                ),
                                onTapOutside: (_) => FocusManager
                                    .instance
                                    .primaryFocus
                                    ?.unfocus(),
                              ),
                              const Gap(SolSpace.lg),
                              Text(
                                'walletOwner'.tr(),
                                style: theme.textTheme.labelMedium?.copyWith(
                                  color: colorScheme.onSurfaceVariant,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              const Gap(SolSpace.sm),
                              DropdownButtonHideUnderline(
                                child: DropdownButton2<SnRealm?>(
                                  underline: const SizedBox.shrink(),
                                  isExpanded: true,
                                  hint: Text('selectWalletOwner'.tr()),
                                  valueListenable: selected,
                                  items: [
                                    DropdownItem<SnRealm?>(
                                      value: null,
                                      child: Row(
                                        children: [
                                          const Icon(Symbols.person, size: 18),
                                          const Gap(SolSpace.sm),
                                          Text('personalWallet'.tr()),
                                        ],
                                      ),
                                    ),
                                    ...realms.map(
                                      (realm) => DropdownItem<SnRealm?>(
                                        value: realm,
                                        child: Row(
                                          children: [
                                            const Icon(
                                              Symbols.workspaces,
                                              size: 18,
                                            ),
                                            const Gap(SolSpace.sm),
                                            Expanded(
                                              child: Text(
                                                realm.name,
                                                overflow: TextOverflow.ellipsis,
                                              ),
                                            ),
                                          ],
                                        ),
                                      ),
                                    ),
                                  ],
                                  onChanged: (value) {
                                    selected.value = value;
                                  },
                                  buttonStyleData: ButtonStyleData(
                                    height: SolSpace.control + 4,
                                    padding: const EdgeInsets.only(
                                      left: SolSpace.md,
                                      right: SolSpace.sm,
                                    ),
                                    decoration: BoxDecoration(
                                      color: colorScheme.surfaceContainerLowest,
                                      borderRadius: BorderRadius.circular(
                                        SolRadius.md,
                                      ),
                                    ),
                                  ),
                                  iconStyleData: IconStyleData(
                                    icon: Icon(
                                      Symbols.keyboard_arrow_down,
                                      color: colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                  dropdownStyleData: DropdownStyleData(
                                    decoration: BoxDecoration(
                                      color: colorScheme.surfaceContainerHigh,
                                      borderRadius: SolRadius.menuRadius,
                                    ),
                                  ),
                                ),
                              ),
                              const Gap(SolSpace.sm),
                              Text(
                                selected.value != null
                                    ? 'realmWalletHint'.tr()
                                    : 'personalWalletHint'.tr(),
                                style: theme.textTheme.bodySmall?.copyWith(
                                  color: colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ),
                  _WalletSheetFooter(
                    onCancel: () => Navigator.pop(context),
                    onSubmit: () => Navigator.pop(context, {
                      'name': nameController.text,
                      'realm_id': selected.value?.id,
                    }),
                    submitLabel: 'create'.tr(),
                  ),
                ],
              ),
            );
          },
        ),
      );
      if (result == null) return;
      if ((result['name'] as String?)?.isEmpty ?? true) return;

      final client = ref.read(solarNetworkClientProvider);
      try {
        if (!context.mounted) return;
        showLoadingModal(context);
        await client.wallet.createWallet(
          name: result['name'],
          realmId: result['realm_id'],
        );
        ref.invalidate(walletListProvider);
        ref.invalidate(walletCurrentProvider);
        if (context.mounted) hideLoadingModal(context);
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> setDefaultWallet(String walletId) async {
      final client = ref.read(solarNetworkClientProvider);
      try {
        showLoadingModal(context);
        await client.wallet.setDefaultWallet(walletId);
        ref.invalidate(walletListProvider);
        ref.invalidate(walletCurrentProvider);
        if (context.mounted) {
          hideLoadingModal(context);
          showSnackBar('walletSetDefaultSuccess'.tr());
        }
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> togglePublicId(String walletId, bool enable) async {
      final client = ref.read(solarNetworkClientProvider);
      try {
        showLoadingModal(context);
        if (enable) {
          await client.wallet.enablePublicId(walletId);
        } else {
          await client.wallet.disablePublicId(walletId);
        }
        ref.invalidate(walletListProvider);
        ref.invalidate(walletCurrentProvider);
        if (context.mounted) {
          hideLoadingModal(context);
          showSnackBar(
            enable
                ? 'walletPublicIdEnabled'.tr()
                : 'walletPublicIdDisabled'.tr(),
          );
        }
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> createFund() async {
      final result = await showModalBottomSheet<Map<String, dynamic>>(
        context: context,
        useRootNavigator: true,
        isScrollControlled: true,
        builder: (context) =>
            CreateFundSheet(payerWalletId: selectedWalletId.value),
      );

      if (result != null && context.mounted) {
        await _handleFundCreation(context, ref, result);
      }
    }

    Future<void> createTransfer() async {
      final result = await showModalBottomSheet<Map<String, dynamic>>(
        context: context,
        useRootNavigator: true,
        isScrollControlled: true,
        builder: (context) =>
            CreateTransferSheet(payerWalletId: selectedWalletId.value),
      );

      if (result != null && context.mounted) {
        await _handleTransferCreation(context, ref, result);
      }
    }

    Future<void> exchangeCurrency() async {
      final result = await showModalBottomSheet<SnWalletExchangeResponse>(
        context: context,
        useRootNavigator: true,
        isScrollControlled: true,
        builder: (context) =>
            ExchangeCurrencySheet(walletId: selectedWalletId.value),
      );

      if (result == null || !context.mounted) return;
      showSnackBar(
        'walletExchangeSuccess'.tr(
          namedArgs: {
            'sourceAmount': result.sourceAmount.toStringAsFixed(3),
            'sourceCurrency': result.sourceCurrency,
            'targetAmount': result.targetAmount.toStringAsFixed(3),
            'targetCurrency': result.targetCurrency,
          },
        ),
      );
    }

    List<SnWalletPocket> getAllCurrencies(List<SnWalletPocket> pockets) {
      final allCurrencies = <String>{};
      allCurrencies.addAll(kCurrencyIconData.keys);
      allCurrencies.addAll(pockets.map((p) => p.currency));

      return allCurrencies.map((currency) {
        final existingPocket = pockets.firstWhere(
          (p) => p.currency == currency,
          orElse: () => SnWalletPocket(
            id: '',
            currency: currency,
            amount: 0.0,
            walletId: '',
            createdAt: DateTime.now(),
            updatedAt: DateTime.now(),
            deletedAt: null,
          ),
        );
        return existingPocket;
      }).toList();
    }

    final isWide = isWideScreen(context);
    const walletContentMaxWidth = 600.0;
    // The pill's band, reserved by the header slivers below: measured here so
    // the capsule and the content it floats over agree on one number.
    final statusTop = MediaQuery.paddingOf(context).top;
    // The header sliding under the pill is what drives its glass; at rest the
    // capsule is invisible and the page is just its content.
    final fade = useValueNotifier(0.0);

    Widget buildBody() {
      final theme = Theme.of(context);
      final colorScheme = theme.colorScheme;

      return wallets.when(
        data: (walletList) {
          if (walletList.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(SolSpace.xl),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 340),
                  child: Container(
                    padding: const EdgeInsets.all(SolSpace.xxl),
                    decoration: BoxDecoration(
                      color: colorScheme.surfaceContainerLow,
                      borderRadius: SolRadius.cardRadius,
                    ),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Container(
                          width: 56,
                          height: 56,
                          decoration: BoxDecoration(
                            color: colorScheme.primaryContainer,
                            shape: BoxShape.circle,
                          ),
                          child: Icon(
                            Symbols.account_balance_wallet,
                            color: colorScheme.onPrimaryContainer,
                            size: 28,
                          ),
                        ),
                        const Gap(SolSpace.lg),
                        Text(
                          'walletNotFound'.tr(),
                          style: theme.textTheme.titleMedium?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                          textAlign: TextAlign.center,
                        ),
                        const Gap(SolSpace.sm),
                        Text(
                          'walletCreateHint'.tr(),
                          style: theme.textTheme.bodyMedium?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                          textAlign: TextAlign.center,
                        ),
                        const Gap(SolSpace.xl),
                        FilledButton.icon(
                          onPressed: createWallet,
                          icon: const Icon(Symbols.add),
                          label: Text('walletCreate'.tr()),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            );
          }

          if (selectedWallet == null) {
            return const Center(child: CircularProgressIndicator());
          }

          final allPockets = getAllCurrencies(selectedWallet.pockets);

          return NotificationListener<ScrollNotification>(
            // Only the outer scrollable counts: the tab lists inside report a
            // deeper `depth` and restart at 0 whenever the header re-expands.
            onNotification: (notification) =>
                updatePillFade(notification, fade),
            child: NestedScrollView(
              headerSliverBuilder: (context, innerBoxIsScrolled) => [
                SliverToBoxAdapter(
                  child: SizedBox(height: statusTop + kPillAppBarHeight),
                ),
                SliverToBoxAdapter(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(
                      SolSpace.lg,
                      SolSpace.sm,
                      SolSpace.lg,
                      SolSpace.md,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      spacing: SolSpace.md,
                      children: [
                        _buildBalanceCard(
                          context,
                          allPockets,
                          selectedCurrency,
                          isBalanceVisible,
                          isFullAmountVisible,
                          balanceAnimationController,
                          animatedBalance,
                          selectedWallet,
                          onOpenWalletSwitcher: () => _showWalletSwitcherSheet(
                            context,
                            walletList,
                            selectedWalletId,
                            selectedCurrency.value,
                            isBalanceVisible,
                            setDefaultWallet,
                            togglePublicId,
                            createWallet,
                          ),
                          onSetDefault: () =>
                              setDefaultWallet(selectedWallet.id),
                          onTogglePublicId: (enable) =>
                              togglePublicId(selectedWallet.id, enable),
                        ),
                        _buildBalanceStats(
                          context,
                          ref,
                          selectedWallet,
                          selectedCurrency,
                        ),
                        _buildQuickActionsGrid(
                          context,
                          createTransfer,
                          createFund,
                          exchangeCurrency,
                        ),
                        Material(
                          color: colorScheme.surfaceContainerLow,
                          borderRadius: SolRadius.menuRadius,
                          child: TabBar(
                            controller: tabController,
                            isScrollable: false,
                            tabAlignment: TabAlignment.fill,
                            dividerColor: Colors.transparent,
                            indicatorSize: TabBarIndicatorSize.tab,
                            indicator: BoxDecoration(
                              color: colorScheme.primaryContainer,
                              borderRadius: BorderRadius.circular(SolRadius.md),
                            ),
                            labelColor: colorScheme.onPrimaryContainer,
                            unselectedLabelColor: colorScheme.onSurfaceVariant,
                            labelStyle: theme.textTheme.labelLarge?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                            unselectedLabelStyle: theme.textTheme.labelLarge,
                            padding: const EdgeInsets.all(SolSpace.xs),
                            tabs: [
                              Tab(text: 'transactions'.tr()),
                              Tab(text: 'myFunds'.tr()),
                              Tab(text: 'walletOrder'.tr()),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
              body: TabBarView(
                controller: tabController,
                children: [
                  _buildTransactionsList(
                    context,
                    ref,
                    selectedWallet,
                    transactionFilter,
                    selectedTransactionId,
                    selectedOrderId,
                    selectedInvoiceId,
                    createTransfer,
                  ),
                  _buildFundsList(context, ref),
                  _buildOrdersList(
                    context,
                    ref,
                    ordersMode,
                    invoiceStatusFilter,
                    selectedOrderId,
                    selectedInvoiceId,
                    selectedTransactionId,
                  ),
                ],
              ),
            ),
          );
        },
        error: (error, stackTrace) => ResponseErrorWidget(
          error: error,
          onRetry: () => ref.invalidate(walletListProvider),
        ),
        loading: () => const Center(child: CircularProgressIndicator()),
      );
    }

    return AppScaffold(
      // The header scrolls under the pill and drives its glass, instead of
      // being pushed below a solid band.
      appBarOverContent: true,
      appBar: PillAppBar(
        fade: fade,
        statusTop: statusTop,
        child: Row(
          children: [
            const SolDrawerButton(),
            const Gap(SolSpace.sm),
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'wallet',
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ).tr(),
              ),
            ),
            IconButton(
              icon: const Icon(Symbols.add),
              onPressed: createWallet,
              tooltip: 'walletCreateNew'.tr(),
            ),
          ],
        ),
      ),
      body: isWide
          ? Row(
              children: [
                ConstrainedBox(
                  constraints: const BoxConstraints(
                    maxWidth: walletContentMaxWidth,
                    minWidth: 360,
                  ),
                  child: buildBody(),
                ),
                const Gap(SolSpace.md),
                Expanded(
                  child:
                      ColoredBox(
                        color: Theme.of(
                          context,
                        ).colorScheme.surfaceContainerLow,
                        child: Padding(
                          padding: EdgeInsets.only(
                            top: statusTop + kPillAppBarHeight,
                          ),
                          child: selectedInvoiceId.value != null
                              ? WalletInvoiceDetailView(
                                  invoiceId: selectedInvoiceId.value!,
                                )
                              : selectedOrderId.value != null
                              ? WalletOrderDetailView(
                                  orderId: selectedOrderId.value!,
                                )
                              : selectedTransactionId.value != null
                              ? TransactionDetailEmbedded(
                                  transactionId: selectedTransactionId.value!,
                                  currentWalletId: selectedWalletId.value,
                                )
                              : _buildEmptyDetailPlaceholder(),
                        ),
                      ).clipRRect(
                        topLeft: SolRadius.card,
                        bottomLeft: SolRadius.card,
                      ),
                ),
              ],
            )
          : buildBody(),
    );
  }

  Widget _buildBalanceStats(
    BuildContext context,
    WidgetRef ref,
    SnWallet selectedWallet,
    ValueNotifier<String> selectedCurrency,
  ) {
    final stats = ref.watch(
      walletStatsFilteredProvider((
        period: 30,
        walletId: selectedWallet.id,
        currency: selectedCurrency.value,
      )),
    );

    return stats.when(
      data: (data) => Row(
        children: [
          Expanded(
            child: _statCard(
              context: context,
              label: 'income'.tr(),
              amount: data.totalIncome,
              currency: selectedCurrency.value,
              icon: Symbols.arrow_downward_alt,
              color: incomeColor(context),
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: _statCard(
              context: context,
              label: 'expense'.tr(),
              amount: data.totalOutgoing,
              currency: selectedCurrency.value,
              icon: Symbols.arrow_upward_alt,
              color: expenseColor(context),
            ),
          ),
        ],
      ),
      loading: () => Row(
        children: [
          Expanded(child: _statCardSkeleton(context)),
          const Gap(SolSpace.md),
          Expanded(child: _statCardSkeleton(context)),
        ],
      ),
      error: (error, stack) => _StatsErrorCard(
        error: error,
        onRetry: () => ref.invalidate(
          walletStatsFilteredProvider((
            period: 30,
            walletId: selectedWallet.id,
            currency: selectedCurrency.value,
          )),
        ),
      ),
    );
  }

  Widget _statCardSkeleton(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return Container(
      height: 68,
      padding: const EdgeInsets.all(SolSpace.md),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Row(
        children: [
          Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(
              color: colorScheme.surfaceContainerHigh,
              shape: BoxShape.circle,
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Container(
                  height: 10,
                  width: 52,
                  decoration: BoxDecoration(
                    color: colorScheme.surfaceContainerHigh,
                    borderRadius: SolRadius.pillRadius,
                  ),
                ),
                const Gap(SolSpace.sm),
                Container(
                  height: 14,
                  width: 84,
                  decoration: BoxDecoration(
                    color: colorScheme.surfaceContainerHigh,
                    borderRadius: SolRadius.pillRadius,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _currencyChip({
    required ValueNotifier<String> selectedCurrency,
    required List<SnWalletPocket> pockets,
    required ThemeData theme,
  }) {
    final colorScheme = theme.colorScheme;
    return DropdownButtonHideUnderline(
      child: DropdownButton2<String>(
        underline: const SizedBox.shrink(),
        valueListenable: selectedCurrency,
        onChanged: (value) {
          if (value != null) {
            selectedCurrency.value = value;
          }
        },
        customButton: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: SolSpace.md,
            vertical: 6,
          ),
          decoration: BoxDecoration(
            color: colorScheme.onPrimaryContainer.withValues(alpha: 0.12),
            borderRadius: SolRadius.pillRadius,
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                kCurrencyIconData[selectedCurrency.value] ??
                    Symbols.monetization_on,
                size: 16,
                color: colorScheme.onPrimaryContainer,
              ),
              const Gap(SolSpace.xs + 2),
              Text(
                walletCurrencyShort(selectedCurrency.value),
                style: theme.textTheme.labelLarge?.copyWith(
                  color: colorScheme.onPrimaryContainer,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const Gap(SolSpace.xxs),
              Icon(
                Symbols.keyboard_arrow_down,
                size: 16,
                color: colorScheme.onPrimaryContainer,
              ),
            ],
          ),
        ),
        dropdownStyleData: DropdownStyleData(
          decoration: BoxDecoration(
            color: colorScheme.surfaceContainerHigh,
            borderRadius: SolRadius.menuRadius,
          ),
          offset: const Offset(0, -4),
          padding: const EdgeInsets.symmetric(vertical: SolSpace.xs),
        ),
        menuItemStyleData: const MenuItemStyleData(
          padding: EdgeInsets.symmetric(horizontal: SolSpace.md),
        ),
        items: pockets.map((pocket) {
          return DropdownItem<String>(
            value: pocket.currency,
            child: Row(
              children: [
                Icon(
                  kCurrencyIconData[pocket.currency] ?? Symbols.monetization_on,
                  size: 18,
                ),
                const Gap(SolSpace.sm),
                Expanded(
                  child: Text(
                    walletCurrencyShort(pocket.currency),
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ],
            ),
          );
        }).toList(),
      ),
    );
  }

  Widget _statCard({
    required BuildContext context,
    required String label,
    required double amount,
    required String currency,
    required IconData icon,
    required Color color,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Container(
      padding: const EdgeInsets.all(SolSpace.md),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Row(
        children: [
          Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.14),
              shape: BoxShape.circle,
            ),
            child: Icon(icon, color: color, size: 18),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                    fontWeight: FontWeight.w600,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                const Gap(SolSpace.xxs),
                Text(
                  '${formatAmountWithSuffix(amount)} ${walletCurrencyShort(currency)}',
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: color,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildBalanceCard(
    BuildContext context,
    List<SnWalletPocket> pockets,
    ValueNotifier<String> selectedCurrency,
    ValueNotifier<bool> isBalanceVisible,
    ValueNotifier<bool> isFullAmountVisible,
    AnimationController balanceAnimationController,
    ValueNotifier<double> animatedBalance,
    SnWallet wallet, {
    required VoidCallback onOpenWalletSwitcher,
    required VoidCallback onSetDefault,
    required void Function(bool enable) onTogglePublicId,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final isWide = isWideScreen(context);
    final activePocket = pockets.firstWhere(
      (p) => p.currency == selectedCurrency.value,
      orElse: () => SnWalletPocket(
        id: '',
        currency: selectedCurrency.value,
        amount: 0.0,
        walletId: '',
        createdAt: DateTime.now(),
        updatedAt: DateTime.now(),
        deletedAt: null,
      ),
    );

    String formatDisplayAmount(double amount) {
      if (!isBalanceVisible.value) {
        return '••••••';
      }
      if (isFullAmountVisible.value) {
        return amount.toStringAsFixed(2);
      }
      return formatAmountWithSuffix(amount);
    }

    final displayAmount = isBalanceVisible.value ? animatedBalance.value : 0.0;

    return TweenAnimationBuilder<double>(
      tween: Tween<double>(begin: 0, end: displayAmount),
      duration: const Duration(milliseconds: 900),
      curve: Curves.easeOutCubic,
      builder: (context, animatedValue, child) {
        return WalletGlow(
          color: colorScheme.primary,
          intensity: 0.14,
          breathing: !MediaQuery.of(context).disableAnimations,
          borderRadius: BorderRadius.circular(SolRadius.xl),
          child: Material(
            color: colorScheme.primaryContainer,
            elevation: 0,
            borderRadius: BorderRadius.circular(SolRadius.xl),
            clipBehavior: Clip.antiAlias,
            child: Padding(
              padding: EdgeInsets.all(isWide ? SolSpace.xxl : SolSpace.xl),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Material(
                          color: colorScheme.onPrimaryContainer.withValues(
                            alpha: 0.12,
                          ),
                          borderRadius: SolRadius.pillRadius,
                          clipBehavior: Clip.antiAlias,
                          child: InkWell(
                            onTap: onOpenWalletSwitcher,
                            child: Padding(
                              padding: const EdgeInsets.fromLTRB(
                                SolSpace.md,
                                6,
                                SolSpace.sm,
                                6,
                              ),
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Icon(
                                    wallet.realmId != null
                                        ? Symbols.workspaces
                                        : (wallet.isPrimary
                                              ? Symbols.star
                                              : Symbols.account_balance_wallet),
                                    color: colorScheme.onPrimaryContainer,
                                    size: 16,
                                  ),
                                  const Gap(SolSpace.sm),
                                  Flexible(
                                    child: Text(
                                      wallet.name.isNotEmpty
                                          ? wallet.name
                                          : 'balance'.tr(),
                                      style: theme.textTheme.labelLarge
                                          ?.copyWith(
                                            color:
                                                colorScheme.onPrimaryContainer,
                                            fontWeight: FontWeight.w700,
                                          ),
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                  ),
                                  const Gap(SolSpace.xs),
                                  Icon(
                                    Symbols.unfold_more,
                                    size: 16,
                                    color: colorScheme.onPrimaryContainer
                                        .withValues(alpha: 0.72),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                      const Gap(SolSpace.sm),
                      IconButton(
                        icon: Icon(
                          isBalanceVisible.value
                              ? Symbols.visibility
                              : Symbols.visibility_off,
                          color: colorScheme.onPrimaryContainer,
                          size: 20,
                        ),
                        tooltip: isBalanceVisible.value
                            ? 'hideBalance'.tr()
                            : 'showBalance'.tr(),
                        visualDensity: VisualDensity.compact,
                        onPressed: () {
                          isBalanceVisible.value = !isBalanceVisible.value;
                        },
                      ),
                      PopupMenuButton<String>(
                        icon: Icon(
                          Symbols.more_horiz,
                          color: colorScheme.onPrimaryContainer,
                          size: 20,
                        ),
                        iconSize: 20,
                        style: const ButtonStyle(
                          visualDensity: VisualDensity.compact,
                        ),
                        padding: EdgeInsets.zero,
                        onSelected: (value) {
                          if (value == 'full_amount') {
                            isFullAmountVisible.value =
                                !isFullAmountVisible.value;
                          } else if (value == 'copy_wallet_id') {
                            Clipboard.setData(ClipboardData(text: wallet.id));
                            showSnackBar('walletIdCopied'.tr());
                          } else if (value == 'copy_public_id' &&
                              wallet.publicId != null) {
                            Clipboard.setData(
                              ClipboardData(text: wallet.publicId!),
                            );
                            showSnackBar('walletPublicIdCopied'.tr());
                          } else if (value == 'set_default' &&
                              !wallet.isPrimary) {
                            onSetDefault();
                          } else if (value == 'enable_public_id') {
                            onTogglePublicId(true);
                          } else if (value == 'disable_public_id') {
                            onTogglePublicId(false);
                          }
                        },
                        itemBuilder: (context) => [
                          if (isBalanceVisible.value)
                            PopupMenuItem(
                              value: 'full_amount',
                              child: Row(
                                children: [
                                  Icon(
                                    isFullAmountVisible.value
                                        ? Symbols.unfold_less
                                        : Symbols.unfold_more,
                                    size: 18,
                                  ),
                                  const Gap(SolSpace.sm),
                                  Text(
                                    isFullAmountVisible.value
                                        ? 'collapseAmount'.tr()
                                        : 'expandAmount'.tr(),
                                  ),
                                ],
                              ),
                            ),
                          if (!wallet.isPrimary && wallet.realmId == null)
                            PopupMenuItem(
                              value: 'set_default',
                              child: Row(
                                children: [
                                  const Icon(Symbols.star, size: 18),
                                  const Gap(SolSpace.sm),
                                  Text('walletSetDefault'.tr()),
                                ],
                              ),
                            ),
                          PopupMenuItem(
                            value: 'copy_wallet_id',
                            child: Row(
                              children: [
                                const Icon(Symbols.key, size: 18),
                                const Gap(SolSpace.sm),
                                Text('walletCopyId'.tr()),
                              ],
                            ),
                          ),
                          if (wallet.publicId != null)
                            PopupMenuItem(
                              value: 'copy_public_id',
                              child: Row(
                                children: [
                                  const Icon(Symbols.content_copy, size: 18),
                                  const Gap(SolSpace.sm),
                                  Text('walletCopyPublicId'.tr()),
                                ],
                              ),
                            ),
                          if (wallet.publicId == null)
                            PopupMenuItem(
                              value: 'enable_public_id',
                              child: Row(
                                children: [
                                  const Icon(Symbols.tag, size: 18),
                                  const Gap(SolSpace.sm),
                                  Text('walletEnablePublicId'.tr()),
                                ],
                              ),
                            )
                          else
                            PopupMenuItem(
                              value: 'disable_public_id',
                              child: Row(
                                children: [
                                  const Icon(Symbols.tag, size: 18),
                                  const Gap(SolSpace.sm),
                                  Text('walletDisablePublicId'.tr()),
                                ],
                              ),
                            ),
                        ],
                      ),
                    ],
                  ),
                  const Gap(SolSpace.lg),
                  Wrap(
                    crossAxisAlignment: WrapCrossAlignment.center,
                    spacing: SolSpace.md,
                    runSpacing: SolSpace.sm,
                    children: [
                      Text(
                        formatDisplayAmount(animatedValue),
                        style: theme.textTheme.headlineLarge?.copyWith(
                          color: colorScheme.onPrimaryContainer,
                          fontWeight: FontWeight.w800,
                          fontSize: isWide ? 44 : 38,
                          letterSpacing: -1.4,
                          height: 1.05,
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                      ),
                      _currencyChip(
                        selectedCurrency: selectedCurrency,
                        pockets: pockets,
                        theme: theme,
                      ),
                    ],
                  ),
                  if ((activePocket.heldAmount > 0 && isBalanceVisible.value) ||
                      wallet.publicId != null) ...[
                    const Gap(SolSpace.md),
                    Wrap(
                      spacing: SolSpace.sm,
                      runSpacing: SolSpace.xs,
                      children: [
                        if (wallet.publicId != null)
                          Material(
                            color: colorScheme.onPrimaryContainer.withValues(
                              alpha: 0.1,
                            ),
                            borderRadius: SolRadius.pillRadius,
                            clipBehavior: Clip.antiAlias,
                            child: InkWell(
                              onTap: () {
                                Clipboard.setData(
                                  ClipboardData(text: wallet.publicId!),
                                );
                                showSnackBar('walletPublicIdCopied'.tr());
                              },
                              child: Padding(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: SolSpace.md,
                                  vertical: SolSpace.xs + 1,
                                ),
                                child: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Icon(
                                      Symbols.tag,
                                      size: 13,
                                      color: colorScheme.onPrimaryContainer
                                          .withValues(alpha: 0.78),
                                    ),
                                    const Gap(SolSpace.xs),
                                    Text(
                                      wallet.publicId!,
                                      style: theme.textTheme.labelSmall
                                          ?.copyWith(
                                            color: colorScheme
                                                .onPrimaryContainer
                                                .withValues(alpha: 0.85),
                                            fontFamily: 'monospace',
                                            fontWeight: FontWeight.w600,
                                          ),
                                    ),
                                    const Gap(SolSpace.xs + 2),
                                    Icon(
                                      Symbols.content_copy,
                                      size: 12,
                                      color: colorScheme.onPrimaryContainer
                                          .withValues(alpha: 0.65),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          ),
                        if (activePocket.heldAmount > 0 &&
                            isBalanceVisible.value)
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: SolSpace.md,
                              vertical: SolSpace.xs + 1,
                            ),
                            decoration: BoxDecoration(
                              color: colorScheme.errorContainer.withValues(
                                alpha: 0.85,
                              ),
                              borderRadius: SolRadius.pillRadius,
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(
                                  Symbols.lock,
                                  size: 13,
                                  color: colorScheme.onErrorContainer,
                                ),
                                const Gap(SolSpace.xs),
                                Text(
                                  '${'held'.tr()}: ${formatAmountWithSuffix(activePocket.heldAmount)} ${walletCurrencyShort(activePocket.currency)}',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: colorScheme.onErrorContainer,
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
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _buildQuickActionsGrid(
    BuildContext context,
    Future<void> Function() onTransfer,
    Future<void> Function() onCreateFund,
    Future<void> Function() onExchange,
  ) {
    final colorScheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        Expanded(
          child: _buildActionTile(
            context: context,
            label: 'transfer'.tr(),
            icon: Symbols.arrow_outward,
            badgeColor: colorScheme.primaryContainer,
            iconColor: colorScheme.onPrimaryContainer,
            onPressed: onTransfer,
          ),
        ),
        const Gap(SolSpace.sm),
        Expanded(
          child: _buildActionTile(
            context: context,
            label: 'createFund'.tr(),
            icon: Symbols.money_bag,
            badgeColor: colorScheme.secondaryContainer,
            iconColor: colorScheme.onSecondaryContainer,
            onPressed: onCreateFund,
          ),
        ),
        const Gap(SolSpace.sm),
        Expanded(
          child: _buildActionTile(
            context: context,
            label: 'walletExchangeTitle'.tr(),
            icon: Symbols.currency_exchange,
            badgeColor: colorScheme.tertiaryContainer,
            iconColor: colorScheme.onTertiaryContainer,
            onPressed: onExchange,
          ),
        ),
      ],
    );
  }

  Widget _buildActionTile({
    required BuildContext context,
    required String label,
    required IconData icon,
    required Color badgeColor,
    required Color iconColor,
    required VoidCallback onPressed,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Material(
      color: colorScheme.surfaceContainerLow,
      borderRadius: SolRadius.cardRadius,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onPressed,
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: SolSpace.sm,
            vertical: SolSpace.md + 2,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 40,
                height: 40,
                decoration: BoxDecoration(
                  color: badgeColor,
                  shape: BoxShape.circle,
                ),
                child: Icon(icon, size: 20, color: iconColor),
              ),
              const Gap(SolSpace.sm),
              Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: theme.textTheme.labelMedium?.copyWith(
                  fontWeight: FontWeight.w700,
                  color: colorScheme.onSurface,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildTransactionsList(
    BuildContext context,
    WidgetRef ref,
    SnWallet? wallet,
    ValueNotifier<int> filter,
    ValueNotifier<String?> selectedTransactionId,
    ValueNotifier<String?> selectedOrderId,
    ValueNotifier<String?> selectedInvoiceId,
    Future<void> Function() onCreateTransfer,
  ) {
    final direction = switch (filter.value) {
      1 => 'income',
      2 => 'outcome',
      _ => null,
    };

    final provider = transactionListProvider((
      walletId: wallet?.id,
      direction: direction,
      type: null,
    ));
    final data = ref.watch(provider);
    final items = data.value?.items ?? const <SnTransaction>[];
    final dayHeaders = groupTransactionsByDay(items, wallet?.id);
    final isEmptyState =
        items.isEmpty &&
        data.hasValue &&
        data.isLoading == false &&
        data.hasError == false;
    final isWide = isWideScreen(context);

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            SolSpace.lg,
            SolSpace.xs,
            SolSpace.lg,
            SolSpace.md,
          ),
          child: _WalletTonalSegmentBar<int>(
            selected: filter.value,
            onChanged: (value) {
              if (value != filter.value) {
                filter.value = value;
                ref.invalidate(provider);
              }
            },
            segments: [
              _WalletTonalSegment(value: 0, label: 'all'.tr()),
              _WalletTonalSegment(value: 1, label: 'income'.tr()),
              _WalletTonalSegment(value: 2, label: 'expense'.tr()),
            ],
          ),
        ),
        Expanded(
          child: isEmptyState
              ? _buildEmptyTransactions(onCreateTransfer)
              : PaginationList(
                  padding: EdgeInsets.only(
                    bottom: SolSpace.lg + MediaQuery.paddingOf(context).bottom,
                  ),
                  provider: provider,
                  notifier: provider.notifier,
                  itemBuilder: (context, index, transaction) {
                    final isSelected =
                        isWide && selectedTransactionId.value == transaction.id;
                    final item = Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: SolSpace.lg,
                        vertical: SolSpace.xs,
                      ),
                      child: _buildTransactionItem(
                        context,
                        transaction,
                        wallet?.id == transaction.payeeWalletId,
                        isSelected: isSelected,
                        onTap: () {
                          if (isWide) {
                            selectedOrderId.value = null;
                            selectedInvoiceId.value = null;
                            selectedTransactionId.value = transaction.id;
                          } else {
                            context.router.push(
                              TransactionDetailRoute(
                                transactionId: transaction.id,
                                currentWalletId: wallet?.id,
                              ),
                            );
                          }
                        },
                      ),
                    );
                    final day = dayHeaders[index];
                    if (day == null) return item;
                    return Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        _buildDayHeader(context, day, isFirst: index == 0),
                        item,
                      ],
                    );
                  },
                ),
        ),
      ],
    );
  }

  Widget _buildDayHeader(
    BuildContext context,
    TransactionDayGroup day, {
    bool isFirst = false,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final figures = <Widget>[];
    day.byCurrency.forEach((currency, amounts) {
      if (amounts.inAmount > 0) {
        figures.add(_buildNetFigure(context, '+', amounts.inAmount, currency));
      }
      if (amounts.outAmount > 0) {
        figures.add(_buildNetFigure(context, '-', amounts.outAmount, currency));
      }
    });

    final netRow = <Widget>[];
    for (var i = 0; i < figures.length; i++) {
      if (i > 0) {
        netRow.add(const Gap(SolSpace.sm));
      }
      netRow.add(figures[i]);
    }

    return Padding(
      padding: EdgeInsets.fromLTRB(
        SolSpace.xl,
        isFirst ? SolSpace.xs : SolSpace.lg,
        SolSpace.xl,
        SolSpace.xs,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Text(
            DateFormat.MMMd().format(day.date).toUpperCase(),
            style: theme.textTheme.labelSmall?.copyWith(
              color: colorScheme.onSurfaceVariant,
              fontWeight: FontWeight.w700,
              letterSpacing: 1.0,
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Align(
              alignment: Alignment.centerRight,
              child: FittedBox(
                fit: BoxFit.scaleDown,
                child: Row(mainAxisSize: MainAxisSize.min, children: netRow),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildNetFigure(
    BuildContext context,
    String sign,
    double amount,
    String currency,
  ) {
    final theme = Theme.of(context);
    final color = sign == '+' ? incomeColor(context) : expenseColor(context);
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.sm,
        vertical: SolSpace.xxs + 1,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: SolRadius.pillRadius,
      ),
      child: Text.rich(
        TextSpan(
          children: [
            TextSpan(
              text: '$sign${formatAmountWithSuffix(amount)} ',
              style: TextStyle(
                color: color,
                fontSize: 11.5,
                fontWeight: FontWeight.w700,
                fontFeatures: const [FontFeature.tabularFigures()],
              ),
            ),
            TextSpan(
              text: walletCurrencyShort(currency),
              style: TextStyle(
                color: theme.colorScheme.onSurfaceVariant,
                fontSize: 10.5,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildEmptyTransactions(Future<void> Function() onCreateTransfer) {
    return EmptyState(
      icon: Symbols.receipt_long,
      title: 'noTransactions'.tr(),
      description: 'noTransactionsHint'.tr(),
      action: FilledButton.tonalIcon(
        onPressed: onCreateTransfer,
        icon: const Icon(Symbols.arrow_outward, size: 18),
        label: Text('createTransfer'.tr()),
      ),
    );
  }

  Widget _buildTransactionItem(
    BuildContext context,
    SnTransaction transaction,
    bool isIncome, {
    bool isSelected = false,
    VoidCallback? onTap,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final amountColor = isIncome ? incomeColor(context) : expenseColor(context);
    final description = (transaction.remarks?.isNotEmpty ?? false)
        ? transaction.remarks!
        : (transaction.type == 0 ? 'transfer'.tr() : 'payment'.tr());
    final statusLabel = _buildTransactionStatusLabel(context, transaction);

    return Material(
      color: isSelected
          ? colorScheme.primaryContainer.withValues(alpha: 0.55)
          : colorScheme.surfaceContainerLow,
      borderRadius: SolRadius.cardRadius,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: SolSpace.lg,
            vertical: SolSpace.md,
          ),
          child: Row(
            children: [
              Container(
                width: 40,
                height: 40,
                decoration: BoxDecoration(
                  color: amountColor.withValues(alpha: 0.14),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  isIncome
                      ? Symbols.arrow_downward_alt
                      : Symbols.arrow_upward_alt,
                  size: 20,
                  color: amountColor,
                ),
              ),
              const Gap(SolSpace.md),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      _transactionCounterparty(transaction, isIncome),
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    const Gap(SolSpace.xxs),
                    Text(
                      '$description · ${DateFormat.Hm().format(transaction.createdAt)}',
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                ),
              ),
              const Gap(SolSpace.md),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text.rich(
                    TextSpan(
                      children: [
                        TextSpan(
                          text:
                              '${isIncome ? '+' : '-'}${formatAmountWithSuffix(transaction.amount)} ',
                          style: TextStyle(
                            color: amountColor,
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                        TextSpan(
                          text: walletCurrencyShort(transaction.currency),
                          style: TextStyle(
                            color: colorScheme.onSurfaceVariant,
                            fontSize: 12.5,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (statusLabel != null) ...[const Gap(3), statusLabel],
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildEmptyDetailPlaceholder() {
    return EmptyState(
      icon: Symbols.receipt_long,
      title: 'selectTransaction'.tr(),
      description: 'selectTransactionHint'.tr(),
    );
  }

  Widget _buildOrdersList(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<int> ordersMode,
    ValueNotifier<String?> invoiceStatusFilter,
    ValueNotifier<String?> selectedOrderId,
    ValueNotifier<String?> selectedInvoiceId,
    ValueNotifier<String?> selectedTransactionId,
  ) {
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            SolSpace.lg,
            SolSpace.xs,
            SolSpace.lg,
            SolSpace.md,
          ),
          child: _WalletTonalSegmentBar<int>(
            selected: ordersMode.value,
            onChanged: (value) => ordersMode.value = value,
            segments: [
              _WalletTonalSegment(
                value: 0,
                label: 'walletOrder'.tr(),
                icon: Symbols.shopping_bag,
              ),
              _WalletTonalSegment(
                value: 1,
                label: 'walletInvoices'.tr(),
                icon: Symbols.request_quote,
              ),
            ],
          ),
        ),
        Expanded(
          child: ordersMode.value == 0
              ? _buildPurchaseOrdersList(
                  context,
                  ref,
                  selectedOrderId,
                  selectedInvoiceId,
                  selectedTransactionId,
                )
              : _buildInvoicesList(
                  context,
                  ref,
                  invoiceStatusFilter,
                  selectedInvoiceId,
                  selectedOrderId,
                  selectedTransactionId,
                ),
        ),
      ],
    );
  }

  Widget _buildPurchaseOrdersList(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<String?> selectedOrderId,
    ValueNotifier<String?> selectedInvoiceId,
    ValueNotifier<String?> selectedTransactionId,
  ) {
    final provider = walletMyOrdersProvider;
    final orders = ref.watch(provider);
    final items = orders.value?.items ?? const <SnWalletOrder>[];
    final isWide = isWideScreen(context);

    if (items.isEmpty &&
        orders.hasValue &&
        orders.isLoading == false &&
        orders.hasError == false) {
      return EmptyState(
        icon: Symbols.receipt_long,
        title: 'noPurchasesToRestore'.tr(),
      );
    }

    return PaginationList(
      padding: EdgeInsets.fromLTRB(
        SolSpace.lg,
        0,
        SolSpace.lg,
        SolSpace.lg + MediaQuery.paddingOf(context).bottom,
      ),
      provider: provider,
      notifier: provider.notifier,
      itemBuilder: (context, index, order) {
        final theme = Theme.of(context);
        final colorScheme = theme.colorScheme;
        final app = _walletOrderApp(order);
        final appIdentifier = order.appIdentifier.trim();
        final appName = app?.name.trim();
        final productIdentifier =
            order.meta['product_identifier']?.toString() ??
            order.meta['productIdentifier']?.toString();
        final title = [
          if (appName != null && appName.isNotEmpty) appName,
          if (app == null && appIdentifier.isNotEmpty) appIdentifier,
          if (productIdentifier != null && productIdentifier.isNotEmpty)
            productIdentifier,
        ].join(' · ');
        final appSlug = (app?.slug ?? appIdentifier).trim().toLowerCase();
        final isInternalApp = appSlug == 'internal';
        final appIcon = isInternalApp && app?.picture == null
            ? ClipRRect(
                borderRadius: BorderRadius.circular(SolRadius.sm),
                child: Image.asset(
                  'assets/icons/icon.webp',
                  width: 40,
                  height: 40,
                  fit: BoxFit.cover,
                ),
              )
            : ProfilePictureWidget(
                file: app?.picture,
                radius: 20,
                fallbackIcon: Symbols.apps,
              );
        final statusText = switch (order.status) {
          0 => 'pending'.tr(),
          1 => 'paymentSuccess'.tr(),
          2 => 'cancel'.tr(),
          3 => 'done'.tr(),
          4 => 'expired'.tr(),
          _ => 'order'.tr(),
        };
        final statusColor = switch (order.status) {
          0 => pendingColor(context),
          1 => incomeColor(context),
          2 => cancelledColor(context),
          3 => frozenColor(context),
          4 => expenseColor(context),
          _ => colorScheme.onSurfaceVariant,
        };
        final isSelected = isWide && selectedOrderId.value == order.id;

        return Padding(
          padding: const EdgeInsets.only(bottom: SolSpace.sm),
          child: Material(
            color: isSelected
                ? colorScheme.primaryContainer.withValues(alpha: 0.55)
                : colorScheme.surfaceContainerLow,
            borderRadius: SolRadius.cardRadius,
            clipBehavior: Clip.antiAlias,
            child: InkWell(
              onTap: () {
                if (isWide) {
                  selectedTransactionId.value = null;
                  selectedInvoiceId.value = null;
                  selectedOrderId.value = order.id;
                } else {
                  context.router.push(
                    WalletOrderDetailRoute(orderId: order.id),
                  );
                }
              },
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: SolSpace.lg,
                  vertical: SolSpace.md,
                ),
                child: Row(
                  children: [
                    appIcon,
                    const Gap(SolSpace.md),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            title.isEmpty ? 'order'.tr() : title,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                          const Gap(SolSpace.xxs),
                          Text(
                            '${DateFormat.yMMMd().format(order.createdAt)} · ${order.id}',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                    const Gap(SolSpace.md),
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.end,
                      children: [
                        Text(
                          '${formatAmountWithSuffix(order.amount)} ${walletCurrencyShort(order.currency)}',
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                        const Gap(SolSpace.xs),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: SolSpace.sm,
                            vertical: SolSpace.xxs,
                          ),
                          decoration: BoxDecoration(
                            color: statusColor.withValues(alpha: 0.14),
                            borderRadius: SolRadius.pillRadius,
                          ),
                          child: Text(
                            statusText,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: statusColor,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _buildInvoicesList(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<String?> statusFilter,
    ValueNotifier<String?> selectedInvoiceId,
    ValueNotifier<String?> selectedOrderId,
    ValueNotifier<String?> selectedTransactionId,
  ) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final provider = walletMyInvoicesProvider((status: statusFilter.value));
    final invoices = ref.watch(provider);
    final items = invoices.value?.items ?? const <WalletInvoice>[];
    final isWide = isWideScreen(context);
    final isEmptyState =
        items.isEmpty &&
        invoices.hasValue &&
        invoices.isLoading == false &&
        invoices.hasError == false;

    final filterOptions = <(String?, String)>[
      (null, 'all'.tr()),
      ('open', 'walletInvoiceStatusOpen'.tr()),
      ('paid', 'walletInvoiceStatusPaid'.tr()),
      ('void', 'walletInvoiceStatusVoid'.tr()),
      ('refunded', 'walletInvoiceStatusRefunded'.tr()),
    ];

    return Column(
      children: [
        SizedBox(
          height: 36,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.lg),
            itemCount: filterOptions.length,
            separatorBuilder: (_, _) => const Gap(SolSpace.sm),
            itemBuilder: (context, index) {
              final (value, label) = filterOptions[index];
              final selected = statusFilter.value == value;
              return Material(
                color: selected
                    ? colorScheme.primaryContainer
                    : colorScheme.surfaceContainerLow,
                borderRadius: SolRadius.pillRadius,
                clipBehavior: Clip.antiAlias,
                child: InkWell(
                  onTap: () {
                    if (statusFilter.value != value) {
                      statusFilter.value = value;
                    }
                  },
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: SolSpace.md,
                      vertical: SolSpace.sm,
                    ),
                    child: Center(
                      child: Text(
                        label,
                        style: theme.textTheme.labelMedium?.copyWith(
                          color: selected
                              ? colorScheme.onPrimaryContainer
                              : colorScheme.onSurfaceVariant,
                          fontWeight: selected
                              ? FontWeight.w700
                              : FontWeight.w600,
                        ),
                      ),
                    ),
                  ),
                ),
              );
            },
          ),
        ),
        const Gap(SolSpace.md),
        Expanded(
          child: isEmptyState
              ? EmptyState(
                  icon: Symbols.request_quote,
                  title: 'walletInvoiceEmpty'.tr(),
                  description: 'walletInvoiceEmptyHint'.tr(),
                )
              : PaginationList(
                  padding: EdgeInsets.fromLTRB(
                    SolSpace.lg,
                    0,
                    SolSpace.lg,
                    SolSpace.lg + MediaQuery.paddingOf(context).bottom,
                  ),
                  provider: provider,
                  notifier: provider.notifier,
                  itemBuilder: (context, index, invoice) {
                    final statusColor = walletInvoiceStatusColor(
                      context,
                      invoice.status,
                    );
                    final statusText = walletInvoiceStatusText(invoice.status);
                    final isSelected =
                        isWide && selectedInvoiceId.value == invoice.id;
                    final subtitleParts = <String>[
                      if (invoice.description?.trim().isNotEmpty == true &&
                          invoice.reference.isNotEmpty)
                        invoice.reference,
                      if (invoice.createdAt != null)
                        DateFormat.yMMMd().format(invoice.createdAt!),
                      if (invoice.dueAt != null)
                        '${'walletInvoiceDueAt'.tr()} ${DateFormat.MMMd().format(invoice.dueAt!)}',
                    ];

                    return Padding(
                      padding: const EdgeInsets.only(bottom: SolSpace.sm),
                      child: Material(
                        color: isSelected
                            ? colorScheme.primaryContainer.withValues(
                                alpha: 0.55,
                              )
                            : colorScheme.surfaceContainerLow,
                        borderRadius: SolRadius.cardRadius,
                        clipBehavior: Clip.antiAlias,
                        child: InkWell(
                          onTap: () {
                            if (isWide) {
                              selectedTransactionId.value = null;
                              selectedOrderId.value = null;
                              selectedInvoiceId.value = invoice.id;
                            } else {
                              Navigator.of(context).push(
                                MaterialPageRoute<void>(
                                  builder: (_) => WalletInvoiceDetailScreen(
                                    invoiceId: invoice.id,
                                  ),
                                ),
                              );
                            }
                          },
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                              horizontal: SolSpace.lg,
                              vertical: SolSpace.md,
                            ),
                            child: Row(
                              children: [
                                Container(
                                  width: 40,
                                  height: 40,
                                  decoration: BoxDecoration(
                                    color: invoice.isOpen
                                        ? colorScheme.primaryContainer
                                        : colorScheme.surfaceContainerHigh,
                                    shape: BoxShape.circle,
                                  ),
                                  child: Icon(
                                    Symbols.request_quote,
                                    size: 20,
                                    color: invoice.isOpen
                                        ? colorScheme.onPrimaryContainer
                                        : colorScheme.onSurfaceVariant,
                                  ),
                                ),
                                const Gap(SolSpace.md),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        invoice.displayTitle,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: theme.textTheme.titleSmall
                                            ?.copyWith(
                                              fontWeight: FontWeight.w600,
                                            ),
                                      ),
                                      const Gap(SolSpace.xxs),
                                      Text(
                                        subtitleParts.join(' · '),
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: theme.textTheme.bodySmall
                                            ?.copyWith(
                                              color: invoice.isOverdue
                                                  ? expenseColor(context)
                                                  : colorScheme
                                                        .onSurfaceVariant,
                                            ),
                                      ),
                                    ],
                                  ),
                                ),
                                const Gap(SolSpace.md),
                                Column(
                                  crossAxisAlignment: CrossAxisAlignment.end,
                                  children: [
                                    Text(
                                      '${formatAmountWithSuffix(invoice.amount)} ${walletCurrencyShort(invoice.currency)}',
                                      style: theme.textTheme.titleSmall
                                          ?.copyWith(
                                            fontWeight: FontWeight.w700,
                                            fontFeatures: const [
                                              FontFeature.tabularFigures(),
                                            ],
                                          ),
                                    ),
                                    const Gap(SolSpace.xs),
                                    Container(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: SolSpace.sm,
                                        vertical: SolSpace.xxs,
                                      ),
                                      decoration: BoxDecoration(
                                        color: statusColor.withValues(
                                          alpha: 0.14,
                                        ),
                                        borderRadius: SolRadius.pillRadius,
                                      ),
                                      child: Text(
                                        statusText,
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color: statusColor,
                                              fontWeight: FontWeight.w700,
                                            ),
                                      ),
                                    ),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    );
                  },
                ),
        ),
      ],
    );
  }

  Widget _buildFundsList(BuildContext context, WidgetRef ref) {
    final funds = ref.watch(walletFundsProvider);
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return funds.when(
      data: (fundList) {
        if (fundList.items.isEmpty) {
          return EmptyState(
            icon: Symbols.money_bag,
            title: 'noFundsCreated'.tr(),
            description: 'createYourFirstFund'.tr(),
          );
        }

        return ListView.separated(
          padding: EdgeInsets.fromLTRB(
            SolSpace.lg,
            SolSpace.xs,
            SolSpace.lg,
            SolSpace.lg + MediaQuery.paddingOf(context).bottom,
          ),
          itemCount: fundList.items.length,
          separatorBuilder: (_, _) => const Gap(SolSpace.sm),
          itemBuilder: (context, index) {
            final fund = fundList.items[index];
            final claimedCount = fund.recipients
                .where((r) => r.isReceived)
                .length;
            final totalRecipients = fund.recipients.length;
            final statusColor = _getFundStatusColor(context, fund.status);

            return Container(
              padding: const EdgeInsets.all(SolSpace.lg),
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainerLow,
                borderRadius: SolRadius.cardRadius,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Container(
                        width: 40,
                        height: 40,
                        decoration: BoxDecoration(
                          color: colorScheme.secondaryContainer,
                          shape: BoxShape.circle,
                        ),
                        child: Icon(
                          Symbols.money_bag,
                          size: 20,
                          color: colorScheme.onSecondaryContainer,
                        ),
                      ),
                      const Gap(SolSpace.md),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              '${formatAmountWithSuffix(fund.totalAmount)} ${walletCurrencyShort(fund.currency)}',
                              style: theme.textTheme.titleMedium?.copyWith(
                                fontWeight: FontWeight.w800,
                                fontFeatures: const [
                                  FontFeature.tabularFigures(),
                                ],
                              ),
                            ),
                            Text(
                              DateFormat.yMd().add_Hm().format(fund.createdAt),
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                      ),
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.md,
                          vertical: SolSpace.xs,
                        ),
                        decoration: BoxDecoration(
                          color: statusColor.withValues(alpha: 0.14),
                          borderRadius: SolRadius.pillRadius,
                        ),
                        child: Text(
                          _getFundStatusText(fund.status),
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: statusColor,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const Gap(SolSpace.md),
                  Container(
                    width: double.infinity,
                    padding: const EdgeInsets.all(SolSpace.md),
                    decoration: BoxDecoration(
                      color: colorScheme.surfaceContainerLowest,
                      borderRadius: BorderRadius.circular(SolRadius.md),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      spacing: SolSpace.xs + 2,
                      children: [
                        if (fund.isRaising) ...[
                          Text(
                            '${'raised'.tr()}: ${formatAmountWithSuffix(fund.raisedAmount)} / ${fund.targetAmount > 0 ? formatAmountWithSuffix(fund.targetAmount) : '∞'} ${walletCurrencyShort(fund.currency)}',
                            style: theme.textTheme.bodyMedium?.copyWith(
                              fontWeight: FontWeight.w600,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                          if (fund.targetAmount > 0)
                            ClipRRect(
                              borderRadius: SolRadius.pillRadius,
                              child: LinearProgressIndicator(
                                minHeight: 6,
                                value: (fund.raisedAmount / fund.targetAmount)
                                    .clamp(0.0, 1.0),
                                backgroundColor:
                                    colorScheme.surfaceContainerHigh,
                              ),
                            ),
                          Text(
                            '${'contributors'.tr()}: $claimedCount/$totalRecipients',
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                          if (fund.deadlineAt != null)
                            Text(
                              '${'deadline'.tr()}: ${DateFormat.yMd().add_Hm().format(fund.deadlineAt!)}',
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: fund.deadlineAt!.isBefore(DateTime.now())
                                    ? colorScheme.error
                                    : colorScheme.onSurfaceVariant,
                              ),
                            ),
                        ] else
                          Text(
                            '${'recipients'.tr()}: $claimedCount/$totalRecipients',
                            style: theme.textTheme.bodyMedium?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        if (fund.message != null && fund.message!.isNotEmpty)
                          Text(
                            fund.message!,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            );
          },
        );
      },
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, stack) => ResponseErrorWidget(
        error: error,
        onRetry: () => ref.invalidate(walletFundsProvider),
      ),
    );
  }

  Future<void> _handleFundCreation(
    BuildContext context,
    WidgetRef ref,
    Map<String, dynamic> fundData,
  ) async {
    final client = ref.read(solarNetworkClientProvider);
    try {
      showLoadingModal(context);
      final resp = await client.dio.post(
        '/stargate/wallets/funds',
        data: fundData,
        options: Options(headers: {'X-Noop': true}),
      );
      final fund = SnWalletFund.fromJson(resp.data);
      if (fund.status == 0) return; // Already created

      final orderResp = await client.dio.post(
        '/stargate/wallets/funds/${fund.id}/order',
      );
      final order = SnWalletOrder.fromJson(orderResp.data);

      if (context.mounted) hideLoadingModal(context);

      // Show payment overlay to complete the payment
      if (!context.mounted) return;
      final paidOrder = await PaymentOverlay.show(
        context: context,
        order: order,
        payerWalletId: order.payerWalletId,
        enableBiometric: true,
      );

      if (context.mounted) showLoadingModal(context);

      if (paidOrder != null) {
        // Wait for server to handle order
        await Future.delayed(const Duration(seconds: 1));
        ref.invalidate(walletFundsProvider);
        ref.invalidate(walletCurrentProvider);
        if (context.mounted) {
          showSnackBar('fundCreatedSuccessfully'.tr());
        }
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }

  Future<void> _handleTransferCreation(
    BuildContext context,
    WidgetRef ref,
    Map<String, dynamic> transferData,
  ) async {
    await submitWalletTransfer(context, ref, transferData);
  }

  String _getFundStatusText(int status) {
    switch (status) {
      case 0:
        return 'fundStatusCreated'.tr();
      case 1:
        return 'fundStatusPartial'.tr();
      case 2:
        return 'fundStatusCompleted'.tr();
      case 3:
        return 'fundStatusExpired'.tr();
      default:
        return 'fundStatusUnknown'.tr();
    }
  }

  Color _getFundStatusColor(BuildContext context, int status) {
    switch (status) {
      case 0:
        return frozenColor(context);
      case 1:
        return pendingColor(context);
      case 2:
        return incomeColor(context);
      case 3:
        return expenseColor(context);
      default:
        return Theme.of(context).colorScheme.primary;
    }
  }

  Future<void> _showWalletSwitcherSheet(
    BuildContext context,
    List<SnWallet> wallets,
    ValueNotifier<String?> selectedWalletId,
    String selectedCurrency,
    ValueNotifier<bool> isBalanceVisible,
    Future<void> Function(String) setDefaultWallet,
    Future<void> Function(String, bool) togglePublicId,
    Future<void> Function() createWallet,
  ) async {
    await showModalBottomSheet<void>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (sheetContext) {
        final theme = Theme.of(sheetContext);
        final colorScheme = theme.colorScheme;

        return SheetScaffold(
          titleText: 'wallet'.tr(),
          heightFactor: 0.65,
          child: Column(
            children: [
              Expanded(
                child: ListView.separated(
                  padding: const EdgeInsets.fromLTRB(
                    SolSpace.xl,
                    SolSpace.xs,
                    SolSpace.xl,
                    SolSpace.xl,
                  ),
                  itemCount: wallets.length,
                  separatorBuilder: (_, _) => const Gap(SolSpace.sm),
                  itemBuilder: (context, index) {
                    final wallet = wallets[index];
                    final isSelected = wallet.id == selectedWalletId.value;
                    final wPocket = wallet.pockets.firstWhere(
                      (p) => p.currency == selectedCurrency,
                      orElse: () => SnWalletPocket(
                        id: '',
                        currency: selectedCurrency,
                        amount: 0.0,
                        walletId: '',
                        createdAt: DateTime.now(),
                        updatedAt: DateTime.now(),
                        deletedAt: null,
                      ),
                    );

                    return Material(
                      color: isSelected
                          ? colorScheme.primaryContainer
                          : colorScheme.surfaceContainerLow,
                      borderRadius: SolRadius.cardRadius,
                      clipBehavior: Clip.antiAlias,
                      child: InkWell(
                        onTap: () {
                          selectedWalletId.value = wallet.id;
                          Navigator.of(sheetContext).pop();
                        },
                        child: Padding(
                          padding: const EdgeInsets.all(SolSpace.lg),
                          child: Row(
                            children: [
                              Container(
                                width: 42,
                                height: 42,
                                decoration: BoxDecoration(
                                  color: isSelected
                                      ? colorScheme.onPrimaryContainer
                                            .withValues(alpha: 0.14)
                                      : (wallet.realmId != null
                                            ? colorScheme.secondaryContainer
                                            : colorScheme.surfaceContainerHigh),
                                  shape: BoxShape.circle,
                                ),
                                child: Icon(
                                  wallet.realmId != null
                                      ? Symbols.workspaces
                                      : (wallet.isPrimary
                                            ? Symbols.star
                                            : Symbols.account_balance_wallet),
                                  size: 20,
                                  color: isSelected
                                      ? colorScheme.onPrimaryContainer
                                      : (wallet.realmId != null
                                            ? colorScheme.onSecondaryContainer
                                            : colorScheme.onSurfaceVariant),
                                ),
                              ),
                              const Gap(SolSpace.md),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Row(
                                      children: [
                                        Flexible(
                                          child: Text(
                                            wallet.name.isNotEmpty
                                                ? wallet.name
                                                : 'Default Wallet',
                                            style: theme.textTheme.titleSmall
                                                ?.copyWith(
                                                  fontWeight: FontWeight.w700,
                                                  color: isSelected
                                                      ? colorScheme
                                                            .onPrimaryContainer
                                                      : colorScheme.onSurface,
                                                ),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                          ),
                                        ),
                                        if (wallet.isPrimary ||
                                            wallet.realmId != null) ...[
                                          const Gap(SolSpace.sm),
                                          Container(
                                            padding: const EdgeInsets.symmetric(
                                              horizontal: SolSpace.sm,
                                              vertical: SolSpace.xxs,
                                            ),
                                            decoration: BoxDecoration(
                                              color: isSelected
                                                  ? colorScheme
                                                        .onPrimaryContainer
                                                        .withValues(alpha: 0.14)
                                                  : colorScheme
                                                        .tertiaryContainer,
                                              borderRadius:
                                                  SolRadius.pillRadius,
                                            ),
                                            child: Text(
                                              wallet.realmId != null
                                                  ? 'realmWallet'.tr()
                                                  : 'walletIsDefault'.tr(),
                                              style: theme.textTheme.labelSmall
                                                  ?.copyWith(
                                                    color: isSelected
                                                        ? colorScheme
                                                              .onPrimaryContainer
                                                        : colorScheme
                                                              .onTertiaryContainer,
                                                    fontWeight: FontWeight.w700,
                                                  ),
                                            ),
                                          ),
                                        ],
                                      ],
                                    ),
                                    const Gap(SolSpace.xxs),
                                    Text(
                                      isBalanceVisible.value
                                          ? '${formatAmountWithSuffix(wPocket.amount)} ${walletCurrencyShort(wPocket.currency)}'
                                          : '••••••',
                                      style: theme.textTheme.bodySmall
                                          ?.copyWith(
                                            color: isSelected
                                                ? colorScheme.onPrimaryContainer
                                                      .withValues(alpha: 0.78)
                                                : colorScheme.onSurfaceVariant,
                                            fontFeatures: const [
                                              FontFeature.tabularFigures(),
                                            ],
                                          ),
                                    ),
                                  ],
                                ),
                              ),
                              PopupMenuButton<String>(
                                icon: Icon(
                                  Symbols.more_vert,
                                  size: 20,
                                  color: isSelected
                                      ? colorScheme.onPrimaryContainer
                                      : colorScheme.onSurfaceVariant,
                                ),
                                onSelected: (value) async {
                                  Navigator.of(sheetContext).pop();
                                  if (value == 'set_default' &&
                                      !wallet.isPrimary) {
                                    await setDefaultWallet(wallet.id);
                                  } else if (value == 'enable_public_id') {
                                    await togglePublicId(wallet.id, true);
                                  } else if (value == 'disable_public_id') {
                                    await togglePublicId(wallet.id, false);
                                  }
                                },
                                itemBuilder: (context) => [
                                  if (!wallet.isPrimary &&
                                      wallet.realmId == null)
                                    PopupMenuItem(
                                      value: 'set_default',
                                      child: Row(
                                        children: [
                                          const Icon(Symbols.star, size: 18),
                                          const Gap(SolSpace.sm),
                                          Text('walletSetDefault'.tr()),
                                        ],
                                      ),
                                    ),
                                  if (wallet.publicId == null)
                                    PopupMenuItem(
                                      value: 'enable_public_id',
                                      child: Row(
                                        children: [
                                          const Icon(Symbols.tag, size: 18),
                                          const Gap(SolSpace.sm),
                                          Text('walletEnablePublicId'.tr()),
                                        ],
                                      ),
                                    )
                                  else
                                    PopupMenuItem(
                                      value: 'disable_public_id',
                                      child: Row(
                                        children: [
                                          const Icon(Symbols.tag, size: 18),
                                          const Gap(SolSpace.sm),
                                          Text('walletDisablePublicId'.tr()),
                                        ],
                                      ),
                                    ),
                                ],
                              ),
                            ],
                          ),
                        ),
                      ),
                    );
                  },
                ),
              ),
              ColoredBox(
                color: colorScheme.surfaceContainerLow,
                child: Padding(
                  padding: EdgeInsets.fromLTRB(
                    SolSpace.xl,
                    SolSpace.md,
                    SolSpace.xl,
                    SolSpace.md + MediaQuery.viewPaddingOf(sheetContext).bottom,
                  ),
                  child: SizedBox(
                    width: double.infinity,
                    child: FilledButton.tonalIcon(
                      onPressed: () {
                        Navigator.of(sheetContext).pop();
                        createWallet();
                      },
                      icon: const Icon(Symbols.add),
                      label: Text('walletCreateNew'.tr()),
                    ),
                  ),
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

class _StatsErrorCard extends StatelessWidget {
  final Object error;
  final VoidCallback onRetry;

  const _StatsErrorCard({required this.error, required this.onRetry});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.lg,
        vertical: SolSpace.md,
      ),
      decoration: BoxDecoration(
        color: colorScheme.errorContainer.withValues(alpha: 0.6),
        borderRadius: SolRadius.cardRadius,
      ),
      child: Row(
        children: [
          Icon(Symbols.error, color: colorScheme.onErrorContainer, size: 20),
          const Gap(SolSpace.md),
          Expanded(
            child: Text(
              'Unable to load wallet stats.',
              style: theme.textTheme.bodyMedium?.copyWith(
                color: colorScheme.onErrorContainer,
              ),
            ),
          ),
          TextButton(
            onPressed: onRetry,
            style: TextButton.styleFrom(
              foregroundColor: colorScheme.onErrorContainer,
            ),
            child: const Text('Retry'),
          ),
        ],
      ),
    );
  }
}

PaymentOverlayOrderApp? _walletOrderApp(SnWalletOrder order) {
  final rawApp = order.app ?? order.meta['app'];
  if (rawApp is! Map) return null;

  try {
    return PaymentOverlayOrderApp.fromJson(Map<String, dynamic>.from(rawApp));
  } catch (_) {
    return null;
  }
}

const Map<String, IconData> kCurrencyIconData = {
  'points': Symbols.save,
  'golds': Symbols.account_balance,
};

String formatAmountWithSuffix(double amount) {
  if (amount >= 1000000) {
    return '${(amount / 1000000).toStringAsFixed(2)}m';
  } else if (amount >= 1000) {
    return '${(amount / 1000).toStringAsFixed(2)}k';
  } else {
    return amount.toStringAsFixed(2);
  }
}

/// Short localized currency name (e.g. "Gold", "Bits"), falling back to the
/// raw currency code when no translation exists.
String walletCurrencyShort(String currency) {
  if (currency.isEmpty) return currency;
  final key = 'walletCurrencyShort${currency.capitalizeEachWord()}';
  final localized = key.tr();
  return localized == key ? currency : localized;
}

/// A single day in the transaction ledger, with per-currency in/out sums.
class TransactionDayGroup {
  final DateTime date;
  final Map<String, ({double inAmount, double outAmount})> byCurrency;

  const TransactionDayGroup({required this.date, required this.byCurrency});
}

/// Groups consecutive same-day transactions and computes each day's
/// per-currency income/outcome sums. Returns a map from the list index where
/// a day begins to that day's header data. Income is determined by [walletId]
/// being the payee, matching the row-level direction logic.
Map<int, TransactionDayGroup> groupTransactionsByDay(
  List<SnTransaction> items,
  String? walletId,
) {
  final days = <DateTime, List<int>>{};
  for (var i = 0; i < items.length; i++) {
    final createdAt = items[i].createdAt;
    final date = DateTime(createdAt.year, createdAt.month, createdAt.day);
    days.putIfAbsent(date, () => []).add(i);
  }

  return {
    for (final entry in days.entries)
      entry.value.first: TransactionDayGroup(
        date: entry.key,
        byCurrency: _sumDay(items, entry.value, walletId),
      ),
  };
}

Map<String, ({double inAmount, double outAmount})> _sumDay(
  List<SnTransaction> items,
  List<int> indexes,
  String? walletId,
) {
  final sums = <String, ({double inAmount, double outAmount})>{};
  for (final i in indexes) {
    final transaction = items[i];
    final acc = sums[transaction.currency] ?? (inAmount: 0.0, outAmount: 0.0);
    final isIncome = walletId == transaction.payeeWalletId;
    sums[transaction.currency] = isIncome
        ? (
            inAmount: acc.inAmount + transaction.amount,
            outAmount: acc.outAmount,
          )
        : (
            inAmount: acc.inAmount,
            outAmount: acc.outAmount + transaction.amount,
          );
  }
  return sums;
}

/// Green used for money coming in (income amounts, confirmed states).
Color incomeColor(BuildContext context) =>
    Theme.of(context).brightness == Brightness.dark
    ? const Color(0xFF81C784)
    : const Color(0xFF2E7D32);

/// Red used for money going out (expense amounts, refunded states).
Color expenseColor(BuildContext context) =>
    Theme.of(context).brightness == Brightness.dark
    ? const Color(0xFFE57373)
    : const Color(0xFFC62828);

/// Amber used for pending states.
Color pendingColor(BuildContext context) =>
    Theme.of(context).brightness == Brightness.dark
    ? const Color(0xFFFFB74D)
    : const Color(0xFFEF6C00);

/// Blue used for frozen/escrow states.
Color frozenColor(BuildContext context) =>
    Theme.of(context).brightness == Brightness.dark
    ? const Color(0xFF64B5F6)
    : const Color(0xFF1565C0);

/// Grey used for cancelled states.
Color cancelledColor(BuildContext context) =>
    Theme.of(context).brightness == Brightness.dark
    ? const Color(0xFFBDBDBD)
    : const Color(0xFF757575);

String _transactionCounterparty(SnTransaction transaction, bool isIncome) {
  final wallet = isIncome ? transaction.payerWallet : transaction.payeeWallet;
  final account = wallet?.account;
  if (account != null && account.nick.isNotEmpty) return account.nick;
  if (wallet != null && wallet.name.isNotEmpty) return wallet.name;
  return 'systemWallet'.tr();
}

Widget? _buildTransactionStatusLabel(BuildContext context, SnTransaction t) {
  String? text;
  Color color;
  switch (t.status) {
    case TransactionStatus.pending:
      text = 'pendingShort'.tr();
      color = pendingColor(context);
    case TransactionStatus.frozen:
      text = 'frozenShort'.tr();
      color = frozenColor(context);
    case TransactionStatus.refunded:
      text = 'refundedShort'.tr();
      color = expenseColor(context);
    case TransactionStatus.cancelled:
      text = 'cancelledShort'.tr();
      color = cancelledColor(context);
    default:
      text = t.requireConfirmation ? 'confirmationRequired'.tr() : null;
      color = frozenColor(context);
  }
  if (text == null) return null;

  return Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      Container(
        width: 6,
        height: 6,
        decoration: BoxDecoration(color: color, shape: BoxShape.circle),
      ),
      const Gap(4),
      Text(
        text,
        style: TextStyle(
          color: color,
          fontSize: 10.5,
          fontWeight: FontWeight.w700,
          letterSpacing: 0.8,
        ),
      ),
    ],
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// Solar Core — wallet design language
// ─────────────────────────────────────────────────────────────────────────────

/// Solar Core corner radii — the wallet's signature softness.
const double kSolarRadius = 22.0;
const double kSolarRadiusSm = 16.0;
const double kSolarRadiusXs = 12.0;

/// Soft radial "core of light" halo behind the balance hero and other focal
/// wallet surfaces. It keys off [ColorScheme.primary] so it adapts to the
/// user's chosen accent and stays coherent across light/dark and custom themes.
/// When [breathing] is set it slowly pulses; this is disabled under
/// [MediaQueryData.disableAnimations].
class WalletGlow extends StatefulWidget {
  final Widget child;
  final Color color;
  final double intensity;
  final bool breathing;
  final BorderRadius borderRadius;

  const WalletGlow({
    super.key,
    required this.child,
    required this.color,
    this.intensity = 0.16,
    this.breathing = false,
    this.borderRadius = const BorderRadius.all(Radius.circular(kSolarRadius)),
  });

  @override
  State<WalletGlow> createState() => _WalletGlowState();
}

class _WalletGlowState extends State<WalletGlow>
    with SingleTickerProviderStateMixin {
  late final AnimationController _breath = AnimationController(
    vsync: this,
    duration: const Duration(seconds: 4),
  )..repeat(reverse: true);

  @override
  void dispose() {
    _breath.dispose();
    super.dispose();
  }

  Widget _paint(double opacity) => Positioned.fill(
    child: DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: widget.borderRadius,
        gradient: RadialGradient(
          center: const Alignment(-0.35, -0.65),
          radius: 1.25,
          colors: [
            widget.color.withOpacity(widget.intensity * opacity),
            widget.color.withOpacity(0.0),
          ],
        ),
      ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    if (!widget.breathing || MediaQuery.of(context).disableAnimations) {
      return Stack(children: [_paint(1), widget.child]);
    }
    return AnimatedBuilder(
      animation: _breath,
      builder: (context, _) =>
          Stack(children: [_paint(0.55 + 0.45 * _breath.value), widget.child]),
    );
  }
}

/// Luminous currency token used for the balance currency, exchange legs, and
/// ledger rows. [emphasized] switches to the primary-container treatment.
class WalletCurrencyMedallion extends StatelessWidget {
  final String currency;
  final double size;
  final double iconSize;
  final bool emphasized;

  const WalletCurrencyMedallion({
    super.key,
    required this.currency,
    this.size = 40,
    this.iconSize = 22,
    this.emphasized = false,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final fg = emphasized ? scheme.onPrimaryContainer : scheme.onSurfaceVariant;
    final bg = emphasized
        ? scheme.primaryContainer
        : scheme.surfaceContainerHighest;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: bg,
        shape: BoxShape.circle,
        boxShadow: emphasized
            ? [
                BoxShadow(
                  color: scheme.primary.withOpacity(0.25),
                  blurRadius: 14,
                  spreadRadius: 1,
                ),
              ]
            : null,
      ),
      child: Icon(
        kCurrencyIconData[currency] ?? Symbols.monetization_on,
        size: iconSize,
        color: fg,
      ),
    );
  }
}
