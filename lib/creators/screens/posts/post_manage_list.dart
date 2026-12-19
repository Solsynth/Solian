import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:island/shared/hooks/material_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/creators/widgets/analytics_summary_view.dart';
import 'package:island/posts/pods/post_list.dart';
import 'package:island/posts/screens/post_detail.dart' show postProvider;
import 'package:island/posts/widgets/compose/post_card_tile.dart';
import 'package:island/posts/widgets/compose/filters/post_filter.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:island/posts/widgets/compose/post_shared.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/pagination_list.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

@RoutePage()
class CreatorPostListScreen extends HookConsumerWidget {
  final String pubName;

  const CreatorPostListScreen({
    super.key,
    @PathParam("pubName") required this.pubName,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final categoryTabController = useMaterialTabController(initialLength: 3);
    final queryState = useState(PostListQuery(pubName: pubName));
    final isFilterVisible = useState(true);
    final isSelectionMode = useState(false);
    final selectedIds = useState<Set<String>>({});
    final selectionMode = isSelectionMode.value;

    void clearSelection() {
      selectedIds.value = {};
    }

    void enterSelectionMode() {
      isSelectionMode.value = true;
    }

    void exitSelectionMode() {
      isSelectionMode.value = false;
      clearSelection();
    }

    Future<void> runBatchAction(
      Future<void> Function(List<String>) action,
    ) async {
      final ids = selectedIds.value.toList();
      if (ids.isEmpty) return;
      if (context.mounted) showLoadingModal(context);
      try {
        await action(ids);
        clearSelection();
      } catch (err) {
        showErrorAlert(err);
      } finally {
        if (context.mounted) hideLoadingModal(context);
      }
    }

    useEffect(() {
      final index = switch (queryState.value.type) {
        0 => 1,
        1 => 2,
        _ => 0,
      };
      categoryTabController.index = index;
      return null;
    }, [categoryTabController, queryState.value.type]);

    final provider = postListProvider(
      PostListQueryConfig(
        id: 'creator_post_list_$pubName',
        initialFilter: queryState.value,
      ),
    );
    final loadedPosts = ref.watch(provider).value?.items ?? const <SnPost>[];

    void selectAllLoaded() {
      if (loadedPosts.isEmpty) return;
      selectedIds.value = loadedPosts.map((post) => post.id).toSet();
      isSelectionMode.value = true;
    }

    return AppScaffold(
      appBar: AppBar(
        leading: selectionMode
            ? IconButton(
                onPressed: exitSelectionMode,
                icon: const Icon(Symbols.close),
                tooltip: 'cancelSelection'.tr(),
              )
            : const AutoLeadingButton(),
        title: selectionMode
            ? Text('selectedCount'.tr(args: ['${selectedIds.value.length}']))
            : Text('posts').tr(),
        actions: [
          if (!selectionMode)
            IconButton(
              onPressed: enterSelectionMode,
              icon: const Icon(Symbols.select_all),
              tooltip: 'selectPosts'.tr(),
            ),
          if (selectionMode)
            PopupMenuButton<_BatchAction>(
              icon: const Icon(Symbols.more_vert),
              tooltip: 'batchActions'.tr(),
              onSelected: (action) async {
                final ids = selectedIds.value.toList();
                switch (action) {
                  case _BatchAction.selectAllLoaded:
                    selectAllLoaded();
                  case _BatchAction.delete:
                    final confirmed = await showConfirmAlert(
                      'deleteSelectedPostsConfirm'.tr(),
                      'deletePost'.tr(),
                      isDanger: true,
                    );
                    if (confirmed == true) {
                      await runBatchAction(
                        (ids) => ref
                            .read(solarNetworkClientProvider)
                            .sphere
                            .batchDeletePosts(ids),
                      );
                    }
                  case _BatchAction.changeVisibility:
                    await _showBatchVisibilitySheet(
                      context,
                      ref,
                      ids,
                      exitSelectionMode,
                    );
                  case _BatchAction.addToCollections:
                    await _showBatchCollectionSheet(
                      context,
                      ref,
                      pubName,
                      ids,
                      exitSelectionMode,
                    );
                  case _BatchAction.removeFromCollections:
                    await _showBatchCollectionSheet(
                      context,
                      ref,
                      pubName,
                      ids,
                      exitSelectionMode,
                    );
                }
              },
              itemBuilder: (context) => [
                PopupMenuItem(
                  value: _BatchAction.selectAllLoaded,
                  enabled: loadedPosts.isNotEmpty,
                  child: Text('selectAllLoaded'.tr()),
                ),
                PopupMenuItem(
                  value: _BatchAction.changeVisibility,
                  child: Text('changeVisibility'.tr()),
                ),
                PopupMenuItem(
                  value: _BatchAction.addToCollections,
                  child: Text('addToCollections'.tr()),
                ),
                PopupMenuItem(
                  value: _BatchAction.removeFromCollections,
                  child: Text('removeFromCollections'.tr()),
                ),
                PopupMenuItem(
                  value: _BatchAction.delete,
                  child: Text('deleteSelected'.tr()),
                ),
              ],
            ),
          IconButton(
            onPressed: () => isFilterVisible.value = !isFilterVisible.value,
            icon: Icon(
              isFilterVisible.value
                  ? Symbols.filter_list_off
                  : Symbols.filter_list,
            ),
            tooltip: isFilterVisible.value
                ? 'hideFilters'.tr()
                : 'showFilters'.tr(),
          ),
          const Gap(8),
        ],
      ),
      body: Column(
        children: [
          AnimatedSlide(
            duration: const Duration(milliseconds: 220),
            curve: Curves.easeOutCubic,
            offset: isFilterVisible.value
                ? Offset.zero
                : const Offset(0, -0.08),
            child: AnimatedSize(
              duration: const Duration(milliseconds: 220),
              curve: Curves.easeOutCubic,
              alignment: Alignment.topCenter,
              child: AnimatedSwitcher(
                duration: const Duration(milliseconds: 180),
                switchInCurve: Curves.easeOutCubic,
                switchOutCurve: Curves.easeInCubic,
                child: isFilterVisible.value
                    ? Padding(
                        key: const ValueKey('filters-visible'),
                        padding: const EdgeInsets.fromLTRB(8, 12, 8, 12),
                        child: PostFilterWidget(
                          categoryTabController: categoryTabController,
                          initialQuery: queryState.value,
                          onQueryChanged: (newQuery) =>
                              queryState.value = newQuery,
                          showSearchAtTop: true,
                        ),
                      )
                    : const SizedBox(key: ValueKey('filters-hidden')),
              ),
            ),
          ),
          Expanded(
            child: NotificationListener<UserScrollNotification>(
              onNotification: (notification) {
                if (notification.depth != 0) return false;
                switch (notification.direction) {
                  case ScrollDirection.reverse:
                    if (isFilterVisible.value) {
                      isFilterVisible.value = false;
                    }
                  case ScrollDirection.forward:
                    if (!isFilterVisible.value) {
                      isFilterVisible.value = true;
                    }
                  case ScrollDirection.idle:
                    break;
                }
                return false;
              },
              child: PaginationList<SnPost>(
                key: ValueKey(queryState.value),
                provider: provider,
                notifier: provider.notifier,
                padding: const EdgeInsets.symmetric(horizontal: 12),
                spacing: 12,
                itemBuilder: (context, index, post) => CreatorPostCardTile(
                  index: index,
                  post: post,
                  isSelected: selectedIds.value.contains(post.id),
                  showSelectionControl: selectionMode,
                  onTap: selectionMode
                      ? () {
                          final next = Set<String>.from(selectedIds.value);
                          if (!next.add(post.id)) next.remove(post.id);
                          selectedIds.value = next;
                        }
                      : () => _openPostDetailPage(context, post),
                  onSelectionToggle: () {
                    final next = Set<String>.from(selectedIds.value);
                    if (!next.add(post.id)) next.remove(post.id);
                    selectedIds.value = next;
                  },
                  onLongPress: () {
                    enterSelectionMode();
                    final next = Set<String>.from(selectedIds.value)
                      ..add(post.id);
                    selectedIds.value = next;
                  },
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Future<void> _showBatchVisibilitySheet(
    BuildContext context,
    WidgetRef ref,
    List<String> postIds,
    VoidCallback clearSelection,
  ) async {
    final visibility = await showModalBottomSheet<int?>(
      context: context,
      isScrollControlled: true,
      builder: (context) => _BatchVisibilitySheet(),
    );
    if (visibility == null) return;
    if (context.mounted) showLoadingModal(context);
    try {
      await ref
          .read(solarNetworkClientProvider)
          .sphere
          .batchUpdatePostVisibility(
            postIds: postIds,
            visibility: switch (visibility) {
              1 => 'friends',
              2 => 'unlisted',
              3 => 'private',
              _ => 'public',
            },
          );
      clearSelection();
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }

  Future<void> _showBatchCollectionSheet(
    BuildContext context,
    WidgetRef ref,
    String pubName,
    List<String> postIds,
    VoidCallback clearSelection,
  ) async {
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      builder: (context) =>
          _BatchCollectionSheet(pubName: pubName, postIds: postIds),
    );
    clearSelection();
  }

  void _openPostDetailPage(BuildContext context, SnPost post) {
    context.router.push(
      CreatorPostManageDetailRoute(
        pubName: pubName,
        postId: post.id,
        initialPost: post,
      ),
    );
  }
}

class _BatchVisibilitySheet extends StatefulWidget {
  const _BatchVisibilitySheet();

  @override
  State<_BatchVisibilitySheet> createState() => _BatchVisibilitySheetState();
}

class _BatchVisibilitySheetState extends State<_BatchVisibilitySheet> {
  int _selected = 0;

  @override
  Widget build(BuildContext context) {
    return SheetScaffold(
      titleText: 'changeVisibility'.tr(),
      child: ListView(
        padding: const EdgeInsets.all(SolSpace.xl),
        children: [
          for (final option in [
            (0, 'public'),
            (1, 'friends'),
            (2, 'unlisted'),
            (3, 'private'),
          ])
            RadioListTile<int>(
              value: option.$1,
              groupValue: _selected,
              onChanged: (value) => setState(() => _selected = value ?? 0),
              title: Text(option.$2.tr()),
            ),
          const Gap(SolSpace.md),
          FilledButton(
            onPressed: () => Navigator.pop(context, _selected),
            child: Text('apply'.tr()),
          ),
        ],
      ),
    );
  }
}

class _BatchCollectionSheet extends HookConsumerWidget {
  final String pubName;
  final List<String> postIds;

  const _BatchCollectionSheet({required this.pubName, required this.postIds});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isLoading = useState(false);
    final collections = useState<List<SnPostCollection>>([]);

    Future<void> load() async {
      if (isLoading.value) return;
      try {
        isLoading.value = true;
        final client = ref.read(solarNetworkClientProvider);
        collections.value = await client.sphere.listPublisherCollections(
          pubName,
        );
      } catch (err) {
        showErrorAlert(err);
      } finally {
        isLoading.value = false;
      }
    }

    useEffect(() {
      load();
      return null;
    }, [pubName]);

    Future<void> addToCollection(SnPostCollection collection) async {
      if (postIds.isEmpty) return;
      try {
        isLoading.value = true;
        final client = ref.read(solarNetworkClientProvider);
        await client.sphere.batchAddPostsToCollection(
          publisherName: pubName,
          slug: collection.slug,
          postIds: postIds,
        );
        if (context.mounted) Navigator.pop(context, true);
      } catch (err) {
        showErrorAlert(err);
      } finally {
        isLoading.value = false;
      }
    }

    Future<void> removeFromCollection(SnPostCollection collection) async {
      if (postIds.isEmpty) return;
      try {
        isLoading.value = true;
        final client = ref.read(solarNetworkClientProvider);
        await client.sphere.batchRemovePostsFromCollection(
          publisherName: pubName,
          slug: collection.slug,
          postIds: postIds,
        );
        if (context.mounted) Navigator.pop(context, true);
      } catch (err) {
        showErrorAlert(err);
      } finally {
        isLoading.value = false;
      }
    }

    return SheetScaffold(
      titleText: 'collections'.tr(),
      actions: [
        IconButton(
          onPressed: isLoading.value ? null : load,
          icon: const Icon(Symbols.refresh),
        ),
      ],
      child: collections.value.isEmpty && isLoading.value
          ? const Center(child: CircularProgressIndicator())
          : ListView.separated(
              padding: const EdgeInsets.all(16),
              itemCount: collections.value.length,
              separatorBuilder: (_, _) => const Gap(8),
              itemBuilder: (context, index) {
                final c = collections.value[index];
                return Card(
                  child: ListTile(
                    leading: const Icon(Symbols.collections),
                    title: Text(c.name?.isNotEmpty == true ? c.name! : c.slug),
                    subtitle: Text(c.slug),
                    trailing: Wrap(
                      spacing: 8,
                      children: [
                        TextButton(
                          onPressed: isLoading.value
                              ? null
                              : () => addToCollection(c),
                          child: Text('add'.tr()),
                        ),
                        TextButton(
                          onPressed: isLoading.value
                              ? null
                              : () => removeFromCollection(c),
                          child: Text('remove'.tr()),
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
    );
  }
}

enum _BatchAction {
  selectAllLoaded,
  changeVisibility,
  addToCollections,
  removeFromCollections,
  delete,
}

@RoutePage()
class CreatorPostManageDetailScreen extends ConsumerWidget {
  final String pubName;
  final String postId;
  final SnPost? initialPost;

  const CreatorPostManageDetailScreen({
    super.key,
    @PathParam('pubName') required this.pubName,
    @PathParam('postId') required this.postId,
    this.initialPost,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final postState = ref.watch(postProvider(postId));
    final post = postState.value ?? initialPost;
    final title = post?.title?.trim();

    void refresh() {
      ref.invalidate(postProvider(postId));
    }

    return AppScaffold(
      appBar: AppBar(
        leading: const AutoLeadingButton(),
        title: Text(
          title != null && title.isNotEmpty ? title : 'postDetail'.tr(),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        actions: [
          IconButton(
            icon: const Icon(Symbols.refresh),
            tooltip: 'refresh'.tr(),
            onPressed: refresh,
          ),
          const Gap(SolSpace.sm),
        ],
      ),
      body: post == null
          ? postState.when(
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (error, _) => Center(
                child: ResponseErrorWidget(error: error, onRetry: refresh),
              ),
              data: (value) => Center(
                child: Text(
                  value == null ? 'postNotFound'.tr() : 'postDetail'.tr(),
                  style: Theme.of(context).textTheme.bodyLarge,
                ),
              ),
            )
          : SingleChildScrollView(
              padding: EdgeInsets.fromLTRB(
                SolSpace.lg,
                SolSpace.lg,
                SolSpace.lg,
                SolSpace.xxl + MediaQuery.paddingOf(context).bottom,
              ),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 960),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      PostHeader(
                        item: post,
                        isFullPost: true,
                        isCompact: false,
                        renderingPadding: EdgeInsets.zero,
                      ),
                      const Gap(SolSpace.md),
                      PostBody(
                        item: post,
                        isFullPost: true,
                        isTextSelectable: true,
                        renderingPadding: EdgeInsets.zero,
                      ),
                      const Gap(SolSpace.xl),
                      _buildAnalyticsCard(context, post),
                      if (post.reactionsCount.isNotEmpty) ...[
                        const Gap(SolSpace.lg),
                        _buildReactionsCard(context, post),
                      ],
                      const Gap(SolSpace.lg),
                      _buildMetricsCard(context, post),
                      const Gap(SolSpace.lg),
                      _buildActionsSection(context, post),
                    ],
                  ),
                ),
              ),
            ),
    );
  }

  Widget _buildAnalyticsCard(BuildContext context, SnPost post) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: scheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      child: Padding(
        padding: const EdgeInsets.all(SolSpace.card),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            PostAnalyticsSection(postId: post.id),
            const Gap(SolSpace.lg),
            Row(
              children: [
                _buildMetricChip(
                  context,
                  Symbols.visibility,
                  '${post.viewsUnique}',
                  'postMetricUnique'.tr(),
                ),
                const Gap(SolSpace.sm),
                _buildMetricChip(
                  context,
                  Icons.bar_chart,
                  '${post.viewsTotal}',
                  'total'.tr(),
                ),
                const Gap(SolSpace.sm),
                _buildMetricChip(
                  context,
                  Symbols.thumb_up,
                  '${post.upvotes}',
                  'postMetricUp'.tr(),
                ),
                const Gap(SolSpace.sm),
                _buildMetricChip(
                  context,
                  Symbols.thumb_down,
                  '${post.downvotes}',
                  'postMetricDown'.tr(),
                ),
              ],
            ),
            const Gap(SolSpace.md),
            Row(
              children: [
                Icon(
                  Symbols.chat_bubble,
                  size: 14,
                  color: scheme.onSurfaceVariant,
                ),
                const Gap(SolSpace.xs),
                Text(
                  'postRepliesSummary'.tr(args: ['${post.repliesCount}']),
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
            const Gap(SolSpace.sm),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  'postCreatedLine'.tr(
                    args: [post.createdAt?.formatSystem() ?? '-'],
                  ),
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                if (post.editedAt != null)
                  Text(
                    'postEditedLine'.tr(args: [post.editedAt!.formatSystem()]),
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildReactionsCard(BuildContext context, SnPost post) {
    final theme = Theme.of(context);
    return Card(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: theme.colorScheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      child: Padding(
        padding: const EdgeInsets.all(SolSpace.card),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'postMetricReactions'.tr(),
              style: theme.textTheme.titleMedium?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
            const Gap(SolSpace.md),
            PostReactionList(
              item: post,
              reactions: post.reactionsCount,
              reactionsMade: post.reactionsMade,
              padding: EdgeInsets.zero,
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildMetricsCard(BuildContext context, SnPost post) {
    final theme = Theme.of(context);
    final details = <({String label, String value, IconData icon})>[
      (
        label: 'postMetricPublished'.tr(),
        value: post.publishedAt?.formatSystem() ?? '-',
        icon: Symbols.schedule,
      ),
      (
        label: 'postMetricCreated'.tr(),
        value: post.createdAt?.formatSystem() ?? '-',
        icon: Symbols.event,
      ),
      (
        label: 'edited'.tr(),
        value: post.editedAt?.formatSystem() ?? '-',
        icon: Symbols.edit,
      ),
      (
        label: 'visibility'.tr(),
        value: PostVisibilityHelpers.getVisibilityText(post.visibility).tr(),
        icon: PostVisibilityHelpers.getVisibilityIcon(post.visibility),
      ),
      (
        label: 'replies'.tr(),
        value: '${post.repliesCount}',
        icon: Symbols.chat_bubble,
      ),
      (
        label: 'attachments'.tr(),
        value: '${post.attachments.length}',
        icon: Symbols.attach_file,
      ),
      (label: 'tags'.tr(), value: '${post.tags.length}', icon: Symbols.label),
      (
        label: 'categories'.tr(),
        value: '${post.categories.length}',
        icon: Symbols.category,
      ),
      (
        label: 'postMetricFeatured'.tr(),
        value: '${post.featuredRecords.length}',
        icon: Symbols.highlight,
      ),
      (
        label: 'postMetricScore'.tr(),
        value: '${post.awardedScore}',
        icon: Symbols.emoji_events,
      ),
    ];

    return Card(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: theme.colorScheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      child: Padding(
        padding: const EdgeInsets.all(SolSpace.card),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'details'.tr(),
              style: theme.textTheme.titleMedium?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
            const Gap(SolSpace.md),
            LayoutBuilder(
              builder: (context, constraints) {
                final columns = constraints.maxWidth >= 600 ? 5 : 2;
                const spacing = SolSpace.sm;
                final itemWidth =
                    (constraints.maxWidth - spacing * (columns - 1)) / columns;
                return Wrap(
                  spacing: spacing,
                  runSpacing: spacing,
                  children: [
                    for (final detail in details)
                      Container(
                        width: itemWidth,
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.md,
                          vertical: SolSpace.sm,
                        ),
                        decoration: BoxDecoration(
                          color: theme.colorScheme.surfaceContainer,
                          borderRadius: BorderRadius.circular(SolRadius.sm),
                        ),
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Icon(
                              detail.icon,
                              size: 14,
                              color: theme.colorScheme.secondary,
                            ),
                            const Gap(SolSpace.sm),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    detail.label,
                                    style: theme.textTheme.labelSmall?.copyWith(
                                      color: theme.colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                  Text(
                                    detail.value,
                                    maxLines: 2,
                                    overflow: TextOverflow.ellipsis,
                                    style: theme.textTheme.bodySmall,
                                  ),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ),
                  ],
                );
              },
            ),
            if (post.tags.isNotEmpty || post.categories.isNotEmpty) ...[
              const Gap(12),
              if (post.tags.isNotEmpty)
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    Text(
                      'postMetricTagsColon'.tr(),
                      style: theme.textTheme.labelSmall,
                    ),
                    for (final tag in post.tags)
                      Chip(
                        avatar: tag.isProtected
                            ? const Icon(Symbols.lock, size: 16)
                            : null,
                        label: Text(tag.name ?? tag.slug),
                      ),
                  ],
                ),
              if (post.categories.isNotEmpty) ...[
                const Gap(8),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    Text(
                      'postMetricCategoriesColon'.tr(),
                      style: theme.textTheme.labelSmall,
                    ),
                    for (final category in post.categories)
                      Chip(label: Text(category.categoryTranslationKey.tr())),
                  ],
                ),
              ],
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildMetricChip(
    BuildContext context,
    IconData icon,
    String value,
    String label,
  ) {
    return Expanded(
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 4),
        decoration: BoxDecoration(
          color: Theme.of(context).colorScheme.surfaceContainer,
          borderRadius: BorderRadius.circular(SolRadius.sm),
        ),
        child: Column(
          children: [
            Icon(icon, size: 16, color: Theme.of(context).colorScheme.primary),
            const Gap(4),
            Text(
              value,
              style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold),
            ),
            Text(
              label,
              style: TextStyle(
                fontSize: 10,
                color: Theme.of(context).colorScheme.secondary,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildActionsSection(BuildContext context, SnPost post) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        FilledButton.icon(
          onPressed: () {
            context.router.push(PostDetailRoute(id: post.id));
          },
          icon: const Icon(Symbols.open_in_full, size: 18),
          label: const Text('openFullPost').tr(),
        ),
        const Gap(8),
        if (post.reactionsCount.isNotEmpty)
          PostReactionList(
            item: post,
            reactions: post.reactionsCount,
            reactionsMade: post.reactionsMade,
            padding: EdgeInsets.zero,
          ),
      ],
    );
  }
}
