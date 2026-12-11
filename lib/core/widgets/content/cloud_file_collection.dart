import 'dart:math' as math;
import 'dart:ui';
import 'package:auto_route/auto_route.dart';
import 'package:dismissible_page/dismissible_page.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_blurhash/flutter_blurhash.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:island/shared/hooks/material_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/widgets/content/cloud_file_lightbox.dart';
import 'package:island/core/widgets/content/sensitive.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/route.gr.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class CloudFileList extends HookConsumerWidget {
  final List<IDisplayableCloudFile> files;
  final SnPost? sourcePost;
  final double maxHeight;
  final double maxWidth;
  final double? minWidth;
  final bool disableZoomIn;
  final bool disableConstraint;
  final EdgeInsets? padding;
  final bool isColumn;
  final bool isFullBleed;
  final double fullBleedFraction;
  /// Gap between two adjacent carousel cards.
  ///
  /// `CarouselView.padding` wraps every card from outside its surface, so a
  /// horizontal h yields a 1× leading inset but a 2× gap between neighbours.
  /// When set, half of it goes to the view and the rest of the caller's gutter
  /// is inset outside the viewport, putting the first card exactly on the body
  /// gutter. Left null, the full-bleed strip keeps its card-side 8px inset and
  /// a contained carousel keeps the padding it was given.
  final double? itemGap;
  final ValueChanged<int>? onIndexChanged;
  final bool initiallyCollapsed;
  final String heroTagPrefix;
  final double borderRadius;
  final bool embeddedInBubble;

  /// When true, multi-file collections render as a compact stacked card deck
  /// with an "Expand N" pill that opens a horizontal scrollable strip instead
  /// of a [CarouselView]. Intended for chat message bubbles while posts keep
  /// the carousel.
  final bool useStackedLayout;

  const CloudFileList({
    super.key,
    required this.files,
    this.sourcePost,
    this.maxHeight = 560,
    this.maxWidth = double.infinity,
    this.minWidth,
    this.disableZoomIn = false,
    this.disableConstraint = false,
    this.padding,
    this.isColumn = false,
    this.isFullBleed = false,
    this.fullBleedFraction = 0.9,
    this.itemGap,
    this.onIndexChanged,
    this.initiallyCollapsed = true,
    this.heroTagPrefix = 'cloud-file',
    this.borderRadius = 8,
    this.embeddedInBubble = false,
    this.useStackedLayout = false,
  });

  String _heroTag(String fileId) => '$heroTagPrefix-$fileId';

  double calculateAspectRatio() {
    final ratios = <double>[];

    // Collect all valid ratios
    for (final file in files) {
      final ratioValue = file.ratio;
      if (ratioValue != null && ratioValue > 0) {
        ratios.add(ratioValue.toDouble());
      }
    }

    if (ratios.isEmpty) {
      // Default to 4:3 aspect ratio when no valid ratios found
      return 4 / 3;
    }

    if (ratios.length == 1) {
      return ratios.first;
    }

    // Group similar ratios and find the most common one
    final commonRatios = <double, int>{};

    // Common aspect ratios to round to (with tolerance)
    const tolerance = 0.05;
    final standardRatios = [
      1.0,
      4 / 3,
      3 / 2,
      16 / 9,
      5 / 3,
      5 / 4,
      7 / 5,
      9 / 16,
      2 / 3,
      3 / 4,
      4 / 5,
    ];

    for (final ratio in ratios) {
      // Find the closest standard ratio within tolerance
      double closestRatio = ratio;
      double minDiff = double.infinity;

      for (final standard in standardRatios) {
        final diff = (ratio - standard).abs();
        if (diff < minDiff && diff <= tolerance) {
          minDiff = diff;
          closestRatio = standard;
        }
      }

      // If no standard ratio is close enough, keep original
      if (minDiff == double.infinity || minDiff > tolerance) {
        closestRatio = ratio;
      }

      commonRatios[closestRatio] = (commonRatios[closestRatio] ?? 0) + 1;
    }

    // Find the most frequent ratio(s)
    int maxCount = 0;
    final mostFrequent = <double>[];

    for (final entry in commonRatios.entries) {
      if (entry.value > maxCount) {
        maxCount = entry.value;
        mostFrequent.clear();
        mostFrequent.add(entry.key);
      } else if (entry.value == maxCount) {
        mostFrequent.add(entry.key);
      }
    }

    // If only one most frequent ratio, return it
    if (mostFrequent.length == 1) {
      return mostFrequent.first;
    }

    // If multiple ratios have the same highest frequency, use median of them
    mostFrequent.sort();
    final mid = mostFrequent.length ~/ 2;
    return mostFrequent.length.isEven
        ? (mostFrequent[mid - 1] + mostFrequent[mid]) / 2
        : mostFrequent[mid];
  }

  void _openLightbox(BuildContext context, int index) {
    if (disableZoomIn) return;
    final viewableFiles = files
        .asMap()
        .entries
        .where((e) => isLightboxMedia(e.value))
        .toList();
    final viewableIndex = viewableFiles.indexWhere((e) => e.key == index);
    if (viewableIndex == -1) return;
    context.pushTransparentRoute(
      CloudFileLightbox(
        items: viewableFiles.map((e) => e.value).toList(),
        initialIndex: viewableIndex,
        heroTag: _heroTag(files[index].id),
        sourcePost: sourcePost,
      ),
      rootNavigator: true,
    );
  }

  void _openFileDetail(BuildContext context, String fileId) {
    context.router.push(FileDetailRoute(id: fileId, sourcePost: sourcePost));
  }

  Widget _buildCarouselEntry(int index) {
    final entry = _CloudFileListEntry(
      file: files[index],
      heroTag: _heroTag(files[index].id),
      isImage: files[index].mimeType.startsWith('image'),
      disableZoomIn: disableZoomIn,
      sourcePost: sourcePost,
    );
    // Inter-item gap in full-bleed peek mode. Applied to the card itself (not
    // the CarouselView padding, which is uniform) so the last page carries no
    // trailing inset and snaps flush to the right border. Full-width pages
    // (fraction >= 1) have no peek, so cards stay flush on both edges.
    if (!isFullBleed || index == files.length - 1 || fullBleedFraction >= 1) {
      return entry;
    }
    return Padding(padding: const EdgeInsets.only(right: 8), child: entry);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (files.isEmpty) return const SizedBox.shrink();

    final settings = ref.watch(appSettingsProvider);

    void openLightbox(int index) => _openLightbox(context, index);

    final renderInColumn =
        settings.attachmentsListStyle == 'column' || isColumn;

    if (renderInColumn) {
      final isExpanded = useState(!initiallyCollapsed);

      const maxFiles = 2;
      final filesToShow = isExpanded.value
          ? files
          : files.take(maxFiles).toList();

      // Folders and audio render as compact fixed-height tiles; media keeps
      // its own aspect ratio. A folder has no intrinsic ratio, so an
      // AspectRatio fallback of 1.0 would blow it up into a full-width
      // square inside the post body.
      Widget buildColumnItem(int i) {
        final file = filesToShow[i];
        final isImage = file.mimeType.startsWith('image');
        final isAudio = file.mimeType.startsWith('audio');
        final isMedia = isLightboxMedia(file);
        final entry = ClipRRect(
          borderRadius: BorderRadius.all(Radius.circular(borderRadius)),
          child: _CloudFileListEntry(
            file: file,
            heroTag: _heroTag(file.id),
            isImage: isImage,
            disableZoomIn: disableZoomIn,
            sourcePost: sourcePost,
            embeddedInBubble: embeddedInBubble,
            disableInlinePreview:
                (!disableConstraint && maxHeight < 180) || maxWidth < 220,
            onTap: () {
              if (isMedia) {
                openLightbox(i);
                return;
              }
              _openFileDetail(context, file.id);
            },
          ),
        );
        if (isAudio) {
          return ConstrainedBox(
            constraints: BoxConstraints(maxWidth: math.min(maxWidth, 420)),
            child: SizedBox(height: 120, child: entry),
          );
        }
        if (file.isFolder) {
          return ConstrainedBox(
            constraints: BoxConstraints(maxWidth: math.min(maxWidth, 420)),
            child: SizedBox(height: 92, child: entry),
          );
        }
        if (!isMedia) {
          return ConstrainedBox(
            constraints: BoxConstraints(maxWidth: math.min(maxWidth, 460)),
            child: IntrinsicHeight(child: entry),
          );
        }
        final ratio = (file.ratio as num?)?.toDouble() ?? 1.0;
        return ConstrainedBox(
          constraints: BoxConstraints(
            maxWidth: files.length == 1 ? double.infinity : 320,
            maxHeight: maxHeight,
          ),
          child: AspectRatio(aspectRatio: ratio, child: entry),
        );
      }

      return Padding(
        padding: padding ?? EdgeInsets.zero,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            ConstrainedBox(
              constraints: BoxConstraints(maxWidth: maxWidth),
              child: Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (var i = 0; i < filesToShow.length; i++)
                    buildColumnItem(i),
                ],
              ),
            ),
            if (!isExpanded.value && files.length > maxFiles) ...[
              const Gap(8),
              Text(
                'filesListAdditional'.plural(files.length - maxFiles),
                textAlign: TextAlign.center,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(
                    context,
                  ).colorScheme.onSurface.withOpacity(0.7),
                ),
              ),
            ],
            if (files.length > maxFiles) ...[
              const Gap(4),
              InkWell(
                onTap: () => isExpanded.value = !isExpanded.value,
                borderRadius: BorderRadius.circular(8),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  child: Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Icon(
                        isExpanded.value
                            ? Symbols.expand_less
                            : Symbols.expand_more,
                        size: 16,
                        color: Theme.of(context).colorScheme.primary,
                      ),
                      const Gap(4),
                      Text(
                        isExpanded.value ? 'collapse' : 'expand',
                        style: TextStyle(
                          color: Theme.of(context).colorScheme.primary,
                          fontSize: 12,
                        ),
                      ).tr(),
                    ],
                  ),
                ),
              ),
            ],
          ],
        ),
      );
    }

    if (files.length == 1) {
      final isImage = files.first.mimeType.startsWith('image');
      final isAudio = files.first.mimeType.startsWith('audio');
      final opensInLightbox = isLightboxMedia(files.first);
      final opensInDetail =
          !opensInLightbox && !files.first.isFolder;
      final ratio = files.first.ratio as num?;
      final widgetItem = ClipRRect(
        borderRadius: BorderRadius.all(Radius.circular(borderRadius)),
        child: _CloudFileListEntry(
          file: files.first,
          heroTag: _heroTag(files.first.id),
          isImage: isImage,
          disableZoomIn: disableZoomIn,
          sourcePost: sourcePost,
          embeddedInBubble: embeddedInBubble,
          disableInlinePreview:
              (!disableConstraint && maxHeight < 180) || maxWidth < 220,
          onTap: () {
            if (opensInLightbox) {
              openLightbox(0);
              return;
            }
            if (opensInDetail) {
              _openFileDetail(context, files.first.id);
            }
          },
        ),
      );
      return Container(
        padding: padding,
        constraints: BoxConstraints(
          maxHeight: disableConstraint ? double.infinity : maxHeight,
          minWidth: minWidth ?? 0,
          maxWidth: files.length == 1 ? maxWidth : double.infinity,
        ),
        // A folder has no intrinsic ratio; a full-width square is far too
        // tall, so render it as a compact fixed-height tile instead.
        child: files.first.isFolder
            ? SizedBox(height: 92, child: widgetItem)
            : (ratio == null && isImage)
            ? IntrinsicWidth(child: IntrinsicHeight(child: widgetItem))
            : (ratio == null && (isAudio || opensInDetail))
            ? IntrinsicHeight(child: widgetItem)
            : AspectRatio(
                aspectRatio: ratio?.toDouble() ?? 1,
                child: widgetItem,
              ),
      );
    }

    if (useStackedLayout && files.length > 1) {
      return _StackedCloudFileGallery(
        files: files,
        sourcePost: sourcePost,
        maxHeight: maxHeight,
        maxWidth: maxWidth,
        padding: padding,
        borderRadius: borderRadius,
        disableZoomIn: disableZoomIn,
        disableConstraint: disableConstraint,
        embeddedInBubble: embeddedInBubble,
        heroTagPrefix: heroTagPrefix,
        onOpenLightbox: openLightbox,
        onOpenFileDetail: (fileId) => _openFileDetail(context, fileId),
      );
    }

    // Use the compact carousel when every attachment is lightbox-viewable
    // (images and/or videos). Mixed with other types falls back below.
    final allLightboxMedia = files.every(isLightboxMedia);

    if (allLightboxMedia) {
      // `CarouselView.padding` wraps every card from outside its surface, so a
      // horizontal h both insets the leading edge by h and doubles into a 2h
      // gap between neighbours. With an explicit [itemGap], half of the gap is
      // fed to the view and the rest of the caller's gutter is inset outside
      // the viewport: the first card lands exactly on the body gutter while two
      // images sit [itemGap] apart.
      final gutter = padding ?? EdgeInsets.zero;
      final gap = itemGap;
      EdgeInsets? itemPadding = padding;
      var edgePadding = EdgeInsets.zero;
      if (isFullBleed) {
        // The bleed reaches the host's edges, so its gap rides on the cards.
        itemPadding = gutter.copyWith(left: 0, right: 0);
      } else if (gap != null) {
        final halfGap = gap / 2;
        itemPadding = EdgeInsets.fromLTRB(
          halfGap,
          gutter.top,
          halfGap,
          gutter.bottom,
        );
        edgePadding = EdgeInsets.only(
          left: math.max(gutter.left - halfGap, 0),
          right: math.max(gutter.right - halfGap, 0),
        );
      }

      return Padding(
        padding: edgePadding,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: maxHeight,
            minWidth: maxWidth,
          ),
          child: AspectRatio(
            aspectRatio: calculateAspectRatio(),
            child: LayoutBuilder(
              builder: (context, constraints) {
                final availableWidth = constraints.maxWidth.isFinite
                    ? constraints.maxWidth
                    : MediaQuery.of(context).size.width;
                // Keep a peek of the next attachment: each page takes
                // [fullBleedFraction] of the viewport (1.0 = full width).
                final itemExtent = isFullBleed
                    ? availableWidth * fullBleedFraction
                    : math.min(
                        math.min(availableWidth * 0.75, maxWidth * 0.75)
                            .toDouble(),
                        640.0,
                      );

                return _HoverCarouselGallery(
                  itemExtent: itemExtent,
                  itemCount: files.length,
                  borderRadius: isFullBleed ? 0 : borderRadius,
                  padding: itemPadding,
                  onIndexChanged: onIndexChanged,
                  children: [
                    for (var i = 0; i < files.length; i++)
                      _buildCarouselEntry(i),
                  ],
                  onTap: (index) {
                    if (files[index].isFolder) {
                      showModalBottomSheet(
                        context: context,
                        isScrollControlled: true,
                        builder: (_) => FolderContentsSheet(
                          folderId: files[index].id,
                          folderName: files[index].name,
                        ),
                      );
                      return;
                    }
                    if (isLightboxMedia(files[index])) {
                      openLightbox(index);
                      return;
                    }
                    _openFileDetail(context, files[index].id);
                  },
                );
              },
            ),
          ),
        ),
      );
    }

    // A gallery of only folders has no media ratios to derive a height from,
    // and a 4:3 strip of folder icons is far taller than useful. Render them
    // as compact tiles instead.
    final allFolders = files.every((f) => f.isFolder);
    if (allFolders) {
      return Padding(
        padding: padding ?? EdgeInsets.zero,
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: maxWidth),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (var i = 0; i < files.length; i++) ...[
                SizedBox(
                  height: 92,
                  child: ClipRRect(
                    borderRadius: BorderRadius.all(
                      Radius.circular(borderRadius),
                    ),
                    child: _CloudFileListEntry(
                      file: files[i],
                      heroTag: _heroTag(files[i].id),
                      isImage: false,
                      disableZoomIn: disableZoomIn,
                      sourcePost: sourcePost,
                    ),
                  ),
                ),
                if (i < files.length - 1) const Gap(8),
              ],
            ],
          ),
        ),
      );
    }

    return ConstrainedBox(
      constraints: BoxConstraints(maxHeight: maxHeight, minWidth: maxWidth),
      child: AspectRatio(
        aspectRatio: calculateAspectRatio(),
        child: _HoverScrollableGallery(
          padding: padding,
          children: [
            for (var index = 0; index < files.length; index++)
              files[index].isFolder
                  ? SizedBox(
                      width: 280,
                      height: 92,
                      child: ClipRRect(
                        borderRadius: BorderRadius.all(
                          Radius.circular(borderRadius),
                        ),
                        child: _CloudFileListEntry(
                          file: files[index],
                          heroTag: _heroTag(files[index].id),
                          isImage: false,
                          disableZoomIn: disableZoomIn,
                          sourcePost: sourcePost,
                        ),
                      ),
                    )
                  : AspectRatio(
                      aspectRatio: files[index].ratio ?? 1.0,
                      child: ClipRRect(
                        borderRadius: BorderRadius.all(
                          Radius.circular(borderRadius),
                        ),
                        child: _CloudFileListEntry(
                          file: files[index],
                          heroTag: _heroTag(files[index].id),
                          isImage: files[index].mimeType.startsWith('image'),
                          disableZoomIn: disableZoomIn,
                          sourcePost: sourcePost,
                          onTap: () {
                            if (isLightboxMedia(files[index])) {
                              openLightbox(index);
                              return;
                            }
                            _openFileDetail(context, files[index].id);
                          },
                        ),
                      ),
                    ),
          ],
        ),
      ),
    );
  }
}

class _StackedCloudFileGallery extends HookWidget {
  final List<IDisplayableCloudFile> files;
  final SnPost? sourcePost;
  final double maxHeight;
  final double maxWidth;
  final EdgeInsets? padding;
  final double borderRadius;
  final bool disableZoomIn;
  final bool disableConstraint;
  final bool embeddedInBubble;
  final String heroTagPrefix;
  final ValueChanged<int> onOpenLightbox;
  final ValueChanged<String> onOpenFileDetail;

  const _StackedCloudFileGallery({
    required this.files,
    this.sourcePost,
    required this.maxHeight,
    required this.maxWidth,
    this.padding,
    required this.borderRadius,
    required this.disableZoomIn,
    required this.disableConstraint,
    required this.embeddedInBubble,
    required this.heroTagPrefix,
    required this.onOpenLightbox,
    required this.onOpenFileDetail,
  });

  String _heroTag(String fileId) => '$heroTagPrefix-$fileId';

  double _expandedItemWidth(
    IDisplayableCloudFile file, {
    required double height,
    required double maxItemWidth,
    required bool isCompact,
  }) {
    if (file.isFolder) {
      return math.min(maxItemWidth, isCompact ? 168.0 : 220.0);
    }
    if (!isLightboxMedia(file)) {
      return math.min(maxItemWidth, isCompact ? 180.0 : 240.0);
    }
    final rawRatio = (file.ratio as num?)?.toDouble();
    final ratio = (rawRatio != null && rawRatio > 0)
        ? rawRatio.clamp(0.55, 2.0)
        : 1.0;
    final minW = math.min(maxItemWidth, isCompact ? 72.0 : 108.0);
    return (height * ratio).clamp(minW, maxItemWidth);
  }

  @override
  Widget build(BuildContext context) {
    final isExpanded = useState(false);
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final isDark = theme.brightness == Brightness.dark;
    final disableAnimations = MediaQuery.disableAnimationsOf(context);

    Widget buildTogglePill({
      required String label,
      IconData? icon,
      required VoidCallback onTap,
      required bool isCompact,
    }) {
      final pillColor = colorScheme.onSurface.withValues(
        alpha: embeddedInBubble ? 0.10 : 0.08,
      );
      final pillTextColor = colorScheme.onSurface.withValues(alpha: 0.78);
      return Material(
        color: pillColor,
        shape: const StadiumBorder(),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          customBorder: const StadiumBorder(),
          onTap: onTap,
          child: Padding(
            padding: isCompact
                ? const EdgeInsets.symmetric(horizontal: 10, vertical: 5)
                : const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (icon != null) ...[
                  Icon(icon, size: isCompact ? 14 : 16, color: pillTextColor),
                  const Gap(4),
                ],
                Text(
                  label,
                  maxLines: 1,
                  style:
                      (isCompact
                              ? theme.textTheme.labelMedium
                              : theme.textTheme.labelLarge)
                          ?.copyWith(
                            color: pillTextColor,
                            fontWeight: FontWeight.w500,
                          ),
                ),
              ],
            ),
          ),
        ),
      );
    }

    Widget buildFileCard({
      required int index,
      required double cardRadius,
      required double itemWidth,
      required double itemHeight,
      required bool isBackgroundPreview,
      required int depth,
    }) {
      final file = files[index];
      final isImage = file.mimeType.startsWith('image');
      final isMedia = isLightboxMedia(file);
      final borderColor = isDark
          ? Colors.white.withValues(alpha: depth == 0 ? 0.34 : 0.24)
          : colorScheme.outlineVariant.withValues(
              alpha: depth == 0 ? 0.9 : 0.65,
            );
      final radius = BorderRadius.all(Radius.circular(cardRadius));

      final entry = _CloudFileListEntry(
        file: file,
        heroTag: isBackgroundPreview
            ? '$heroTagPrefix-stack-bg-$index-${file.id}'
            : _heroTag(file.id),
        isImage: isImage,
        disableZoomIn: disableZoomIn,
        sourcePost: sourcePost,
        embeddedInBubble: embeddedInBubble,
        disableInlinePreview:
            (!disableConstraint && itemHeight < 180) || itemWidth < 220,
        onTap: isBackgroundPreview
            ? null
            : () {
                if (isMedia) {
                  onOpenLightbox(index);
                  return;
                }
                onOpenFileDetail(file.id);
              },
      );

      final clipped = ClipRRect(
        borderRadius: radius,
        child: Stack(
          fit: StackFit.expand,
          children: [
            if (!isImage)
              ColoredBox(color: colorScheme.surfaceContainerLowest),
            isBackgroundPreview ? IgnorePointer(child: entry) : entry,
            if (isBackgroundPreview)
              IgnorePointer(
                child: ColoredBox(
                  color: Colors.black.withValues(alpha: depth * 0.08),
                ),
              ),
            Positioned.fill(
              child: IgnorePointer(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    borderRadius: radius,
                    border: Border.all(color: borderColor, width: 1.1),
                  ),
                ),
              ),
            ),
          ],
        ),
      );

      final decorated = DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: radius,
          boxShadow: depth == 0
              ? [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: isDark ? 0.28 : 0.14),
                    blurRadius: 8,
                    offset: const Offset(2, 1),
                  ),
                ]
              : [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: isDark ? 0.18 : 0.08),
                    blurRadius: 4,
                    offset: const Offset(1, 0),
                  ),
                ],
        ),
        child: clipped,
      );

      if (isBackgroundPreview) {
        return GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: () => isExpanded.value = true,
          child: decorated,
        );
      }
      return decorated;
    }

    return Padding(
      padding: padding ?? EdgeInsets.zero,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final layoutMaxWidth = constraints.maxWidth.isFinite
              ? constraints.maxWidth
              : MediaQuery.sizeOf(context).width;
          final effectiveMaxWidth = maxWidth.isFinite
              ? math.min(layoutMaxWidth, maxWidth)
              : layoutMaxWidth;
          final isCompact = maxHeight < 140 || effectiveMaxWidth < 220;
          final cardRadius = isCompact
              ? 8.0
              : math.max(borderRadius, 12.0).clamp(10.0, 16.0);

          final Widget body;
          if (!isExpanded.value) {
            final visibleCount = math.min(files.length, 3);
            final peekStep = isCompact ? 6.0 : 11.0;
            final peekTotal = (visibleCount - 1) * peekStep;
            final placePillBelow = effectiveMaxWidth < 235;
            final pillReserve = placePillBelow ? 0.0 : 112.0;
            final maxFrontWidth = math.max(
              72.0,
              math.min(
                placePillBelow ? 220.0 : 210.0,
                effectiveMaxWidth - peekTotal - pillReserve,
              ),
            );
            final maxFrontHeight = isCompact
                ? math.min(maxHeight, 104.0)
                : math.min(maxHeight, 240.0);

            final first = files.first;
            final rawRatio = (first.ratio as num?)?.toDouble();
            final double aspectRatio;
            if (isLightboxMedia(first) && rawRatio != null && rawRatio > 0) {
              aspectRatio = rawRatio.clamp(0.65, 1.5);
            } else if (first.isFolder || !isLightboxMedia(first)) {
              aspectRatio = 1.25;
            } else {
              aspectRatio = 1.0;
            }

            double frontWidth = maxFrontWidth;
            double frontHeight = frontWidth / aspectRatio;
            if (frontHeight > maxFrontHeight) {
              frontHeight = maxFrontHeight;
              frontWidth = frontHeight * aspectRatio;
            }
            final minW = math.min(88.0, maxFrontWidth);
            final minH = math.min(72.0, maxFrontHeight);
            frontWidth = frontWidth.clamp(minW, maxFrontWidth);
            frontHeight = frontHeight.clamp(minH, maxFrontHeight);

            final stackWidget = SizedBox(
              width: frontWidth + peekTotal,
              height: frontHeight,
              child: Stack(
                clipBehavior: Clip.none,
                children: [
                  for (var i = visibleCount - 1; i >= 0; i--)
                    Positioned(
                      left: i * peekStep,
                      top: i * math.min(10.0, frontHeight * 0.085),
                      width: frontWidth,
                      height: math.max(
                        24.0,
                        frontHeight -
                            i * math.min(10.0, frontHeight * 0.085) * 2,
                      ),
                      child: buildFileCard(
                        index: i,
                        cardRadius: cardRadius,
                        itemWidth: frontWidth,
                        itemHeight: math.max(
                          24.0,
                          frontHeight -
                              i * math.min(10.0, frontHeight * 0.085) * 2,
                        ),
                        isBackgroundPreview: i > 0,
                        depth: i,
                      ),
                    ),
                ],
              ),
            );

            final expandPill = buildTogglePill(
              label: '${'expand'.tr()} ${files.length}',
              onTap: () => isExpanded.value = true,
              isCompact: isCompact,
            );

            body = Wrap(
              key: const ValueKey('stacked-collapsed'),
              spacing: 10,
              runSpacing: 6,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [stackWidget, expandPill],
            );
          } else {
            final expandedHeight = isCompact
                ? math.min(maxHeight, 120.0)
                : math.min(maxHeight, 260.0);
            const itemSpacing = 8.0;
            final maxItemWidth = math.max(
              88.0,
              math.min(effectiveMaxWidth * 0.85, 360.0),
            );
            final itemWidths = <double>[
              for (final file in files)
                _expandedItemWidth(
                  file,
                  height: expandedHeight,
                  maxItemWidth: maxItemWidth,
                  isCompact: isCompact,
                ),
            ];
            final totalContentWidth =
                itemWidths.fold<double>(0, (sum, w) => sum + w) +
                math.max(0, files.length - 1) * itemSpacing;
            final stripWidth = math.min(effectiveMaxWidth, totalContentWidth);

            body = Column(
              key: const ValueKey('stacked-expanded'),
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: stripWidth,
                  height: expandedHeight,
                  child: _HoverScrollableGallery(
                    padding: EdgeInsets.zero,
                    children: [
                      for (var i = 0; i < files.length; i++)
                        SizedBox(
                          width: itemWidths[i],
                          height: expandedHeight,
                          child: buildFileCard(
                            index: i,
                            cardRadius: cardRadius,
                            itemWidth: itemWidths[i],
                            itemHeight: expandedHeight,
                            isBackgroundPreview: false,
                            depth: 0,
                          ),
                        ),
                    ],
                  ),
                ),
                Gap(isCompact ? 6 : 8),
                buildTogglePill(
                  label: '${'collapse'.tr()} ${files.length}',
                  icon: Symbols.unfold_less,
                  onTap: () => isExpanded.value = false,
                  isCompact: isCompact,
                ),
              ],
            );
          }

          return AnimatedSize(
            duration: disableAnimations
                ? Duration.zero
                : const Duration(milliseconds: 220),
            curve: Curves.easeOutCubic,
            alignment: Alignment.topLeft,
            child: body,
          );
        },
      ),
    );
  }
}

class _HoverScrollableGallery extends HookWidget {
  final List<Widget> children;
  final EdgeInsets? padding;

  const _HoverScrollableGallery({required this.children, this.padding});

  @override
  Widget build(BuildContext context) {
    final controller = useScrollController();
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
      canScrollLeft.value = position.pixels > 0;
      canScrollRight.value = position.pixels < position.maxScrollExtent;
    }

    useEffect(() {
      void listener() => updateScrollState();

      controller.addListener(listener);
      WidgetsBinding.instance.addPostFrameCallback((_) => updateScrollState());

      return () => controller.removeListener(listener);
    }, [controller, children.length, padding]);

    Future<void> scrollBy(double direction) async {
      if (!controller.hasClients) return;
      final position = controller.position;
      final delta = math.max(position.viewportDimension * 0.8, 240.0);
      final target = (position.pixels + delta * direction).clamp(
        0.0,
        position.maxScrollExtent,
      );
      await controller.animateTo(
        target,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
      );
    }

    final scrollBehavior = ScrollConfiguration.of(context).copyWith(
      dragDevices: {PointerDeviceKind.touch, PointerDeviceKind.trackpad},
    );

    return MouseRegion(
      onEnter: (_) => isHovered.value = true,
      onExit: (_) => isHovered.value = false,
      child: Stack(
        children: [
          Positioned.fill(
            child: ScrollConfiguration(
              behavior: scrollBehavior,
              child: ListView.separated(
                controller: controller,
                scrollDirection: Axis.horizontal,
                padding: padding,
                itemCount: children.length,
                itemBuilder: (context, index) => children[index],
                separatorBuilder: (_, _) => const Gap(8),
              ),
            ),
          ),
          Positioned(
            left: 12,
            top: 0,
            bottom: 0,
            child: Center(
              child: _AnimatedScrollArrowButton(
                icon: Symbols.chevron_left,
                isVisible: isHovered.value && canScrollLeft.value,
                hiddenOffset: const Offset(-0.4, 0),
                onTap: () => scrollBy(-1),
              ),
            ),
          ),
          Positioned(
            right: 12,
            top: 0,
            bottom: 0,
            child: Center(
              child: _AnimatedScrollArrowButton(
                icon: Symbols.chevron_right,
                isVisible: isHovered.value && canScrollRight.value,
                hiddenOffset: const Offset(0.4, 0),
                onTap: () => scrollBy(1),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _HoverCarouselGallery extends HookWidget {
  final List<Widget> children;
  final double itemExtent;
  final int itemCount;
  final ValueChanged<int>? onTap;
  final ValueChanged<int>? onIndexChanged;
  final double borderRadius;
  final EdgeInsets? padding;

  const _HoverCarouselGallery({
    required this.children,
    required this.itemExtent,
    required this.itemCount,
    this.onTap,
    this.onIndexChanged,
    this.borderRadius = 16,
    this.padding,
  });

  @override
  Widget build(BuildContext context) {
    final controller = useMaterialCarouselController();
    final isHovered = useState(false);
    final currentIndex = useState(0);

    void updateCurrentIndex() {
      if (!controller.hasClients) {
        currentIndex.value = 0;
        return;
      }

      final nextIndex = (controller.offset / itemExtent).round().clamp(
        0,
        itemCount - 1,
      );
      if (currentIndex.value != nextIndex) {
        currentIndex.value = nextIndex;
      }
    }

    useEffect(() {
      void listener() => updateCurrentIndex();

      controller.addListener(listener);
      WidgetsBinding.instance.addPostFrameCallback((_) => updateCurrentIndex());

      return () => controller.removeListener(listener);
    }, [controller, itemExtent, itemCount]);

    Future<void> scrollBy(int delta) async {
      final targetIndex = (currentIndex.value + delta).clamp(0, itemCount - 1);
      if (targetIndex == currentIndex.value) return;
      await controller.animateToItem(
        targetIndex,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
      );
      currentIndex.value = targetIndex;
    }

    final scrollBehavior = ScrollConfiguration.of(context).copyWith(
      dragDevices: {PointerDeviceKind.touch, PointerDeviceKind.trackpad},
    );

    return MouseRegion(
      onEnter: (_) => isHovered.value = true,
      onExit: (_) => isHovered.value = false,
      child: Stack(
        children: [
          Positioned.fill(
            child: ScrollConfiguration(
              behavior: scrollBehavior,
              child: CarouselView(
                controller: controller,
                itemSnapping: true,
                itemExtent: itemExtent,
                padding: padding,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.all(Radius.circular(borderRadius)),
                ),
                onTap: onTap,
                onIndexChanged: onIndexChanged,
                children: children,
              ),
            ),
          ),
          Positioned(
            left: 12,
            top: 0,
            bottom: 0,
            child: Center(
              child: _AnimatedScrollArrowButton(
                icon: Symbols.chevron_left,
                isVisible: isHovered.value && currentIndex.value > 0,
                hiddenOffset: const Offset(-0.4, 0),
                onTap: () => scrollBy(-1),
              ),
            ),
          ),
          Positioned(
            right: 12,
            top: 0,
            bottom: 0,
            child: Center(
              child: _AnimatedScrollArrowButton(
                icon: Symbols.chevron_right,
                isVisible:
                    isHovered.value && currentIndex.value < itemCount - 1,
                hiddenOffset: const Offset(0.4, 0),
                onTap: () => scrollBy(1),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _AnimatedScrollArrowButton extends StatelessWidget {
  final IconData icon;
  final bool isVisible;
  final Offset hiddenOffset;
  final VoidCallback onTap;

  const _AnimatedScrollArrowButton({
    required this.icon,
    required this.isVisible,
    required this.hiddenOffset,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      ignoring: !isVisible,
      child: AnimatedSlide(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        offset: isVisible ? Offset.zero : hiddenOffset,
        child: AnimatedOpacity(
          duration: const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          opacity: isVisible ? 1 : 0,
          child: Material(
            color: Colors.black45,
            shape: const CircleBorder(),
            clipBehavior: Clip.antiAlias,
            child: InkWell(
              onTap: onTap,
              child: SizedBox(
                width: 40,
                height: 40,
                child: Icon(icon, color: Colors.white, size: 20),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _CloudFileListEntry extends HookConsumerWidget {
  final IDisplayableCloudFile file;
  final String heroTag;
  final bool isImage;
  final bool disableZoomIn;
  final VoidCallback? onTap;
  final SnPost? sourcePost;
  final bool embeddedInBubble;
  final bool disableInlinePreview;

  const _CloudFileListEntry({
    required this.file,
    required this.heroTag,
    required this.isImage,
    required this.disableZoomIn,
    this.onTap,
    this.sourcePost,
    this.embeddedInBubble = false,
    this.disableInlinePreview = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final dataSaving = ref.watch(
      appSettingsProvider.select((s) => s.dataSavingMode),
    );
    final showMature = useState(false);
    final showDataSaving = useState(!dataSaving);
    final lockedByDS = dataSaving && !showDataSaving.value;
    final lockedByMature = file.sensitiveMarks.isNotEmpty && !showMature.value;

    final fit = BoxFit.cover;

    Widget bg = const SizedBox.shrink();
    if (isImage) {
      if (file.blurhash != null && file.blurhash!.isNotEmpty) {
        bg = BlurHash(hash: file.blurhash!);
      } else {
        bg = const ColoredBox(color: Colors.black26);
      }
    }

    final bool fullyUnlocked = !lockedByDS && !lockedByMature;
    Widget fg = fullyUnlocked
        ? (isImage
              ? CloudFileWidget(
                  item: file,
                  heroTag: heroTag,
                  noBlurhash: true,
                  fit: fit,
                  useInternalGate: false,
                  sourcePost: sourcePost,
                )
              : CloudFileWidget(
                  item: file,
                  heroTag: heroTag,
                  fit: fit,
                  useInternalGate: false,
                  handleVideoTap: false,
                  sourcePost: sourcePost,
                  embeddedInBubble: embeddedInBubble,
                  disableInlinePreview: disableInlinePreview,
                ))
        : const SizedBox.shrink();

    Widget overlays = AnimatedSwitcher(
      duration: const Duration(milliseconds: 300),
      child: lockedByDS
          ? _DataSavingOverlay(key: const ValueKey('ds'))
          : (file.sensitiveMarks.isNotEmpty && !showMature.value
                ? _SensitiveOverlay(
                    key: const ValueKey('sensitive-blur'),
                    file: file,
                  )
                : const SizedBox.shrink(key: ValueKey('none'))),
    );

    Widget hideButton = const SizedBox.shrink();
    if (file.sensitiveMarks.isNotEmpty && showMature.value) {
      hideButton = Positioned(
        top: 3,
        left: 4,
        child: IconButton(
          iconSize: 16,
          constraints: const BoxConstraints(),
          icon: const Icon(
            Icons.visibility_off,
            color: Colors.white,
            shadows: [
              Shadow(
                color: Colors.black,
                blurRadius: 5.0,
                offset: Offset(1.0, 1.0),
              ),
            ],
          ),
          tooltip: 'Blur content',
          onPressed: () => showMature.value = false,
        ),
      );
    }

    final content = Stack(
      fit: isImage ? StackFit.expand : StackFit.passthrough,
      children: [
        if (isImage) Positioned.fill(child: bg),
        fg,
        if (lockedByDS || (file.sensitiveMarks.isNotEmpty && !showMature.value))
          Positioned.fill(child: overlays),
        hideButton,
      ],
    );

    return InkWell(
      borderRadius: const BorderRadius.all(Radius.circular(16)),
      onTap: () {
        if (lockedByDS) {
          showDataSaving.value = true;
        } else if (lockedByMature) {
          showMature.value = true;
        } else if (file.isFolder) {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            builder: (_) =>
                FolderContentsSheet(folderId: file.id, folderName: file.name),
          );
        } else {
          onTap?.call();
        }
      },
      child: content,
    );
  }
}

class _SensitiveOverlay extends StatelessWidget {
  final IDisplayableCloudFile file;

  const _SensitiveOverlay({required this.file, super.key});

  @override
  Widget build(BuildContext context) {
    return BackdropFilter(
      filter: ImageFilter.blur(sigmaX: 64, sigmaY: 64),
      child: Container(
        color: Colors.transparent,
        child: Center(
          child: _OverlayCard(
            icon: Icons.warning,
            title: file.sensitiveMarks
                .map(sensitiveCategoryLabel)
                .join(' · '),
            subtitle: 'contentWarning'.tr(),
            hint: 'tapToReveal'.tr(),
          ),
        ),
      ),
    );
  }
}

class _DataSavingOverlay extends StatelessWidget {
  const _DataSavingOverlay({super.key});

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: Colors.black38,
      child: Center(
        child: _OverlayCard(
          icon: Symbols.image,
          title: 'Data Saving Mode',
          subtitle: '',
          hint: 'Tap to Load',
        ),
      ),
    );
  }
}

class _OverlayCard extends StatelessWidget {
  final IconData icon;
  final String title;
  final String subtitle;
  final String hint;

  const _OverlayCard({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.hint,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.all(12),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: Colors.black54,
        borderRadius: BorderRadius.circular(12),
      ),
      constraints: const BoxConstraints(maxWidth: 280),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: Colors.white, size: 24),
          const Gap(4),
          Text(
            title,
            style: const TextStyle(
              color: Colors.white,
              fontWeight: FontWeight.w600,
            ),
            textAlign: TextAlign.center,
          ),
          Text(
            subtitle,
            style: const TextStyle(color: Colors.white, fontSize: 13),
          ),
          const Gap(4),
          Text(hint, style: const TextStyle(color: Colors.white, fontSize: 11)),
        ],
      ),
    );
  }
}
