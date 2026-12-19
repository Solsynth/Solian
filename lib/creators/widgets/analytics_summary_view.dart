import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/creators/models/analytics_summary.dart';
import 'package:island/creators/pods/analytics.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

const _analyticsWindows = [7, 30, 90];

/// Per-resource analytics from Sphere's analytics module: totals, human/bot
/// split, unique visitors and the daily series, with a selectable window.
class PostAnalyticsSection extends HookConsumerWidget {
  final String postId;
  final bool showHeader;

  const PostAnalyticsSection({
    super.key,
    required this.postId,
    this.showHeader = true,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final days = useState(30);
    final query = (postId: postId, days: days.value);
    final analytics = ref.watch(postAnalyticsProvider(query));

    final content = analytics.when(
      data: (summary) => AnalyticsSummaryView(summary: summary),
      loading: () => const Padding(
        padding: EdgeInsets.symmetric(vertical: 8),
        child: LinearProgressIndicator(),
      ),
      error: (_, _) => Row(
        children: [
          Expanded(
            child: Text(
              'analyticsUnavailable'.tr(),
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
          IconButton(
            icon: const Icon(Symbols.refresh, size: 18),
            onPressed: () => ref.invalidate(postAnalyticsProvider(query)),
            tooltip: 'retry'.tr(),
          ),
        ],
      ),
    );

    if (!showHeader) return content;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _AnalyticsHeader(
          days: days.value,
          onDaysChanged: (value) => days.value = value,
        ),
        const Gap(8),
        content,
      ],
    );
  }
}

class _AnalyticsHeader extends StatelessWidget {
  final int days;
  final ValueChanged<int> onDaysChanged;

  const _AnalyticsHeader({required this.days, required this.onDaysChanged});

  @override
  Widget build(BuildContext context) {
    final textTheme = Theme.of(context).textTheme;
    return Row(
      children: [
        Expanded(child: Text('analytics'.tr(), style: textTheme.titleSmall)),
        PopupMenuButton<int>(
          initialValue: days,
          onSelected: onDaysChanged,
          itemBuilder: (context) => [
            for (final window in _analyticsWindows)
              PopupMenuItem(
                value: window,
                child: Text('analyticsLastDays'.tr(args: ['$window'])),
              ),
          ],
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  'analyticsLastDays'.tr(args: ['$days']),
                  style: textTheme.labelMedium?.copyWith(
                    color: Theme.of(context).colorScheme.primary,
                  ),
                ),
                const Gap(2),
                Icon(
                  Symbols.arrow_drop_down,
                  size: 18,
                  color: Theme.of(context).colorScheme.primary,
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

class AnalyticsSummaryView extends StatelessWidget {
  final AnalyticsSummary summary;

  const AnalyticsSummaryView({super.key, required this.summary});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    if (summary.events.isEmpty) {
      return Text(
        'analyticsEmpty'.tr(),
        style: theme.textTheme.bodySmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
        ),
      );
    }

    final dailyTotals = <String, int>{};
    for (final point in summary.daily) {
      if (point.date.isEmpty) continue;
      dailyTotals[point.date] = (dailyTotals[point.date] ?? 0) + point.total;
    }
    final sortedDays = dailyTotals.keys.toList()..sort();

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final event in summary.events)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: _AnalyticsEventRow(event: event),
          ),
        if (sortedDays.isNotEmpty) ...[
          const Gap(8),
          Text(
            'analyticsDailyActivity'.tr(),
            style: theme.textTheme.labelMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const Gap(8),
          _AnalyticsDailyBars(days: sortedDays, totals: dailyTotals),
        ],
      ],
    );
  }
}

class _AnalyticsEventRow extends StatelessWidget {
  final AnalyticsEventSummary event;

  const _AnalyticsEventRow({required this.event});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(
          _eventIcon(event.event),
          size: 18,
          color: theme.colorScheme.primary,
        ),
        const Gap(10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(_eventLabel(event.event), style: theme.textTheme.bodyMedium),
              const Gap(2),
              Text(
                'analyticsEventMeta'.tr(
                  args: [
                    '${event.humans}',
                    '${event.bots}',
                    '${event.uniqueVisitors}',
                  ],
                ),
                style: theme.textTheme.labelSmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
        Text(
          '${event.total}',
          style: theme.textTheme.titleMedium?.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
      ],
    );
  }
}

class _AnalyticsDailyBars extends StatelessWidget {
  final List<String> days;
  final Map<String, int> totals;

  const _AnalyticsDailyBars({required this.days, required this.totals});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final maxTotal = totals.values.fold<int>(0, (a, b) => a > b ? a : b);
    final scale = maxTotal > 0 ? maxTotal : 1;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          height: 64,
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              for (final day in days)
                Expanded(
                  child: Tooltip(
                    message: '$day: ${totals[day] ?? 0}',
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 0.5),
                      child: Align(
                        alignment: Alignment.bottomCenter,
                        child: FractionallySizedBox(
                          heightFactor: (totals[day] ?? 0) / scale,
                          widthFactor: 1,
                          child: DecoratedBox(
                            decoration: BoxDecoration(
                              color: theme.colorScheme.primary.withValues(
                                alpha: 0.75,
                              ),
                              borderRadius: BorderRadius.circular(2),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
        const Gap(4),
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            Text(
              days.first,
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            if (days.length > 1)
              Text(
                days.last,
                style: theme.textTheme.labelSmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
          ],
        ),
      ],
    );
  }
}

String _eventLabel(String event) {
  return switch (event) {
    'view' => 'analyticsEventView'.tr(),
    'reaction.add' => 'analyticsEventReactionAdd'.tr(),
    'reaction.remove' => 'analyticsEventReactionRemove'.tr(),
    'bookmark.add' => 'analyticsEventBookmarkAdd'.tr(),
    'bookmark.remove' => 'analyticsEventBookmarkRemove'.tr(),
    'boost.add' => 'analyticsEventBoostAdd'.tr(),
    'boost.remove' => 'analyticsEventBoostRemove'.tr(),
    'reply' => 'analyticsEventReply'.tr(),
    'award' => 'analyticsEventAward'.tr(),
    _ => event,
  };
}

IconData _eventIcon(String event) {
  return switch (event) {
    'view' => Symbols.visibility,
    'reaction.add' || 'reaction.remove' => Symbols.favorite,
    'bookmark.add' || 'bookmark.remove' => Symbols.bookmark,
    'boost.add' || 'boost.remove' => Symbols.rocket_launch,
    'reply' => Symbols.chat_bubble,
    'award' => Symbols.emoji_events,
    _ => Symbols.insights,
  };
}
