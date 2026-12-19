import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/models/authorized_app.dart';
import 'package:island/accounts/widgets/account/account_authorized_apps.dart';
import 'package:island/core/ai_authorization.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

@immutable
class _PersonaRunUsage {
  const _PersonaRunUsage({required this.used, this.max});

  final String used;
  final String? max;

  factory _PersonaRunUsage.fromJson(Map<String, dynamic> json) =>
      _PersonaRunUsage(
        used: (json['used'] ?? '0').toString(),
        max: json['max']?.toString(),
      );
}

@immutable
class _PersonaBillingUsage {
  const _PersonaBillingUsage({this.hourly = const {}, this.daily = const {}});

  final Map<String, _PersonaRunUsage> hourly;
  final Map<String, _PersonaRunUsage> daily;

  factory _PersonaBillingUsage.fromJson(Map<String, dynamic> json) {
    Map<String, _PersonaRunUsage> parse(dynamic raw) {
      if (raw is! Map) return const {};
      return {
        for (final entry in raw.entries)
          entry.key.toString(): _PersonaRunUsage.fromJson(
            Map<String, dynamic>.from(entry.value as Map? ?? const {}),
          ),
      };
    }

    return _PersonaBillingUsage(
      hourly: parse(json['hourly_usage']),
      daily: parse(json['daily_usage']),
    );
  }
}

@immutable
class _PersonaBilling {
  const _PersonaBilling({
    this.spendingQuota,
    this.blacklisted = false,
    this.usage = const _PersonaBillingUsage(),
  });

  final String? spendingQuota;
  final bool blacklisted;
  final _PersonaBillingUsage usage;

  factory _PersonaBilling.fromJson(Map<String, dynamic> json) =>
      _PersonaBilling(
        spendingQuota: json['spending_quota']?.toString(),
        blacklisted: json['blacklisted'] == true,
        usage: _PersonaBillingUsage.fromJson(
          Map<String, dynamic>.from(json['usage'] as Map? ?? const {}),
        ),
      );
}

final _personaBillingProvider = FutureProvider.autoDispose<_PersonaBilling>((
  ref,
) async {
  final resp = await ref.watch(apiClientProvider).get('/persona/billing/me');
  return _PersonaBilling.fromJson(
    Map<String, dynamic>.from(resp.data as Map? ?? const {}),
  );
});

final _personaAppPattern = RegExp(r'(^|[-_\s])persona($|[-_\s])');

bool _isPersonaAuthorizedApp(AuthorizedApp app) =>
    _personaAppPattern.hasMatch(app.appSlug?.trim().toLowerCase() ?? '') ||
    _personaAppPattern.hasMatch(app.appName?.trim().toLowerCase() ?? '');

/// The account's Persona authorization, if it is currently granted. Persona
/// OAuth grants appear in Stargate's authorized apps under the Persona app, so
/// revoking that entry is what deauthorizes the AI.
final _personaAuthorizationProvider =
    FutureProvider.autoDispose<AuthorizedApp?>((ref) async {
      final stargate = ref.watch(solarNetworkClientProvider).stargate;
      const pageSize = 50;
      var offset = 0;
      while (true) {
        final page = await stargate.getAuthorizedApps(
          offset: offset,
          take: pageSize,
        );
        for (final raw in page.items) {
          final app = AuthorizedApp.fromJson(raw);
          if (_isPersonaAuthorizedApp(app)) return app;
        }
        offset += page.items.length;
        if (page.items.length < pageSize) return null;
        if (page.totalCount > 0 && offset >= page.totalCount) return null;
      }
    });

class AiConsoleSheet extends HookConsumerWidget {
  const AiConsoleSheet({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final authorization = ref.watch(_personaAuthorizationProvider);
    final billing = ref.watch(_personaBillingProvider);

    Future<void> authorize() async {
      await maybePromptAIAuthorization(
        prefs: ref.read(sharedPreferencesProvider),
        dio: ref.read(apiClientProvider),
        request: const AIAuthorizationRequest(),
        force: true,
      );
      ref.invalidate(_personaAuthorizationProvider);
      ref.invalidate(authorizedAppsProvider);
      ref.invalidate(_personaBillingProvider);
    }

    Future<void> deauthorize(AuthorizedApp app) async {
      final confirmed = await showConfirmAlert(
        'aiConsoleDeauthorizeHint'.tr(),
        'aiConsoleDeauthorize'.tr(),
        isDanger: true,
      );
      if (!confirmed || !context.mounted) return;
      try {
        final stargate = ref.read(solarNetworkClientProvider).stargate;
        await withSudoRetry(
          context,
          ref,
          () => stargate.deauthorizeApp(app.id),
        );
        await ref
            .read(sharedPreferencesProvider)
            .setBool(kAIAuthorizationPromptDismissedKey, true);
        ref.invalidate(_personaAuthorizationProvider);
        ref.invalidate(authorizedAppsProvider);
        ref.invalidate(_personaBillingProvider);
        if (context.mounted) {
          showSnackBar('aiConsoleDeauthorized'.tr());
        }
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    return SheetScaffold(
      titleText: 'thoughtsConsoleTitle'.tr(),
      heightFactor: 0.8,
      actions: [
        IconButton(
          tooltip: 'refresh'.tr(),
          onPressed: () {
            ref.invalidate(_personaAuthorizationProvider);
            ref.invalidate(_personaBillingProvider);
          },
          icon: const Icon(Symbols.refresh_rounded),
        ),
      ],
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.lg,
          SolSpace.md,
          SolSpace.lg,
          SolSpace.xxl,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _Card(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'aiConsoleAuthorization'.tr(),
                    style: Theme.of(context).textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const Gap(SolSpace.md),
                  authorization.when(
                    data: (app) => app != null
                        ? Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                'aiConsoleAuthorized'.tr(),
                                style: Theme.of(context).textTheme.bodyMedium,
                              ),
                              const Gap(SolSpace.md),
                              OutlinedButton.icon(
                                onPressed: () => deauthorize(app),
                                icon: const Icon(Symbols.logout, size: 18),
                                label: Text('aiConsoleDeauthorize'.tr()),
                                style: OutlinedButton.styleFrom(
                                  foregroundColor: Theme.of(
                                    context,
                                  ).colorScheme.error,
                                ),
                              ),
                            ],
                          )
                        : Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                'aiConsoleNotAuthorized'.tr(),
                                style: Theme.of(context).textTheme.bodyMedium,
                              ),
                              const Gap(SolSpace.md),
                              FilledButton.tonalIcon(
                                onPressed: authorize,
                                icon: const Icon(
                                  Symbols.auto_awesome_rounded,
                                  size: 18,
                                ),
                                label: Text('aiConsoleAuthorize'.tr()),
                              ),
                            ],
                          ),
                    loading: () => const Padding(
                      padding: EdgeInsets.symmetric(vertical: SolSpace.sm),
                      child: Center(
                        child: SizedBox(
                          width: 20,
                          height: 20,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      ),
                    ),
                    error: (_, _) => Row(
                      children: [
                        Expanded(child: Text('failedToLoad'.tr())),
                        TextButton(
                          onPressed: () =>
                              ref.invalidate(_personaAuthorizationProvider),
                          child: Text('retry'.tr()),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
            const Gap(SolSpace.lg),
            Text(
              'thoughtsConsoleBilling'.tr(),
              style: Theme.of(
                context,
              ).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700),
            ),
            const Gap(SolSpace.sm),
            billing.when(
              data: (value) => _BillingSection(billing: value),
              error: (error, _) => ResponseErrorWidget(
                error: error,
                onRetry: () => ref.invalidate(_personaBillingProvider),
              ),
              loading: () => const Padding(
                padding: EdgeInsets.symmetric(vertical: SolSpace.xl),
                child: ResponseLoadingWidget(),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _BillingSection extends HookConsumerWidget {
  const _BillingSection({required this.billing});

  final _PersonaBilling billing;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final quotaController = useTextEditingController();
    final initialized = useState(false);
    final quotaText = useValueListenable(quotaController).text.trim();

    if (!initialized.value) {
      quotaController.text = billing.spendingQuota ?? '0';
      initialized.value = true;
    }
    final saved = (billing.spendingQuota ?? '0').trim();

    Future<void> saveQuota() async {
      try {
        await ref
            .read(apiClientProvider)
            .put(
              '/persona/billing/me/spending-quota',
              data: {'spending_quota': quotaText},
            );
        ref.invalidate(_personaBillingProvider);
        if (context.mounted) showSnackBar('settingsSaved'.tr());
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    Future<void> settle() async {
      try {
        await ref.read(apiClientProvider).post('/persona/billing/me/settle');
        ref.invalidate(_personaBillingProvider);
        if (context.mounted) {
          showSnackBar('thoughtsConsoleUsageSettled'.tr());
        }
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _StandingCard(blacklisted: billing.blacklisted, onSettle: settle),
        const Gap(SolSpace.md),
        _Card(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'thoughtsConsoleSpendingQuota'.tr(),
                style: Theme.of(context).textTheme.titleSmall,
              ),
              const Gap(SolSpace.xs),
              Text(
                'thoughtsConsoleSpendingQuotaHint'.tr(),
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const Gap(SolSpace.md),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: quotaController,
                      keyboardType: const TextInputType.numberWithOptions(
                        decimal: true,
                      ),
                      textInputAction: TextInputAction.done,
                      onSubmitted: (_) {
                        if (quotaText.isNotEmpty && quotaText != saved) {
                          saveQuota();
                        }
                      },
                      decoration: const InputDecoration(hintText: '0'),
                    ),
                  ),
                  const Gap(SolSpace.sm),
                  FilledButton(
                    onPressed: quotaText.isEmpty || quotaText == saved
                        ? null
                        : saveQuota,
                    child: Text('save'.tr()),
                  ),
                ],
              ),
            ],
          ),
        ),
        const Gap(SolSpace.md),
        _MeteredUsageCard(usage: billing.usage),
      ],
    );
  }
}

class _StandingCard extends StatelessWidget {
  const _StandingCard({required this.blacklisted, required this.onSettle});

  final bool blacklisted;
  final VoidCallback onSettle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = blacklisted ? scheme.error : scheme.primary;
    return _Card(
      color: blacklisted ? scheme.errorContainer.withValues(alpha: 0.4) : null,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: 38,
                height: 38,
                decoration: BoxDecoration(
                  color: blacklisted
                      ? scheme.errorContainer
                      : scheme.primaryContainer.withValues(alpha: 0.7),
                  borderRadius: BorderRadius.circular(SolRadius.sm),
                ),
                child: Icon(
                  blacklisted
                      ? Symbols.block_rounded
                      : Symbols.check_circle_rounded,
                  color: accent,
                  size: 20,
                ),
              ),
              const Gap(SolSpace.md),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      blacklisted
                          ? 'thoughtsConsoleBillingSuspended'.tr()
                          : 'thoughtsConsoleBillingActive'.tr(),
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                        color: blacklisted ? scheme.error : null,
                      ),
                    ),
                    const Gap(SolSpace.xxs),
                    Text(
                      blacklisted
                          ? 'thoughtsConsoleBillingSuspendedHint'.tr()
                          : 'thoughtsConsoleBillingActiveHint'.tr(),
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          if (blacklisted) ...[
            const Gap(SolSpace.md),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: onSettle,
                icon: const Icon(Symbols.paid_rounded, size: 18),
                label: Text('thoughtsConsoleSettleUsage'.tr()),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _MeteredUsageCard extends StatelessWidget {
  const _MeteredUsageCard({required this.usage});

  final _PersonaBillingUsage usage;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final empty = usage.hourly.isEmpty && usage.daily.isEmpty;
    return _Card(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'thoughtsConsoleMeteredUsage'.tr(),
            style: theme.textTheme.titleSmall?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          const Gap(SolSpace.md),
          if (empty)
            Text(
              'thoughtsConsoleNothingMetered'.tr(),
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            )
          else ...[
            _UsageInterval(
              label: 'thoughtsConsoleThisHour'.tr(),
              usage: usage.hourly,
            ),
            const Gap(SolSpace.lg),
            _UsageInterval(
              label: 'thoughtsConsoleToday'.tr(),
              usage: usage.daily,
            ),
          ],
        ],
      ),
    );
  }
}

class _UsageInterval extends StatelessWidget {
  const _UsageInterval({required this.label, required this.usage});

  final String label;
  final Map<String, _PersonaRunUsage> usage;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: theme.textTheme.labelSmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
            fontWeight: FontWeight.w700,
          ),
        ),
        const Gap(SolSpace.sm),
        if (usage.isEmpty)
          Text(
            'thoughtsConsoleNothingMetered'.tr(),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          )
        else
          for (final entry in usage.entries)
            _UsageRow(label: entry.key, usage: entry.value),
      ],
    );
  }
}

class _UsageRow extends StatelessWidget {
  const _UsageRow({required this.label, required this.usage});

  final String label;
  final _PersonaRunUsage usage;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final max = usage.max == null ? null : double.tryParse(usage.max!.trim());
    final used = double.tryParse(usage.used.trim()) ?? 0;
    final ratio = max != null && max > 0 ? (used / max).clamp(0.0, 1.0) : null;
    final nearLimit = ratio != null && ratio >= 0.9;
    return Padding(
      padding: const EdgeInsets.only(bottom: SolSpace.sm),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.baseline,
            textBaseline: TextBaseline.alphabetic,
            children: [
              Expanded(child: Text(label, style: theme.textTheme.bodySmall)),
              Text(
                max == null
                    ? '${_formatAmount(usage.used)} '
                          '${'thoughtsConsoleUsedSuffix'.tr()}'
                    : '${_formatAmount(usage.used)} / '
                          '${_formatAmount(usage.max!)}',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: nearLimit ? scheme.error : scheme.onSurface,
                  fontWeight: FontWeight.w600,
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
              ),
            ],
          ),
          if (ratio != null) ...[
            const Gap(SolSpace.xs + 2),
            LinearProgressIndicator(
              value: ratio,
              minHeight: 6,
              borderRadius: SolRadius.pillRadius,
              backgroundColor: scheme.surfaceContainerHighest,
              color: nearLimit ? scheme.error : scheme.primary,
            ),
          ],
        ],
      ),
    );
  }
}

class _Card extends StatelessWidget {
  const _Card({required this.child, this.color});

  final Widget child;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      color: color ?? scheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      clipBehavior: Clip.antiAlias,
      child: Padding(padding: const EdgeInsets.all(SolSpace.lg), child: child),
    );
  }
}

String _formatAmount(String raw) {
  final value = double.tryParse(raw.trim()) ?? 0;
  if (value == 0) return '0';
  if (value.abs() < 0.01) return '<0.01';
  return value.toStringAsFixed(2);
}
