import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/core/network.dart';
import 'package:island/core/utils/currency.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/payments/payment_overlay.dart';
import 'package:island/realms/models/realm_overview.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:styled_widget/styled_widget.dart';

const kRealmBoostThresholds = [0, 10, 25, 50];

class RealmBoostCard extends StatelessWidget {
  final String realmSlug;
  final SnRealm realm;
  final RealmBoostStatus boost;

  const RealmBoostCard({
    super.key,
    required this.realmSlug,
    required this.realm,
    required this.boost,
  });

  @override
  Widget build(BuildContext context) {
    final nextThreshold = boost.boostLevel >= kRealmBoostThresholds.length - 1
        ? null
        : kRealmBoostThresholds[boost.boostLevel + 1];
    final progress = (boost.boostPoints / (nextThreshold ?? 1)).clamp(0.0, 1.0);

    return Card(
      margin: EdgeInsets.zero,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  'realmBoost'.tr(),
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              IconButton(
                tooltip: 'actionOpenBoostLeaderboard'.tr(),
                onPressed: () {
                  showModalBottomSheet(
                    context: context,
                    isScrollControlled: true,
                    useRootNavigator: true,
                    builder: (_) =>
                        RealmBoostLeaderboardSheet(realmSlug: realmSlug),
                  );
                },
                visualDensity: const VisualDensity(vertical: -3),
                padding: const EdgeInsets.symmetric(horizontal: 12),
                icon: const Icon(Symbols.leaderboard),
              ),
              FilledButton.tonalIcon(
                onPressed: () {
                  showModalBottomSheet(
                    context: context,
                    isScrollControlled: true,
                    useRootNavigator: true,
                    builder: (_) => RealmBoostSheet(
                      realmSlug: realmSlug,
                      realmName: realm.name,
                    ),
                  );
                },
                style: const ButtonStyle(
                  visualDensity: VisualDensity(vertical: -3),
                ),
                icon: const Icon(Symbols.volunteer_activism),
                label: Text('boost'.tr()),
              ),
            ],
          ),
          const Gap(12),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                spacing: 6,
                children: [
                  const Icon(Symbols.rocket_launch, size: 17, fill: 1),
                  Text(
                    'boostLevel'.tr(
                      namedArgs: {'level': boost.boostLevel.toString()},
                    ),
                  ).fontSize(12),
                ],
              ),
              const Gap(4),
              Row(
                spacing: 6,
                children: [
                  const Icon(Symbols.label, size: 17, fill: 1),
                  Text(
                    'labelCap'.tr(
                      namedArgs: {'cap': boost.labelCap.toString()},
                    ),
                  ).fontSize(12),
                ],
              ),
            ],
          ),
          const Gap(4),
          Row(
            spacing: 6,
            children: [
              const Icon(Symbols.local_fire_department, size: 17, fill: 1),
              Text(
                nextThreshold == null
                    ? 'boostMax'.tr()
                    : '${boost.boostPoints}/$nextThreshold boosts',
              ).fontSize(12),
            ],
          ),
          const Gap(12),
          LinearProgressIndicator(value: progress),
          const Gap(8),
          Text(
            boost.boostLevel >= 3
                ? 'boostAllUnlocked'.tr()
                : switch (boost.boostLevel) {
                    0 => 'boostLevel1Hint'.tr(),
                    1 => 'boostLevel2Hint'.tr(),
                    2 => 'boostLevel3Hint'.tr(),
                    _ => 'boostProgressAvailable'.tr(),
                  },
            style: Theme.of(context).textTheme.bodySmall,
          ),
          const Gap(6),
          Text(
            'boostInfo'.tr(
              namedArgs: {
                'days': boost.expiresAfterDays.toString(),
                'currencies': boost.supportedCurrencies.join(', '),
              },
            ),
            style: Theme.of(context).textTheme.bodySmall,
          ),
        ],
      ).padding(all: 16),
    );
  }
}

class RealmBoostSheet extends HookConsumerWidget {
  const RealmBoostSheet({
    super.key,
    required this.realmSlug,
    required this.realmName,
  });

  final String realmSlug;
  final String realmName;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final boostStatus = ref.watch(realmBoostStatusProvider(realmSlug));
    final sharesController = useTextEditingController(text: '1');
    final shares = useState<int>(1);
    final selectedCurrency = useState<String?>(null);

    useEffect(() {
      void listener() {
        final parsed = int.tryParse(sharesController.text.trim());
        shares.value = (parsed != null && parsed > 0) ? parsed : 0;
      }

      sharesController.addListener(listener);
      return () => sharesController.removeListener(listener);
    }, [sharesController]);

    final status = boostStatus.asData?.value;
    selectedCurrency.value ??= status?.defaultCurrency ?? 'golds';
    final currency = selectedCurrency.value ?? 'golds';
    final amount = switch (currency) {
      'points' => shares.value * 1000,
      _ => shares.value,
    };

    return SheetScaffold(
      titleText: 'Boost Realm',
      heightFactor: 0.7,
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(16),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    realmName,
                    style: Theme.of(context).textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const Gap(8),
                  Text(
                    'Choose a wallet currency before creating the boost order. Shares stay active for 30 days after payment is applied.',
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                ],
              ),
            ),
            const Gap(16),
            TextField(
              controller: sharesController,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(
                hintText: 'Enter number of shares...',
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.all(Radius.circular(16)),
                ),
              ),
            ),
            const Gap(12),
            DropdownButtonFormField<String>(
              value: currency,
              decoration: InputDecoration(
                labelText: 'currency'.tr(),
                border: const OutlineInputBorder(
                  borderRadius: BorderRadius.all(Radius.circular(12)),
                ),
              ),
              items: (status?.supportedCurrencies ?? const ['golds', 'points'])
                  .map(
                    (item) => DropdownMenuItem<String>(
                      value: item,
                      child: Text(walletCurrencyShort(item)),
                    ),
                  )
                  .toList(),
              onChanged: (value) {
                if (value != null) {
                  selectedCurrency.value = value;
                }
              },
            ),
            const Gap(16),
            Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: Theme.of(
                  context,
                ).colorScheme.primaryContainer.withValues(alpha: 0.28),
                borderRadius: BorderRadius.circular(12),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '${shares.value} share${shares.value == 1 ? '' : 's'}',
                          style: Theme.of(context).textTheme.titleMedium
                              ?.copyWith(fontWeight: FontWeight.w700),
                        ),
                        Text(
                          '$amount ${walletCurrencyShort(currency)}',
                          style: Theme.of(context).textTheme.bodyMedium,
                        ),
                      ],
                    ),
                  ),
                  const Icon(Symbols.local_atm),
                ],
              ),
            ),
            const Gap(24),
            FilledButton.tonalIcon(
              onPressed: () async {
                final value = int.tryParse(sharesController.text.trim());
                if (value == null || value <= 0) {
                  showSnackBar('Please enter a valid share count.');
                  return;
                }

                try {
                  showLoadingModal(context);

                  final client = ref.read(solarNetworkClientProvider);
                  final response = await client.realms.boostRealm(
                    slug: realmSlug,
                    shares: value,
                    currency: selectedCurrency.value,
                  );

                  final orderId = response['order_id'] as String;
                  final order = await client.wallet.getOrder(orderId);

                  if (!context.mounted) return;
                  hideLoadingModal(context);

                  final paidOrder = await PaymentOverlay.show(
                    context: context,
                    order: order,
                    payerWalletId: order.payerWalletId,
                    enableBiometric: true,
                  );

                  if (paidOrder != null && context.mounted) {
                    ref.invalidate(realmBoostStatusProvider(realmSlug));
                    ref.invalidate(realmBoostLeaderboardProvider(realmSlug));
                    ref.invalidate(realmLabelsProvider(realmSlug));
                    ref.invalidate(realmOverviewProvider(realmSlug));
                    showSnackBar(
                      'Boost payment completed. Active boost points will update after the order event is processed.',
                    );
                    Navigator.of(context).pop();
                  }
                } catch (err) {
                  if (context.mounted) {
                    hideLoadingModal(context);
                    showErrorAlert(err);
                  }
                }
              },
              icon: const Icon(Symbols.volunteer_activism),
              label: const Text('Donate boost'),
            ),
          ],
        ),
      ),
    );
  }
}

class RealmBoostLeaderboardSheet extends ConsumerWidget {
  const RealmBoostLeaderboardSheet({super.key, required this.realmSlug});

  final String realmSlug;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final leaderboardAsync = ref.watch(
      realmBoostLeaderboardProvider(realmSlug),
    );

    return SheetScaffold(
      titleText: 'Boost Leaderboard',
      child: leaderboardAsync.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (_, _) => Center(
          child: Text(
            'Failed to load boost leaderboard',
            style: Theme.of(context).textTheme.bodyMedium,
          ),
        ),
        data: (entries) {
          if (entries.isEmpty) {
            return Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Symbols.leaderboard, size: 40),
                  const Gap(12),
                  Text(
                    'No boosts yet',
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ],
              ),
            );
          }

          return ListView.builder(
            padding: const EdgeInsets.all(16),
            itemCount: entries.length,
            itemBuilder: (context, index) {
              final entry = entries[index];
              final rank = index + 1;
              final rankColor = switch (rank) {
                1 => Colors.amber,
                2 => Colors.grey,
                3 => Colors.brown,
                _ => Theme.of(context).colorScheme.onSurfaceVariant,
              };

              return Card(
                margin: const EdgeInsets.only(bottom: 8),
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Row(
                    children: [
                      Container(
                        width: 36,
                        height: 36,
                        decoration: BoxDecoration(
                          color: rankColor.withValues(alpha: 0.18),
                          shape: BoxShape.circle,
                        ),
                        child: Center(
                          child: Text(
                            '$rank',
                            style: TextStyle(
                              color: rankColor,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ),
                      const Gap(12),
                      if (entry.account != null)
                        ProfilePictureWidget(
                          file: entry.account!.profile.picture,
                          fallbackName: entry.account!.nick,
                          radius: 18,
                        )
                      else
                        const CircleAvatar(radius: 18, child: Text('?')),
                      const Gap(12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (entry.account != null)
                              AccountName(
                                account: entry.account!,
                                style: const TextStyle(
                                  fontWeight: FontWeight.w600,
                                ),
                              )
                            else
                              Text(
                                entry.accountId,
                                style: const TextStyle(
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            Text(
                              '${entry.boosts} boost order${entry.boosts == 1 ? '' : 's'}',
                              style: Theme.of(context).textTheme.bodySmall,
                            ),
                            if (entry.lastBoostedAt != null)
                              Text(
                                'Last boosted ${DateFormat.yMd().add_jm().format(entry.lastBoostedAt!.toLocal())}',
                                style: Theme.of(context).textTheme.bodySmall,
                              ),
                          ],
                        ),
                      ),
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          Text(
                            '${entry.amountGolds.toStringAsFixed(0)} ${walletCurrencyShort('golds')}',
                            style: TextStyle(
                              color: Theme.of(context).colorScheme.primary,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          if (entry.amountPoints > 0)
                            Text(
                              '${entry.amountPoints.toStringAsFixed(0)} ${walletCurrencyShort('points')}',
                              style: Theme.of(context).textTheme.bodySmall,
                            ),
                          Text(
                            '${entry.shares.toStringAsFixed(0)} shares',
                            style: Theme.of(context).textTheme.bodySmall,
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              );
            },
          );
        },
      ),
    );
  }
}
