import 'package:auto_route/auto_route.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/accounts/widgets/account/account_pfc.dart';
import 'package:island/activity/pulsar_artwork.dart';
import 'package:island/activity/pulsar_models.dart';
import 'package:island/activity/pulsar_pod.dart';
import 'package:island/activity/work_detail_screen.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/friend_presence_widgets.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/hover_horizontal_scroll_list.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Localized action label for any fleet timeline service event type.
String serviceEventLabel(String? eventType) => switch (eventType) {
  'profile.updated' => 'timelineEventProfileUpdated'.tr(),
  'name.changed' => 'timelineEventNameChanged'.tr(),
  'scrobble.created' => 'timelineEventScrobbleCreated'.tr(),
  'realm.created' => 'timelineEventRealmCreated'.tr(),
  'realm.joined' => 'timelineEventRealmJoined'.tr(),
  'work.reviewed' => 'timelineEventWorkReviewed'.tr(),
  'work.review_deleted' => 'timelineEventWorkReviewDeleted'.tr(),
  'work.status_updated' => 'timelineEventWorkStatusUpdated'.tr(),
  'work.favorite_added' => 'timelineEventWorkFavoriteAdded'.tr(),
  'work.favorite_removed' => 'timelineEventWorkFavoriteRemoved'.tr(),
  _ => 'timelineEventGeneric'.tr(),
};

/// Localized label for a Pulsar work status slug in a timeline event payload.
String? serviceEventWorkStatusLabel(String? workStatus) => switch (workStatus) {
  'plan_to_watch' => 'workStatusPlanToWatch'.tr(),
  'watching' => 'workStatusWatching'.tr(),
  'completed' => 'workStatusCompleted'.tr(),
  'on_hold' => 'workStatusOnHold'.tr(),
  'dropped' => 'workStatusDropped'.tr(),
  _ => null,
};

/// Semantic icon for a fleet timeline service event.
IconData serviceEventIcon(String? eventType, {String? workStatus}) =>
    switch (eventType) {
      'profile.updated' => Symbols.person_edit,
      'name.changed' => Symbols.badge,
      'scrobble.created' => Symbols.music_note,
      'realm.created' || 'realm.joined' => Symbols.group_add,
      'work.reviewed' => Symbols.star_rounded,
      'work.review_deleted' => Symbols.rate_review,
      'work.status_updated' => workStatus != null
          ? PulsarWorkStatus.icon(workStatus)
          : Symbols.bookmark_added,
      'work.favorite_added' => Symbols.favorite_rounded,
      'work.favorite_removed' => Symbols.heart_broken_rounded,
      _ => Symbols.bolt,
    };

/// Semantic accent color for a fleet timeline service event.
Color serviceEventAccentColor(
  BuildContext context,
  String? eventType, {
  String? workStatus,
}) {
  final scheme = Theme.of(context).colorScheme;
  return switch (eventType) {
    'profile.updated' || 'name.changed' => scheme.secondary,
    'scrobble.created' => Colors.green,
    'realm.created' || 'realm.joined' => scheme.tertiary,
    'work.reviewed' => Colors.amber.shade700,
    'work.review_deleted' => scheme.onSurfaceVariant,
    'work.status_updated' => workStatus != null
        ? PulsarWorkStatus.color(context, workStatus)
        : scheme.primary,
    'work.favorite_added' => Colors.pink,
    'work.favorite_removed' => scheme.onSurfaceVariant,
    _ => scheme.primary,
  };
}

/// Builds the rich embedded detail card for a timeline service event when its
/// payload carries work, realm, or name-change details; returns null otherwise.
Widget? buildServiceEventDetailCard(
  String eventType,
  Map<String, dynamic> payload,
) {
  final workStatus = payload['status'] as String?;
  final statusLabel = serviceEventWorkStatusLabel(workStatus);
  final catalogId = payload['catalog_id'] as String?;
  final rating = _asInt(payload['rating']);
  final reviewBody = (payload['body'] as String?)?.trim();
  final realmSlug = payload['slug'] as String?;
  final realmFallbackName = payload['name'] as String?;

  final isWorkEvent =
      eventType == 'work.reviewed' ||
      eventType == 'work.review_deleted' ||
      eventType == 'work.status_updated' ||
      eventType == 'work.favorite_added' ||
      eventType == 'work.favorite_removed';
  final isRealmEvent =
      eventType == 'realm.created' || eventType == 'realm.joined';

  final embeddedWork = _embeddedWorkFromPayload(payload, catalogId);
  if (isWorkEvent &&
      (embeddedWork != null || (catalogId != null && catalogId.isNotEmpty))) {
    return _WorkEventCard(
      catalogId: catalogId ?? '',
      embeddedWork: embeddedWork,
      eventType: eventType,
      rating: eventType == 'work.reviewed' ? rating : null,
      reviewBody:
          eventType == 'work.reviewed' &&
              reviewBody != null &&
              reviewBody.isNotEmpty
          ? reviewBody
          : null,
      workStatus: eventType == 'work.status_updated' ? workStatus : null,
      statusLabel: eventType == 'work.status_updated' ? statusLabel : null,
    );
  }
  if (isRealmEvent && realmSlug != null && realmSlug.isNotEmpty) {
    return _RealmEventCard(
      slug: realmSlug,
      fallbackName: realmFallbackName,
    );
  }
  return null;
}

/// Coalesced display row for the explore activity feed.
///
/// Non-`service.event` items keep their original [dataIndex] untouched.
/// Consecutive runs of `service.event` items from the same `(account_id,
/// event_group)` fold into the first row's [dataOverride] regardless of
/// timestamp so back-to-back activity (e.g. interleaved work reviews and
/// status updates, even hours apart or across page boundaries) never floods
/// the timeline.
class CoalescedTimelineEntry {
  final int dataIndex;
  final Map<String, dynamic>? dataOverride;

  const CoalescedTimelineEntry({
    required this.dataIndex,
    this.dataOverride,
  });
}

const int _kMaxClientBundledEvents = 20;

/// Returns whether [item] should be hidden given [excludedEventTypes].
bool isTimelineEventExcluded(
  SnTimelineEvent item,
  Set<String> excludedEventTypes,
) {
  if (excludedEventTypes.isEmpty) return false;
  if (excludedEventTypes.contains(item.type)) return true;
  if (item.type == 'discovery.v2' && excludedEventTypes.contains('discovery')) {
    return true;
  }
  if (item.type == 'service.event' && item.data != null) {
    final rawData = asStringKeyedMap(item.data);
    final eventType = (rawData['event_type'] as String?)?.trim() ?? '';
    if (eventType.isNotEmpty && excludedEventTypes.contains(eventType)) {
      return true;
    }
  }
  return false;
}

/// Folds contiguous runs of `service.event` items in [data] (newest-first) by
/// `(account_id, event_group)` without using time windows, deduplicating
/// repeated updates to the same work (`catalog_id`) or realm (`slug`) and
/// skipping any types in [excludedEventTypes].
List<CoalescedTimelineEntry> coalesceExploreTimelineEvents(
  List<SnTimelineEvent> data, {
  Set<String> excludedEventTypes = const <String>{},
}) {
  final entries = <CoalescedTimelineEntry>[];
  final activeRun = <String, _ClientServiceEventGroup>{};

  for (var i = 0; i < data.length; i++) {
    final item = data[i];
    if (isTimelineEventExcluded(item, excludedEventTypes)) {
      continue;
    }
    if (item.type != 'service.event' || item.data == null) {
      activeRun.clear();
      entries.add(CoalescedTimelineEntry(dataIndex: i));
      continue;
    }

    final rawData = asStringKeyedMap(item.data);
    final accountId = (rawData['account_id'] as String?)?.trim() ?? '';
    final eventType = (rawData['event_type'] as String?)?.trim() ?? '';
    if (accountId.isEmpty || eventType.isEmpty) {
      entries.add(CoalescedTimelineEntry(dataIndex: i));
      continue;
    }

    final groupKey = '$accountId:${_serviceEventGroupKey(eventType)}';
    final match = activeRun[groupKey];

    if (match != null) {
      match.absorb(item, rawData, excludedEventTypes);
      entries[match.entryIndex] = CoalescedTimelineEntry(
        dataIndex: match.leadDataIndex,
        dataOverride: match.toDataMap(),
      );
      continue;
    }

    final group = _ClientServiceEventGroup(
      entryIndex: entries.length,
      leadDataIndex: i,
      accountId: accountId,
      eventType: eventType,
      baseData: Map<String, dynamic>.from(rawData),
    );
    group.absorb(item, rawData, excludedEventTypes);
    activeRun[groupKey] = group;
    entries.add(
      CoalescedTimelineEntry(
        dataIndex: i,
        dataOverride: group.hasMerged ? group.toDataMap() : null,
      ),
    );
  }

  return entries;
}

String _serviceEventGroupKey(String eventType) {
  switch (eventType) {
    case 'work.reviewed':
    case 'work.review_deleted':
    case 'work.status_updated':
    case 'work.favorite_added':
    case 'work.favorite_removed':
      return 'work';
    case 'realm.created':
    case 'realm.joined':
      return 'realm';
    default:
      return eventType;
  }
}

class _ClientServiceEventGroup {
  final int entryIndex;
  final int leadDataIndex;
  final String accountId;
  String eventType;
  Map<String, dynamic> baseData;

  final List<Map<String, dynamic>> bundled = <Map<String, dynamic>>[];
  final Set<String> seenIds = <String>{};
  final Map<String, int> seenTargets = <String, int>{};
  int overflowCount = 0;
  int absorbCalls = 0;

  _ClientServiceEventGroup({
    required this.entryIndex,
    required this.leadDataIndex,
    required this.accountId,
    required this.eventType,
    required this.baseData,
  });

  bool get hasMerged => absorbCalls > 1;

  void absorb(
    SnTimelineEvent item,
    Map<String, dynamic> rawData,
    Set<String> excludedEventTypes,
  ) {
    absorbCalls++;
    final itemEventType =
        (rawData['event_type'] as String?)?.trim() ?? eventType;
    final rawBundled = (rawData['bundled_events'] as List?)
        ?.whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();

    final subEvents = (rawBundled != null && rawBundled.isNotEmpty)
        ? rawBundled
        : <Map<String, dynamic>>[
            <String, dynamic>{
              'id': item.id,
              'source': rawData['source'],
              'event_type': itemEventType,
              'occurred_at': item.createdAt.toUtc().toIso8601String(),
              'payload': asStringKeyedMap(rawData['payload']),
            },
          ];

    final declaredCount = _asInt(rawData['bundled_count']) ?? subEvents.length;
    if (declaredCount > subEvents.length) {
      overflowCount += declaredCount - subEvents.length;
    }

    for (final sub in subEvents) {
      final subType =
          (sub['event_type'] as String?)?.trim() ?? itemEventType;
      if (excludedEventTypes.contains(subType)) {
        continue;
      }
      final subId = (sub['id'] as String?)?.trim() ?? '';
      if (subId.isNotEmpty && !seenIds.add(subId)) {
        continue;
      }
      final subPayload = asStringKeyedMap(sub['payload']);
      final targetKey = _serviceEventTargetKey(subType, subPayload);
      if (targetKey.isNotEmpty && seenTargets.containsKey(targetKey)) {
        final existingIdx = seenTargets[targetKey]!;
        if (existingIdx >= 0 &&
            existingIdx < bundled.length &&
            bundled[existingIdx]['event_type'] == 'work.status_updated' &&
            subType == 'work.reviewed') {
          bundled[existingIdx] = sub;
          if (existingIdx == 0) {
            eventType = subType;
            baseData = <String, dynamic>{
              ...baseData,
              'event_type': subType,
              'payload': subPayload,
            };
          }
        }
        continue;
      }
      if (bundled.length < _kMaxClientBundledEvents) {
        final idx = bundled.length;
        bundled.add(sub);
        if (targetKey.isNotEmpty) {
          seenTargets[targetKey] = idx;
        }
      } else {
        if (targetKey.isNotEmpty) {
          seenTargets[targetKey] = -1;
        }
        overflowCount++;
      }
    }
  }

  Map<String, dynamic> toDataMap() {
    final totalCount = bundled.length + overflowCount;
    if (totalCount <= 1) return baseData;
    return <String, dynamic>{
      ...baseData,
      'bundled_count': totalCount,
      'bundled_events': bundled,
    };
  }
}

String _serviceEventTargetKey(String eventType, Map<String, dynamic> payload) {
  switch (eventType) {
    case 'work.reviewed':
    case 'work.review_deleted':
    case 'work.status_updated':
    case 'work.favorite_added':
    case 'work.favorite_removed':
      return (payload['catalog_id'] as String?)?.trim() ?? '';
    case 'realm.created':
    case 'realm.joined':
      return (payload['slug'] as String?)?.trim() ?? '';
    default:
      return '';
  }
}

/// One excerpt from the fleet timeline event log, interleaved into the
/// explorable feed by Sphere (`type: "service.event"`). [data] carries
/// `{source, event_type, account_id, payload}` and, when multiple events of
/// the same type by the same user occurred in a short window, optional
/// `{bundled_count, bundled_events}`.
class ServiceEventItem extends ConsumerWidget {
  final Map<String, dynamic> data;
  final DateTime createdAt;

  const ServiceEventItem({
    super.key,
    required this.data,
    required this.createdAt,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final eventType = data['event_type'] as String? ?? '';
    final payload = asStringKeyedMap(data['payload']);
    final accountId = data['account_id'] as String? ?? '';

    final rawBundled = (data['bundled_events'] as List?)
        ?.whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList() ??
        const <Map<String, dynamic>>[];
    final bundledCount = _asInt(data['bundled_count']) ??
        (rawBundled.isNotEmpty ? rawBundled.length : 1);
    final extraCount = bundledCount > 1 ? bundledCount - 1 : 0;

    final extraCards = <Widget>[];
    if (rawBundled.length > 1) {
      for (final sub in rawBundled.skip(1)) {
        final subType = (sub['event_type'] as String?) ?? eventType;
        final subPayload = asStringKeyedMap(sub['payload']);
        final card = buildServiceEventDetailCard(subType, subPayload);
        if (card != null) {
          extraCards.add(card);
        }
      }
    }

    final currentUser = ref.watch(userInfoProvider).value;
    final friendMap = ref.watch(friendAccountMapProvider);
    final cachedAccount = currentUser?.id == accountId
        ? currentUser
        : friendMap[accountId];
    final fetchedAccount = cachedAccount == null && accountId.isNotEmpty
        ? ref.watch(_serviceEventAccountProvider(accountId)).value
        : null;
    final account = cachedAccount ?? fetchedAccount;

    final label = serviceEventLabel(eventType);
    final workStatus = payload['status'] as String?;
    final statusLabel = serviceEventWorkStatusLabel(workStatus);
    final accentColor = serviceEventAccentColor(
      context,
      eventType,
      workStatus: workStatus,
    );
    final icon = serviceEventIcon(eventType, workStatus: workStatus);
    final detailCard = buildServiceEventDetailCard(eventType, payload);
    final detailCards = <Widget>[?detailCard, ...extraCards];

    final actorHeader = Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: SolSpace.md,
      children: [
        _EventActorAvatar(
          account: account,
          accentColor: accentColor,
          badgeIcon: icon,
        ),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                children: [
                  if (account != null)
                    Flexible(
                      child: AccountName(
                        account: account,
                        style: theme.textTheme.labelMedium?.copyWith(
                          color: colorScheme.onSurface,
                          fontWeight: FontWeight.w600,
                        ),
                        hideOverlay: true,
                      ),
                    )
                  else
                    Text(
                      '…',
                      style: theme.textTheme.labelMedium?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ),
                  const Gap(4),
                  Text(
                    '·',
                    style: theme.textTheme.labelMedium?.copyWith(
                      color: colorScheme.onSurfaceVariant.withValues(
                        alpha: 0.5,
                      ),
                    ),
                  ),
                  const Gap(4),
                  Text(
                    createdAt.toLocal().formatRelative(context),
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: colorScheme.onSurfaceVariant.withValues(
                        alpha: 0.75,
                      ),
                    ),
                  ),
                ],
              ),
              const Gap(2),
              Row(
                spacing: 6,
                children: [
                  Flexible(
                    child: Text(
                      label,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                        fontWeight: FontWeight.w500,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (extraCount > 0)
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 6,
                        vertical: 1,
                      ),
                      decoration: BoxDecoration(
                        color: accentColor.withValues(alpha: 0.14),
                        borderRadius: BorderRadius.circular(SolRadius.chip),
                      ),
                      child: Text(
                        '+$extraCount',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: accentColor,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                  if (detailCard == null && statusLabel != null)
                    _WorkStatusPill(
                      status: workStatus,
                      label: statusLabel,
                    ),
                ],
              ),
            ],
          ),
        ),
      ],
    );

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: SolSpace.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.lg),
            child: account != null
                ? AccountPfcRegion(uname: account.name, child: actorHeader)
                : actorHeader,
          ),
          if (detailCards.length == 1) ...[
            const Gap(10),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: SolSpace.lg),
              child: detailCards.single,
            ),
          ] else if (detailCards.length > 1) ...[
            const Gap(10),
            LayoutBuilder(
              builder: (context, constraints) {
                final cardWidth =
                    (constraints.maxWidth - SolSpace.lg * 2 - 28).clamp(
                  220.0,
                  300.0,
                );
                return HoverHorizontalScrollList(
                  intrinsicHeight: true,
                  padding: const EdgeInsets.symmetric(horizontal: SolSpace.lg),
                  separatorWidth: SolSpace.sm,
                  snapExtent: cardWidth + SolSpace.sm,
                  itemCount: detailCards.length,
                  itemBuilder: (context, index) => SizedBox(
                    width: cardWidth,
                    child: detailCards[index],
                  ),
                );
              },
            ),
          ],
        ],
      ),
    );
  }
}

class _EventActorAvatar extends StatelessWidget {
  final SnAccount? account;
  final Color accentColor;
  final IconData badgeIcon;

  const _EventActorAvatar({
    required this.account,
    required this.accentColor,
    required this.badgeIcon,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return Stack(
      clipBehavior: Clip.none,
      children: [
        if (account != null)
          ProfilePictureWidget(
            file: account!.profile.picture,
            fallbackName: account!.nick,
            radius: 18,
          )
        else
          Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(
              color: accentColor.withValues(alpha: 0.15),
              shape: BoxShape.circle,
            ),
            child: Icon(badgeIcon, size: 18, color: accentColor, fill: 1),
          ),
        Positioned(
          right: -3,
          bottom: -3,
          child: Container(
            width: 18,
            height: 18,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: accentColor,
              shape: BoxShape.circle,
              border: Border.all(
                color: colorScheme.surfaceContainerLow,
                width: 2,
              ),
            ),
            child: Icon(badgeIcon, size: 10, color: Colors.white, fill: 1),
          ),
        ),
      ],
    );
  }
}

/// Embedded work card inside a `work.reviewed`, `work.review_deleted`,
/// `work.status_updated`, `work.favorite_added`, or `work.favorite_removed`
/// service event. Uses embedded payload metadata when
/// available and falls back to fetching the catalog entry for older events.
class _WorkEventCard extends ConsumerWidget {
  final String catalogId;
  final PulsarCatalogItem? embeddedWork;
  final String eventType;
  final int? rating;
  final String? reviewBody;
  final String? workStatus;
  final String? statusLabel;

  const _WorkEventCard({
    required this.catalogId,
    this.embeddedWork,
    required this.eventType,
    this.rating,
    this.reviewBody,
    this.workStatus,
    this.statusLabel,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final serverUrl = ref.watch(serverUrlProvider);
    final workAsync = embeddedWork == null && catalogId.isNotEmpty
        ? ref.watch(pulsarCatalogItemProvider(catalogId))
        : null;
    final work = embeddedWork ?? workAsync?.value;
    final isLoading = embeddedWork == null && (workAsync?.isLoading ?? false);

    final isSquareCover = work?.domain == PulsarDomain.music;
    final coverWidth = isSquareCover ? 52.0 : 46.0;
    final coverHeight = isSquareCover ? 52.0 : 64.0;
    final artworkUrls = PulsarArtwork.catalogUrls(work, serverUrl: serverUrl);

    final subtitleParts = <String>[
      if (work != null) PulsarDomain.label(work.domain),
      if (work?.subtitle?.trim().isNotEmpty == true) work!.subtitle!.trim(),
    ];

    return Material(
      color: colorScheme.surfaceContainerHigh,
      borderRadius: BorderRadius.circular(SolRadius.md),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: catalogId.isNotEmpty
            ? () => WorkDetailScreen.show(
                context,
                catalogId: catalogId,
                initialWork: work,
              )
            : null,
        child: Padding(
          padding: const EdgeInsets.all(SolSpace.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: SolSpace.md,
                children: [
                  _CatalogCoverThumb(
                    urls: artworkUrls,
                    domain: work?.domain,
                    width: coverWidth,
                    height: coverHeight,
                  ),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (work != null && work.title.isNotEmpty)
                          Text(
                            work.title,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w600,
                              height: 1.25,
                            ),
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                          )
                        else if (isLoading)
                          Container(
                            width: 140,
                            height: 14,
                            margin: const EdgeInsets.only(top: 2, bottom: 4),
                            decoration: BoxDecoration(
                              color: colorScheme.surfaceContainerHighest,
                              borderRadius: BorderRadius.circular(4),
                            ),
                          ),
                        if (subtitleParts.isNotEmpty) ...[
                          const Gap(2),
                          Row(
                            spacing: 4,
                            children: [
                              if (work != null)
                                Icon(
                                  PulsarDomain.icon(work.domain),
                                  size: 13,
                                  color: colorScheme.onSurfaceVariant,
                                ),
                              Expanded(
                                child: Text(
                                  subtitleParts.join(' · '),
                                  style: theme.textTheme.bodySmall?.copyWith(
                                    color: colorScheme.onSurfaceVariant,
                                  ),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ],
                          ),
                        ],
                        if (rating != null || statusLabel != null) ...[
                          const Gap(6),
                          Wrap(
                            spacing: SolSpace.xs,
                            runSpacing: SolSpace.xs,
                            children: [
                              if (rating != null)
                                _WorkRatingPill(rating: rating!),
                              if (statusLabel != null)
                                _WorkStatusPill(
                                  status: workStatus,
                                  label: statusLabel!,
                                ),
                            ],
                          ),
                        ],
                      ],
                    ),
                  ),
                  if (catalogId.isNotEmpty)
                    Icon(
                      Symbols.chevron_right,
                      size: 18,
                      color: colorScheme.onSurfaceVariant.withValues(
                        alpha: 0.65,
                      ),
                    ),
                ],
              ),
              if (reviewBody != null && reviewBody!.isNotEmpty) ...[
                const Gap(8),
                Text(
                  reviewBody!,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: colorScheme.onSurface,
                    height: 1.45,
                  ),
                  maxLines: 3,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _WorkRatingPill extends StatelessWidget {
  final int rating;

  const _WorkRatingPill({required this.rating});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final starColor = Colors.amber.shade700;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: SolSpace.sm, vertical: 2),
      decoration: BoxDecoration(
        color: starColor.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(SolRadius.chip),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 3,
        children: [
          Icon(Symbols.star_rounded, size: 13, fill: 1, color: starColor),
          Text(
            '$rating/10',
            style: theme.textTheme.labelSmall?.copyWith(
              color: starColor,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

class _WorkStatusPill extends StatelessWidget {
  final String? status;
  final String label;

  const _WorkStatusPill({required this.status, required this.label});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final statusColor = PulsarWorkStatus.color(context, status);

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: SolSpace.sm, vertical: 2),
      decoration: BoxDecoration(
        color: statusColor.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(SolRadius.chip),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 4,
        children: [
          Icon(
            PulsarWorkStatus.icon(status),
            size: 13,
            fill: 1,
            color: statusColor,
          ),
          Flexible(
            child: Text(
              label,
              style: theme.textTheme.labelSmall?.copyWith(
                color: statusColor,
                fontWeight: FontWeight.w600,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ),
    );
  }
}

/// Cover artwork with fallback across [PulsarArtwork] candidate URLs and a
/// domain-icon placeholder when no image is available.
class _CatalogCoverThumb extends StatelessWidget {
  final List<String> urls;
  final String? domain;
  final double width;
  final double height;
  final int index;

  const _CatalogCoverThumb({
    required this.urls,
    required this.domain,
    required this.width,
    required this.height,
    this.index = 0,
  });

  Widget _placeholder(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      width: width,
      height: height,
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(SolRadius.xs),
      ),
      alignment: Alignment.center,
      child: Icon(
        PulsarDomain.icon(domain),
        size: 20,
        color: colorScheme.onSurfaceVariant.withValues(alpha: 0.7),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (index >= urls.length) return _placeholder(context);

    return ClipRRect(
      borderRadius: BorderRadius.circular(SolRadius.xs),
      child: CachedNetworkImage(
        imageUrl: urls[index],
        width: width,
        height: height,
        memCacheWidth: (width * 2).round().clamp(64, 256),
        fit: BoxFit.cover,
        placeholder: (context, _) => _placeholder(context),
        errorWidget: (context, _, _) => _CatalogCoverThumb(
          urls: urls,
          domain: domain,
          width: width,
          height: height,
          index: index + 1,
        ),
      ),
    );
  }
}

/// Embedded realm card inside `realm.created` and `realm.joined` service
/// events. Tapping navigates to the realm detail page.
class _RealmEventCard extends ConsumerWidget {
  final String slug;
  final String? fallbackName;

  const _RealmEventCard({required this.slug, this.fallbackName});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final realm = ref.watch(_serviceEventRealmProvider(slug)).value;
    final displayName = realm?.name.trim().isNotEmpty == true
        ? realm!.name
        : (fallbackName?.trim().isNotEmpty == true ? fallbackName! : slug);
    final description = realm?.description.trim();

    return Material(
      color: colorScheme.surfaceContainerHigh,
      borderRadius: BorderRadius.circular(SolRadius.md),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => context.router.push(RealmDetailRoute(slug: slug)),
        child: Padding(
          padding: const EdgeInsets.all(SolSpace.md),
          child: Row(
            spacing: SolSpace.md,
            children: [
              ProfilePictureWidget(
                file: realm?.picture,
                fallbackName: displayName,
                fallbackIcon: Symbols.group,
                radius: 20,
              ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Row(
                      spacing: 6,
                      children: [
                        Flexible(
                          child: Text(
                            displayName,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        Text(
                          '@$slug',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ],
                    ),
                    if (description != null && description.isNotEmpty) ...[
                      const Gap(2),
                      Text(
                        description,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  ],
                ),
              ),
              Icon(
                Symbols.chevron_right,
                size: 18,
                color: colorScheme.onSurfaceVariant.withValues(alpha: 0.7),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

PulsarCatalogItem? _embeddedWorkFromPayload(
  Map<String, dynamic> payload,
  String? catalogId,
) {
  final title = (payload['work_title'] as String?)?.trim();
  if (title == null || title.isEmpty) return null;
  return PulsarCatalogItem(
    id: catalogId ?? '',
    domain: (payload['work_domain'] as String?)?.trim().isNotEmpty == true
        ? (payload['work_domain'] as String).trim()
        : PulsarDomain.custom,
    provider: (payload['work_provider'] as String?)?.trim() ?? '',
    providerKey: (payload['work_provider_key'] as String?)?.trim(),
    title: title,
    subtitle: (payload['work_subtitle'] as String?)?.trim(),
    artworkUrl: (payload['work_artwork_url'] as String?)?.trim(),
  );
}

int? _asInt(dynamic value) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value);
  return null;
}

/// Resolves the actor of a feed service event by account id.
final _serviceEventAccountProvider = FutureProvider.autoDispose
    .family<SnAccount?, String>((ref, accountId) async {
      if (accountId.isEmpty) return null;
      final client = ref.read(apiClientProvider);
      try {
        final response = await client.get('/stargate/accounts/$accountId');
        return SnAccount.fromJson(response.data as Map<String, dynamic>);
      } catch (_) {
        return null;
      }
    });

/// Resolves a realm referenced by a `realm.created` or `realm.joined` event.
final _serviceEventRealmProvider = FutureProvider.autoDispose
    .family<SnRealm?, String>((ref, slug) async {
      if (slug.isEmpty) return null;
      final client = ref.read(solarNetworkClientProvider);
      try {
        return await client.realms.getRealm(slug);
      } catch (_) {
        return null;
      }
    });
