import 'dart:math' as math;

import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:island/posts/widgets/compose/post_shared.dart';
import 'package:island/shared/hooks/material_hooks.dart';
import 'package:logging/logging.dart';

import 'package:material_symbols_icons/symbols.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:island/core/config.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

part 'post_featured.g.dart';

@riverpod
Future<List<SnPost>> featuredPosts(Ref ref) async {
  final client = ref.watch(solarNetworkClientProvider);
  // Note: There's no typed API for featured posts in PostsApi
  // We fall back to raw Dio call
  final resp = await client.dio.get('/sphere/posts/featured');
  return resp.data.map((e) => SnPost.fromJson(e)).cast<SnPost>().toList();
}

class PostFeaturedList extends HookConsumerWidget {
  final bool collapsable;
  final double? maxHeight;
  final bool emphasizeHeader;
  final double borderRadius;

  /// Hosts that already own the surface (the wide explore timeline) drop the
  /// card chrome and lay the posts out as a snapping horizontal list of cards
  /// with their own fixed width, instead of one full-width page per post.
  final bool flush;
  const PostFeaturedList({
    super.key,
    this.collapsable = true,
    this.maxHeight,
    this.emphasizeHeader = true,
    this.borderRadius = SolRadius.card,
    this.flush = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final featuredPostsAsync = ref.watch(featuredPostsProvider);

    final carouselController = useMaterialCarouselController();
    final prefs = ref.watch(sharedPreferencesProvider);
    final carouselIndex = useState(0);
    final previousFirstPostId = useState<String?>(null);
    final storedCollapsedId = useState<String?>(
      prefs.getString(kFeaturedPostsCollapsedId),
    );
    final isCollapsed = useState(false);

    // Log isCollapsed state changes
    useEffect(() {
      Logger.root.info('isCollapsed changed to ${isCollapsed.value}');
      return null;
    }, [isCollapsed]);

    useEffect(() {
      if (featuredPostsAsync.hasValue && featuredPostsAsync.value!.isNotEmpty) {
        final currentFirstPostId = featuredPostsAsync.value!.first.id;
        Logger.root.info('Current first post ID: $currentFirstPostId');
        Logger.root.info(
          'Previous first post ID: ${previousFirstPostId.value}',
        );
        Logger.root.info('Stored collapsed ID: ${storedCollapsedId.value}');

        if (previousFirstPostId.value == null) {
          // Initial load
          previousFirstPostId.value = currentFirstPostId;
          isCollapsed.value = (storedCollapsedId.value == currentFirstPostId);
          Logger.root.info(
            'Initial load. isCollapsed set to ${isCollapsed.value}',
          );
        } else if (previousFirstPostId.value != currentFirstPostId) {
          // First post changed, expand by default
          previousFirstPostId.value = currentFirstPostId;
          isCollapsed.value = false;
          prefs.remove(
            kFeaturedPostsCollapsedId,
          ); // Clear stored ID if post changes
          Logger.root.info('First post changed. isCollapsed set to false.');
        } else {
          // Same first post, maintain current collapse state
          // No change needed for isCollapsed.value unless manually toggled
          Logger.root.info(
            'Same first post. Maintaining current collapse state.',
          );
        }
      } else {
        Logger.root.info('featuredPostsAsync has no value or is empty.');
      }
      return null;
    }, [featuredPostsAsync]);

    final appSettings = ref.watch(appSettingsProvider);

    void toggleCollapse() {
      isCollapsed.value = !isCollapsed.value;
      Logger.root.info(
        'Manual toggle. isCollapsed set to ${isCollapsed.value}',
      );
      if (isCollapsed.value &&
          featuredPostsAsync.hasValue &&
          featuredPostsAsync.value!.isNotEmpty) {
        prefs.setString(
          kFeaturedPostsCollapsedId,
          featuredPostsAsync.value!.first.id,
        );
        Logger.root.info(
          'Stored collapsed ID: ${featuredPostsAsync.value!.first.id}',
        );
      } else {
        prefs.remove(kFeaturedPostsCollapsedId);
        Logger.root.info('Removed stored collapsed ID.');
      }
    }

    // The whole header band toggles the section, not just the chevron: when
    // collapsed the band is all that stays on screen, so the tile itself is
    // the natural hit target for expanding or hiding the posts again. In
    // flush hosts (the explore timeline) the band spans the pane width.
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final header = Material(
      type: MaterialType.transparency,
      child: InkWell(
        onTap: collapsable ? toggleCollapse : null,
        child: Padding(
          padding: flush
              ? const EdgeInsets.symmetric(
                  horizontal: _kFeaturedCarouselGap * 1.5,
                  vertical: SolSpace.sm,
                )
              : const EdgeInsets.fromLTRB(
                  SolSpace.card,
                  SolSpace.lg,
                  SolSpace.card,
                  SolSpace.md,
                ),
          child: Row(
            children: [
              if (!flush && emphasizeHeader) ...[
                Container(
                  width: 32,
                  height: 32,
                  decoration: BoxDecoration(
                    color: colorScheme.primaryContainer.withValues(alpha: 0.55),
                    borderRadius: BorderRadius.circular(SolRadius.xs + 2),
                  ),
                  child: Icon(
                    Symbols.highlight,
                    size: 18,
                    color: colorScheme.primary,
                  ),
                ),
                const SizedBox(width: SolSpace.md),
              ] else ...[
                Icon(
                  Symbols.highlight,
                  size: 20,
                  color: emphasizeHeader ? colorScheme.primary : null,
                ),
                const SizedBox(width: SolSpace.sm),
              ],
              Expanded(
                child: Text(
                  'highlightPost'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: emphasizeHeader
                        ? FontWeight.w700
                        : FontWeight.normal,
                  ),
                ),
              ),
              // The arrows page the carousel; the flush strip scrolls and
              // snaps on its own.
              if (!flush) ...[
                IconButton(
                  padding: EdgeInsets.zero,
                  visualDensity: VisualDensity.compact,
                  constraints: const BoxConstraints(
                    minWidth: 32,
                    minHeight: 32,
                  ),
                  onPressed: () {
                    carouselController.animateToItem(
                      carouselIndex.value - 1,
                      duration: const Duration(milliseconds: 250),
                      curve: Curves.easeInOut,
                    );
                  },
                  icon: const Icon(Symbols.arrow_left),
                ),
                IconButton(
                  padding: EdgeInsets.zero,
                  visualDensity: VisualDensity.compact,
                  constraints: const BoxConstraints(
                    minWidth: 32,
                    minHeight: 32,
                  ),
                  onPressed: () {
                    carouselController.animateToItem(
                      carouselIndex.value + 1,
                      duration: const Duration(milliseconds: 250),
                      curve: Curves.easeInOut,
                    );
                  },
                  icon: const Icon(Symbols.arrow_right),
                ),
              ],
              if (collapsable)
                IconButton(
                  padding: EdgeInsets.zero,
                  visualDensity: VisualDensity.compact,
                  constraints: const BoxConstraints(
                    minWidth: 32,
                    minHeight: 32,
                  ),
                  onPressed: toggleCollapse,
                  icon: Icon(
                    isCollapsed.value
                        ? Symbols.expand_more
                        : Symbols.expand_less,
                  ),
                ),
            ],
          ),
        ),
      ),
    );

    final body = AnimatedSize(
      duration: const Duration(milliseconds: 300),
      curve: Curves.easeInOut,
      child: Visibility(
        visible: collapsable ? !isCollapsed.value : true,
        child: featuredPostsAsync.when(
          loading: () => const Center(
            child: Padding(
              padding: EdgeInsets.symmetric(vertical: SolSpace.xxl),
              child: CircularProgressIndicator(),
            ),
          ),
          error: (error, stack) => Padding(
            padding: const EdgeInsets.fromLTRB(
              SolSpace.card,
              0,
              SolSpace.card,
              SolSpace.card,
            ),
            child: Text(
              '$error',
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodySmall?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
          data: (posts) {
            if (posts.isEmpty) return const SizedBox.shrink();
            return SizedBox(
              height: maxHeight == null ? 332 : (maxHeight! - 60),
              child: _FeaturedPostCarousel(
                posts: posts,
                controller: carouselController,
                compact: flush,
                showHoverArrows: flush,
                itemWidth: flush ? _FeaturedPostCarousel.stripItemWidth : null,
                sideGap: flush ? _kFeaturedCarouselGap : SolSpace.card,
                onIndexChanged: (index) => carouselIndex.value = index,
              ),
            );
          },
        ),
      ),
    );

    if (flush) {
      return Column(mainAxisSize: MainAxisSize.min, children: [header, body]);
    }

    // The section itself is the deepest sheet — `surfaceContainerLowest` — and
    // the post cards inside it step up to `surfaceContainerLow`, so the section
    // reads as a well the cards sit in rather than a card inside a card.
    return Card(
      color: Theme.of(context).colorScheme.surfaceContainerLow.withValues(
        alpha: appSettings.cardTransparency,
      ),
      margin: EdgeInsets.zero,
      elevation: 0,
      shadowColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.all(Radius.circular(borderRadius)),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(mainAxisSize: MainAxisSize.min, children: [header, body]),
    );
  }
}

/// Gutter kept on each side of a featured post card, and between two cards.
const double _kFeaturedCarouselGap = 12;

/// Snapping carousel of featured posts, built on Material's [CarouselView].
///
/// In the flush strip ([itemWidth] set) cards keep a fixed width so several are
/// visible at once; otherwise each post fills the viewport. Either way the card
/// is inset from the container edges, and its attachments are inset too (see
/// [PostActionableItem.containAttachments]), so an image never touches an edge.
class _FeaturedPostCarousel extends HookWidget {
  /// Width of a card in the flush strip layout.
  static const double stripItemWidth = 320;

  final List<SnPost> posts;
  final CarouselController controller;
  final bool compact;
  final bool showHoverArrows;

  /// Fixed card width for the multi-card strip; null makes each post fill the
  /// viewport with [sideGap] on both sides.
  final double? itemWidth;
  final double sideGap;
  final ValueChanged<int>? onIndexChanged;

  const _FeaturedPostCarousel({
    required this.posts,
    required this.controller,
    this.compact = false,
    this.showHoverArrows = false,
    this.itemWidth,
    this.sideGap = 16,
    this.onIndexChanged,
  });

  @override
  Widget build(BuildContext context) {
    final isHovered = useState(false);
    final canScrollLeft = useState(false);
    final canScrollRight = useState(false);

    void updateScrollState() {
      if (!controller.hasClients) {
        canScrollLeft.value = false;
        canScrollRight.value = false;
        return;
      }
      final position = controller.position;
      canScrollLeft.value = position.pixels > 0.5;
      canScrollRight.value = position.pixels < position.maxScrollExtent - 0.5;
    }

    useEffect(() {
      void listener() => updateScrollState();
      controller.addListener(listener);
      WidgetsBinding.instance.addPostFrameCallback((_) => updateScrollState());
      return () => controller.removeListener(listener);
    }, [controller, posts.length]);

    void step(int direction, double itemExtent) {
      final current = itemExtent <= 0
          ? 0
          : (controller.offset / itemExtent).round();
      controller.animateToItem(
        current + direction,
        duration: const Duration(milliseconds: 250),
        curve: Curves.easeOutCubic,
      );
    }

    return LayoutBuilder(
      builder: (context, constraints) {
        final viewport = constraints.maxWidth;
        if (viewport <= 0) return const SizedBox.shrink();

        final double itemExtent;
        final EdgeInsets itemPadding;
        final fixedWidth = itemWidth;
        if (fixedWidth != null) {
          // Fixed-width cards: [sideGap] at each edge of the strip and twice
          // that between two cards.
          final cardWidth = math.min(
            fixedWidth,
            math.max(0.0, viewport - sideGap * 2),
          );
          itemExtent = cardWidth + sideGap * 2;
          itemPadding = EdgeInsets.symmetric(horizontal: sideGap);
        } else {
          // One post per viewport, inset on both sides.
          itemExtent = viewport;
          itemPadding = EdgeInsets.symmetric(horizontal: sideGap);
        }

        return MouseRegion(
          onEnter: (_) => isHovered.value = true,
          onExit: (_) => isHovered.value = false,
          child: Stack(
            children: [
              Positioned.fill(
                child: CarouselView(
                  controller: controller,
                  itemSnapping: true,
                  itemExtent: itemExtent,
                  padding: itemPadding,
                  backgroundColor: Colors.transparent,
                  enableSplash: false,
                  shape: const RoundedRectangleBorder(
                    borderRadius: BorderRadius.all(
                      Radius.circular(_FeaturedPostCard.radius),
                    ),
                  ),
                  onIndexChanged: onIndexChanged,
                  children: [
                    for (final post in posts)
                      _FeaturedPostCard(post: post, compact: compact),
                  ],
                ),
              ),
              if (showHoverArrows) ...[
                Positioned(
                  left: 6,
                  top: 0,
                  bottom: 0,
                  child: Center(
                    child: _CarouselArrowButton(
                      icon: Symbols.chevron_left,
                      isVisible: isHovered.value && canScrollLeft.value,
                      onTap: () => step(-1, itemExtent),
                    ),
                  ),
                ),
                Positioned(
                  right: 6,
                  top: 0,
                  bottom: 0,
                  child: Center(
                    child: _CarouselArrowButton(
                      icon: Symbols.chevron_right,
                      isVisible: isHovered.value && canScrollRight.value,
                      onTap: () => step(1, itemExtent),
                    ),
                  ),
                ),
              ],
            ],
          ),
        );
      },
    );
  }
}

/// Flat, rounded card wrapping one featured post.
///
/// Featured posts sit one tone above the section that contains them, so the
/// carousel reads as a stack of cards on a well: `surfaceContainerLow` on the
/// section's `surfaceContainerLowest`. In the flush host (the explore timeline)
/// the same card lands directly on the page ground, where `Low` still separates
/// it from `surface`.
class _FeaturedPostCard extends StatelessWidget {
  final SnPost post;
  final bool compact;

  /// Radius of every featured card. The carousel also rounds its own viewport
  /// with the same value so the page transition clips to the same curve.
  static const double radius = SolRadius.card;

  const _FeaturedPostCard({required this.post, required this.compact});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: SolSpace.md),
      child: PostRowSurface(
        color: Theme.of(context).colorScheme.surfaceContainerLow,
        child: SingleChildScrollView(
          child: PostActionableItem(
            item: post,
            isCompact: compact,
            containAttachments: true,
          ),
        ),
      ),
    );
  }
}

class _CarouselArrowButton extends StatelessWidget {
  final IconData icon;
  final bool isVisible;
  final VoidCallback onTap;

  const _CarouselArrowButton({
    required this.icon,
    required this.isVisible,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return IgnorePointer(
      ignoring: !isVisible,
      child: AnimatedOpacity(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        opacity: isVisible ? 1 : 0,
        child: Material(
          color: colorScheme.surface.withValues(alpha: 0.92),
          elevation: 0,
          shape: const CircleBorder(),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onTap,
            customBorder: const CircleBorder(),
            child: SizedBox(
              width: 32,
              height: 32,
              child: Icon(icon, size: 20, color: colorScheme.onSurface),
            ),
          ),
        ),
      ),
    );
  }
}
