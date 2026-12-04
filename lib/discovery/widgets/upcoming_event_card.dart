import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/event_countdown_sheet.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/route.gr.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Fetches nearby upcoming or ongoing calendar events (within the next 7 days)
/// to interleave as gentle reminders in the explore timeline.
final upcomingTimelineEventsProvider =
    FutureProvider.autoDispose<List<SnEventCountdownItem>>((ref) async {
      final user = ref.watch(userInfoProvider).value;
      if (user == null) return const [];

      final client = ref.watch(solarNetworkClientProvider);
      try {
        final result = await client.accounts.getEventCountdowns(
          take: 10,
          offset: 0,
          includeNotableDays: true,
        );
        final nearby = result.items
            .where((item) => item.isOngoing || item.daysRemaining <= 7)
            .toList()
          ..sort((a, b) {
            if (a.isOngoing != b.isOngoing) return a.isOngoing ? -1 : 1;
            return a.startTime.compareTo(b.startTime);
          });
        return nearby.take(3).toList();
      } catch (_) {
        return const [];
      }
    });

/// Compact calendar reminder row mixed into the explore timeline for ongoing
/// or soon-upcoming events.
class UpcomingEventTimelineCard extends ConsumerWidget {
  final SnEventCountdownItem item;

  const UpcomingEventTimelineCard({super.key, required this.item});

  String _formatCountdown(Duration remaining) {
    if (remaining.isNegative || remaining.inMinutes < 1) {
      return 'countdownNow'.tr();
    }
    if (remaining.inHours < 1) {
      return 'countdownFuture'.tr(
        args: ['countdownMinutesFuture'.tr(args: ['${remaining.inMinutes}'])],
      );
    }
    if (remaining.inDays < 1) {
      return 'countdownFuture'.tr(
        args: ['countdownHoursFuture'.tr(args: ['${remaining.inHours}'])],
      );
    }
    return 'countdownFuture'.tr(
      args: ['countdownDaysFuture'.tr(args: ['${remaining.inDays}'])],
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final currentUser = ref.watch(userInfoProvider).value;

    final isUserEvent = item.eventType == SnEventCountdownType.userEvent;
    final containerColor = isUserEvent
        ? colorScheme.primaryContainer
        : colorScheme.tertiaryContainer;
    final onContainerColor = isUserEvent
        ? colorScheme.onPrimaryContainer
        : colorScheme.onTertiaryContainer;
    final accentColor = isUserEvent
        ? colorScheme.primary
        : colorScheme.tertiary;

    final localStart = item.startTime.toLocal();
    final hasSpecificTime =
        !item.isAllDay && (localStart.hour != 0 || localStart.minute != 0);
    final dateLabel = hasSpecificTime
        ? DateFormat.MMMd().add_Hm().format(localStart)
        : DateFormat.MMMd().format(localStart);
    final monthLabel = DateFormat.MMM().format(localStart).toUpperCase();
    final dayLabel = DateFormat.d().format(localStart);
    final description = item.description?.trim();
    final location = item.location?.trim();

    final remaining = item.startTime.difference(DateTime.now());
    final badgeText = item.isOngoing
        ? 'countdownOngoing'.tr()
        : _formatCountdown(remaining);

    return InkWell(
      onTap: () {
        final eventId = item.eventId;
        if (isUserEvent && eventId != null && eventId.isNotEmpty) {
          context.router.push(
            CalendarEventDetailRoute(
              username: currentUser?.name ?? 'me',
              eventId: eventId,
            ),
          );
        } else {
          showModalBottomSheet<void>(
            context: context,
            isScrollControlled: true,
            useRootNavigator: true,
            builder: (_) => const EventCountdownSheet(),
          );
        }
      },
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.lg,
          SolSpace.md,
          SolSpace.lg,
          SolSpace.md,
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          spacing: SolSpace.md,
          children: [
            // Calendar date tile
            Container(
              width: 44,
              height: 46,
              decoration: BoxDecoration(
                color: containerColor.withValues(alpha: 0.8),
                borderRadius: BorderRadius.circular(SolRadius.sm),
              ),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Text(
                    monthLabel,
                    style: theme.textTheme.labelSmall?.copyWith(
                      fontSize: 9,
                      fontWeight: FontWeight.w700,
                      letterSpacing: 0.6,
                      color: onContainerColor.withValues(alpha: 0.85),
                      height: 1.0,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.clip,
                  ),
                  const Gap(2),
                  Text(
                    dayLabel,
                    style: theme.textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                      color: onContainerColor,
                      height: 1.05,
                    ),
                  ),
                ],
              ),
            ),
            // Event info
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Row(
                    spacing: 4,
                    children: [
                      Icon(
                        isUserEvent ? Symbols.event : Symbols.celebration,
                        size: 13,
                        color: accentColor,
                      ),
                      Flexible(
                        child: Text(
                          location != null && location.isNotEmpty
                              ? '$dateLabel · $location'
                              : dateLabel,
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                  const Gap(2),
                  Text(
                    item.title,
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w600,
                      height: 1.25,
                    ),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                  if (description != null && description.isNotEmpty) ...[
                    const Gap(2),
                    Text(
                      description,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                ],
              ),
            ),
            // Countdown pill
            Container(
              padding: const EdgeInsets.symmetric(
                horizontal: SolSpace.sm + 2,
                vertical: SolSpace.xs,
              ),
              decoration: BoxDecoration(
                color: item.isOngoing
                    ? containerColor
                    : colorScheme.surfaceContainerHigh,
                borderRadius: SolRadius.pillRadius,
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                spacing: 4,
                children: [
                  if (item.isOngoing)
                    Container(
                      width: 6,
                      height: 6,
                      decoration: BoxDecoration(
                        color: accentColor,
                        shape: BoxShape.circle,
                      ),
                    ),
                  Text(
                    badgeText,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: item.isOngoing
                          ? onContainerColor
                          : accentColor,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
