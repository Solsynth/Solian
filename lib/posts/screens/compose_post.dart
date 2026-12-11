import 'package:auto_route/auto_route.dart';
import 'package:desktop_drop/desktop_drop.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/core/database.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/core/theme.dart';
import 'package:island/posts/compose.dart';
import 'package:island/posts/compose_storage_db.dart';
import 'package:island/posts/screens/post_detail.dart';
import 'package:island/posts/widgets/compose/compose_card.dart';
import 'package:island/posts/widgets/compose/compose_settings_sheet.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/posts/widgets/compose/compose_state_utils.dart';
import 'package:island/posts/widgets/compose/quick_compose_overlay.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// A request to author a post somewhere other than the composer route.
///
/// Wide pages host the composer in a pane beside their content;
/// [ComposePaneHost] carries that pane's opener down to every reply, forward,
/// chain and edit affordance in the page, so those keep calling
/// [PostComposeScreen.show] exactly as they always have.
typedef ComposePaneRequest =
    Future<bool?> Function({
      SnPost? originalPost,
      PostComposeInitialState? initialState,
      SnPost? replyingTo,
      SnPost? forwardingTo,
      SnPost? chainingTo,
    });

/// Routes [PostComposeScreen.show] into the enclosing page's own pane.
///
/// Subtrees without a host keep pushing the composer route, so only pages that
/// opt in change where authoring happens.
class ComposePaneHost extends InheritedWidget {
  final ComposePaneRequest show;

  const ComposePaneHost({super.key, required this.show, required super.child});

  static ComposePaneHost? maybeOf(BuildContext context) =>
      context.getInheritedWidgetOfExactType<ComposePaneHost>();

  @override
  bool updateShouldNotify(ComposePaneHost oldWidget) => show != oldWidget.show;
}

/// Where a [PostComposePane] draws its own chrome.
enum PostComposeChrome {
  /// The composer route: a scaffold app bar over the page's own surface.
  page,

  /// A pane inside another page: a pill header over the content, inside the
  /// card the host draws around the pane.
  pane,

  /// Gmail-style floating dock anchored in the bottom-right corner.
  dock,
}

/// The post composer, as a page.
///
/// Authoring a post is a place you go, not a modal that interrupts the feed:
/// the composer owns the whole viewport, the keyboard and the window's own
/// back/close affordances, and a draft survives leaving it. [show] keeps the
/// push-and-await-result shape its callers already use.
@RoutePage()
class PostComposeScreen extends HookConsumerWidget {
  final SnPost? originalPost;
  final PostComposeInitialState? initialState;

  /// Reply, forward and chain targets that the caller resolved itself, used
  /// when [originalPost] carries only their ids — a draft saved on this device
  /// has no server payload to read them from.
  final SnPost? replyingTo;
  final SnPost? forwardingTo;
  final SnPost? chainingTo;

  const PostComposeScreen({
    super.key,
    this.originalPost,
    this.initialState,
    this.replyingTo,
    this.forwardingTo,
    this.chainingTo,
  });

  /// Opens the composer and resolves to `true` once a post was submitted.
  ///
  /// Editing an article or a blog is a different authoring surface entirely, so
  /// those two types are routed to their own pages instead.
  static Future<bool?> show(
    BuildContext context, {
    SnPost? originalPost,
    PostComposeInitialState? initialState,
    SnPost? replyingTo,
    SnPost? forwardingTo,
    SnPost? chainingTo,
  }) async {
    if (originalPost != null && originalPost.type == 1) {
      await context.router.push(ArticleEditRoute(id: originalPost.id));
      return true;
    }
    if (originalPost != null && originalPost.type == 2) {
      await context.router.push(BlogComposeRoute(originalPost: originalPost));
      return true;
    }

    final host = ComposePaneHost.maybeOf(context);
    if (host != null) {
      return host.show(
        originalPost: originalPost,
        initialState: initialState,
        replyingTo: replyingTo,
        forwardingTo: forwardingTo,
        chainingTo: chainingTo,
      );
    }

    if (isWideScreen(context)) {
      return QuickComposeController.instance.show(
        context,
        originalPost: originalPost,
        initialState: initialState,
        replyingTo: replyingTo,
        forwardingTo: forwardingTo,
        chainingTo: chainingTo,
      );
    }

    return context.router.push<bool?>(
      PostComposeRoute(
        originalPost: originalPost,
        initialState: initialState,
        replyingTo: replyingTo,
        forwardingTo: forwardingTo,
        chainingTo: chainingTo,
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return PostComposePane(
      originalPost: originalPost,
      initialState: initialState,
      replyingTo: replyingTo,
      forwardingTo: forwardingTo,
      chainingTo: chainingTo,
      chrome: PostComposeChrome.page,
      onFinished: (submitted) {
        if (submitted && context.mounted) context.router.maybePop(true);
      },
    );
  }
}

/// The composer itself — draft lifecycle, form, preview and submit — with the
/// chrome left to whoever hosts it.
///
/// The route page wraps it in a scaffold; a wide page's pane wraps it in its
/// own floating card. Either way the host decides when the form goes away, and
/// leaving it always saves the draft.
class PostComposePane extends StatelessWidget {
  final SnPost? originalPost;
  final PostComposeInitialState? initialState;
  final SnPost? replyingTo;
  final SnPost? forwardingTo;
  final SnPost? chainingTo;
  final PostComposeChrome chrome;
  final bool isMinimized;
  final bool isExpanded;
  final VoidCallback? onToggleMinimize;
  final VoidCallback? onToggleExpand;

  /// Told when the host's own dismiss affordance was used. `true` reports a
  /// submission; `false` a plain close.
  final ValueChanged<bool> onFinished;

  const PostComposePane({
    super.key,
    this.originalPost,
    this.initialState,
    this.replyingTo,
    this.forwardingTo,
    this.chainingTo,
    this.chrome = PostComposeChrome.page,
    this.isMinimized = false,
    this.isExpanded = false,
    this.onToggleMinimize,
    this.onToggleExpand,
    required this.onFinished,
  });

  @override
  Widget build(BuildContext context) {
    final postId = ComposeLogic.serverBackedPostId(originalPost);
    // Editing opens on the server's own copy, the same way
    // [ArticleEditScreen] does: a record read off the feed can carry an
    // abridged body ([SnPost.isTruncated]) and, in lists, only the ids of the
    // post it replies to or chains onto. Both have to be whole before the
    // editor starts, because the editing session's document is seeded once.
    //
    // Seeding it from the caller's copy and swapping it when the fetch landed
    // is what broke editing: the swap built a fresh state whose editor was
    // never booted, so the content field rendered as an inert, empty box.
    if (postId == null) {
      return _PostComposeEditor(
        originalPost: originalPost,
        initialState: initialState,
        replyingTo: replyingTo,
        forwardingTo: forwardingTo,
        chainingTo: chainingTo,
        chrome: chrome,
        isMinimized: isMinimized,
        isExpanded: isExpanded,
        onToggleMinimize: onToggleMinimize,
        onToggleExpand: onToggleExpand,
        onFinished: onFinished,
      );
    }

    // The page chrome owns the whole viewport, so its close pops the route —
    // `onFinished(false)` only reports to a pane host. The pane chrome's pill
    // is not drawn before the form exists, so these states carry their own
    // way out either way.
    void close() {
      if (chrome == PostComposeChrome.page) {
        context.router.maybePop();
      } else {
        onFinished(false);
      }
    }

    return Consumer(
      builder: (context, ref, _) {
        final fullPost = ref.watch(postProvider(postId));
        final post = fullPost.value;
        if (post == null) {
          if (fullPost.hasError) {
            return _PostComposeLoadFailed(
              onRetry: () => ref.invalidate(postProvider(postId)),
              onClose: close,
            );
          }
          return _PostComposeLoading(onClose: close);
        }
        return _PostComposeEditor(
          originalPost: post,
          initialState: initialState,
          replyingTo: replyingTo,
          forwardingTo: forwardingTo,
          chainingTo: chainingTo,
          chrome: chrome,
          isMinimized: isMinimized,
          isExpanded: isExpanded,
          onToggleMinimize: onToggleMinimize,
          onToggleExpand: onToggleExpand,
          onFinished: onFinished,
        );
      },
    );
  }
}

/// Placeholder while an edit waits for the post's full body. Keeps a close
/// affordance: the composer's own pill is not drawn until the form exists.
class _PostComposeLoading extends StatelessWidget {
  final VoidCallback onClose;

  const _PostComposeLoading({required this.onClose});

  @override
  Widget build(BuildContext context) {
    return Stack(
      children: [
        const Center(child: CircularProgressIndicator()),
        Positioned(
          top: 8,
          right: 8,
          child: IconButton(
            icon: const Icon(Symbols.close),
            tooltip: 'close'.tr(),
            onPressed: onClose,
          ),
        ),
      ],
    );
  }
}

/// The composer could not obtain the post it was asked to edit.
class _PostComposeLoadFailed extends StatelessWidget {
  final VoidCallback onRetry;
  final VoidCallback onClose;

  const _PostComposeLoadFailed({
    required this.onRetry,
    required this.onClose,
  });

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Symbols.error,
            size: 40,
            color: Theme.of(context).colorScheme.error,
          ),
          const Gap(SolSpace.md),
          Text('failedToLoadPost'.tr()),
          const Gap(SolSpace.md),
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextButton(onPressed: onClose, child: Text('close'.tr())),
              TextButton(onPressed: onRetry, child: Text('retry'.tr())),
            ],
          ),
        ],
      ),
    );
  }
}

/// The composer itself, once [PostComposePane] has the post it authors.
class _PostComposeEditor extends HookConsumerWidget {
  final SnPost? originalPost;
  final PostComposeInitialState? initialState;
  final SnPost? replyingTo;
  final SnPost? forwardingTo;
  final SnPost? chainingTo;
  final PostComposeChrome chrome;
  final bool isMinimized;
  final bool isExpanded;
  final VoidCallback? onToggleMinimize;
  final VoidCallback? onToggleExpand;
  final ValueChanged<bool> onFinished;

  const _PostComposeEditor({
    this.originalPost,
    this.initialState,
    this.replyingTo,
    this.forwardingTo,
    this.chainingTo,
    this.chrome = PostComposeChrome.page,
    this.isMinimized = false,
    this.isExpanded = false,
    this.onToggleMinimize,
    this.onToggleExpand,
    required this.onFinished,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    ref.watch(composeStorageProvider);
    final prompted = useState(false);
    final showPreview = useState(false);
    final isDragging = useState(false);

    final repliedPost =
        replyingTo ?? initialState?.replyingTo ?? originalPost?.repliedPost;
    final forwardedPost =
        forwardingTo ??
        initialState?.forwardingTo ??
        originalPost?.forwardedPost;
    final chainedPost =
        chainingTo ?? initialState?.chainingTo ?? originalPost?.chainedPost;

    // Keyed by the request, never by the post payload: the editor owns the
    // live document, so any later copy of the post that reaches this widget
    // (a refresh, a realtime update) must not replace the state under it.
    final ComposeState state = useMemoized(
      () => ComposeLogic.createState(
        originalPost: originalPost,
        forwardedPost: forwardedPost,
        repliedPost: repliedPost,
        cloudDraftId: initialState?.cloudDraftId,
        postType: 0,
      ),
      [
        originalPost?.id,
        repliedPost?.id,
        forwardedPost?.id,
        initialState?.cloudDraftId,
      ],
    );

    final stateNotifier = useMemoized(
      () => Listenable.merge([
        state.titleController,
        state.descriptionController,
        state.contentController,
        state.visibility,
        state.attachments,
        state.attachmentProgress,
        state.currentPublisher,
        state.submitting,
      ]),
      [state],
    );
    useListenable(stateNotifier);

    ComposeStateUtils.usePublisherInitialization(
      ref,
      state,
      preferredPublisher: chainedPost?.publisher,
    );
    ComposeStateUtils.useInitialStateLoader(state, initialState);
    ComposeStateUtils.useEditorBootstrap(state);

    // A composer page never traps the user: leaving saves the draft, whether
    // they pop the route or a submit dismisses it.
    useEffect(() {
      final database = ref.read(databaseProvider);
      return () {
        state.stopAutoSave();
        ComposeLogic.saveDraftWithoutUploadWithDatabase(database, state);
        ComposeLogic.dispose(state);
      };
    }, [state]);

    useEffect(() {
      final database = ref.read(databaseProvider);
      final isNewPost =
          originalPost == null && repliedPost == null && forwardedPost == null;
      if (isNewPost) {
        state.startAutoSave(
          (composeState) => ComposeLogic.saveDraftWithoutUploadWithDatabase(
            database,
            composeState,
          ),
        );
      }
      return null;
    }, [state, originalPost, repliedPost, forwardedPost]);

    useEffect(
      () {
        if (!prompted.value &&
            originalPost == null &&
            initialState?.replyingTo == null &&
            initialState?.forwardingTo == null) {
          final latestDraft = ref
              .read(composeStorageProvider.notifier)
              .getLatestDraftByType(0);
          if (latestDraft == null) return null;
          prompted.value = true;
          WidgetsBinding.instance.addPostFrameCallback((_) {
            _showRestoreDialog(ref, state, latestDraft);
          });
        }
        return null;
      },
      [
        prompted.value,
        originalPost,
        initialState?.replyingTo,
        initialState?.forwardingTo,
      ],
    );

    Future<void> performSubmit() async {
      await ComposeLogic.submitInBackground(
        ref,
        state,
        originalPost: originalPost,
        repliedPost: repliedPost,
        forwardedPost: forwardedPost,
        chainedPost: chainedPost,
        autoChain: state.chainWithPrevious.value,
        onSubmitted: () {
          if (context.mounted) onFinished(true);
        },
      );
    }

    // Contextual title for the header bar.
    String buildDockTitle() {
      if (isMinimized) {
        final typedTitle = state.titleController.text.trim();
        if (typedTitle.isNotEmpty) return typedTitle;
        final typedContent = state.contentController.text.trim();
        if (typedContent.isNotEmpty) {
          return typedContent.replaceAll('\n', ' ');
        }
      }
      if (originalPost != null) return 'postEditing'.tr();
      if (repliedPost != null) {
        final target = repliedPost.publisher?.effectiveName;
        return target != null
            ? '${'postReplyingTo'.tr()} $target'
            : 'postReplyingTo'.tr();
      }
      if (forwardedPost != null) {
        final target = forwardedPost.publisher?.effectiveName;
        return target != null
            ? '${'postForwardingTo'.tr()} $target'
            : 'postForwardingTo'.tr();
      }
      if (chainedPost != null) return 'postChainingTo'.tr();
      return 'postCompose'.tr();
    }

    IconData buildDockIcon() {
      if (originalPost != null) return Symbols.edit;
      if (repliedPost != null) return Symbols.reply;
      if (forwardedPost != null) return Symbols.forward;
      if (chainedPost != null) return Symbols.link;
      return Symbols.edit_note;
    }

    final title = originalPost != null && chrome == PostComposeChrome.page
        ? 'postEditing'.tr()
        : 'postCompose'.tr();

    final isDock = chrome == PostComposeChrome.dock;
    final colorScheme = Theme.of(context).colorScheme;

    final previewToggle = IconButton(
      icon: Icon(
        showPreview.value ? Symbols.preview_off : Symbols.preview,
        size: isDock ? 18 : null,
      ),
      visualDensity: isDock ? VisualDensity.compact : null,
      onPressed: () => showPreview.value = !showPreview.value,
      tooltip: 'togglePreview'.tr(),
    );
    final settingsButton = IconButton(
      icon: Icon(Symbols.tune, size: isDock ? 18 : null),
      visualDensity: isDock ? VisualDensity.compact : null,
      onPressed: () => showComposeSettingsSheet(context, state),
      tooltip: 'postSettings'.tr(),
    );
    final submitIconButton = ValueListenableBuilder<bool>(
      valueListenable: state.submitting,
      builder: (context, submitting, _) {
        return IconButton(
          onPressed: (submitting || state.currentPublisher.value == null)
              ? null
              : performSubmit,
          icon: submitting
              ? const SizedBox(
                  width: 20,
                  height: 20,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : Icon(
                  originalPost != null ? Symbols.edit : Symbols.upload,
                ),
          tooltip: originalPost != null
              ? 'postUpdate'.tr()
              : 'postPublish'.tr(),
        );
      },
    );
    final publishCtaButton = ValueListenableBuilder<bool>(
      valueListenable: state.submitting,
      builder: (context, submitting, _) {
        final disabled = submitting || state.currentPublisher.value == null;
        return FilledButton.icon(
          onPressed: disabled ? null : performSubmit,
          style: FilledButton.styleFrom(
            visualDensity: VisualDensity.compact,
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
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
                  originalPost != null ? Symbols.check : Symbols.send,
                  size: 16,
                ),
          label: Text(
            originalPost != null ? 'postUpdate'.tr() : 'postPublish'.tr(),
          ),
        );
      },
    );
    final closeButton = IconButton(
      icon: Icon(Symbols.close, size: isDock ? 18 : null),
      visualDensity: isDock ? VisualDensity.compact : null,
      onPressed: () => onFinished(false),
      tooltip: 'close'.tr(),
    );

    final form = Column(
      children: [
        Expanded(
          child: AnimatedSwitcher(
            duration: const Duration(milliseconds: 200),
            child: showPreview.value
                ? _ComposePreviewPane(
                    key: const ValueKey('preview'),
                    state: state,
                  )
                : PostComposeForm(
                    key: const ValueKey('compose'),
                    originalPost: originalPost,
                    initialState: initialState,
                    providedState: state,
                    isDock: isDock,
                    toolbarTrailing: isDock ? publishCtaButton : null,
                    onSubmitRequest: performSubmit,
                  ),
          ),
        ),
      ],
    );

    return PopScope(
      child: DropTarget(
        onDragEntered: (_) => isDragging.value = true,
        onDragExited: (_) => isDragging.value = false,
        onDragDone: (details) {
          isDragging.value = false;
          ComposeLogic.addDroppedFiles(ref, state, details.files);
        },
        child: Stack(
          children: [
            switch (chrome) {
              PostComposeChrome.page => AppScaffold(
                // Solid page ground like every other content screen: the wide
                // default paints the scaffold transparent, which washes the
                // window backdrop's radial orbs through as a gradient.
                isNoBackground: false,
                appBar: AppBar(
                  leading: const AutoLeadingButton(),
                  title: Text(title),
                  actions: [
                    previewToggle,
                    settingsButton,
                    Padding(
                      padding: const EdgeInsets.only(right: SolSpace.sm),
                      child: publishCtaButton,
                    ),
                  ],
                ),
                body: form,
              ),
              // A pane's host draws the card; the composer floats the same
              // glass pill the rest of the page uses, with its close, settings
              // and publish actions in it. The form starts one pill below so
              // its first field never hides under the header.
              PostComposeChrome.pane => Stack(
                children: [
                  Padding(
                    padding: const EdgeInsets.only(top: kPillAppBarHeight),
                    child: form,
                  ),
                  Positioned(
                    top: 0,
                    left: 0,
                    right: 0,
                    child: PillAppBar(
                      statusTop: 0,
                      child: Row(
                        children: [
                          Expanded(
                            child: Text(
                              title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: Theme.of(
                                context,
                              ).appBarTheme.titleTextStyle,
                            ),
                          ),
                          previewToggle,
                          settingsButton,
                          submitIconButton,
                          closeButton,
                        ],
                      ),
                    ),
                  ),
                ],
              ),
              // Gmail-style bottom-right floating dock: compact header bar
              // that toggles minimize on tap, keeping the editor state alive
              // while collapsed.
              PostComposeChrome.dock => Column(
                children: [
                  GestureDetector(
                    behavior: HitTestBehavior.opaque,
                    onTap: onToggleMinimize,
                    child: Container(
                      height: 52,
                      padding: const EdgeInsets.only(
                        left: SolSpace.xl,
                        right: SolSpace.sm,
                      ),
                      color: colorScheme.surfaceContainerHigh,
                      child: Row(
                        children: [
                          Icon(
                            buildDockIcon(),
                            size: 18,
                            color: colorScheme.primary,
                          ),
                          const Gap(SolSpace.md),
                          Expanded(
                            child: Text(
                              buildDockTitle(),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: Theme.of(context).textTheme.titleSmall
                                  ?.copyWith(fontWeight: FontWeight.w600),
                            ),
                          ),
                          if (!isMinimized) ...[
                            previewToggle,
                            settingsButton,
                          ],
                          if (onToggleMinimize != null)
                            IconButton(
                              icon: Icon(
                                isMinimized
                                    ? Symbols.expand_less
                                    : Symbols.remove,
                                size: 18,
                              ),
                              visualDensity: VisualDensity.compact,
                              onPressed: onToggleMinimize,
                              tooltip: isMinimized ? 'expand'.tr() : 'minimize',
                            ),
                          if (!isMinimized && onToggleExpand != null)
                            IconButton(
                              icon: Icon(
                                isExpanded
                                    ? Symbols.close_fullscreen
                                    : Symbols.open_in_full,
                                size: 16,
                              ),
                              visualDensity: VisualDensity.compact,
                              onPressed: onToggleExpand,
                              tooltip: 'fullscreen'.tr(),
                            ),
                          closeButton,
                        ],
                      ),
                    ),
                  ),
                  Expanded(
                    child: Offstage(
                      offstage: isMinimized,
                      child: LayoutBuilder(
                        builder: (context, constraints) {
                          // Always keep the same ClipRect -> OverflowBox -> form
                          // tree structure so crossing the 240px height threshold
                          // during minimize/expand animations never unmounts and
                          // remounts the editor (which caused a visible flash).
                          final height = constraints.maxHeight < 240
                              ? 480.0
                              : constraints.maxHeight;
                          return ClipRect(
                            child: OverflowBox(
                              alignment: Alignment.topCenter,
                              minWidth: constraints.maxWidth,
                              maxWidth: constraints.maxWidth,
                              minHeight: height,
                              maxHeight: height,
                              child: form,
                            ),
                          );
                        },
                      ),
                    ),
                  ),
                ],
              ),
            },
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
                          const Gap(SolSpace.lg),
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

  Future<void> _showRestoreDialog(
    WidgetRef ref,
    ComposeState state,
    SnPost latestDraft,
  ) async {
    final restore = await showDialog<bool>(
      context: ref.context,
      useRootNavigator: true,
      builder: (context) => AlertDialog(
        constraints: const BoxConstraints(maxWidth: 520),
        title: Text('restoreDraftTitle'.tr()),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('restoreDraftMessage'.tr()),
            const Gap(SolSpace.lg),
            _buildCompactDraftPreview(context, latestDraft),
          ],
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
    if (restore == true) {
      ComposeLogic.applyDraftToState(state, latestDraft);
    }
  }

  Widget _buildCompactDraftPreview(BuildContext context, SnPost draft) {
    final theme = Theme.of(context);
    return Container(
      padding: const EdgeInsets.all(SolSpace.md),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Symbols.description,
                size: 16,
                color: theme.colorScheme.primary,
              ),
              const Gap(SolSpace.sm),
              Text(
                'draft'.tr(),
                style: theme.textTheme.labelMedium?.copyWith(
                  color: theme.colorScheme.primary,
                ),
              ),
            ],
          ),
          const Gap(SolSpace.sm),
          if (draft.title?.isNotEmpty ?? false)
            Text(
              draft.title!,
              style: TextStyle(
                fontWeight: FontWeight.w500,
                fontSize: 14,
                color: theme.colorScheme.onSurface,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          if (draft.content?.isNotEmpty ?? false)
            Text(
              draft.content!,
              style: TextStyle(
                fontSize: 12,
                color: theme.colorScheme.onSurfaceVariant,
              ),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
            ),
          if (draft.attachments.isNotEmpty)
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Symbols.attach_file,
                  size: 12,
                  color: theme.colorScheme.secondary,
                ),
                const Gap(SolSpace.xs),
                Text(
                  'postHasAttachments',
                  style: TextStyle(
                    color: theme.colorScheme.secondary,
                    fontSize: 11,
                  ),
                ).plural(draft.attachments.length),
              ],
            ),
        ],
      ),
    );
  }
}

/// Renders the post exactly as the feed would, on the composer's own surface.
class _ComposePreviewPane extends HookWidget {
  final ComposeState state;

  const _ComposePreviewPane({super.key, required this.state});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final content = useValueListenable(state.contentController);
    final attachments = useValueListenable(state.attachments);

    if (content.text.isEmpty && attachments.isEmpty) {
      return EmptyState(
        icon: Symbols.edit_note,
        title: 'previewEmpty'.tr(),
        compact: true,
      );
    }

    return SingleChildScrollView(
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 640),
          child: Padding(
            padding: const EdgeInsets.all(SolSpace.lg),
            child: MarkdownTextContent(
              content: content.text,
              textStyle: theme.textTheme.bodyMedium,
              attachments: attachments
                  .where((e) => e.isOnCloud)
                  .map((e) => e.data as IDisplayableCloudFile)
                  .toList(),
            ),
          ),
        ),
      ),
    );
  }
}
