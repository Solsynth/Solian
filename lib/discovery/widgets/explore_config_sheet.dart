import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/discovery_profile_sheet.dart';
import 'package:island/posts/widgets/compose/filters/post_subscription_filter.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';

/// Opens the explore page's quick configuration sheet.
///
/// The same three knobs the settings screen owns — the ranking mode, the
/// aggressive filter and the discovery profile — plus the subscription
/// publisher/category/tag filter, reachable without leaving the feed.
///
/// [selectedPublisherNames] is the page's session-scoped publisher pick: it
/// supersedes the persisted category/tag filters while it is non-empty, so the
/// sheet writes it back to the caller instead of persisting it.
void showExploreConfigSheet(
  BuildContext context, {
  required ValueNotifier<List<String>> selectedPublisherNames,
}) {
  showModalBottomSheet(
    context: context,
    isScrollControlled: true,
    useRootNavigator: true,
    builder: (sheetContext) {
      return SheetScaffold(
        titleText: 'explorePreferred'.tr(),
        heightFactor: 0.7,
        child: _ExploreConfigSheet(
          selectedPublisherNames: selectedPublisherNames,
        ),
      );
    },
  );
}

class _ExploreConfigSheet extends ConsumerWidget {
  final ValueNotifier<List<String>> selectedPublisherNames;

  const _ExploreConfigSheet({required this.selectedPublisherNames});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final settings = ref.watch(appSettingsProvider);
    final exploreSettings = settings.exploreSettings;
    final notifier = ref.read(appSettingsProvider.notifier);

    void apply(ExploreSettings value) => notifier.setExploreSettings(value);

    return ListView(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.sm,
        SolSpace.lg,
        SolSpace.xxl,
      ),
      children: [
        _ConfigGroup(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  SolSpace.lg,
                  SolSpace.md,
                  SolSpace.lg,
                  SolSpace.sm,
                ),
                child: Text(
                  'explorePreferred'.tr(),
                  style: theme.textTheme.titleSmall,
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  SolSpace.md,
                  0,
                  SolSpace.md,
                  SolSpace.md,
                ),
                child: SegmentedButton<String>(
                  segments: [
                    ButtonSegment(
                      value: 'personalized',
                      label: Text('exploreModePersonalized'.tr()),
                      icon: const Icon(Symbols.mindfulness, size: 18),
                    ),
                    ButtonSegment(
                      value: 'top',
                      label: Text('exploreModeTop'.tr()),
                      icon: const Icon(Symbols.trending_up, size: 18),
                    ),
                    ButtonSegment(
                      value: 'latest',
                      label: Text('exploreModeLatest'.tr()),
                      icon: const Icon(Symbols.schedule, size: 18),
                    ),
                  ],
                  selected: {exploreSettings.mode},
                  showSelectedIcon: false,
                  onSelectionChanged: (selection) =>
                      apply(exploreSettings.copyWith(mode: selection.first)),
                ),
              ),
              const Divider(height: 1),
              SwitchListTile(
                title: Text('exploreAggressiveMode'.tr()),
                subtitle: Text('exploreAggressiveModeDescription'.tr()),
                secondary: const Icon(Symbols.bolt),
                value: exploreSettings.aggressiveMode,
                onChanged: (value) =>
                    apply(exploreSettings.copyWith(aggressiveMode: value)),
              ),
              if (exploreSettings.mode == 'personalized') ...[
                const Divider(height: 1),
                ListTile(
                  leading: const Icon(Symbols.mindfulness),
                  title: Text('exploreDiscoveryProfile'.tr()),
                  subtitle: Text('exploreDiscoveryProfileDescription'.tr()),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: () => showDiscoveryProfileSheet(context),
                ),
              ],
            ],
          ),
        ),
        const Gap(SolSpace.lg),
        _ConfigGroup(
          child: _ExploreTimelineEventsSection(
            excludedEventTypes: exploreSettings.excludedEventTypes,
            onChanged: (excluded) =>
                apply(exploreSettings.copyWith(excludedEventTypes: excluded)),
          ),
        ),
        const Gap(SolSpace.lg),
        _ConfigGroup(
          child: PostSubscriptionFilterWidget(
            initialSelectedPublishers: selectedPublisherNames.value,
            initialSelectedCategories: exploreSettings.selectedCategoryIds,
            initialSelectedTags: exploreSettings.selectedTagIds,
            onSelectedPublishersChanged: (names) {
              selectedPublisherNames.value = names;
            },
            onSelectedCategoriesChanged: (ids) =>
                apply(exploreSettings.copyWith(selectedCategoryIds: ids)),
            onSelectedTagsChanged: (ids) =>
                apply(exploreSettings.copyWith(selectedTagIds: ids)),
          ),
        ),
      ],
    );
  }
}

/// Toggles for which non-post timeline event kinds appear in the explore feed.
///
/// Each option maps to one or more canonical event type identifiers sent to
/// `GET /sphere/timeline?exclude_events=...` when turned off.
class _ExploreTimelineEventsSection extends StatelessWidget {
  final List<String> excludedEventTypes;
  final ValueChanged<List<String>> onChanged;

  const _ExploreTimelineEventsSection({
    required this.excludedEventTypes,
    required this.onChanged,
  });

  static const _options = <_TimelineEventToggleOption>[
    _TimelineEventToggleOption(
      labelKey: 'exploreEventWorkReviews',
      icon: Symbols.star_rounded,
      eventTypes: ['work.reviewed', 'work.review_deleted'],
    ),
    _TimelineEventToggleOption(
      labelKey: 'exploreEventWorkStatus',
      icon: Symbols.bookmark_added,
      eventTypes: ['work.status_updated'],
    ),
    _TimelineEventToggleOption(
      labelKey: 'exploreEventWorkFavorites',
      icon: Symbols.favorite_rounded,
      eventTypes: ['work.favorite_added', 'work.favorite_removed'],
    ),
    _TimelineEventToggleOption(
      labelKey: 'exploreEventRealmActivity',
      icon: Symbols.group_add,
      eventTypes: ['realm.created', 'realm.joined'],
    ),
    _TimelineEventToggleOption(
      labelKey: 'exploreEventFriendPresence',
      icon: Symbols.sensors,
      eventTypes: ['presence.friend'],
    ),
    _TimelineEventToggleOption(
      labelKey: 'exploreEventFriendStatus',
      icon: Symbols.mood,
      eventTypes: ['status.friend'],
    ),
    _TimelineEventToggleOption(
      labelKey: 'exploreEventDiscovery',
      icon: Symbols.explore,
      eventTypes: ['discovery'],
    ),
  ];

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final excludedSet = excludedEventTypes.toSet();

    void toggleOption(_TimelineEventToggleOption option, bool enabled) {
      final next = Set<String>.from(excludedSet);
      if (enabled) {
        next.removeAll(option.eventTypes);
      } else {
        next.addAll(option.eventTypes);
      }
      final sorted = next.toList()..sort();
      onChanged(sorted);
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.md,
        SolSpace.lg,
        SolSpace.md,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            'exploreTimelineEvents'.tr(),
            style: theme.textTheme.titleSmall,
          ),
          const Gap(2),
          Text(
            'exploreTimelineEventsDescription'.tr(),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const Gap(SolSpace.sm),
          Wrap(
            spacing: SolSpace.sm,
            runSpacing: SolSpace.xs,
            children: [
              for (final option in _options)
                FilterChip(
                  avatar: Icon(option.icon, size: 16),
                  label: Text(option.labelKey.tr()),
                  selected: !option.eventTypes.every(excludedSet.contains),
                  onSelected: (selected) => toggleOption(option, selected),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _TimelineEventToggleOption {
  final String labelKey;
  final IconData icon;
  final List<String> eventTypes;

  const _TimelineEventToggleOption({
    required this.labelKey,
    required this.icon,
    required this.eventTypes,
  });
}

/// A tonal card grouping the sheet's rows, matching the page's own cards.
class _ConfigGroup extends StatelessWidget {
  final Widget child;

  const _ConfigGroup({required this.child});

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Theme.of(
        context,
      ).colorScheme.surfaceContainerHigh.withOpacity(0.55),
      borderRadius: SolRadius.cardRadius,
      clipBehavior: Clip.antiAlias,
      child: child,
    );
  }
}
