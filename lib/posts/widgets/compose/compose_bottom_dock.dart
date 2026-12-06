import 'dart:math' as math;

import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/theme.dart';
import 'package:island/posts/widgets/compose/compose_attachments.dart';
import 'package:island/posts/widgets/compose/compose_embed_previews.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/stickers/widgets/stickers/sticker_picker.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

/// Unified bottom dock shared by post and article composers.
///
/// Houses collapsible embed previews and the attachment strip alongside the
/// expandable sticker picker inside a single scroll view on the toolbar's
/// surface, bounded by [maxHeight] so the writing area never overflows.
class ComposeBottomDock extends HookConsumerWidget {
  final ComposeState state;
  final bool stickersExpanded;
  final double maxHeight;
  final double horizontalPadding;
  final double? maxContentWidth;
  final double stickerHorizontalInset;

  const ComposeBottomDock({
    super.key,
    required this.state,
    required this.stickersExpanded,
    required this.maxHeight,
    this.horizontalPadding = SolSpace.xxl,
    this.maxContentWidth = 680,
    this.stickerHorizontalInset = 0,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final colorScheme = Theme.of(context).colorScheme;
    final attachments = useValueListenable(state.attachments);
    final attachmentProgress = useValueListenable(state.attachmentProgress);
    final embeds = useValueListenable(state.embeds);
    final embedView = useValueListenable(state.embedView);

    final embedCount = embeds.length + (embedView != null ? 1 : 0);
    final hasTrayContent = embedCount > 0 || attachments.isNotEmpty;

    final trayExpanded = useState(true);
    final prevAttachmentCount = useRef(attachments.length);
    final prevEmbedCount = useRef(embedCount);

    // Auto-expand the tray whenever the user adds a new attachment or embed
    // so the newly attached item is immediately visible.
    useEffect(() {
      if (attachments.length > prevAttachmentCount.value ||
          embedCount > prevEmbedCount.value) {
        trayExpanded.value = true;
      }
      prevAttachmentCount.value = attachments.length;
      prevEmbedCount.value = embedCount;
      return null;
    }, [attachments.length, embedCount]);

    const headerHeight = 36.0;
    const bandPadding = SolSpace.sm;
    const embedTileHeight = 48.0;
    const stickerSectionHeight = 280.0;

    final embedsHeight = embedCount == 0
        ? 0.0
        : embedCount * embedTileHeight + (embedCount - 1) * SolSpace.xs;
    final attachmentsHeight = attachments.isEmpty ? 0.0 : 160.0;

    final trayBodyHeight = (hasTrayContent && trayExpanded.value)
        ? bandPadding +
              embedsHeight +
              (embedsHeight > 0 && attachmentsHeight > 0 ? SolSpace.sm : 0.0) +
              attachmentsHeight +
              bandPadding
        : 0.0;

    final trayHeight = hasTrayContent ? headerHeight + trayBodyHeight : 0.0;
    final desiredHeight =
        trayHeight + (stickersExpanded ? stickerSectionHeight : 0.0);
    final bottomHeight = math.min(desiredHeight, maxHeight);

    if (bottomHeight <= 0) {
      return const SizedBox.shrink();
    }

    Widget constrainContent(Widget child) {
      if (maxContentWidth == null) return child;
      return Center(
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: maxContentWidth!),
          child: child,
        ),
      );
    }

    return AnimatedSize(
      duration: const Duration(milliseconds: 220),
      curve: Curves.easeOutCubic,
      alignment: Alignment.bottomCenter,
      child: SizedBox(
        height: bottomHeight,
        child: Material(
          elevation: 0,
          color: colorScheme.surfaceContainer,
          child: CustomScrollView(
            physics: const ClampingScrollPhysics(),
            slivers: [
              if (hasTrayContent)
                SliverToBoxAdapter(
                  child: constrainContent(
                    _ComposeTrayHeader(
                      embedCount: embedCount,
                      attachmentCount: attachments.length,
                      isUploading: attachmentProgress.isNotEmpty,
                      expanded: trayExpanded.value,
                      horizontalPadding: horizontalPadding,
                      onToggle: () => trayExpanded.value = !trayExpanded.value,
                    ),
                  ),
                ),
              if (hasTrayContent && trayExpanded.value && embedCount > 0)
                SliverPadding(
                  padding: EdgeInsets.fromLTRB(
                    horizontalPadding,
                    bandPadding,
                    horizontalPadding,
                    attachments.isEmpty ? bandPadding : 0,
                  ),
                  sliver: SliverToBoxAdapter(
                    child: constrainContent(ComposeEmbedPreviews(state: state)),
                  ),
                ),
              if (hasTrayContent &&
                  trayExpanded.value &&
                  attachments.isNotEmpty)
                SliverPadding(
                  padding: EdgeInsets.fromLTRB(
                    horizontalPadding,
                    embedCount > 0 ? SolSpace.sm : bandPadding,
                    horizontalPadding,
                    bandPadding,
                  ),
                  sliver: SliverToBoxAdapter(
                    child: constrainContent(
                      ComposeAttachments(
                        state: state,
                        isCompact: true,
                        horizontalStrip: true,
                      ),
                    ),
                  ),
                ),
              if (stickersExpanded)
                SliverPadding(
                  padding: EdgeInsets.symmetric(
                    horizontal: stickerHorizontalInset,
                  ),
                  sliver: StickerPickerEmbeddedSliver(
                    onPick: (pack, sticker) {
                      state.insertContent(':${pack.prefix}+${sticker.slug}:');
                    },
                    onLongPress: (pack, sticker) {
                      state.insertContent(':${pack.prefix}+${sticker.slug}:');
                    },
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ComposeTrayHeader extends StatelessWidget {
  final int embedCount;
  final int attachmentCount;
  final bool isUploading;
  final bool expanded;
  final double horizontalPadding;
  final VoidCallback onToggle;

  const _ComposeTrayHeader({
    required this.embedCount,
    required this.attachmentCount,
    required this.isUploading,
    required this.expanded,
    required this.horizontalPadding,
    required this.onToggle,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final labelStyle = theme.textTheme.labelMedium?.copyWith(
      color: colorScheme.onSurfaceVariant,
      fontWeight: FontWeight.w500,
    );

    return Tooltip(
      message: expanded ? 'collapse'.tr() : 'expand'.tr(),
      child: InkWell(
        onTap: onToggle,
        child: SizedBox(
          height: 36,
          child: Padding(
            padding: EdgeInsets.symmetric(horizontal: horizontalPadding),
            child: Row(
              children: [
                if (embedCount > 0) ...[
                  Icon(Symbols.widgets, size: 15, color: colorScheme.primary),
                  const Gap(SolSpace.xs),
                  Text('hasEmbeds'.plural(embedCount), style: labelStyle),
                ],
                if (embedCount > 0 && attachmentCount > 0) ...[
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: SolSpace.sm,
                    ),
                    child: Text(
                      '·',
                      style: labelStyle?.copyWith(
                        color: colorScheme.onSurfaceVariant.withValues(
                          alpha: 0.6,
                        ),
                      ),
                    ),
                  ),
                ],
                if (attachmentCount > 0) ...[
                  Icon(
                    Symbols.attach_file,
                    size: 15,
                    color: colorScheme.primary,
                  ),
                  const Gap(SolSpace.xs),
                  Text(
                    'hasAttachments'.plural(attachmentCount),
                    style: labelStyle,
                  ),
                ],
                if (isUploading) ...[
                  const Gap(SolSpace.sm),
                  SizedBox(
                    width: 12,
                    height: 12,
                    child: CircularProgressIndicator(
                      strokeWidth: 1.8,
                      color: colorScheme.primary,
                    ),
                  ),
                ],
                const Spacer(),
                AnimatedRotation(
                  turns: expanded ? 0.0 : 0.5,
                  duration: const Duration(milliseconds: 180),
                  curve: Curves.easeOutCubic,
                  child: Icon(
                    Symbols.keyboard_arrow_down,
                    size: 18,
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
