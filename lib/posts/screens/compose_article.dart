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
import 'package:island/posts/widgets/compose/compose_bottom_dock.dart';
import 'package:island/posts/widgets/compose/compose_form_fields.dart';
import 'package:island/posts/widgets/compose/compose_metadata_bar.dart';
import 'package:island/posts/widgets/compose/compose_settings_sheet.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/posts/widgets/compose/compose_state_utils.dart';
import 'package:island/posts/widgets/compose/compose_toolbar.dart';
import 'package:island/posts/widgets/compose/publishers_modal.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:island_editor/island_editor.dart';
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
      child: SelectionArea(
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
                isSelectable: true,
                textStyle:
                    (theme.textTheme.bodyLarge ?? const TextStyle(fontSize: 16))
                        .copyWith(fontSize: 16, height: 1.6),
                attachments: attachments
                    .where((e) => e.isOnCloud)
                    .map((e) => e.data as IDisplayableCloudFile)
                    .toList(),
              ),
          ],
        ),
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
  static const double _articleMaxWidth = 840;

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
    final zenMode = useState(false);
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
      final isZen = zenMode.value;
      final isWide = isWideScreen(context);
      final editorContent = Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: _articleMaxWidth),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Lifted audience controls: Publisher, Visibility, Realm, Schedule
              AnimatedSize(
                duration: const Duration(milliseconds: 220),
                curve: Curves.easeOutCubic,
                child: isZen
                    ? const SizedBox.shrink()
                    : Padding(
                        padding: const EdgeInsets.fromLTRB(
                          SolSpace.xxl,
                          SolSpace.lg,
                          SolSpace.xxl,
                          SolSpace.sm,
                        ),
                        child: ComposeAudienceBar(state: state),
                      ),
              ),
              Expanded(
                child: Padding(
                  padding: EdgeInsets.fromLTRB(
                    SolSpace.lg,
                    isZen ? SolSpace.xxl : SolSpace.md,
                    SolSpace.lg,
                    SolSpace.md,
                  ),
                  child: ComposeFormFields(
                    key: const ValueKey('article-compose-fields'),
                    state: state,
                    showPublisherAvatar: false,
                    expandContent: true,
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
              AnimatedSize(
                duration: const Duration(milliseconds: 220),
                curve: Curves.easeOutCubic,
                child: isZen
                    ? const SizedBox.shrink()
                    : Padding(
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
              ),
            ],
          ),
        ),
      );

      // Keep a stable widget hierarchy across Zen Mode toggles so the block
      // editor never loses focus or cursor position.
      final useMobileCard = !isWide && !isZen;
      return SafeArea(
        top: isZen,
        bottom: isZen,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 220),
          curve: Curves.easeOutCubic,
          decoration: useMobileCard
              ? BoxDecoration(
                  color: colorScheme.surfaceContainerLow,
                  borderRadius: SolRadius.cardRadius,
                )
              : null,
          margin: useMobileCard
              ? const EdgeInsets.symmetric(vertical: SolSpace.sm)
              : EdgeInsets.zero,
          child: editorContent,
        ),
      );
    }

    final isDragging = useState(false);
    final isZen = zenMode.value;
    final showEffectivePreview = showPreview.value;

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
          ComposeLogic.addDroppedFiles(ref, state, details.files);
        },
        child: Stack(
          children: [
            AppScaffold(
              isNoBackground: false,
              appBar: isZen
                  ? null
                  : AppBar(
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
                          icon: const Icon(Symbols.fullscreen),
                          onPressed: () => zenMode.value = true,
                          tooltip: 'zenMode'.tr(),
                        ),
                        IconButton(
                          icon: const Icon(Symbols.tune),
                          onPressed: () =>
                              showComposeSettingsSheet(context, state),
                          tooltip: 'postSettings'.tr(),
                        ),
                        Tooltip(
                          message: 'togglePreview'.tr(),
                          child: IconButton(
                            icon: Icon(
                              showPreview.value
                                  ? Symbols.preview_off
                                  : Symbols.preview,
                            ),
                            onPressed: () =>
                                showPreview.value = !showPreview.value,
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
                                  submitting ||
                                  state.currentPublisher.value == null;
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
                  const chromeReserve = 360.0;
                  final maxBottomHeight = constraints.hasBoundedHeight
                      ? (constraints.maxHeight - chromeReserve).clamp(
                          0.0,
                          double.infinity,
                        )
                      : double.infinity;
                  // Keep the picker aligned with the editor column on wide
                  // windows instead of spreading across the whole dock.
                  final dockInset = math.max(
                    0.0,
                    (constraints.maxWidth - _articleMaxWidth) / 2,
                  );

                  return Column(
                    children: [
                      Expanded(
                        child: Stack(
                          children: [
                            Padding(
                              padding: const EdgeInsets.only(
                                left: 16,
                                right: 16,
                              ),
                              child: AnimatedSwitcher(
                                duration: const Duration(milliseconds: 250),
                                switchInCurve: Curves.easeOutCubic,
                                switchOutCurve: Curves.easeOutCubic,
                                transitionBuilder:
                                    (
                                      Widget child,
                                      Animation<double> animation,
                                    ) {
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
                                        key: const ValueKey('wide-editor-row'),
                                        spacing: 16,
                                        children: [
                                          Expanded(child: buildEditorPane()),
                                          if (showEffectivePreview)
                                            Expanded(
                                              child: SafeArea(
                                                top: isZen,
                                                bottom: isZen,
                                                child: _ArticlePreviewPane(
                                                  state: state,
                                                  theme: theme,
                                                  colorScheme: colorScheme,
                                                ),
                                              ),
                                            ),
                                        ],
                                      )
                                    : Container(
                                        key: ValueKey(
                                          'narrow-$showEffectivePreview',
                                        ),
                                        child: showEffectivePreview
                                            ? _ArticlePreviewPane(
                                                state: state,
                                                theme: theme,
                                                colorScheme: colorScheme,
                                              )
                                            : buildEditorPane(),
                                      ),
                              ),
                            ),
                            Positioned(
                              right: SolSpace.md,
                              bottom: SolSpace.sm,
                              child: IgnorePointer(
                                child: SafeArea(
                                  top: false,
                                  left: false,
                                  bottom: isZen,
                                  child: _ArticleCharacterCounter(state: state),
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),

                      // Collapsible bottom dock (embeds + attachments + stickers)
                      if (!isZen)
                        ComposeBottomDock(
                          state: state,
                          stickersExpanded: stickersExpanded.value,
                          maxHeight: maxBottomHeight,
                          horizontalPadding: SolSpace.xxl,
                          maxContentWidth: _articleMaxWidth,
                          stickerHorizontalInset: dockInset,
                        ),

                      // Bottom toolbar
                      if (!isZen)
                        ComposeToolbar(
                          state: state,
                          originalPost: originalPost,
                          maxContentWidth: _articleMaxWidth,
                          stickersExpanded: stickersExpanded.value,
                          onToggleStickers: () =>
                              stickersExpanded.value = !stickersExpanded.value,
                        ),
                    ],
                  );
                },
              ),
            ),
            if (isZen)
              Positioned(
                top: 0,
                right: 0,
                child: SafeArea(
                  child: Padding(
                    padding: const EdgeInsets.all(SolSpace.md),
                    child: Material(
                      color: colorScheme.surfaceContainerHigh.withValues(
                        alpha: 0.88,
                      ),
                      borderRadius: BorderRadius.circular(SolRadius.pill),
                      clipBehavior: Clip.antiAlias,
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Tooltip(
                            message: 'togglePreview'.tr(),
                            child: InkWell(
                              onTap: () =>
                                  showPreview.value = !showPreview.value,
                              child: Padding(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: SolSpace.md,
                                  vertical: SolSpace.sm,
                                ),
                                child: Icon(
                                  showPreview.value
                                      ? Symbols.preview_off
                                      : Symbols.preview,
                                  size: 18,
                                  color: showPreview.value
                                      ? colorScheme.primary
                                      : colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ),
                          ),
                          SizedBox(
                            height: 18,
                            child: VerticalDivider(
                              width: 1,
                              thickness: 1,
                              color: colorScheme.outlineVariant.withValues(
                                alpha: 0.5,
                              ),
                            ),
                          ),
                          InkWell(
                            onTap: () => zenMode.value = false,
                            child: Padding(
                              padding: const EdgeInsets.symmetric(
                                horizontal: SolSpace.md,
                                vertical: SolSpace.sm,
                              ),
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Icon(
                                    Symbols.fullscreen_exit,
                                    size: 18,
                                    color: colorScheme.onSurfaceVariant,
                                  ),
                                  const Gap(SolSpace.xs),
                                  Text(
                                    'exitZenMode'.tr(),
                                    style: theme.textTheme.labelMedium
                                        ?.copyWith(
                                          color: colorScheme.onSurfaceVariant,
                                          fontWeight: FontWeight.w500,
                                        ),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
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

class _ArticleCharacterCounter extends HookWidget {
  final ComposeState state;

  const _ArticleCharacterCounter({required this.state});

  static int _countNodeCharacters(Node node) {
    var total = node.delta?.toPlainText().characters.length ?? 0;
    for (final child in node.children) {
      total += _countNodeCharacters(child);
    }
    return total;
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    useValueListenable(state.editorLoaded);
    final controller = state.solarEditorController;
    final listenable = useMemoized(
      () => Listenable.merge([
        state.contentController,
        if (controller != null) controller.contentChanged,
      ]),
      [state.contentController, controller],
    );
    useListenable(listenable);

    final count = controller != null
        ? _countNodeCharacters(controller.editorState.document.root)
        : state.contentController.text.characters.length;

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.sm,
        vertical: SolSpace.xs,
      ),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHigh.withValues(alpha: 0.78),
        borderRadius: BorderRadius.circular(SolRadius.pill),
      ),
      child: Text(
        'characterCount'.plural(
          count,
          args: [NumberFormat.decimalPattern().format(count)],
        ),
        style: theme.textTheme.labelSmall?.copyWith(
          color: colorScheme.onSurfaceVariant,
          fontFeatures: const [FontFeature.tabularFigures()],
        ),
      ),
    );
  }
}
