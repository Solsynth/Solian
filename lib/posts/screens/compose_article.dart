import 'dart:async';
import 'dart:math' as math;

import 'package:desktop_drop/desktop_drop.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/database.dart';
import 'package:island/posts/screens/post_detail.dart';
import 'package:island/posts/compose.dart';
import 'package:island/posts/compose_storage_db.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/posts/widgets/compose/compose_attachments.dart';
import 'package:island/posts/widgets/compose/compose_embed_previews.dart';
import 'package:island/posts/widgets/compose/compose_form_fields.dart';
import 'package:island/posts/widgets/compose/compose_metadata_bar.dart';
import 'package:island/posts/widgets/compose/compose_settings_sheet.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/posts/widgets/compose/compose_state_utils.dart';
import 'package:island/posts/widgets/compose/compose_toolbar.dart';
import 'package:island/posts/widgets/compose/publishers_modal.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:island/posts/widgets/compose/article_responsive_sidebar.dart';
import 'package:island/stickers/widgets/stickers/sticker_picker.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

@RoutePage()
class ArticleEditScreen extends HookConsumerWidget {
  final String id;
  const ArticleEditScreen({super.key, @PathParam("id") required this.id});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final post = ref.watch(postProvider(id));
    return post.when(
      data: (post) => ArticleComposeScreen(originalPost: post),
      loading: () => AppScaffold(
        appBar: AppBar(leading: const AutoLeadingButton()),
        body: const Center(child: CircularProgressIndicator()),
      ),
      error: (e, _) => AppScaffold(
        appBar: AppBar(leading: const AutoLeadingButton()),
        body: Text('Error: $e', textAlign: TextAlign.center),
      ),
    );
  }
}

class _ArticlePreviewPane extends HookWidget {
  final ComposeState state;
  final ThemeData theme;
  final ColorScheme colorScheme;

  const _ArticlePreviewPane({
    required this.state,
    required this.theme,
    required this.colorScheme,
  });

  @override
  Widget build(BuildContext context) {
    final title = useValueListenable(state.titleController);
    final description = useValueListenable(state.descriptionController);
    final content = useValueListenable(state.contentController);
    final attachments = useValueListenable(state.attachments);

    final widgetItem = SingleChildScrollView(
      padding: const EdgeInsets.symmetric(vertical: 24, horizontal: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (title.text.isNotEmpty) ...[
            Text(
              title.text,
              style: theme.textTheme.headlineSmall?.copyWith(
                fontWeight: FontWeight.bold,
              ),
            ),
            const Gap(20),
          ],
          if (description.text.isNotEmpty) ...[
            Text(
              description.text,
              style: theme.textTheme.bodyLarge?.copyWith(
                color: colorScheme.onSurface.withOpacity(0.7),
              ),
            ),
            const Gap(20),
          ],
          if (content.text.isNotEmpty)
            MarkdownTextContent(
              content: content.text,
              textStyle: theme.textTheme.bodyMedium,
              attachments: attachments
                  .where((e) => e.isOnCloud)
                  .map((e) => e.data as IDisplayableCloudFile)
                  .toList(),
            ),
        ],
      ),
    );

    if (isWideScreen(context)) {
      return Align(alignment: Alignment.topLeft, child: widgetItem);
    }

    return Container(
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      margin: const EdgeInsets.symmetric(vertical: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: colorScheme.surfaceContainerLowest,
              borderRadius: const BorderRadius.vertical(
                top: Radius.circular(SolRadius.card),
              ),
            ),
            child: Row(
              children: [
                Icon(Symbols.preview, size: 20),
                const Gap(8),
                Text('preview'.tr(), style: theme.textTheme.titleMedium),
              ],
            ),
          ),
          Expanded(child: widgetItem),
        ],
      ),
    );
  }
}

@RoutePage()
class ArticleComposeScreen extends HookConsumerWidget {
  final SnPost? originalPost;
  final PostComposeInitialState? initialState;

  const ArticleComposeScreen({super.key, this.originalPost, this.initialState});

  static const int _articlePostType = 1;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final database = ref.read(databaseProvider);
    final state = useMemoized(
      () => ComposeLogic.createState(
        originalPost: originalPost,
        cloudDraftId: initialState?.cloudDraftId,
        postType: 1, // Article type
      ),
      [originalPost, initialState?.cloudDraftId],
    );

    // Start auto-save when component mounts
    useEffect(() {
      Timer? autoSaveTimer;
      if (originalPost == null) {
        // Only auto-save for new articles, not edits
        autoSaveTimer = Timer.periodic(const Duration(seconds: 3), (_) {
          ComposeLogic.saveDraftWithoutUploadWithDatabase(database, state);
        });
      }
      return () {
        // Stop auto-save first to prevent race conditions
        state.stopAutoSave();
        // Save final draft before disposing
        if (originalPost == null) {
          ComposeLogic.saveDraftWithoutUploadWithDatabase(database, state);
        }
        ComposeLogic.dispose(state);
        autoSaveTimer?.cancel();
      };
    }, [database, state]);

    final showPreview = useState(false);
    final showSidebar = useState(false);
    // Owned here so the expanded picker can live in the unified bottom dock,
    // beside the embeds and attachments.
    final stickersExpanded = useState(false);

    // Initialize publisher once when data is available; never overrides an
    // existing publisher (e.g. the one loaded from the original post).
    ComposeStateUtils.usePublisherInitialization(ref, state);

    // Load initial state if provided (for sharing functionality)
    useEffect(() {
      if (initialState != null) {
        state.titleController.text = initialState!.title ?? '';
        state.descriptionController.text = initialState!.description ?? '';
        state.contentController.text = initialState!.content ?? '';
        if (initialState!.visibility != null) {
          state.visibility.value = initialState!.visibility!;
        }
        if (initialState!.attachments.isNotEmpty) {
          state.attachments.value = List.from(initialState!.attachments);
        }
      }
      return null;
    }, [initialState]);

    final stateNotifier = ComposeStateUtils.useStateNotifier(state);
    useListenable(stateNotifier);

    // Boot the block editor from the (possibly restored) content markdown.
    ComposeStateUtils.useEditorBootstrap(state);

    final restorePrompted = useState(false);

    // Prompt restore if available (only for new articles)
    useEffect(() {
      if (restorePrompted.value ||
          originalPost != null ||
          initialState != null) {
        return null;
      }
      final latestDraft = ref
          .read(composeStorageProvider.notifier)
          .getLatestDraftByType(_articlePostType);
      if (latestDraft == null) return null;
      final hasMeaningfulContent =
          latestDraft.content?.trim().isNotEmpty == true ||
          latestDraft.title?.trim().isNotEmpty == true ||
          latestDraft.description?.trim().isNotEmpty == true ||
          latestDraft.attachments.isNotEmpty;
      if (!hasMeaningfulContent) return null;

      restorePrompted.value = true;
      WidgetsBinding.instance.addPostFrameCallback((_) async {
        final shouldRestore = await showDialog<bool>(
          context: context,
          useRootNavigator: true,
          builder: (context) => AlertDialog(
            content: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 520),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'restoreDraftTitle'.tr(),
                    style: Theme.of(context).textTheme.titleLarge,
                  ),
                  const Gap(12),
                  Text('restoreDraftMessage'.tr()),
                ],
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(false),
                child: Text('no'.tr()),
              ),
              TextButton(
                onPressed: () => Navigator.of(context).pop(true),
                child: Text('yes'.tr()),
              ),
            ],
          ),
        );

        if (shouldRestore == true) {
          if (latestDraft.draftedAt != null) {
            state.cloudDraftId.value = latestDraft.id;
          }
          state.titleController.text = latestDraft.title ?? '';
          state.descriptionController.text = latestDraft.description ?? '';
          state.contentController.text = latestDraft.content ?? '';
          state.visibility.value = latestDraft.visibility;
          if (latestDraft.attachments.isNotEmpty) {
            state.attachments.value = latestDraft.attachments
                .map((e) => UniversalFile.fromAttachment(e))
                .toList();
          }
          await ref
              .read(composeStorageProvider.notifier)
              .deleteLocalDraft(latestDraft.id);
        }
      });
      return null;
    }, [originalPost, initialState, restorePrompted.value]);

    // Helper methods
    Widget buildEditorPane() {
      final hasPublisher = state.currentPublisher.value != null;
      final editorContent = Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 680),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Lifted audience controls: Publisher, Visibility, Realm, Schedule
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  SolSpace.xxl,
                  SolSpace.lg,
                  SolSpace.xxl,
                  SolSpace.sm,
                ),
                child: ComposeAudienceBar(state: state),
              ),
              Expanded(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(
                    SolSpace.xxl,
                    SolSpace.md,
                    SolSpace.xxl,
                    SolSpace.xxl,
                  ),
                  child: ComposeFormFields(
                    state: state,
                    showPublisherAvatar: false,
                    onPublisherTap: () {
                      showModalBottomSheet(
                        isScrollControlled: true,
                        context: context,
                        builder: (context) => const PublisherModal(),
                      ).then((value) {
                        if (value != null) {
                          state.currentPublisher.value = value;
                        }
                      });
                    },
                  ),
                ),
              ),
              // Lifted inline Tags & Categories (tags take main space,
              // categories pinned right)
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  SolSpace.xxl,
                  SolSpace.sm,
                  SolSpace.xxl,
                  SolSpace.md,
                ),
                child: ComposeInlineMetadataFields(
                  state: state,
                  enabled: hasPublisher,
                ),
              ),
            ],
          ),
        ),
      );

      // Add soft tonal card surface for mobile editor pane (no borders)
      if (!isWideScreen(context)) {
        return Container(
          decoration: BoxDecoration(
            color: colorScheme.surfaceContainerLow,
            borderRadius: SolRadius.cardRadius,
          ),
          margin: const EdgeInsets.symmetric(vertical: SolSpace.sm),
          child: editorContent,
        );
      }

      return editorContent;
    }

    final isDragging = useState(false);

    return PopScope(
      onPopInvoked: (_) {
        if (originalPost == null) {
          ComposeLogic.saveDraftWithoutUploadWithDatabase(database, state);
        }
      },
      child: DropTarget(
        onDragEntered: (_) => isDragging.value = true,
        onDragExited: (_) => isDragging.value = false,
        onDragDone: (details) {
          isDragging.value = false;
          final added = ComposeLogic.addDroppedFiles(ref, state, details.files);
          if (added > 0) {
            showSidebar.value = true;
          }
        },
        child: Stack(
          children: [
            AppScaffold(
              isNoBackground: false,
              appBar: AppBar(
                leading: const AutoLeadingButton(),
                title: ValueListenableBuilder<TextEditingValue>(
                  valueListenable: state.titleController,
                  builder: (context, titleValue, _) {
                    return AnimatedSwitcher(
                      duration: const Duration(milliseconds: 150),
                      switchInCurve: Curves.fastEaseInToSlowEaseOut,
                      switchOutCurve: Curves.fastEaseInToSlowEaseOut,
                      child: Text(
                        titleValue.text.isEmpty
                            ? 'postTitle'.tr()
                            : titleValue.text,
                        key: ValueKey(titleValue.text),
                        overflow: TextOverflow.ellipsis,
                      ),
                    );
                  },
                ),
                actions: [
                  IconButton(
                    icon: const Icon(Symbols.tune),
                    onPressed: () => showSidebar.value = !showSidebar.value,
                    tooltip: 'sidebar'.tr(),
                  ),
                  Tooltip(
                    message: 'togglePreview'.tr(),
                    child: IconButton(
                      icon: Icon(
                        showPreview.value
                            ? Symbols.preview_off
                            : Symbols.preview,
                      ),
                      onPressed: () => showPreview.value = !showPreview.value,
                    ),
                  ),
                  Padding(
                    padding: const EdgeInsets.only(
                      left: SolSpace.xs,
                      right: SolSpace.md,
                    ),
                    child: ValueListenableBuilder<bool>(
                      valueListenable: state.submitting,
                      builder: (context, submitting, _) {
                        final disabled =
                            submitting || state.currentPublisher.value == null;
                        return FilledButton.icon(
                          onPressed: disabled
                              ? null
                              : () => ComposeLogic.performAction(
                                  ref,
                                  state,
                                  context,
                                  originalPost: originalPost,
                                ),
                          style: FilledButton.styleFrom(
                            visualDensity: VisualDensity.compact,
                            padding: const EdgeInsets.symmetric(
                              horizontal: 14,
                              vertical: 8,
                            ),
                            minimumSize: const Size(0, 40),
                          ),
                          icon: submitting
                              ? SizedBox(
                                  width: 14,
                                  height: 14,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                    color: colorScheme.onPrimary,
                                  ),
                                )
                              : Icon(
                                  originalPost != null
                                      ? Symbols.check
                                      : Symbols.send,
                                  size: 16,
                                ),
                          label: Text(
                            originalPost != null
                                ? 'postUpdate'.tr()
                                : 'postPublish'.tr(),
                          ),
                        );
                      },
                    ),
                  ),
                ],
              ),
              body: LayoutBuilder(
                builder: (context, constraints) {
                  // Unified bottom dock: embeds, attachments and the expanded
                  // sticker picker share one scroll view on the toolbar's
                  // surface, capped to what the editor and toolbar leave
                  // behind so the screen never overflows.
                  const chromeReserve = 360.0;
                  const bandPadding = SolSpace.sm;
                  const embedTileHeight = 48.0;
                  const stickerSectionHeight = 280.0;
                  final attachments = state.attachments.value;
                  final embedCount =
                      state.embeds.value.length +
                      (state.embedView.value != null ? 1 : 0);
                  final embedsHeight = embedCount == 0
                      ? 0.0
                      : embedCount * embedTileHeight +
                            (embedCount - 1) * SolSpace.xs;
                  final attachmentsHeight = attachments.isEmpty ? 0.0 : 160.0;
                  final hasCollapsedContent =
                      embedsHeight > 0 || attachmentsHeight > 0;
                  // No empty band when nothing is attached: the dock only
                  // exists for content (or the expanded picker).
                  final collapsedHeight = hasCollapsedContent
                      ? bandPadding * 2 +
                            embedsHeight +
                            (embedsHeight > 0 && attachmentsHeight > 0
                                ? SolSpace.sm
                                : 0.0) +
                            attachmentsHeight
                      : 0.0;
                  final desiredHeight =
                      collapsedHeight +
                      (stickersExpanded.value ? stickerSectionHeight : 0.0);
                  final maxBottomHeight = constraints.hasBoundedHeight
                      ? (constraints.maxHeight - chromeReserve).clamp(
                          0.0,
                          double.infinity,
                        )
                      : double.infinity;
                  final bottomHeight = math.min(desiredHeight, maxBottomHeight);
                  // Keep the picker aligned with the 680px editor column on
                  // wide windows instead of spreading across the whole dock.
                  final dockInset = math.max(
                    0.0,
                    (constraints.maxWidth - 680) / 2,
                  );

                  return Column(
                    children: [
                      Expanded(
                        child: ArticleResponsiveSidebar(
                          sidebarWidth: 480,
                          attachmentsContent: ArticleComposeAttachments(
                            state: state,
                            onAttachmentAdded: () => showSidebar.value = true,
                          ),
                          settingsContent: ComposeSettingsSheet(state: state),
                          showSidebar: showSidebar,
                          mainContent: Padding(
                            padding: const EdgeInsets.only(left: 16, right: 16),
                            child: AnimatedSwitcher(
                              duration: const Duration(milliseconds: 250),
                              switchInCurve: Curves.easeOutCubic,
                              switchOutCurve: Curves.easeOutCubic,
                              transitionBuilder:
                                  (Widget child, Animation<double> animation) {
                                    final isWide = isWideScreen(context);
                                    if (isWide) {
                                      // Desktop: scale animation
                                      return ScaleTransition(
                                        scale:
                                            Tween<double>(
                                              begin: 0.95,
                                              end: 1.0,
                                            ).animate(
                                              CurvedAnimation(
                                                parent: animation,
                                                curve: Curves.easeOutCubic,
                                              ),
                                            ),
                                        child: child,
                                      );
                                    } else {
                                      // Mobile: horizontal slide animation
                                      return SlideTransition(
                                        position:
                                            Tween<Offset>(
                                              begin: const Offset(0.05, 0),
                                              end: Offset.zero,
                                            ).animate(
                                              CurvedAnimation(
                                                parent: animation,
                                                curve: Curves.easeOutCubic,
                                              ),
                                            ),
                                        child: child,
                                      );
                                    }
                                  },
                              child: isWideScreen(context)
                                  ? Row(
                                      spacing: 16,
                                      children: [
                                        Expanded(child: buildEditorPane()),
                                        if (showPreview.value)
                                          Expanded(
                                            child: _ArticlePreviewPane(
                                              state: state,
                                              theme: theme,
                                              colorScheme: colorScheme,
                                            ),
                                          ),
                                      ],
                                    )
                                  : Container(
                                      key: ValueKey(
                                        'narrow-${showPreview.value}',
                                      ),
                                      child: showPreview.value
                                          ? _ArticlePreviewPane(
                                              state: state,
                                              theme: theme,
                                              colorScheme: colorScheme,
                                            )
                                          : buildEditorPane(),
                                    ),
                            ),
                          ),
                        ),
                      ),

                      // Unified bottom dock (embeds + attachments + stickers)
                      if (bottomHeight > 0)
                        AnimatedSize(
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
                                  if (embedCount > 0)
                                    SliverPadding(
                                      padding: EdgeInsets.fromLTRB(
                                        SolSpace.xxl,
                                        bandPadding,
                                        SolSpace.xxl,
                                        0,
                                      ),
                                      sliver: SliverToBoxAdapter(
                                        child: Center(
                                          child: ConstrainedBox(
                                            constraints: const BoxConstraints(
                                              maxWidth: 680,
                                            ),
                                            child: ComposeEmbedPreviews(
                                              state: state,
                                            ),
                                          ),
                                        ),
                                      ),
                                    ),
                                  if (attachments.isNotEmpty)
                                    SliverPadding(
                                      padding: EdgeInsets.fromLTRB(
                                        SolSpace.xxl,
                                        embedCount > 0
                                            ? SolSpace.sm
                                            : bandPadding,
                                        SolSpace.xxl,
                                        bandPadding,
                                      ),
                                      sliver: SliverToBoxAdapter(
                                        child: Center(
                                          child: ConstrainedBox(
                                            constraints: const BoxConstraints(
                                              maxWidth: 680,
                                            ),
                                            child: ComposeAttachments(
                                              state: state,
                                              isCompact: true,
                                              horizontalStrip: true,
                                            ),
                                          ),
                                        ),
                                      ),
                                    ),
                                  if (stickersExpanded.value)
                                    SliverPadding(
                                      padding: EdgeInsets.symmetric(
                                        horizontal: dockInset,
                                      ),
                                      sliver: StickerPickerEmbeddedSliver(
                                        onPick: (pack, sticker) {
                                          state.insertContent(
                                            ':${pack.prefix}+${sticker.slug}:',
                                          );
                                        },
                                        onLongPress: (pack, sticker) {
                                          state.insertContent(
                                            ':${pack.prefix}+${sticker.slug}:',
                                          );
                                        },
                                      ),
                                    ),
                                ],
                              ),
                            ),
                          ),
                        ),

                      // Bottom toolbar
                      ComposeToolbar(
                        state: state,
                        originalPost: originalPost,
                        onAttachmentAdded: () => showSidebar.value = true,
                        stickersExpanded: stickersExpanded.value,
                        onToggleStickers: () =>
                            stickersExpanded.value = !stickersExpanded.value,
                      ),
                    ],
                  );
                },
              ),
            ),
            if (isDragging.value)
              Positioned.fill(
                child: IgnorePointer(
                  child: Container(
                    color: Theme.of(
                      context,
                    ).colorScheme.primaryContainer.withOpacity(0.9),
                    child: Center(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Symbols.upload_file,
                            size: 64,
                            color: Theme.of(context).colorScheme.primary,
                          ),
                          const Gap(16),
                          Text(
                            'dropFilesHere'.tr(),
                            style: Theme.of(context).textTheme.titleLarge
                                ?.copyWith(
                                  color: Theme.of(context).colorScheme.primary,
                                  fontWeight: FontWeight.bold,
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
      ),
    );
  }
}
