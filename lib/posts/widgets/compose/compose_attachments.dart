import 'package:desktop_drop/desktop_drop.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/shared/widgets/attachment_uploader.dart';
import 'package:island/core/widgets/content/attachment_preview.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// A reusable widget for displaying attachments in compose screens.
/// Supports both grid and list layouts based on screen width.
class ComposeAttachments extends ConsumerWidget {
  final ComposeState state;
  final bool isCompact;

  /// When true, renders attachments as a fixed-height horizontal strip suited
  /// to sit pinned above the compose toolbar.
  final bool horizontalStrip;

  const ComposeAttachments({
    super.key,
    required this.state,
    this.isCompact = false,
    this.horizontalStrip = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (state.attachments.value.isEmpty) {
      return const SizedBox.shrink();
    }

    if (horizontalStrip) {
      return _buildHorizontalStrip(context, ref);
    }

    return LayoutBuilder(
      builder: (context, constraints) {
        final isWide = isWideScreen(context);
        return isWide ? _buildWideGrid(ref) : _buildNarrowList(ref);
      },
    );
  }

  Widget _buildHorizontalStrip(BuildContext context, WidgetRef ref) {
    final attachments = state.attachments.value;
    final platform = Theme.of(context).platform;
    final isDesktop =
        platform == TargetPlatform.macOS ||
        platform == TargetPlatform.windows ||
        platform == TargetPlatform.linux;

    return SizedBox(
      height: 160,
      child: ReorderableListView.builder(
        scrollDirection: Axis.horizontal,
        buildDefaultDragHandles: false,
        itemCount: attachments.length,
        onReorder: (oldIndex, newIndex) =>
            ComposeLogic.reorderAttachment(state, oldIndex, newIndex),
        proxyDecorator: (child, index, animation) {
          return AnimatedBuilder(
            animation: animation,
            builder: (context, child) {
              final t = Curves.easeInOut.transform(animation.value);
              final scale = 1.0 + 0.04 * t;
              return Transform.scale(
                scale: scale,
                child: Material(
                  elevation: 6 * t,
                  color: Colors.transparent,
                  borderRadius: BorderRadius.circular(12),
                  child: child,
                ),
              );
            },
            child: child,
          );
        },
        itemBuilder: (context, idx) {
          final tile = Padding(
            padding: EdgeInsets.only(right: idx < attachments.length - 1 ? 12 : 0),
            child: SizedBox(
              width: 160,
              height: 160,
              child: _buildAttachmentItem(
                ref,
                idx,
                isCompact: true,
                enableMoveButtons: false,
              ),
            ),
          );

          final key = ObjectKey(attachments[idx]);
          return isDesktop
              ? ReorderableDragStartListener(
                  key: key,
                  index: idx,
                  child: MouseRegion(
                    cursor: SystemMouseCursors.grab,
                    child: tile,
                  ),
                )
              : ReorderableDelayedDragStartListener(
                  key: key,
                  index: idx,
                  child: tile,
                );
        },
      ),
    );
  }

  Widget _buildWideGrid(WidgetRef ref) {
    return GridView.builder(
      shrinkWrap: true,
      padding: EdgeInsets.zero,
      physics: const NeverScrollableScrollPhysics(),
      gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: 2,
        crossAxisSpacing: 8,
        mainAxisSpacing: 8,
      ),
      itemCount: state.attachments.value.length,
      itemBuilder: (context, idx) {
        return _buildAttachmentItem(ref, idx, isCompact: true);
      },
    );
  }

  Widget _buildNarrowList(WidgetRef ref) {
    return Column(
      children: [
        for (var idx = 0; idx < state.attachments.value.length; idx++)
          Container(
            margin: const EdgeInsets.only(bottom: 8),
            child: _buildAttachmentItem(ref, idx, isCompact: false),
          ),
      ],
    );
  }

  Widget _buildAttachmentItem(
    WidgetRef ref,
    int idx, {
    required bool isCompact,
    bool enableMoveButtons = true,
  }) {
    final progressMap = state.attachmentProgress.value;
    final isArticle = state.postType == 1;

    Widget buildPreview(String? thumbnailId) {
      return AttachmentPreview(
        isCompact: isCompact,
        // The composer's attachment band is painted on the toolbar's
        // `surfaceContainer`; the tile steps up to `surfaceContainerHigh` so it
        // reads as a card instead of blending into the band.
        bordered: true,
        item: state.attachments.value[idx],
        progress: progressMap[idx],
        isUploading: progressMap.containsKey(idx),
        thumbnailId: isArticle ? thumbnailId : null,
        onSetThumbnail: isArticle
            ? (id) => ComposeLogic.setThumbnail(state, id)
            : null,
        onInsert: isArticle
            ? () => ComposeLogic.insertAttachment(ref, state, idx)
            : null,
        onRequestUpload: () async {
          final config = await showAttachmentUploaderModal(
            ref: ref,
            state: state,
            index: idx,
          );
          if (config != null) {
            await ComposeLogic.uploadAttachment(
              ref,
              state,
              idx,
              poolId: config.poolId,
              imageCompressionEnabled: config.imageCompressionEnabled,
              imageCompressionQuality: config.imageCompressionQuality,
            );
          }
        },
        onCancelUpload: () =>
            ComposeLogic.cancelAttachmentUpload(ref, state, idx),
        onDelete: () => ComposeLogic.deleteAttachment(ref, state, idx),
        onUpdate: (value) =>
            ComposeLogic.updateAttachment(ref, state, value, idx),
        onMove: (!enableMoveButtons || isArticle)
            ? null
            : (delta) {
                state.attachments.value = ComposeLogic.moveAttachment(
                  state.attachments.value,
                  idx,
                  delta,
                );
              },
      );
    }

    if (!isArticle) {
      return buildPreview(null);
    }

    return ValueListenableBuilder<String?>(
      valueListenable: state.thumbnailId,
      builder: (context, thumbnailId, _) => buildPreview(thumbnailId),
    );
  }
}

class ArticleComposeAttachments extends HookConsumerWidget {
  final ComposeState state;
  final EdgeInsets? padding;
  final VoidCallback? onAttachmentAdded;

  const ArticleComposeAttachments({
    super.key,
    required this.state,
    this.padding,
    this.onAttachmentAdded,
  });

  Future<void> _handleDroppedFiles(
    WidgetRef ref,
    DropDoneDetails details,
    ComposeState state,
  ) async {
    final added = ComposeLogic.addDroppedFiles(ref, state, details.files);
    if (added > 0) {
      onAttachmentAdded?.call();
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Padding(
      padding: padding ?? EdgeInsets.all(16),
      child: ValueListenableBuilder<String?>(
        valueListenable: state.thumbnailId,
        builder: (context, thumbnailId, _) {
          return ValueListenableBuilder<List<UniversalFile>>(
            valueListenable: state.attachments,
            builder: (context, attachments, _) {
              return HookBuilder(
                builder: (context) {
                  final isDragging = useState(false);
                  return DropTarget(
                    onDragDone: (details) async =>
                        await _handleDroppedFiles(ref, details, state),
                    onDragEntered: (details) => isDragging.value = true,
                    onDragExited: (details) => isDragging.value = false,
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 200),
                      curve: Curves.easeOut,
                      decoration: isDragging.value
                          ? BoxDecoration(
                              border: Border.all(
                                color: Theme.of(context).colorScheme.primary,
                                width: 2,
                              ),
                              borderRadius: BorderRadius.circular(12),
                            )
                          : null,
                      child: Padding(
                        padding: isDragging.value
                            ? const EdgeInsets.all(8)
                            : EdgeInsets.zero,
                        child: attachments.isEmpty
                            ? AnimatedContainer(
                                duration: const Duration(milliseconds: 200),
                                curve: Curves.easeOut,
                                width: double.infinity,
                                height: 200,
                                decoration: BoxDecoration(
                                  color: Theme.of(context)
                                      .colorScheme
                                      .surfaceContainerHighest
                                      .withOpacity(0.3),
                                  border: Border.all(
                                    color: Theme.of(
                                      context,
                                    ).colorScheme.outline.withOpacity(0.5),
                                    width: 1,
                                  ),
                                  borderRadius: BorderRadius.circular(12),
                                ),
                                child: Column(
                                  mainAxisAlignment: MainAxisAlignment.center,
                                  children: [
                                    Icon(
                                      Symbols.upload,
                                      size: 48,
                                      color: Theme.of(
                                        context,
                                      ).colorScheme.onSurfaceVariant,
                                    ),
                                    const SizedBox(height: 16),
                                    Text(
                                      'dropFilesHere',
                                      style: Theme.of(context)
                                          .textTheme
                                          .titleMedium
                                          ?.copyWith(
                                            color: Theme.of(
                                              context,
                                            ).colorScheme.onSurfaceVariant,
                                          ),
                                    ).tr(),
                                    const SizedBox(height: 8),
                                    Text(
                                      'dragAndDropToAttach',
                                      style: Theme.of(context)
                                          .textTheme
                                          .bodySmall
                                          ?.copyWith(
                                            color: Theme.of(context)
                                                .colorScheme
                                                .onSurfaceVariant
                                                .withOpacity(0.7),
                                          ),
                                    ).tr(),
                                  ],
                                ),
                              )
                            : ValueListenableBuilder<Map<int, double?>>(
                                valueListenable: state.attachmentProgress,
                                builder: (context, progressMap, _) {
                                  return Wrap(
                                    runSpacing: 8,
                                    spacing: 8,
                                    children: [
                                      for (
                                        var idx = 0;
                                        idx < attachments.length;
                                        idx++
                                      )
                                        _AnimatedAttachmentItem(
                                          index: idx,
                                          item: attachments[idx],
                                          progress: progressMap[idx],
                                          isUploading: progressMap.containsKey(
                                            idx,
                                          ),
                                          thumbnailId: thumbnailId,
                                          onSetThumbnail: (id) =>
                                              ComposeLogic.setThumbnail(
                                                state,
                                                id,
                                              ),
                                          onRequestUpload: () async {
                                            final config =
                                                await showAttachmentUploaderModal(
                                                  ref: ref,
                                                  state: state,
                                                  index: idx,
                                                );
                                            if (config != null) {
                                              await ComposeLogic.uploadAttachment(
                                                ref,
                                                state,
                                                idx,
                                                poolId: config.poolId,
                                                imageCompressionEnabled: config
                                                    .imageCompressionEnabled,
                                                imageCompressionQuality: config
                                                    .imageCompressionQuality,
                                              );
                                            }
                                          },
                                          onCancelUpload: () =>
                                              ComposeLogic.cancelAttachmentUpload(
                                                ref,
                                                state,
                                                idx,
                                              ),
                                          onUpdate: (value) =>
                                              ComposeLogic.updateAttachment(
                                                ref,
                                                state,
                                                value,
                                                idx,
                                              ),
                                          onDelete: () =>
                                              ComposeLogic.deleteAttachment(
                                                ref,
                                                state,
                                                idx,
                                              ),
                                          onInsert: () =>
                                              ComposeLogic.insertAttachment(
                                                ref,
                                                state,
                                                idx,
                                              ),
                                        ),
                                    ],
                                  );
                                },
                              ),
                      ),
                    ),
                  );
                },
              );
            },
          );
        },
      ),
    );
  }
}

class _AnimatedAttachmentItem extends HookWidget {
  final int index;
  final UniversalFile item;
  final double? progress;
  final bool isUploading;
  final String? thumbnailId;
  final Function(String?) onSetThumbnail;
  final VoidCallback onRequestUpload;
  final VoidCallback onCancelUpload;
  final Function(UniversalFile) onUpdate;
  final VoidCallback onDelete;
  final VoidCallback onInsert;

  const _AnimatedAttachmentItem({
    required this.index,
    required this.item,
    required this.progress,
    required this.isUploading,
    required this.thumbnailId,
    required this.onSetThumbnail,
    required this.onRequestUpload,
    required this.onCancelUpload,
    required this.onUpdate,
    required this.onDelete,
    required this.onInsert,
  });

  @override
  Widget build(BuildContext context) {
    final animationController = useAnimationController(
      duration: const Duration(milliseconds: 300),
    );

    final fadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(parent: animationController, curve: Curves.easeOut),
    );

    final slideAnimation =
        Tween<Offset>(begin: const Offset(0, 0.1), end: Offset.zero).animate(
          CurvedAnimation(
            parent: animationController,
            curve: Curves.easeOutCubic,
          ),
        );

    useEffect(() {
      final delay = Duration(milliseconds: 50 * index);
      Future.delayed(delay, () {
        animationController.forward();
      });
      return null;
    }, [index]);

    return FadeTransition(
      opacity: fadeAnimation,
      child: SlideTransition(
        position: slideAnimation,
        child: AttachmentPreview(
          isCompact: true,
          item: item,
          progress: progress,
          isUploading: isUploading,
          thumbnailId: thumbnailId,
          onSetThumbnail: onSetThumbnail,
          onRequestUpload: onRequestUpload,
          onCancelUpload: onCancelUpload,
          onUpdate: onUpdate,
          onDelete: onDelete,
          onInsert: onInsert,
          bordered: true,
        ),
      ),
    );
  }
}
