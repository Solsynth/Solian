import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/posts/pods/post_list.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/explore_card.dart';

class PostFilterWidget extends HookConsumerWidget {
  final TabController categoryTabController;
  final PostListQuery initialQuery;
  final ValueChanged<PostListQuery> onQueryChanged;
  final bool hideSearch;
  final bool showSearchAtTop;

  const PostFilterWidget({
    super.key,
    required this.categoryTabController,
    required this.initialQuery,
    required this.onQueryChanged,
    this.hideSearch = false,
    this.showSearchAtTop = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final showSearchInAdvanced = !hideSearch && !showSearchAtTop;
    final initialShowAdvancedFilters =
        (showSearchInAdvanced &&
            (initialQuery.queryTerm?.isNotEmpty ?? false)) ||
        initialQuery.searchEngine != null ||
        initialQuery.periodStart != null ||
        initialQuery.periodEnd != null ||
        initialQuery.order != null;

    final includeReplies = useState<bool?>(
      initialQuery.includeReplies ?? false,
    );
    final mediaOnly = useState<bool>(initialQuery.mediaOnly ?? false);
    final queryTerm = useState<String?>(initialQuery.queryTerm);
    final searchEngine = useState<String?>(initialQuery.searchEngine);
    final order = useState<String?>(initialQuery.order);
    final orderDesc = useState<bool>(initialQuery.orderDesc);
    final periodStart = useState<int?>(initialQuery.periodStart);
    final periodEnd = useState<int?>(initialQuery.periodEnd);
    final type = useState<int?>(initialQuery.type);
    final showAdvancedFilters = useState<bool>(initialShowAdvancedFilters);
    final searchController = useTextEditingController(
      text: initialQuery.queryTerm,
    );

    void updateQuery() {
      final newQuery = initialQuery.copyWith(
        includeReplies: includeReplies.value,
        mediaOnly: mediaOnly.value,
        queryTerm: queryTerm.value,
        searchEngine: searchEngine.value,
        order: order.value,
        periodStart: periodStart.value,
        periodEnd: periodEnd.value,
        orderDesc: orderDesc.value,
        type: type.value,
      );
      onQueryChanged(newQuery);
    }

    Future<void> pickDate(ValueNotifier<int?> target) async {
      final pickedDate = await showDatePicker(
        context: context,
        initialDate: target.value != null
            ? DateTime.fromMillisecondsSinceEpoch(target.value! * 1000)
            : DateTime.now(),
        firstDate: DateTime(2000),
        lastDate: DateTime.now().add(const Duration(days: 365)),
      );
      if (pickedDate != null) {
        target.value = pickedDate.millisecondsSinceEpoch ~/ 1000;
        updateQuery();
      }
    }

    void resetAdvancedFilters() {
      if (showSearchInAdvanced) {
        queryTerm.value = null;
        searchController.clear();
      }
      searchEngine.value = null;
      order.value = null;
      orderDesc.value = true;
      periodStart.value = null;
      periodEnd.value = null;
      updateQuery();
    }

    final activeAdvancedCount = [
      showSearchInAdvanced && (queryTerm.value?.isNotEmpty == true),
      searchEngine.value != null,
      order.value != null,
      periodStart.value != null,
      periodEnd.value != null,
    ].where((it) => it).length;

    useEffect(() {
      includeReplies.value = initialQuery.includeReplies ?? false;
      mediaOnly.value = initialQuery.mediaOnly ?? false;
      queryTerm.value = initialQuery.queryTerm;
      searchEngine.value = initialQuery.searchEngine;
      order.value = initialQuery.order;
      orderDesc.value = initialQuery.orderDesc;
      periodStart.value = initialQuery.periodStart;
      periodEnd.value = initialQuery.periodEnd;
      type.value = initialQuery.type;
      showAdvancedFilters.value = initialShowAdvancedFilters;
      if (searchController.text != (initialQuery.queryTerm ?? '')) {
        searchController.text = initialQuery.queryTerm ?? '';
      }
      return null;
    }, [initialQuery, initialShowAdvancedFilters]);

    useEffect(() {
      void onTabChanged() {
        final tabIndex = categoryTabController.index;
        type.value = switch (tabIndex) {
          1 => 0,
          2 => 1,
          _ => null,
        };
        updateQuery();
      }

      categoryTabController.addListener(onTabChanged);
      return () => categoryTabController.removeListener(onTabChanged);
    }, [categoryTabController]);

    Widget buildSearchField() {
      return TextField(
        controller: searchController,
        decoration: InputDecoration(
          labelText: 'search'.tr(),
          hintText: 'searchPosts'.tr(),
          prefixIcon: const Icon(Symbols.search, size: 20),
          suffixIcon: (queryTerm.value?.isNotEmpty ?? false)
              ? IconButton(
                  icon: const Icon(Symbols.close, size: 18),
                  onPressed: () {
                    searchController.clear();
                    queryTerm.value = null;
                    updateQuery();
                  },
                )
              : null,
        ),
        onChanged: (value) {
          queryTerm.value = value.isEmpty ? null : value;
          updateQuery();
        },
      );
    }

    final quickChips = <Widget>[
      _TypeFilterChip(
        value: type.value,
        onSelected: (value) {
          type.value = value;
          final tabIndex = switch (value) {
            0 => 1,
            1 => 2,
            _ => 0,
          };
          if (categoryTabController.index != tabIndex) {
            categoryTabController.animateTo(tabIndex);
          } else {
            updateQuery();
          }
        },
      ),
      _FilterChipButton(
        icon: Symbols.reply,
        label: 'reply'.tr(),
        trailingIcon: switch (includeReplies.value) {
          true => Symbols.check_circle,
          false => Symbols.remove_circle,
          null => Symbols.radio_button_unchecked,
        },
        emphasized: includeReplies.value == true,
        onTap: () {
          includeReplies.value = switch (includeReplies.value) {
            false => null,
            null => true,
            true => false,
          };
          updateQuery();
        },
      ),
      _FilterChipButton(
        icon: Symbols.attachment,
        label: 'attachments'.tr(),
        trailingIcon: mediaOnly.value ? Symbols.check_circle : null,
        emphasized: mediaOnly.value,
        onTap: () {
          mediaOnly.value = !mediaOnly.value;
          updateQuery();
        },
      ),
    ];

    final advancedToggle = _AdvancedFilterChip(
      expanded: showAdvancedFilters.value,
      activeCount: activeAdvancedCount,
      onTap: () {
        showAdvancedFilters.value = !showAdvancedFilters.value;
      },
    );

    Widget buildSortDropdown() {
      return DropdownButtonFormField<String?>(
        isExpanded: true,
        borderRadius: SolRadius.menuRadius,
        decoration: InputDecoration(
          labelText: 'sortBy'.tr(),
          prefixIcon: const Icon(Symbols.sort, size: 20),
        ),
        initialValue: order.value,
        items: [
          DropdownMenuItem<String?>(
            value: 'date',
            child: Text('date'.tr(), overflow: TextOverflow.ellipsis),
          ),
          DropdownMenuItem<String?>(
            value: 'popularity',
            child: Text('popularity'.tr(), overflow: TextOverflow.ellipsis),
          ),
        ],
        onChanged: (value) {
          order.value = value;
          updateQuery();
        },
      );
    }

    Widget buildOrderDropdown() {
      return DropdownButtonFormField<bool>(
        isExpanded: true,
        borderRadius: SolRadius.menuRadius,
        decoration: InputDecoration(
          labelText: 'order'.tr(),
          prefixIcon: const Icon(Symbols.swap_vert, size: 20),
        ),
        initialValue: orderDesc.value,
        items: [
          DropdownMenuItem<bool>(
            value: true,
            child: Text('descending'.tr(), overflow: TextOverflow.ellipsis),
          ),
          DropdownMenuItem<bool>(
            value: false,
            child: Text('ascending'.tr(), overflow: TextOverflow.ellipsis),
          ),
        ],
        onChanged: (value) {
          orderDesc.value = value ?? true;
          updateQuery();
        },
      );
    }

    Widget buildFromDateField() {
      return _DateFieldButton(
        label: 'fromDate'.tr(),
        value: periodStart.value,
        onTap: () => pickDate(periodStart),
        onClear: periodStart.value == null
            ? null
            : () {
                periodStart.value = null;
                updateQuery();
              },
      );
    }

    Widget buildToDateField() {
      return _DateFieldButton(
        label: 'toDate'.tr(),
        value: periodEnd.value,
        onTap: () => pickDate(periodEnd),
        onClear: periodEnd.value == null
            ? null
            : () {
                periodEnd.value = null;
                updateQuery();
              },
      );
    }

    return Align(
      alignment: Alignment.topCenter,
      heightFactor: 1.0,
      child: ExploreCard(
        padding: const EdgeInsets.all(SolSpace.lg),
        child: LayoutBuilder(
          builder: (context, constraints) {
            final isWideBar = constraints.maxWidth >= 520;
            final useTwoColumns = constraints.maxWidth >= 380;

            return Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (!hideSearch && showSearchAtTop) ...[
                  buildSearchField(),
                  const Gap(SolSpace.md),
                ],
                if (isWideBar)
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.center,
                    children: [
                      Expanded(
                        child: Wrap(
                          spacing: SolSpace.sm,
                          runSpacing: SolSpace.sm,
                          children: quickChips,
                        ),
                      ),
                      const Gap(SolSpace.sm),
                      advancedToggle,
                    ],
                  )
                else
                  Wrap(
                    spacing: SolSpace.sm,
                    runSpacing: SolSpace.sm,
                    children: [...quickChips, advancedToggle],
                  ),
                AnimatedCrossFade(
                  firstChild: const SizedBox.shrink(),
                  secondChild: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      const Gap(SolSpace.lg),
                      if (showSearchInAdvanced) ...[
                        buildSearchField(),
                        const Gap(SolSpace.md),
                      ],
                      DropdownButtonFormField<String?>(
                        isExpanded: true,
                        borderRadius: SolRadius.menuRadius,
                        decoration: InputDecoration(
                          labelText: 'searchEngine'.tr(),
                          prefixIcon: const Icon(
                            Symbols.travel_explore,
                            size: 20,
                          ),
                        ),
                        initialValue: searchEngine.value,
                        items: [
                          DropdownMenuItem<String?>(
                            value: null,
                            child: Text(
                              'searchEngineDefault'.tr(),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          DropdownMenuItem<String?>(
                            value: 'semantic',
                            child: Text(
                              'searchEngineSemantic'.tr(),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          DropdownMenuItem<String?>(
                            value: 'fulltext',
                            child: Text(
                              'searchEngineFulltext'.tr(),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ],
                        onChanged: (value) {
                          searchEngine.value = value;
                          updateQuery();
                        },
                      ),
                      const Gap(SolSpace.md),
                      if (useTwoColumns)
                        Row(
                          children: [
                            Expanded(child: buildSortDropdown()),
                            const Gap(SolSpace.md),
                            Expanded(child: buildOrderDropdown()),
                          ],
                        )
                      else ...[
                        buildSortDropdown(),
                        const Gap(SolSpace.md),
                        buildOrderDropdown(),
                      ],
                      const Gap(SolSpace.md),
                      if (useTwoColumns)
                        Row(
                          children: [
                            Expanded(child: buildFromDateField()),
                            const Gap(SolSpace.md),
                            Expanded(child: buildToDateField()),
                          ],
                        )
                      else ...[
                        buildFromDateField(),
                        const Gap(SolSpace.md),
                        buildToDateField(),
                      ],
                      if (activeAdvancedCount > 0) ...[
                        const Gap(SolSpace.sm),
                        Align(
                          alignment: Alignment.centerRight,
                          child: TextButton.icon(
                            onPressed: resetAdvancedFilters,
                            icon: const Icon(Symbols.restart_alt, size: 18),
                            label: Text('clear'.tr()),
                          ),
                        ),
                      ],
                    ],
                  ),
                  crossFadeState: showAdvancedFilters.value
                      ? CrossFadeState.showSecond
                      : CrossFadeState.showFirst,
                  sizeCurve: Curves.easeOutCubic,
                  duration: const Duration(milliseconds: 200),
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

class _FilterChipButton extends StatelessWidget {
  final IconData icon;
  final String label;
  final IconData? trailingIcon;
  final bool emphasized;
  final VoidCallback onTap;

  const _FilterChipButton({
    required this.icon,
    required this.label,
    this.trailingIcon,
    required this.emphasized,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final foreground = emphasized
        ? colorScheme.onSecondaryContainer
        : colorScheme.onSurface;
    final iconColor = emphasized
        ? colorScheme.onSecondaryContainer
        : colorScheme.onSurfaceVariant;

    return Material(
      color: emphasized
          ? colorScheme.secondaryContainer
          : colorScheme.surfaceContainerHigh,
      borderRadius: BorderRadius.circular(SolRadius.chip),
      child: InkWell(
        borderRadius: BorderRadius.circular(SolRadius.chip),
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 40),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md + 2,
              vertical: SolSpace.sm,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon, size: 18, color: iconColor),
                const Gap(SolSpace.sm),
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.labelLarge?.copyWith(
                      color: foreground,
                      fontWeight: emphasized
                          ? FontWeight.w600
                          : FontWeight.w500,
                    ),
                  ),
                ),
                if (trailingIcon != null) ...[
                  const Gap(SolSpace.xs + 2),
                  Icon(trailingIcon, size: 18, color: iconColor),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _AdvancedFilterChip extends StatelessWidget {
  final bool expanded;
  final int activeCount;
  final VoidCallback onTap;

  const _AdvancedFilterChip({
    required this.expanded,
    required this.activeCount,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final active = expanded || activeCount > 0;
    final foreground = active
        ? colorScheme.onSecondaryContainer
        : colorScheme.onSurface;
    final iconColor = active
        ? colorScheme.onSecondaryContainer
        : colorScheme.onSurfaceVariant;

    return Material(
      color: active
          ? colorScheme.secondaryContainer
          : colorScheme.surfaceContainerHigh,
      borderRadius: BorderRadius.circular(SolRadius.chip),
      child: InkWell(
        borderRadius: BorderRadius.circular(SolRadius.chip),
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 40),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md + 2,
              vertical: SolSpace.sm,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Symbols.tune, size: 18, color: iconColor),
                const Gap(SolSpace.sm),
                Flexible(
                  child: Text(
                    'advancedFilters'.tr(),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.labelLarge?.copyWith(
                      color: foreground,
                      fontWeight: active ? FontWeight.w600 : FontWeight.w500,
                    ),
                  ),
                ),
                if (activeCount > 0) ...[
                  const Gap(SolSpace.sm),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: SolSpace.sm,
                      vertical: 1,
                    ),
                    decoration: BoxDecoration(
                      color: colorScheme.primary,
                      borderRadius: SolRadius.pillRadius,
                    ),
                    child: Text(
                      activeCount.toString(),
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: colorScheme.onPrimary,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                ],
                const Gap(SolSpace.xs),
                AnimatedRotation(
                  turns: expanded ? 0.5 : 0,
                  duration: const Duration(milliseconds: 200),
                  curve: Curves.easeOutCubic,
                  child: Icon(
                    Symbols.keyboard_arrow_down,
                    size: 18,
                    color: iconColor,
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

class _TypeFilterChip extends StatelessWidget {
  final int? value;
  final ValueChanged<int?> onSelected;

  const _TypeFilterChip({required this.value, required this.onSelected});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final selected = value != null;
    final foreground = selected
        ? colorScheme.onSecondaryContainer
        : colorScheme.onSurface;
    final iconColor = selected
        ? colorScheme.onSecondaryContainer
        : colorScheme.onSurfaceVariant;
    final label = switch (value) {
      0 => 'postTypePost'.tr(),
      1 => 'postArticle'.tr(),
      2 => 'postBlog'.tr(),
      _ => 'all'.tr(),
    };

    return PopupMenuButton<int?>(
      initialValue: value,
      tooltip: 'type'.tr(),
      onSelected: onSelected,
      itemBuilder: (context) => [
        PopupMenuItem<int?>(value: null, child: Text('all'.tr())),
        PopupMenuItem<int?>(value: 0, child: Text('postTypePost'.tr())),
        PopupMenuItem<int?>(value: 1, child: Text('postArticle'.tr())),
        PopupMenuItem<int?>(value: 2, child: Text('postBlog'.tr())),
      ],
      child: Material(
        color: selected
            ? colorScheme.secondaryContainer
            : colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(SolRadius.chip),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 40),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md + 2,
              vertical: SolSpace.sm,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Symbols.category, size: 18, color: iconColor),
                const Gap(SolSpace.sm),
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.labelLarge?.copyWith(
                      color: foreground,
                      fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
                    ),
                  ),
                ),
                const Gap(SolSpace.xs),
                Icon(Symbols.keyboard_arrow_down, size: 18, color: iconColor),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _DateFieldButton extends StatelessWidget {
  final String label;
  final int? value;
  final VoidCallback onTap;
  final VoidCallback? onClear;

  const _DateFieldButton({
    required this.label,
    required this.value,
    required this.onTap,
    this.onClear,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final hasValue = value != null;
    final formattedDate = hasValue
        ? DateFormat(
            'yyyy-MM-dd',
          ).format(DateTime.fromMillisecondsSinceEpoch(value! * 1000))
        : 'selectDate'.tr();

    return Material(
      color: colorScheme.surfaceContainerHigh.withValues(alpha: 0.7),
      borderRadius: SolRadius.inputRadius,
      child: InkWell(
        borderRadius: SolRadius.inputRadius,
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 56),
          child: Padding(
            padding: EdgeInsets.fromLTRB(
              SolSpace.lg,
              SolSpace.sm,
              onClear != null ? SolSpace.xs : SolSpace.lg,
              SolSpace.sm,
            ),
            child: Row(
              children: [
                Icon(
                  Symbols.calendar_today,
                  size: 20,
                  color: hasValue
                      ? colorScheme.primary
                      : colorScheme.onSurfaceVariant,
                ),
                const Gap(SolSpace.md),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        label,
                        style: theme.textTheme.labelMedium?.copyWith(
                          color: hasValue
                              ? colorScheme.primary
                              : colorScheme.onSurfaceVariant,
                          fontWeight: hasValue
                              ? FontWeight.w600
                              : FontWeight.w500,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      const Gap(SolSpace.xxs),
                      Text(
                        formattedDate,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: hasValue
                              ? colorScheme.onSurface
                              : colorScheme.onSurfaceVariant.withValues(
                                  alpha: 0.72,
                                ),
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  ),
                ),
                if (onClear != null)
                  IconButton(
                    icon: const Icon(Symbols.close, size: 18),
                    visualDensity: VisualDensity.compact,
                    onPressed: onClear,
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
