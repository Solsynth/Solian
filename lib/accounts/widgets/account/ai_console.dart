import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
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

@immutable
class _WebSearchEngine {
  const _WebSearchEngine({required this.id, required this.free, this.price});

  final String id;
  final bool free;
  final String? price;

  factory _WebSearchEngine.fromJson(Map<String, dynamic> json) =>
      _WebSearchEngine(
        id: (json['id'] ?? '').toString(),
        free: json['free'] == true,
        price: json['price']?.toString(),
      );
}

@immutable
class _WebSearchEngines {
  const _WebSearchEngines({required this.currency, required this.engines});

  final String currency;
  final List<_WebSearchEngine> engines;

  factory _WebSearchEngines.fromJson(Map<String, dynamic> json) =>
      _WebSearchEngines(
        currency: (json['currency'] ?? '').toString(),
        engines: (json['engines'] as List? ?? const [])
            .map(
              (raw) => _WebSearchEngine.fromJson(
                Map<String, dynamic>.from(raw as Map? ?? const {}),
              ),
            )
            .toList(),
      );
}

final _webSearchEnginesProvider = FutureProvider.autoDispose<_WebSearchEngines>(
  (ref) async {
    final resp = await ref
        .watch(apiClientProvider)
        .get('/persona/web/search/engines');
    return _WebSearchEngines.fromJson(
      Map<String, dynamic>.from(resp.data as Map? ?? const {}),
    );
  },
);

/// The account's preferred web search engine. An empty string means the
/// server's own order decides.
final _webSearchPreferenceProvider = FutureProvider.autoDispose<String>((
  ref,
) async {
  final resp = await ref
      .watch(apiClientProvider)
      .get('/persona/web/search/preference');
  return ((resp.data as Map? ?? const {})['engine'] ?? '').toString();
});

@immutable
class _ByokPreset {
  const _ByokPreset({
    required this.id,
    required this.label,
    required this.models,
  });

  final String id;
  final String label;
  final List<String> models;

  factory _ByokPreset.fromJson(Map<String, dynamic> json) => _ByokPreset(
    id: (json['id'] ?? '').toString(),
    label: (json['label'] ?? '').toString(),
    models: (json['models'] as List? ?? const [])
        .map((raw) => raw.toString())
        .toList(),
  );
}

@immutable
class _ByokKey {
  const _ByokKey({
    required this.provider,
    required this.name,
    required this.apiKeyPrefix,
  });

  final String provider;
  final String name;
  final String apiKeyPrefix;

  factory _ByokKey.fromJson(Map<String, dynamic> json) => _ByokKey(
    provider: (json['provider'] ?? '').toString(),
    name: (json['name'] ?? '').toString(),
    apiKeyPrefix: (json['api_key_prefix'] ?? '').toString(),
  );
}

@immutable
class _ByokState {
  const _ByokState({required this.presets, required this.keys});

  final List<_ByokPreset> presets;
  final List<_ByokKey> keys;

  _ByokKey? keyFor(String provider) {
    for (final key in keys) {
      if (key.provider == provider) return key;
    }
    return null;
  }
}

final _byokStateProvider = FutureProvider.autoDispose<_ByokState>((ref) async {
  final client = ref.watch(apiClientProvider);
  final presetsResp = await client.get('/persona/byok/presets');
  final keysResp = await client.get('/persona/byok');
  return _ByokState(
    presets: (presetsResp.data as List? ?? const [])
        .map(
          (raw) => _ByokPreset.fromJson(
            Map<String, dynamic>.from(raw as Map? ?? const {}),
          ),
        )
        .toList(),
    keys: (keysResp.data as List? ?? const [])
        .map(
          (raw) => _ByokKey.fromJson(
            Map<String, dynamic>.from(raw as Map? ?? const {}),
          ),
        )
        .toList(),
  );
});

@immutable
class _OpenAiCredential {
  const _OpenAiCredential({
    required this.id,
    required this.name,
    required this.tokenPrefix,
    required this.usageUsed,
    required this.usageLimit,
    required this.usageCurrency,
    required this.enabled,
    required this.revoked,
  });

  final String id;
  final String name;
  final String tokenPrefix;
  final String usageUsed;
  final String usageLimit;
  final String usageCurrency;
  final bool enabled;
  final DateTime? revoked;

  bool get active => enabled && revoked == null;

  factory _OpenAiCredential.fromJson(Map<String, dynamic> json) =>
      _OpenAiCredential(
        id: (json['id'] ?? '').toString(),
        name: (json['name'] ?? '').toString(),
        tokenPrefix: (json['token_prefix'] ?? '').toString(),
        usageUsed: (json['usage_used'] ?? '0').toString(),
        usageLimit: (json['usage_limit'] ?? '0').toString(),
        usageCurrency: (json['usage_currency'] ?? '').toString(),
        enabled: json['enabled'] == true,
        revoked: json['revoked_at'] != null
            ? DateTime.tryParse(json['revoked_at'].toString())
            : null,
      );
}

final _openAiCredentialsProvider =
    FutureProvider.autoDispose<List<_OpenAiCredential>>((ref) async {
      final resp = await ref
          .watch(apiClientProvider)
          .get('/persona/openai/credentials');
      return ((resp.data as Map? ?? const {})['data'] as List? ?? const [])
          .map(
            (raw) => _OpenAiCredential.fromJson(
              Map<String, dynamic>.from(raw as Map? ?? const {}),
            ),
          )
          .toList();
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
            const Gap(SolSpace.lg),
            const _SearchEngineSection(),
            const Gap(SolSpace.lg),
            const _ByokSection(),
            const Gap(SolSpace.lg),
            const _CredentialsSection(),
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

class _SearchEngineSection extends HookConsumerWidget {
  const _SearchEngineSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final engines = ref.watch(_webSearchEnginesProvider);
    final preference = ref.watch(_webSearchPreferenceProvider);

    Future<void> choose(String engine) async {
      try {
        await ref
            .read(apiClientProvider)
            .put('/persona/web/search/preference', data: {'engine': engine});
        ref.invalidate(_webSearchPreferenceProvider);
        if (context.mounted) {
          showSnackBar(
            engine.isEmpty
                ? 'thoughtsConsoleSearchesAny'.tr()
                : 'thoughtsConsoleSearchesUse'.tr(
                    namedArgs: {'engine': engine},
                  ),
          );
        }
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    // A server without web search reports SERVICE_UNAVAILABLE; hiding the
    // section is the graceful degradation for it.
    return engines.when(
      data: (value) {
        if (value.engines.isEmpty) return const SizedBox.shrink();
        return _Card(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'thoughtsConsoleSearchProvider'.tr(),
                style: theme.textTheme.titleSmall?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
              ),
              const Gap(SolSpace.xs),
              Text(
                'thoughtsConsoleWhereSearchesRun'.tr(),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const Gap(SolSpace.sm),
              preference.maybeWhen(
                data: (saved) => Column(
                  children: [
                    _EngineOption(
                      groupValue: saved,
                      value: '',
                      title: 'thoughtsConsoleServerDefault'.tr(),
                      subtitle: 'thoughtsConsoleWhicheverEngine'.tr(),
                      onSelect: choose,
                    ),
                    for (final engine in value.engines)
                      _EngineOption(
                        groupValue: saved,
                        value: engine.id,
                        title: engine.id,
                        subtitle:
                            engine.free ||
                                (engine.price?.trim().isEmpty ?? true)
                            ? 'thoughtsConsoleEngineFree'.tr()
                            : '${_formatAmount(engine.price!)} '
                                  '${value.currency} '
                                  '${'thoughtsConsolePerSearch'.tr()}',
                        onSelect: choose,
                      ),
                  ],
                ),
                orElse: () => const Padding(
                  padding: EdgeInsets.symmetric(vertical: SolSpace.sm),
                  child: Center(
                    child: SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                  ),
                ),
              ),
            ],
          ),
        );
      },
      loading: () => const SizedBox.shrink(),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}

class _EngineOption extends StatelessWidget {
  const _EngineOption({
    required this.groupValue,
    required this.value,
    required this.title,
    required this.subtitle,
    required this.onSelect,
  });

  final String groupValue;
  final String value;
  final String title;
  final String subtitle;
  final ValueChanged<String> onSelect;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return RadioListTile<String>(
      value: value,
      groupValue: groupValue,
      onChanged: (selected) {
        if (selected != null) onSelect(selected);
      },
      title: Text(title, style: theme.textTheme.bodyMedium),
      subtitle: Text(
        subtitle,
        style: theme.textTheme.bodySmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
        ),
      ),
      dense: true,
      contentPadding: EdgeInsets.zero,
    );
  }
}

class _ByokSection extends HookConsumerWidget {
  const _ByokSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final byok = ref.watch(_byokStateProvider);

    Future<void> saveKey(_ByokPreset preset, String name, String apiKey) async {
      try {
        await ref
            .read(apiClientProvider)
            .put(
              '/persona/byok/${preset.id}',
              data: {'name': name, 'api_key': apiKey},
            );
        ref.invalidate(_byokStateProvider);
        if (context.mounted) showSnackBar('thoughtsConsoleByokSaved'.tr());
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    Future<void> removeKey(_ByokKey key) async {
      final confirmed = await showConfirmAlert(
        'thoughtsConsoleByokRemoveHint'.tr(),
        'thoughtsConsoleByokRemove'.tr(),
        isDanger: true,
      );
      if (!confirmed || !context.mounted) return;
      try {
        await ref
            .read(apiClientProvider)
            .delete('/persona/byok/${key.provider}');
        ref.invalidate(_byokStateProvider);
        if (context.mounted) showSnackBar('thoughtsConsoleByokRemoved'.tr());
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    Future<void> editKey(_ByokPreset preset, _ByokKey? existing) async {
      final result = await showDialog<({String name, String apiKey})>(
        context: context,
        builder: (_) => _ByokKeyDialog(preset: preset, existing: existing),
      );
      if (result == null || result.apiKey.isEmpty) return;
      await saveKey(preset, result.name, result.apiKey);
    }

    return byok.when(
      data: (state) {
        if (state.presets.isEmpty) return const SizedBox.shrink();
        return _Card(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'thoughtsConsoleByok'.tr(),
                style: theme.textTheme.titleSmall?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
              ),
              const Gap(SolSpace.xs),
              Text(
                'thoughtsConsoleByokHint'.tr(),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const Gap(SolSpace.sm),
              for (final preset in state.presets)
                _ByokPresetRow(
                  preset: preset,
                  credential: state.keyFor(preset.id),
                  onEdit: () => editKey(preset, state.keyFor(preset.id)),
                  onRemove: () {
                    final key = state.keyFor(preset.id);
                    if (key != null) removeKey(key);
                  },
                ),
            ],
          ),
        );
      },
      loading: () => const SizedBox.shrink(),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}

class _ByokPresetRow extends StatelessWidget {
  const _ByokPresetRow({
    required this.preset,
    required this.credential,
    required this.onEdit,
    required this.onRemove,
  });

  final _ByokPreset preset;
  final _ByokKey? credential;
  final VoidCallback onEdit;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return InkWell(
      onTap: onEdit,
      borderRadius: BorderRadius.circular(SolRadius.md),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: SolSpace.sm),
        child: Row(
          children: [
            Container(
              width: 38,
              height: 38,
              decoration: BoxDecoration(
                color: scheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(SolRadius.sm),
              ),
              child: Icon(
                credential == null
                    ? Symbols.key_vertical_rounded
                    : Symbols.verified_user_rounded,
                size: 20,
                color: credential == null
                    ? scheme.onSurfaceVariant
                    : scheme.primary,
              ),
            ),
            const Gap(SolSpace.md),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    preset.label,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const Gap(SolSpace.xxs),
                  Text(
                    credential == null
                        ? 'thoughtsConsoleByokModels'.plural(
                            preset.models.length,
                          )
                        : credential!.name,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            if (credential != null)
              IconButton(
                tooltip: 'remove'.tr(),
                onPressed: onRemove,
                icon: const Icon(Symbols.delete_outline, size: 20),
              ),
          ],
        ),
      ),
    );
  }
}

class _ByokKeyDialog extends HookConsumerWidget {
  const _ByokKeyDialog({required this.preset, this.existing});

  final _ByokPreset preset;
  final _ByokKey? existing;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final nameController = useTextEditingController(text: existing?.name);
    final keyController = useTextEditingController();
    return AlertDialog(
      title: Text(
        (existing == null
                ? 'thoughtsConsoleByokAdd'
                : 'thoughtsConsoleByokReplace')
            .tr(),
      ),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            preset.label,
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const Gap(SolSpace.md),
          TextField(
            controller: nameController,
            decoration: InputDecoration(
              labelText: 'thoughtsConsoleByokKeyName'.tr(),
            ),
          ),
          const Gap(SolSpace.md),
          TextField(
            controller: keyController,
            autofocus: existing == null,
            obscureText: true,
            onSubmitted: (_) {
              final apiKey = keyController.text.trim();
              if (apiKey.isEmpty) return;
              Navigator.of(
                context,
              ).pop((name: nameController.text.trim(), apiKey: apiKey));
            },
            decoration: InputDecoration(
              labelText: 'thoughtsConsoleByokApiKey'.tr(),
              hintText: existing?.apiKeyPrefix,
            ),
          ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text('cancel'.tr()),
        ),
        FilledButton(
          onPressed: () {
            final apiKey = keyController.text.trim();
            if (apiKey.isEmpty) return;
            Navigator.of(
              context,
            ).pop((name: nameController.text.trim(), apiKey: apiKey));
          },
          child: Text('save'.tr()),
        ),
      ],
    );
  }
}

class _CredentialsSection extends HookConsumerWidget {
  const _CredentialsSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final credentials = ref.watch(_openAiCredentialsProvider);

    Future<void> create() async {
      final result = await showDialog<({String name, String usageLimit})>(
        context: context,
        builder: (_) => const _CredentialDialog(),
      );
      if (result == null || !context.mounted) return;
      try {
        final resp = await ref
            .read(apiClientProvider)
            .post(
              '/persona/openai/credentials',
              data: {
                'name': result.name,
                if (result.usageLimit.isNotEmpty)
                  'usage_limit': result.usageLimit,
              },
            );
        final token = ((resp.data as Map? ?? const {})['token'] ?? '')
            .toString();
        ref.invalidate(_openAiCredentialsProvider);
        if (context.mounted && token.isNotEmpty) {
          await showCreatedCredentialToken(context, token);
        }
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    Future<void> revoke(_OpenAiCredential credential) async {
      final confirmed = await showConfirmAlert(
        'thoughtsConsoleRevokeHint'.tr(),
        'thoughtsConsoleRevoke'.tr(),
        isDanger: true,
      );
      if (!confirmed || !context.mounted) return;
      try {
        await ref
            .read(apiClientProvider)
            .delete('/persona/openai/credentials/${credential.id}');
        ref.invalidate(_openAiCredentialsProvider);
        if (context.mounted) {
          showSnackBar('thoughtsConsoleCredentialRevoked'.tr());
        }
      } catch (error) {
        if (context.mounted) showErrorAlert(error);
      }
    }

    return _Card(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  'thoughtsConsoleCredentials'.tr(),
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              TextButton.icon(
                onPressed: create,
                icon: const Icon(Symbols.add_rounded, size: 18),
                label: Text('thoughtsConsoleCreateCredential'.tr()),
              ),
            ],
          ),
          Text(
            'thoughtsConsoleCredentialsHint'.tr(),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const Gap(SolSpace.md),
          credentials.when(
            data: (items) => items.isEmpty
                ? Text(
                    'thoughtsConsoleNoCredentials'.tr(),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  )
                : Column(
                    children: [
                      for (final credential in items)
                        _CredentialRow(
                          credential: credential,
                          onRevoke: () => revoke(credential),
                        ),
                    ],
                  ),
            loading: () => const Padding(
              padding: EdgeInsets.symmetric(vertical: SolSpace.sm),
              child: Center(
                child: SizedBox(
                  width: 18,
                  height: 18,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
              ),
            ),
            error: (_, _) => Row(
              children: [
                Expanded(child: Text('failedToLoad'.tr())),
                TextButton(
                  onPressed: () => ref.invalidate(_openAiCredentialsProvider),
                  child: Text('retry'.tr()),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _CredentialRow extends StatelessWidget {
  const _CredentialRow({required this.credential, required this.onRevoke});

  final _OpenAiCredential credential;
  final VoidCallback onRevoke;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.only(bottom: SolSpace.sm),
      child: Row(
        children: [
          Container(
            width: 38,
            height: 38,
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(SolRadius.sm),
            ),
            child: Icon(
              Symbols.token_rounded,
              size: 20,
              color: credential.active
                  ? scheme.primary
                  : scheme.onSurfaceVariant,
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  credential.name,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const Gap(SolSpace.xxs),
                Text(
                  credential.active
                      ? '${_formatAmount(credential.usageUsed)} / '
                            '${_formatAmount(credential.usageLimit)} '
                            '${credential.usageCurrency}'
                      : 'thoughtsConsoleCredentialRevoked'.tr(),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
          ),
          if (credential.active)
            IconButton(
              tooltip: 'thoughtsConsoleRevoke'.tr(),
              onPressed: onRevoke,
              icon: const Icon(Symbols.delete_outline, size: 20),
            ),
        ],
      ),
    );
  }
}

class _CredentialDialog extends HookConsumerWidget {
  const _CredentialDialog();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final nameController = useTextEditingController();
    final limitController = useTextEditingController(text: '0');
    return AlertDialog(
      title: Text('thoughtsConsoleCreateCredential'.tr()),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          TextField(
            controller: nameController,
            autofocus: true,
            decoration: InputDecoration(
              labelText: 'thoughtsConsoleCredentialName'.tr(),
            ),
          ),
          const Gap(SolSpace.md),
          TextField(
            controller: limitController,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: 'thoughtsConsoleUsageLimit'.tr(),
            ),
          ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text('cancel'.tr()),
        ),
        FilledButton(
          onPressed: () {
            final name = nameController.text.trim();
            if (name.isEmpty) return;
            Navigator.of(
              context,
            ).pop((name: name, usageLimit: limitController.text.trim()));
          },
          child: Text('confirm'.tr()),
        ),
      ],
    );
  }
}

Future<void> showCreatedCredentialToken(BuildContext context, String token) {
  return showDialog(
    context: context,
    builder: (context) => AlertDialog(
      title: Text('thoughtsConsoleCredentialCreated'.tr()),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'thoughtsConsoleCopyTokenHint'.tr(),
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const Gap(SolSpace.md),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(SolSpace.md),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.surfaceContainerLowest,
              borderRadius: BorderRadius.circular(SolRadius.md),
            ),
            child: SelectableText(
              token,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        ],
      ),
      actions: [
        TextButton.icon(
          onPressed: () async {
            await Clipboard.setData(ClipboardData(text: token));
            if (context.mounted) showSnackBar('copied'.tr());
          },
          icon: const Icon(Symbols.content_copy, size: 18),
          label: Text('copy'.tr()),
        ),
        FilledButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text('confirm'.tr()),
        ),
      ],
    ),
  );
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
      shape: RoundedRectangleBorder(
        borderRadius: SolRadius.cardRadius,
        // A hairline keeps the card legible on sheets, which sit one tier up.
        side: BorderSide(color: scheme.outlineVariant.withValues(alpha: 0.4)),
      ),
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
