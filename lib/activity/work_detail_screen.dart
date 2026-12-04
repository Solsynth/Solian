import 'package:cached_network_image/cached_network_image.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/accounts/widgets/account/account_pfc.dart';
import 'package:island/activity/pulsar_artwork.dart';
import 'package:island/activity/pulsar_models.dart';
import 'package:island/activity/pulsar_pod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/explore_card.dart';
import 'package:island/discovery/widgets/friend_presence_widgets.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/extended_refresh_indicator.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Full-page overview for a Pulsar catalog work: metadata, rating & tracking
/// overview stats, featured friends' reviews, and all site-wide user reviews.
class WorkDetailScreen extends HookConsumerWidget {
  final String catalogId;
  final PulsarCatalogItem? initialWork;

  const WorkDetailScreen({
    super.key,
    required this.catalogId,
    this.initialWork,
  });

  static Future<void> show(
    BuildContext context, {
    required String catalogId,
    PulsarCatalogItem? initialWork,
  }) {
    return Navigator.of(context).push<void>(
      MaterialPageRoute<void>(
        builder: (_) =>
            WorkDetailScreen(catalogId: catalogId, initialWork: initialWork),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final fade = useValueNotifier(0.0);
    final statusTop = MediaQuery.paddingOf(context).top;
    final bottomInset = MediaQuery.paddingOf(context).bottom;
    final gutter = explorePageGutter(context);

    final workAsync = ref.watch(pulsarCatalogItemProvider(catalogId));
    final statsAsync = ref.watch(pulsarWorkStatsProvider(catalogId));
    final allReviewsAsync = ref.watch(pulsarWorkReviewsProvider(catalogId));
    final friendReviewsAsync = ref.watch(
      pulsarWorkFriendReviewsProvider(catalogId),
    );
    final myReviewAsync = ref.watch(pulsarMyReviewProvider(catalogId));
    final currentUser = ref.watch(userInfoProvider).value;
    final friendMap = ref.watch(friendAccountMapProvider);

    final work = workAsync.value ?? initialWork;
    final stats = statsAsync.value ?? const PulsarWorkReviewStats();
    final allReviews = allReviewsAsync.value ?? const <PulsarReview>[];
    final serverFriendReviews =
        friendReviewsAsync.value ?? const <PulsarReview>[];
    final myReview = myReviewAsync.value;

    // Combine server-returned friend reviews with any locally known friends in
    // the site-wide list so friends are always featured even without gRPC sync.
    final friendReviewById = <String, PulsarReview>{
      for (final r in serverFriendReviews) r.id: r,
      for (final r in allReviews)
        if (friendMap.containsKey(r.accountId)) r.id: r,
    };
    final friendReviews = friendReviewById.values.toList()
      ..sort((a, b) {
        final at = a.updatedAt ?? a.createdAt ?? DateTime(0);
        final bt = b.updatedAt ?? b.createdAt ?? DateTime(0);
        return bt.compareTo(at);
      });
    final friendAccountIds = {
      ...friendMap.keys,
      for (final r in friendReviews) r.accountId,
    };

    Future<void> refreshAll() async {
      ref.invalidate(pulsarCatalogItemProvider(catalogId));
      ref.invalidate(pulsarWorkStatsProvider(catalogId));
      ref.invalidate(pulsarWorkReviewsProvider(catalogId));
      ref.invalidate(pulsarWorkFriendReviewsProvider(catalogId));
      ref.invalidate(pulsarMyReviewProvider(catalogId));
      await Future.wait([
        ref.read(pulsarCatalogItemProvider(catalogId).future),
        ref.read(pulsarWorkStatsProvider(catalogId).future),
        ref.read(pulsarWorkReviewsProvider(catalogId).future),
      ]);
    }

    Future<void> openReviewEditor() async {
      final changed = await showModalBottomSheet<bool>(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (_) =>
            _WorkReviewEditorSheet(catalogId: catalogId, existing: myReview),
      );
      if (changed == true) {
        await refreshAll();
      }
    }

    final appBarBand = kPillAppBarHeight + SolSpace.md;
    final scrollView = NotificationListener<ScrollNotification>(
      onNotification: (notification) => updatePillFade(notification, fade),
      child: ExtendedRefreshIndicator(
        leadingEdgeInset: statusTop + appBarBand,
        hoverRefreshLabel: 'refresh'.tr(),
        onRefresh: refreshAll,
        child: CustomScrollView(
          physics: const AlwaysScrollableScrollPhysics(),
          slivers: [
            SliverGap(statusTop + appBarBand + kExploreCardGap),
            SliverPadding(
              padding: gutter,
              sliver: SliverToBoxAdapter(
                child: _WorkHeroCard(
                  work: work,
                  isLoading: work == null && workAsync.isLoading,
                  canReview: currentUser != null && catalogId.isNotEmpty,
                  hasMyReview: myReview != null,
                  onReviewTap: openReviewEditor,
                ),
              ),
            ),
            const SliverGap(kExploreCardGap),
            SliverPadding(
              padding: gutter,
              sliver: SliverToBoxAdapter(
                child: _WorkOverviewStatsCard(stats: stats),
              ),
            ),
            if (friendReviews.isNotEmpty) ...[
              const SliverGap(SolSpace.xl),
              SliverPadding(
                padding: gutter,
                sliver: SliverToBoxAdapter(
                  child: _SectionHeader(
                    icon: Symbols.group,
                    title: 'workDetailFriendsReviews'.tr(),
                    count: friendReviews.length,
                  ),
                ),
              ),
              const SliverGap(SolSpace.sm),
              SliverPadding(
                padding: gutter,
                sliver: SliverList.separated(
                  itemCount: friendReviews.length,
                  separatorBuilder: (_, _) => const Gap(kExploreCardGap),
                  itemBuilder: (context, index) => _WorkReviewCard(
                    review: friendReviews[index],
                    isFriend: true,
                    isOwn: friendReviews[index].accountId == currentUser?.id,
                  ),
                ),
              ),
            ],
            const SliverGap(SolSpace.xl),
            SliverPadding(
              padding: gutter,
              sliver: SliverToBoxAdapter(
                child: _SectionHeader(
                  icon: Symbols.rate_review,
                  title: 'workDetailAllReviews'.tr(),
                  count: stats.reviewCount > 0
                      ? stats.reviewCount
                      : allReviews.length,
                ),
              ),
            ),
            const SliverGap(SolSpace.sm),
            if (allReviewsAsync.isLoading && allReviews.isEmpty)
              const SliverToBoxAdapter(
                child: Padding(
                  padding: EdgeInsets.symmetric(vertical: SolSpace.xxl),
                  child: Center(child: CircularProgressIndicator()),
                ),
              )
            else if (allReviews.isEmpty)
              SliverPadding(
                padding: gutter,
                sliver: SliverToBoxAdapter(
                  child: ExploreCard(
                    padding: const EdgeInsets.symmetric(
                      horizontal: SolSpace.lg,
                      vertical: SolSpace.xl,
                    ),
                    child: EmptyState(
                      icon: Symbols.rate_review,
                      title: 'workDetailNoReviews'.tr(),
                      description: 'workDetailNoReviewsHint'.tr(),
                      compact: true,
                    ),
                  ),
                ),
              )
            else
              SliverPadding(
                padding: gutter,
                sliver: SliverList.separated(
                  itemCount: allReviews.length,
                  separatorBuilder: (_, _) => const Gap(kExploreCardGap),
                  itemBuilder: (context, index) {
                    final review = allReviews[index];
                    return _WorkReviewCard(
                      review: review,
                      isFriend: friendAccountIds.contains(review.accountId),
                      isOwn: review.accountId == currentUser?.id,
                    );
                  },
                ),
              ),
            SliverGap(bottomInset + SolSpace.xxl),
          ],
        ),
      ),
    );

    return AppScaffold(
      body: Stack(
        fit: StackFit.expand,
        children: [
          Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(
                maxWidth: kDiscoveryWideColumnWidth,
              ),
              child: scrollView,
            ),
          ),
          Positioned(
            top: 0,
            left: 0,
            right: 0,
            child: Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  maxWidth: kDiscoveryWideColumnWidth,
                ),
                child: PillAppBar(
                  fade: fade,
                  statusTop: statusTop,
                  child: Row(
                    children: [
                      IconButton(
                        icon: const Icon(Symbols.arrow_back),
                        onPressed: () => Navigator.of(context).maybePop(),
                      ),
                      const Gap(4),
                      Expanded(
                        child: Text(
                          work?.title.isNotEmpty == true
                              ? work!.title
                              : 'workDetailTitle'.tr(),
                          style: Theme.of(context).textTheme.titleMedium,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _WorkHeroCard extends ConsumerWidget {
  final PulsarCatalogItem? work;
  final bool isLoading;
  final bool canReview;
  final bool hasMyReview;
  final VoidCallback onReviewTap;

  const _WorkHeroCard({
    required this.work,
    required this.isLoading,
    required this.canReview,
    required this.hasMyReview,
    required this.onReviewTap,
  });

  String? _formatDuration(int seconds) {
    if (seconds <= 0) return null;
    final dur = Duration(seconds: seconds);
    final hours = dur.inHours;
    final minutes = dur.inMinutes.remainder(60);
    final secs = dur.inSeconds.remainder(60);
    if (hours > 0) return '${hours}h ${minutes}m';
    if (minutes > 0) return '${minutes}m ${secs.toString().padLeft(2, '0')}s';
    return '${secs}s';
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final serverUrl = ref.watch(serverUrlProvider);

    final isSquareCover = work?.domain == PulsarDomain.music;
    final coverWidth = isSquareCover ? 92.0 : 84.0;
    final coverHeight = isSquareCover ? 92.0 : 120.0;
    final artworkUrls = PulsarArtwork.catalogUrls(work, serverUrl: serverUrl);
    final durationLabel = work != null
        ? _formatDuration(work!.durationSeconds)
        : null;
    final releaseDate = work?.releaseDate?.trim();
    final provider = work?.provider.trim();
    final description = work?.description?.trim();
    final subtitle = work?.subtitle?.trim();
    final caption = work?.caption?.trim();

    return ExploreCard(
      padding: const EdgeInsets.all(SolSpace.lg),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: SolSpace.lg,
            children: [
              _WorkCoverImage(
                urls: artworkUrls,
                domain: work?.domain,
                width: coverWidth,
                height: coverHeight,
              ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (work != null)
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.sm,
                          vertical: 2,
                        ),
                        decoration: BoxDecoration(
                          color: colorScheme.surfaceContainerHigh,
                          borderRadius: BorderRadius.circular(SolRadius.chip),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          spacing: 4,
                          children: [
                            Icon(
                              PulsarDomain.icon(work!.domain),
                              size: 13,
                              color: colorScheme.onSurfaceVariant,
                            ),
                            Text(
                              PulsarDomain.label(work!.domain),
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ],
                        ),
                      ),
                    const Gap(6),
                    if (work != null && work!.title.isNotEmpty)
                      Text(
                        work!.title,
                        style: theme.textTheme.titleLarge?.copyWith(
                          fontWeight: FontWeight.w700,
                          height: 1.2,
                        ),
                      )
                    else if (isLoading)
                      Container(
                        width: 180,
                        height: 20,
                        decoration: BoxDecoration(
                          color: colorScheme.surfaceContainerHigh,
                          borderRadius: BorderRadius.circular(6),
                        ),
                      ),
                    if (subtitle != null && subtitle.isNotEmpty) ...[
                      const Gap(4),
                      Text(
                        subtitle,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                    if (caption != null &&
                        caption.isNotEmpty &&
                        caption != subtitle) ...[
                      const Gap(2),
                      Text(
                        caption,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colorScheme.onSurfaceVariant.withValues(
                            alpha: 0.85,
                          ),
                        ),
                      ),
                    ],
                    if ((releaseDate != null && releaseDate.isNotEmpty) ||
                        durationLabel != null ||
                        (provider != null && provider.isNotEmpty)) ...[
                      const Gap(10),
                      Wrap(
                        spacing: SolSpace.md,
                        runSpacing: SolSpace.xs,
                        children: [
                          if (releaseDate != null && releaseDate.isNotEmpty)
                            _MetaDatum(
                              icon: Symbols.calendar_today,
                              label: '${'workDetailReleaseDate'.tr()}: $releaseDate',
                            ),
                          if (durationLabel != null)
                            _MetaDatum(
                              icon: Symbols.schedule,
                              label: '${'workDetailDuration'.tr()}: $durationLabel',
                            ),
                          if (provider != null && provider.isNotEmpty)
                            _MetaDatum(
                              icon: Symbols.hub,
                              label: '${'workDetailSource'.tr()}: $provider',
                            ),
                        ],
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
          if (description != null && description.isNotEmpty) ...[
            const Gap(SolSpace.md),
            Text(
              description,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: colorScheme.onSurfaceVariant,
                height: 1.45,
              ),
            ),
          ],
          if (canReview) ...[
            const Gap(SolSpace.md),
            FilledButton.tonalIcon(
              onPressed: onReviewTap,
              icon: Icon(
                hasMyReview ? Symbols.edit : Symbols.rate_review,
                size: 18,
              ),
              label: Text(
                hasMyReview
                    ? 'workDetailEditReview'.tr()
                    : 'workDetailWriteReview'.tr(),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _MetaDatum extends StatelessWidget {
  final IconData icon;
  final String label;

  const _MetaDatum({required this.icon, required this.label});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    return Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 4,
      children: [
        Icon(icon, size: 13, color: muted),
        Text(
          label,
          style: theme.textTheme.labelSmall?.copyWith(color: muted),
        ),
      ],
    );
  }
}

class _WorkOverviewStatsCard extends StatelessWidget {
  final PulsarWorkReviewStats stats;

  const _WorkOverviewStatsCard({required this.stats});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final starColor = Colors.amber.shade700;
    final maxBucket = stats.distribution.values.fold<int>(
      1,
      (prev, value) => value > prev ? value : prev,
    );

    final statusEntries = [
      for (final status in PulsarWorkStatus.all)
        if ((stats.statusCounts[status] ?? 0) > 0)
          (status: status, count: stats.statusCounts[status]!),
    ];

    return ExploreCard(
      padding: const EdgeInsets.all(SolSpace.lg),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'workDetailOverview'.tr(),
            style: theme.textTheme.titleSmall?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          const Gap(SolSpace.md),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            spacing: SolSpace.lg,
            children: [
              // Average score block
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    spacing: 4,
                    children: [
                      Icon(
                        Symbols.star_rounded,
                        size: 24,
                        fill: 1,
                        color: starColor,
                      ),
                      Text(
                        stats.count > 0
                            ? stats.average.toStringAsFixed(1)
                            : '—',
                        style: theme.textTheme.headlineMedium?.copyWith(
                          fontWeight: FontWeight.w800,
                          height: 1.0,
                        ),
                      ),
                      if (stats.count > 0)
                        Text(
                          '/10',
                          style: theme.textTheme.labelMedium?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                  const Gap(4),
                  Text(
                    'workDetailRatingsCount'.tr(args: ['${stats.count}']),
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
              // 1..10 rating histogram
              Expanded(
                child: SizedBox(
                  height: 60,
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    spacing: 4,
                    children: [
                      for (var score = 1; score <= 10; score++)
                        Expanded(
                          child: _DistributionBar(
                            score: score,
                            count: stats.distribution[score] ?? 0,
                            maxCount: maxBucket,
                            color: starColor,
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            ],
          ),
          const Gap(SolSpace.md),
          Wrap(
            spacing: SolSpace.md,
            runSpacing: SolSpace.xs,
            children: [
              _MetaDatum(
                icon: Symbols.rate_review,
                label: 'workDetailReviewsCount'.tr(
                  args: ['${stats.reviewCount}'],
                ),
              ),
              if (stats.trackerCount > 0)
                _MetaDatum(
                  icon: Symbols.bookmarks,
                  label: 'workDetailTrackersCount'.tr(
                    args: ['${stats.trackerCount}'],
                  ),
                ),
              if (stats.scrobbleCount > 0)
                _MetaDatum(
                  icon: Symbols.play_arrow,
                  label: 'workDetailPlaysCount'.tr(
                    args: ['${stats.scrobbleCount}'],
                  ),
                ),
            ],
          ),
          if (statusEntries.isNotEmpty) ...[
            const Gap(SolSpace.md),
            Wrap(
              spacing: SolSpace.xs,
              runSpacing: SolSpace.xs,
              children: [
                for (final entry in statusEntries)
                  () {
                    final color = PulsarWorkStatus.color(context, entry.status);
                    return Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: SolSpace.sm,
                        vertical: 3,
                      ),
                      decoration: BoxDecoration(
                        color: color.withValues(alpha: 0.12),
                        borderRadius: BorderRadius.circular(SolRadius.chip),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        spacing: 4,
                        children: [
                          Icon(
                            PulsarWorkStatus.icon(entry.status),
                            size: 13,
                            fill: 1,
                            color: color,
                          ),
                          Text(
                            '${PulsarWorkStatus.label(entry.status)} · ${entry.count}',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: color,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ],
                      ),
                    );
                  }(),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _DistributionBar extends StatelessWidget {
  final int score;
  final int count;
  final int maxCount;
  final Color color;

  const _DistributionBar({
    required this.score,
    required this.count,
    required this.maxCount,
    required this.color,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final ratio = count > 0 ? (count / maxCount).clamp(0.12, 1.0) : 0.0;

    return Tooltip(
      message: '$score/10: $count',
      child: Column(
        mainAxisAlignment: MainAxisAlignment.end,
        children: [
          Expanded(
            child: Align(
              alignment: Alignment.bottomCenter,
              child: FractionallySizedBox(
                heightFactor: ratio == 0 ? 0.08 : ratio,
                child: Container(
                  width: double.infinity,
                  decoration: BoxDecoration(
                    color: count > 0
                        ? color.withValues(alpha: 0.8)
                        : colorScheme.surfaceContainerHighest,
                    borderRadius: BorderRadius.circular(3),
                  ),
                ),
              ),
            ),
          ),
          const Gap(4),
          Text(
            '$score',
            style: theme.textTheme.labelSmall?.copyWith(
              fontSize: 9,
              color: colorScheme.onSurfaceVariant.withValues(alpha: 0.75),
              height: 1.0,
            ),
          ),
        ],
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  final IconData icon;
  final String title;
  final int count;

  const _SectionHeader({
    required this.icon,
    required this.title,
    required this.count,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: SolSpace.xs),
      child: Row(
        spacing: 6,
        children: [
          Icon(icon, size: 17, color: colorScheme.onSurfaceVariant),
          Text(
            title,
            style: theme.textTheme.titleSmall?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          Text(
            '$count',
            style: theme.textTheme.labelMedium?.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _WorkReviewCard extends ConsumerWidget {
  final PulsarReview review;
  final bool isFriend;
  final bool isOwn;

  const _WorkReviewCard({
    required this.review,
    required this.isFriend,
    required this.isOwn,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final currentUser = ref.watch(userInfoProvider).value;
    final friendMap = ref.watch(friendAccountMapProvider);

    final cachedAccount = currentUser?.id == review.accountId
        ? currentUser
        : friendMap[review.accountId];
    final fetchedAccount = cachedAccount == null && review.accountId.isNotEmpty
        ? ref.watch(_workReviewerAccountProvider(review.accountId)).value
        : null;
    final account = cachedAccount ?? fetchedAccount;
    final timestamp = review.updatedAt ?? review.createdAt;
    final body = review.body?.trim();
    final starColor = Colors.amber.shade700;

    final header = Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      spacing: SolSpace.md,
      children: [
        ProfilePictureWidget(
          file: account?.profile.picture,
          fallbackName: account?.nick ?? '?',
          radius: 17,
        ),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                spacing: 6,
                children: [
                  if (account != null)
                    Flexible(
                      child: AccountName(
                        account: account,
                        style: theme.textTheme.labelMedium?.copyWith(
                          fontWeight: FontWeight.w600,
                          color: colorScheme.onSurface,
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
                  if (isOwn)
                    _ReviewerTag(
                      label: 'workDetailYourReview'.tr(),
                      color: colorScheme.primary,
                    )
                  else if (isFriend)
                    _ReviewerTag(
                      label: 'workDetailFriendBadge'.tr(),
                      color: colorScheme.tertiary,
                    ),
                ],
              ),
              if (timestamp != null)
                Text(
                  timestamp.toLocal().formatRelative(context),
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: colorScheme.onSurfaceVariant.withValues(alpha: 0.75),
                  ),
                ),
            ],
          ),
        ),
        if (review.rating != null)
          Container(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.sm,
              vertical: 3,
            ),
            decoration: BoxDecoration(
              color: starColor.withValues(alpha: 0.14),
              borderRadius: BorderRadius.circular(SolRadius.chip),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              spacing: 3,
              children: [
                Icon(Symbols.star_rounded, size: 14, fill: 1, color: starColor),
                Text(
                  '${review.rating}/10',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: starColor,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
          ),
      ],
    );

    return ExploreCard(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.md,
        SolSpace.lg,
        SolSpace.md,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          if (account != null)
            AccountPfcRegion(uname: account.name, child: header)
          else
            header,
          if (body != null && body.isNotEmpty) ...[
            const Gap(SolSpace.sm),
            Text(
              body,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: colorScheme.onSurface,
                height: 1.45,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _ReviewerTag extends StatelessWidget {
  final String label;
  final Color color;

  const _ReviewerTag({required this.label, required this.color});

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(SolRadius.chip),
      ),
      child: Text(
        label,
        style: Theme.of(context).textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w600,
          fontSize: 10,
        ),
      ),
    );
  }
}

class _WorkCoverImage extends StatelessWidget {
  final List<String> urls;
  final String? domain;
  final double width;
  final double height;
  final int index;

  const _WorkCoverImage({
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
        color: colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(SolRadius.sm),
      ),
      alignment: Alignment.center,
      child: Icon(
        PulsarDomain.icon(domain),
        size: 28,
        color: colorScheme.onSurfaceVariant.withValues(alpha: 0.65),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (index >= urls.length) return _placeholder(context);

    return ClipRRect(
      borderRadius: BorderRadius.circular(SolRadius.sm),
      child: CachedNetworkImage(
        imageUrl: urls[index],
        width: width,
        height: height,
        memCacheWidth: (width * 2).round().clamp(128, 384),
        fit: BoxFit.cover,
        placeholder: (context, _) => _placeholder(context),
        errorWidget: (context, _, _) => _WorkCoverImage(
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

class _WorkReviewEditorSheet extends HookConsumerWidget {
  final String catalogId;
  final PulsarReview? existing;

  const _WorkReviewEditorSheet({required this.catalogId, this.existing});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final rating = useState<int?>(existing?.rating);
    final bodyController = useTextEditingController(text: existing?.body ?? '');
    final submitting = useState(false);

    Future<void> save() async {
      final body = bodyController.text.trim();
      if (rating.value == null && body.isEmpty) return;
      submitting.value = true;
      try {
        await ref
            .read(pulsarClientProvider)
            .setReview(
              catalogId,
              rating: rating.value,
              body: body.isNotEmpty ? body : null,
            );
        if (context.mounted) Navigator.of(context).pop(true);
      } catch (err) {
        showErrorAlert(err);
      } finally {
        submitting.value = false;
      }
    }

    Future<void> delete() async {
      if (existing == null) return;
      submitting.value = true;
      try {
        await ref.read(pulsarClientProvider).deleteReview(existing!.id);
        if (context.mounted) Navigator.of(context).pop(true);
      } catch (err) {
        showErrorAlert(err);
      } finally {
        submitting.value = false;
      }
    }

    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SheetScaffold(
        titleText: existing != null
            ? 'workDetailEditReview'.tr()
            : 'workDetailWriteReview'.tr(),
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            SolSpace.lg,
            SolSpace.sm,
            SolSpace.lg,
            SolSpace.xl,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                'workDetailRatingLabel'.tr(),
                style: theme.textTheme.labelMedium?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                  fontWeight: FontWeight.w600,
                ),
              ),
              const Gap(SolSpace.sm),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  for (var score = 1; score <= 10; score++)
                    ChoiceChip(
                      label: Text('$score'),
                      selected: rating.value == score,
                      onSelected: (selected) {
                        rating.value = selected ? score : null;
                      },
                    ),
                ],
              ),
              const Gap(SolSpace.lg),
              TextField(
                controller: bodyController,
                maxLines: 4,
                minLines: 3,
                decoration: InputDecoration(
                  hintText: 'workDetailReviewHint'.tr(),
                  filled: true,
                  fillColor: colorScheme.surfaceContainerHigh,
                  border: OutlineInputBorder(
                    borderRadius: SolRadius.inputRadius,
                    borderSide: BorderSide.none,
                  ),
                ),
              ),
              const Gap(SolSpace.lg),
              Row(
                children: [
                  if (existing != null)
                    TextButton.icon(
                      onPressed: submitting.value ? null : delete,
                      style: TextButton.styleFrom(
                        foregroundColor: colorScheme.error,
                      ),
                      icon: const Icon(Symbols.delete, size: 18),
                      label: Text('workDetailDeleteReview'.tr()),
                    ),
                  const Spacer(),
                  FilledButton(
                    onPressed: submitting.value ? null : save,
                    child: Text('save'.tr()),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final _workReviewerAccountProvider = FutureProvider.autoDispose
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
