import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/models/authorized_app.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/services/time.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/extended_refresh_indicator.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

class AuthorizedAppsNotifier
    extends AsyncNotifier<PaginationState<AuthorizedApp>>
    with AsyncPaginationController<AuthorizedApp> {
  static const int pageSize = 20;

  @override
  FutureOr<PaginationState<AuthorizedApp>> build() async {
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
  Future<List<AuthorizedApp>> fetch() async {
    final stargateApi = ref.read(solarNetworkClientProvider).stargate;
    final result = await stargateApi.getAuthorizedApps(
      offset: fetchedCount,
      take: pageSize,
    );
    totalCount = result.totalCount;
    return result.items.map(AuthorizedApp.fromJson).toList();
  }
}

final authorizedAppsProvider = AsyncNotifierProvider.autoDispose(
  AuthorizedAppsNotifier.new,
);

class _AuthorizedAppCard extends StatelessWidget {
  final AuthorizedApp app;
  final Function(String) deauthorize;
  final VoidCallback? onEditScopes;

  const _AuthorizedAppCard({
    required this.app,
    required this.deauthorize,
    this.onEditScopes,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final lastUsedAt = app.lastUsedAt;
    final typeIcon = _typeIcon(app.type);
    final hasBackground = app.background != null;

    return Material(
      color: colorScheme.surfaceContainerLow,
      borderRadius: SolRadius.cardRadius,
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (hasBackground)
            SizedBox(
              height: 92,
              child: Stack(
                fit: StackFit.expand,
                children: [
                  CloudImageWidget(
                    file: app.background,
                    aspectRatio: 16 / 9,
                    fit: BoxFit.cover,
                    noBlurhash: true,
                  ),
                  DecoratedBox(
                    decoration: BoxDecoration(
                      gradient: LinearGradient(
                        begin: Alignment.topCenter,
                        end: Alignment.bottomCenter,
                        colors: [
                          colorScheme.surfaceContainerLow.withValues(alpha: 0),
                          colorScheme.surfaceContainerLow.withValues(
                            alpha: 0.9,
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          Padding(
            padding: const EdgeInsets.all(SolSpace.lg),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    app.picture != null
                        ? ProfilePictureWidget(
                            file: app.picture,
                            radius: 24,
                            borderRadius: SolRadius.md,
                            fallbackIcon: typeIcon,
                          )
                        : Container(
                            width: 48,
                            height: 48,
                            decoration: BoxDecoration(
                              color: colorScheme.primaryContainer,
                              borderRadius: BorderRadius.circular(SolRadius.md),
                            ),
                            child: Icon(
                              typeIcon,
                              size: 22,
                              color: colorScheme.onPrimaryContainer,
                            ),
                          ),
                    const Gap(SolSpace.md),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            app.appName ?? app.appSlug ?? 'unknownApp'.tr(),
                            style: theme.textTheme.titleMedium?.copyWith(
                              fontWeight: FontWeight.w700,
                              letterSpacing: -0.2,
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          if ((app.appDescription ?? '').isNotEmpty) ...[
                            const Gap(2),
                            Text(
                              app.appDescription!,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                                height: 1.35,
                              ),
                            ),
                          ],
                          const Gap(4),
                          Row(
                            children: [
                              Icon(
                                Symbols.schedule,
                                size: 13,
                                color: colorScheme.outline,
                              ),
                              const Gap(4),
                              Expanded(
                                child: Text(
                                  lastUsedAt != null
                                      ? 'lastActiveAt'.tr(
                                          args: [_formatDate(lastUsedAt)],
                                        )
                                      : 'neverUsed'.tr(),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: theme.textTheme.bodySmall?.copyWith(
                                    color: colorScheme.onSurfaceVariant,
                                    fontFeatures: const [
                                      FontFeature.tabularFigures(),
                                    ],
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                if (app.scopes.isNotEmpty) ...[
                  const Gap(SolSpace.md),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      for (final scope in app.scopes)
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 4,
                          ),
                          decoration: BoxDecoration(
                            color: colorScheme.surfaceContainerHigh,
                            borderRadius: SolRadius.pillRadius,
                          ),
                          child: Text(
                            scope,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                    ],
                  ),
                ],
                const Gap(SolSpace.md),
                Row(
                  children: [
                    if (onEditScopes != null)
                      Expanded(
                        child: FilledButton.tonalIcon(
                          onPressed: onEditScopes,
                          icon: const Icon(Symbols.tune, size: 17),
                          label: Text('authorizedAppEditScopes'.tr()),
                          style: FilledButton.styleFrom(
                            backgroundColor: colorScheme.surfaceContainerHigh,
                            foregroundColor: colorScheme.onSurface,
                            visualDensity: VisualDensity.compact,
                          ),
                        ),
                      ),
                    if (onEditScopes != null) const Gap(SolSpace.sm),
                    Expanded(
                      child: FilledButton.tonalIcon(
                        onPressed: () => deauthorize(app.id),
                        icon: const Icon(Symbols.logout, size: 17),
                        label: Text('deauthorize'.tr()),
                        style: FilledButton.styleFrom(
                          backgroundColor: colorScheme.errorContainer,
                          foregroundColor: colorScheme.onErrorContainer,
                          visualDensity: VisualDensity.compact,
                        ),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  IconData _typeIcon(int type) {
    switch (type) {
      case 0:
        return Symbols.verified_user;
      default:
        return Symbols.extension;
    }
  }

  String _formatDate(String isoDate) {
    try {
      final dt = DateTime.parse(isoDate);
      return dt.toLocal().formatSystem();
    } catch (_) {
      return isoDate;
    }
  }
}

class AccountAuthorizedAppsSheet extends HookConsumerWidget {
  const AccountAuthorizedAppsSheet({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final apps = ref.watch(authorizedAppsProvider);
    final colorScheme = Theme.of(context).colorScheme;
    final textTheme = Theme.of(context).textTheme;

    void deauthorizeApp(String id) async {
      final confirm = await showConfirmAlert(
        'authorizedAppDeauthorizeHint'.tr(),
        'deauthorize'.tr(),
        isDanger: true,
      );
      if (!confirm || !context.mounted) return;
      try {
        final stargateApi = ref.read(solarNetworkClientProvider).stargate;
        await withSudoRetry(context, ref, () => stargateApi.deauthorizeApp(id));
        ref.invalidate(authorizedAppsProvider);
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> editScopes(AuthorizedApp app) async {
      final result = await showModalBottomSheet<List<String>>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (_) => _ScopesEditor(initialScopes: app.scopes),
      );
      if (result == null || !context.mounted) return;
      showLoadingModal(context);
      try {
        await withSudoRetry(
          context,
          ref,
          () => ref
              .read(solarNetworkClientProvider)
              .stargate
              .authorizeAppScopes(app.id, result),
          onBeforePrompt: () => hideLoadingModal(context),
        );
        showSnackBar('scopesUpdated'.tr());
        ref.invalidate(authorizedAppsProvider);
      } catch (err) {
        showErrorAlert(err);
      }
      if (context.mounted) hideLoadingModal(context);
    }

    return SheetScaffold(
      titleText: 'authorizedApps'.tr(),
      child: apps.when(
        data: (data) {
          if (data.items.isEmpty && !data.isLoading) {
            return ExtendedRefreshIndicator(
              onRefresh: () =>
                  Future.sync(() => ref.invalidate(authorizedAppsProvider)),
              child: EmptyState(
                icon: Symbols.apps,
                title: 'dataEmpty'.tr(),
                description: 'authorizedAppsDescription'.tr(),
                compact: true,
              ),
            );
          }
          final isLoadingMore = data.isLoading && data.items.isNotEmpty;
          final count = data.totalCount ?? data.items.length;

          return ExtendedRefreshIndicator(
            onRefresh: () =>
                Future.sync(() => ref.invalidate(authorizedAppsProvider)),
            child: ListView(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.lg,
                SolSpace.xs,
                SolSpace.lg,
                SolSpace.xxl,
              ),
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(4, 0, 4, SolSpace.md),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          'authorizedAppsDescription'.tr(),
                          style: textTheme.bodySmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                      const Gap(SolSpace.sm),
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 10,
                          vertical: 3,
                        ),
                        decoration: BoxDecoration(
                          color: colorScheme.surfaceContainerHigh,
                          borderRadius: SolRadius.pillRadius,
                        ),
                        child: Text(
                          'authorizedAppsCount'.plural(count),
                          style: textTheme.labelSmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                            fontWeight: FontWeight.w600,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
                for (var i = 0; i < data.items.length; i++) ...[
                  _AuthorizedAppCard(
                    app: data.items[i],
                    deauthorize: deauthorizeApp,
                    onEditScopes: () => editScopes(data.items[i]),
                  ),
                  if (i != data.items.length - 1) const Gap(SolSpace.md),
                ],
                if (data.hasMore)
                  Padding(
                    padding: const EdgeInsets.only(top: SolSpace.lg),
                    child: Center(
                      child: isLoadingMore
                          ? const SizedBox(
                              width: 20,
                              height: 20,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : FilledButton.tonal(
                              onPressed: () => ref
                                  .read(authorizedAppsProvider.notifier)
                                  .fetchFurther(),
                              child: Text('loadMore'.tr()),
                            ),
                    ),
                  ),
              ],
            ),
          );
        },
        error: (err, _) => ResponseErrorWidget(
          error: err,
          onRetry: () => ref.invalidate(authorizedAppsProvider),
        ),
        loading: () => const ResponseLoadingWidget(),
      ),
    );
  }
}

const _knownScopes = [
  'openid',
  'profile',
  'email',
  'address',
  'phone',
  'offline_access',
];

class _ScopesEditor extends StatefulWidget {
  final List<String> initialScopes;
  const _ScopesEditor({required this.initialScopes});

  @override
  State<_ScopesEditor> createState() => _ScopesEditorState();
}

class _ScopesEditorState extends State<_ScopesEditor> {
  late Set<String> _selectedScopes;
  final _customController = TextEditingController();

  @override
  void initState() {
    super.initState();
    _selectedScopes = widget.initialScopes.toSet();
  }

  @override
  void dispose() {
    _customController.dispose();
    super.dispose();
  }

  void _addCustom() {
    final text = _customController.text.trim();
    if (text.isNotEmpty) {
      setState(() => _selectedScopes.add(text));
      _customController.clear();
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final customScopes = _selectedScopes.difference(_knownScopes.toSet());

    return SheetScaffold(
      titleText: 'authorizedAppScopes'.tr(),
      heightFactor: 0.65,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.lg,
          SolSpace.sm,
          SolSpace.lg,
          SolSpace.xxl,
        ),
        children: [
          Container(
            padding: const EdgeInsets.all(SolSpace.lg),
            decoration: BoxDecoration(
              color: colorScheme.surfaceContainerLow,
              borderRadius: SolRadius.cardRadius,
            ),
            child: Wrap(
              spacing: SolSpace.sm,
              runSpacing: SolSpace.sm,
              children: [
                for (final scope in _knownScopes)
                  FilterChip(
                    side: BorderSide.none,
                    backgroundColor: colorScheme.surfaceContainerHigh,
                    selectedColor: colorScheme.primaryContainer,
                    checkmarkColor: colorScheme.onPrimaryContainer,
                    shape: const RoundedRectangleBorder(
                      borderRadius: SolRadius.pillRadius,
                    ),
                    labelStyle: theme.textTheme.labelMedium?.copyWith(
                      color: _selectedScopes.contains(scope)
                          ? colorScheme.onPrimaryContainer
                          : colorScheme.onSurfaceVariant,
                      fontWeight: _selectedScopes.contains(scope)
                          ? FontWeight.w700
                          : FontWeight.w500,
                    ),
                    label: Text(scope),
                    selected: _selectedScopes.contains(scope),
                    onSelected: (selected) {
                      setState(() {
                        if (selected) {
                          _selectedScopes.add(scope);
                        } else {
                          _selectedScopes.remove(scope);
                        }
                      });
                    },
                  ),
                for (final scope in customScopes)
                  InputChip(
                    side: BorderSide.none,
                    backgroundColor: colorScheme.secondaryContainer,
                    deleteIconColor: colorScheme.onSecondaryContainer,
                    shape: const RoundedRectangleBorder(
                      borderRadius: SolRadius.pillRadius,
                    ),
                    labelStyle: theme.textTheme.labelMedium?.copyWith(
                      color: colorScheme.onSecondaryContainer,
                      fontWeight: FontWeight.w600,
                    ),
                    label: Text(scope),
                    onDeleted: () {
                      setState(() => _selectedScopes.remove(scope));
                    },
                  ),
              ],
            ),
          ),
          const Gap(SolSpace.lg),
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _customController,
                  decoration: InputDecoration(
                    hintText: 'authorizedAppAddCustomScope'.tr(),
                    filled: true,
                    fillColor: colorScheme.surfaceContainerLow,
                    border: const OutlineInputBorder(
                      borderRadius: SolRadius.inputRadius,
                      borderSide: BorderSide.none,
                    ),
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: SolSpace.lg,
                      vertical: SolSpace.md,
                    ),
                  ),
                  onSubmitted: (_) => _addCustom(),
                ),
              ),
              const Gap(SolSpace.sm),
              IconButton.filledTonal(
                onPressed: _addCustom,
                icon: const Icon(Symbols.add),
                tooltip: 'authorizedAppAddCustomScope'.tr(),
              ),
            ],
          ),
          const Gap(SolSpace.xl),
          SizedBox(
            width: double.infinity,
            child: FilledButton(
              onPressed: () => Navigator.pop(context, _selectedScopes.toList()),
              style: FilledButton.styleFrom(
                padding: const EdgeInsets.symmetric(vertical: SolSpace.md),
              ),
              child: Text('save'.tr()),
            ),
          ),
        ],
      ),
    );
  }
}
