import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/posts/compose.dart';
import 'package:island/posts/widgets/compose/block_content_editor.dart';
import 'package:island/posts/widgets/compose/compose_bottom_dock.dart';
import 'package:island/posts/widgets/compose/compose_info_banner.dart';
import 'package:island/posts/widgets/compose/compose_metadata_bar.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/posts/widgets/compose/compose_state_utils.dart';
import 'package:island/posts/widgets/compose/compose_toolbar.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// The post authoring form: info banners, lifted audience controls (publisher,
/// visibility, realm), body fields, attachments, lifted inline tags/categories
/// and the formatting toolbar, without any window chrome of its own.
///
/// The [ComposeState] is owned and disposed by the enclosing host
/// (`PostComposePane`), which is why [providedState] is required.
class PostComposeForm extends HookConsumerWidget {
  final SnPost? originalPost;
  final PostComposeInitialState? initialState;

  /// Runs the submit flow; the host owns publishing, dismissal and drafts.
  final Future<void> Function()? onSubmitRequest;

  /// Receives the live state once, so a host can render side panels (preview,
  /// schedule, settings) against the same controllers.
  final Function(ComposeState)? onStateChanged;
  final ComposeState? providedState;

  /// Whether this form is hosted inside the compact bottom-right dock.
  final bool isDock;

  /// Optional trailing action placed at the end of [ComposeToolbar] (e.g. a
  /// primary Publish button in dock mode).
  final Widget? toolbarTrailing;

  const PostComposeForm({
    super.key,
    this.originalPost,
    this.initialState,
    this.onSubmitRequest,
    this.onStateChanged,
    this.providedState,
    this.isDock = false,
    this.toolbarTrailing,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final composeState = providedState!;
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final repliedPost = initialState?.replyingTo ?? originalPost?.repliedPost;
    final forwardedPost =
        initialState?.forwardingTo ?? originalPost?.forwardedPost;
    final chainedPost = initialState?.chainingTo ?? originalPost?.chainedPost;

    // Matches server Posts:AutoChainWindowMinutes default (5 minutes).
    const autoChainWindow = Duration(minutes: 5);

    // Show description automatically if prefilled or toggled by the user.
    final showDescription = useState(
      composeState.descriptionController.text.isNotEmpty,
    );

    // Owned here rather than inside the toolbar: the expanded picker lives in
    // the composer's unified bottom scroll view, beside the embeds and
    // attachments.
    final stickersExpanded = useState(false);

    final stateNotifier = useMemoized(
      () => Listenable.merge([
        composeState.titleController,
        composeState.descriptionController,
        composeState.contentController,
        composeState.visibility,
        composeState.attachments,
        composeState.attachmentProgress,
        composeState.currentPublisher,
        composeState.submitting,
        composeState.lastOwnPostPublishedAt,
        composeState.chainWithPrevious,
        composeState.embeds,
        composeState.embedView,
      ]),
      [composeState],
    );
    useListenable(stateNotifier);

    // If a draft or initial state populates description, reveal the field.
    if (!showDescription.value &&
        composeState.descriptionController.text.isNotEmpty) {
      showDescription.value = true;
    }

    useEffect(() {
      onStateChanged?.call(composeState);
      return null;
    }, [composeState]);

    ComposeStateUtils.usePublisherInitialization(
      ref,
      composeState,
      preferredPublisher: chainedPost?.publisher,
    );

    ComposeStateUtils.useEditorBootstrap(composeState);

    // Track the publisher's most recent post so the auto-chain banner can
    // reflect server-side auto-chaining (Posts:AutoChainWindowMinutes).
    final currentPublisherName = composeState.currentPublisher.value?.name;
    useEffect(() {
      if (currentPublisherName == null || currentPublisherName.isEmpty) {
        composeState.lastOwnPostPublishedAt.value = null;
        return null;
      }
      var cancelled = false;
      final client = ref.read(solarNetworkClientProvider);
      client.dio
          .get(
            '/sphere/posts',
            queryParameters: {'pub': currentPublisherName, 'take': 1},
          )
          .then((response) {
            if (cancelled) return;
            final data = response.data;
            if (data is List && data.isNotEmpty) {
              composeState.lastOwnPostPublishedAt.value = SnPost.fromJson(
                data.first as Map<String, dynamic>,
              ).publishedAt;
            } else {
              composeState.lastOwnPostPublishedAt.value = null;
            }
          })
          .catchError((_) {
            if (!cancelled) composeState.lastOwnPostPublishedAt.value = null;
          });
      return () => cancelled = true;
    }, [currentPublisherName]);

    final hasPublisher = composeState.currentPublisher.value != null;
    final keyboardFocusNode = useFocusNode();
    final horizontalPad = isDock ? SolSpace.xl : SolSpace.xxl;

    return LayoutBuilder(
      builder: (context, constraints) {
        // The unified bottom dock (embeds + attachments + the expanded sticker
        // picker) may only take what the rest of the composer does not need:
        // subtract the chrome above it (audience, tags, toolbar, context
        // banner) and a floor for the writing area, so it never overflows.
        const baseChromeReserve = 190.0;
        const minEditorHeight = 32.0;
        final hasContextBanner =
            originalPost != null ||
            repliedPost != null ||
            forwardedPost != null ||
            chainedPost != null;
        final chromeReserve =
            baseChromeReserve + (hasContextBanner ? 60.0 : 0.0);
        final maxBottomHeight = constraints.hasBoundedHeight
            ? (constraints.maxHeight - chromeReserve - minEditorHeight).clamp(
                0.0,
                double.infinity,
              )
            : double.infinity;

        return Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            // Info banner (editing/reply/forward/chain)
            ComposeInfoBanner(
              originalPost: originalPost,
              replyingTo: repliedPost,
              forwardingTo: forwardedPost,
              chainingTo: chainedPost,
              onReferencePostTap: (context, post) {
                showModalBottomSheet(
                  context: context,
                  isScrollControlled: true,
                  useRootNavigator: true,
                  builder: (context) => SheetScaffold(
                    titleText: 'Post Preview',
                    child: SingleChildScrollView(child: PostItem(item: post)),
                  ),
                );
              },
            ),

            // Auto-chain banner (new root post within the server window)
            if (originalPost == null &&
                repliedPost == null &&
                forwardedPost == null &&
                chainedPost == null &&
                composeState.chainWithPrevious.value &&
                composeState.lastOwnPostPublishedAt.value != null &&
                DateTime.now().difference(
                      composeState.lastOwnPostPublishedAt.value!,
                    ) <=
                    autoChainWindow)
              _AutoChainBanner(
                onCancel: () => composeState.chainWithPrevious.value = false,
              ),

            // Lifted audience header: Publisher, Visibility, Realm, Schedule
            Padding(
              padding: EdgeInsets.fromLTRB(
                horizontalPad,
                SolSpace.lg,
                horizontalPad,
                SolSpace.sm,
              ),
              child: Center(
                child: ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: isDock ? double.infinity : 680,
                  ),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: ComposeAudienceBar(state: composeState),
                  ),
                ),
              ),
            ),

            // Main scrollable writing area
            Expanded(
              child: KeyboardListener(
                focusNode: keyboardFocusNode,
                onKeyEvent: (event) {
                  if (event is! KeyDownEvent) {
                    return;
                  }

                  final isModifierPressed =
                      HardwareKeyboard.instance.isMetaPressed ||
                      HardwareKeyboard.instance.isControlPressed;
                  final isSubmit = event.logicalKey == LogicalKeyboardKey.enter;

                  if (isSubmit &&
                      isModifierPressed &&
                      !composeState.submitting.value) {
                    onSubmitRequest?.call();
                    return;
                  }

                  ComposeLogic.handleKeyPress(
                    event,
                    composeState,
                    ref,
                    context,
                    originalPost: originalPost,
                    repliedPost: repliedPost,
                    forwardedPost: forwardedPost,
                  );
                },
                child: Padding(
                  padding: EdgeInsets.fromLTRB(
                    horizontalPad,
                    SolSpace.md,
                    horizontalPad,
                    SolSpace.lg,
                  ),
                  child: Center(
                    child: ConstrainedBox(
                      constraints: BoxConstraints(
                        maxWidth: isDock ? double.infinity : 680,
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          if (!hasPublisher)
                            Container(
                              padding: const EdgeInsets.all(SolSpace.md),
                              margin: const EdgeInsets.only(
                                bottom: SolSpace.sm,
                              ),
                              decoration: BoxDecoration(
                                color: colorScheme.surfaceContainerHigh,
                                borderRadius: BorderRadius.circular(
                                  SolRadius.sm,
                                ),
                              ),
                              child: Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Icon(
                                    Symbols.info,
                                    size: 16,
                                    color: colorScheme.primary,
                                  ),
                                  const Gap(SolSpace.sm),
                                  Expanded(
                                    child: Text(
                                      'Tap the publisher pill above to create a publisher and start composing.',
                                      style: theme.textTheme.bodySmall
                                          ?.copyWith(
                                            color: colorScheme.onSurfaceVariant,
                                          ),
                                    ),
                                  ),
                                ],
                              ),
                            ),

                          // Title row + optional description toggle
                          Row(
                            crossAxisAlignment: CrossAxisAlignment.center,
                            children: [
                              Expanded(
                                child: TextField(
                                  controller: composeState.titleController,
                                  enabled: hasPublisher,
                                  decoration: InputDecoration(
                                    hintText: 'postTitle'.tr(),
                                    hintStyle: theme.textTheme.titleMedium
                                        ?.copyWith(
                                          color: colorScheme.onSurfaceVariant
                                              .withValues(alpha: 0.6),
                                          fontWeight: FontWeight.w500,
                                        ),
                                    border: InputBorder.none,
                                    filled: false,
                                    isCollapsed: true,
                                    contentPadding: const EdgeInsets.symmetric(
                                      vertical: 6,
                                    ),
                                  ),
                                  style: theme.textTheme.titleMedium?.copyWith(
                                    fontWeight: FontWeight.w600,
                                  ),
                                  onTapOutside: (_) => FocusManager
                                      .instance
                                      .primaryFocus
                                      ?.unfocus(),
                                ),
                              ),
                              if (!showDescription.value)
                                Tooltip(
                                  message: 'postDescription'.tr(),
                                  child: InkWell(
                                    borderRadius: BorderRadius.circular(
                                      SolRadius.chip,
                                    ),
                                    onTap: () => showDescription.value = true,
                                    child: Padding(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 6,
                                        vertical: 4,
                                      ),
                                      child: Icon(
                                        Symbols.subject,
                                        size: 17,
                                        color: colorScheme.onSurfaceVariant
                                            .withValues(alpha: 0.7),
                                      ),
                                    ),
                                  ),
                                ),
                            ],
                          ),

                          // Collapsible Description field
                          if (showDescription.value)
                            TextField(
                              controller: composeState.descriptionController,
                              enabled: hasPublisher,
                              decoration: InputDecoration(
                                hintText: 'postDescription'.tr(),
                                hintStyle: theme.textTheme.bodySmall?.copyWith(
                                  color: colorScheme.onSurfaceVariant
                                      .withValues(alpha: 0.6),
                                ),
                                border: InputBorder.none,
                                filled: false,
                                isCollapsed: true,
                                contentPadding: const EdgeInsets.symmetric(
                                  vertical: 4,
                                ),
                              ),
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                              ),
                              minLines: 1,
                              maxLines: 3,
                              onTapOutside: (_) =>
                                  FocusManager.instance.primaryFocus?.unfocus(),
                            ),

                          const Gap(SolSpace.xs),

                          // Main block content editor — expands to fill remaining height
                          Expanded(
                            child: BlockContentEditor(
                              padding: const EdgeInsets.symmetric(
                                vertical: 4,
                                horizontal: 5,
                              ),
                              state: composeState,
                              enabled: hasPublisher,
                              shrinkWrap: false,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),

            // Lifted inline metadata strip (Tags & Categories)
            Padding(
              padding: EdgeInsets.fromLTRB(
                horizontalPad,
                SolSpace.sm,
                horizontalPad,
                composeState.attachments.value.isNotEmpty
                    ? SolSpace.sm
                    : SolSpace.md,
              ),
              child: Center(
                child: ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: isDock ? double.infinity : 680,
                  ),
                  child: ComposeInlineMetadataFields(
                    state: composeState,
                    enabled: hasPublisher,
                  ),
                ),
              ),
            ),

            // Collapsible bottom dock (embeds + attachments + stickers)
            ComposeBottomDock(
              state: composeState,
              stickersExpanded: stickersExpanded.value,
              maxHeight: maxBottomHeight,
              horizontalPadding: horizontalPad,
              maxContentWidth: isDock ? null : 680,
            ),

            // Bottom toolbar
            ComposeToolbar(
              state: composeState,
              originalPost: originalPost,
              useSafeArea: !isDock,
              isDock: isDock,
              trailing: toolbarTrailing,
              stickersExpanded: stickersExpanded.value,
              onToggleStickers: () =>
                  stickersExpanded.value = !stickersExpanded.value,
            ),
          ],
        );
      },
    );
  }
}

/// Card shown above the compose content when the current post will be
/// auto-chained to the publisher's previous post. Tapping the cancel action
/// opts this submission out of auto-chaining.
class _AutoChainBanner extends StatelessWidget {
  final VoidCallback onCancel;

  const _AutoChainBanner({required this.onCancel});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return ComposeIndicatorCard(
      color: theme.colorScheme.secondaryContainer,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.lg,
          SolSpace.xs,
          SolSpace.sm,
          SolSpace.xs,
        ),
        child: Row(
          children: [
            Icon(
              Symbols.link,
              size: 18,
              color: theme.colorScheme.onSecondaryContainer,
            ),
            const Gap(SolSpace.sm),
            Expanded(
              child: Text(
                'postWillBeChained'.tr(),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSecondaryContainer,
                ),
              ),
            ),
            TextButton(onPressed: onCancel, child: Text('cancel'.tr())),
          ],
        ),
      ),
    );
  }
}
