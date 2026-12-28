import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_typeahead/flutter_typeahead.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/creators/screens/publishers_form.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/posts/pods/post_categories.dart';
import 'package:island/posts/widgets/compose/compose_settings_sheet.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/posts/widgets/compose/publishers_modal.dart';
import 'package:island/realms/models/realm_permissions.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/shared/widgets/typeahead_enter_handler.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

typedef _VisibilityOption = ({
  int value,
  IconData icon,
  String title,
  String description,
  bool requiresIndividual,
});

const List<_VisibilityOption> _visibilityOptions = [
  (
    value: 0,
    icon: Symbols.public,
    title: 'postVisibilityPublic',
    description: 'postVisibilityPublicDescription',
    requiresIndividual: false,
  ),
  (
    value: 1,
    icon: Symbols.group,
    title: 'postVisibilityFriends',
    description: 'postVisibilityFriendsDescription',
    requiresIndividual: true,
  ),
  (
    value: 2,
    icon: Symbols.link_off,
    title: 'postVisibilityUnlisted',
    description: 'postVisibilityUnlistedDescription',
    requiresIndividual: false,
  ),
  (
    value: 3,
    icon: Symbols.lock,
    title: 'postVisibilityPrivate',
    description: 'postVisibilityPrivateDescription',
    requiresIndividual: false,
  ),
  (
    value: 4,
    icon: Symbols.favorite,
    title: 'postVisibilityCloseFriends',
    description: 'postVisibilityCloseFriendsDescription',
    requiresIndividual: true,
  ),
  (
    value: 5,
    icon: Symbols.public,
    title: 'postVisibilityQuitePublic',
    description: 'postVisibilityQuitePublicDescription',
    requiresIndividual: false,
  ),
];

/// Top bar inside the compose form that lifts publisher, visibility, realm and
/// schedule out of the nested settings modal so they are one tap away.
class ComposeAudienceBar extends HookConsumerWidget {
  final ComposeState state;

  const ComposeAudienceBar({super.key, required this.state});

  Future<void> _selectPublisher(BuildContext context, WidgetRef ref) async {
    if (state.currentPublisher.value == null) {
      final value = await showModalBottomSheet<dynamic>(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (context) => const NewPublisherScreen(),
      );
      if (value is SnPublisher) {
        state.currentPublisher.value = value;
        ref.invalidate(publishersManagedProvider);
      }
    } else {
      final value = await showModalBottomSheet<dynamic>(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (context) => const PublisherModal(),
      );
      if (value is SnPublisher) {
        state.currentPublisher.value = value;
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final publisher = useValueListenable(state.currentPublisher);
    final visibility = useValueListenable(state.visibility);
    final realm = useValueListenable(state.realm);
    final scheduledAt = useValueListenable(state.scheduledAt);
    final userRealms = ref.watch(realmsJoinedProvider);
    final realmPermissions =
        ref.watch(myRealmEffectivePermissionsProvider).asData?.value ??
        const <String, RealmEffectivePermissions>{};

    final isIndividualPublisher = publisher?.type == 0;
    final currentVisOption = _visibilityOptions.firstWhere(
      (o) => o.value == visibility,
      orElse: () => _visibilityOptions.first,
    );

    return Wrap(
      spacing: SolSpace.sm,
      runSpacing: SolSpace.xs,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        // Publisher selector pill
        InkWell(
          borderRadius: BorderRadius.circular(SolRadius.chip),
          onTap: () => _selectPublisher(context, ref),
          child: _MetadataPill(
            icon: ProfilePictureWidget(
              file: publisher?.picture,
              fallbackName: publisher?.nick,
              radius: 8,
              borderRadius: publisher?.type == 0 ? null : 4,
              fallbackIcon: publisher == null ? Symbols.question_mark : null,
            ),
            label: publisher?.nick ?? 'publisher'.tr(),
            active: false,
            showChevron: true,
          ),
        ),

        // Lifted Visibility selector
        PopupMenuButton<int>(
          tooltip: 'postVisibility'.tr(),
          initialValue: visibility,
          onSelected: (value) => state.visibility.value = value,
          itemBuilder: (context) => _visibilityOptions.map((option) {
            final enabled = !option.requiresIndividual || isIndividualPublisher;
            final isSelected = option.value == visibility;
            return PopupMenuItem<int>(
              value: option.value,
              enabled: enabled,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.center,
                children: [
                  Icon(
                    option.icon,
                    size: 18,
                    color: !enabled
                        ? theme.disabledColor
                        : isSelected
                        ? colorScheme.primary
                        : colorScheme.onSurfaceVariant,
                  ),
                  const Gap(SolSpace.md),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          option.title.tr(),
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: isSelected ? FontWeight.w600 : null,
                            color: !enabled
                                ? theme.disabledColor
                                : isSelected
                                ? colorScheme.primary
                                : null,
                          ),
                        ),
                        Text(
                          option.description.tr(),
                          style: theme.textTheme.bodySmall?.copyWith(
                            fontSize: 11,
                            color: !enabled
                                ? theme.disabledColor
                                : colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (isSelected) ...[
                    const Gap(SolSpace.sm),
                    Icon(Symbols.check, size: 16, color: colorScheme.primary),
                  ],
                ],
              ),
            );
          }).toList(),
          child: _MetadataPill(
            icon: Icon(
              currentVisOption.icon,
              size: 15,
              color: visibility == 0
                  ? colorScheme.onSurfaceVariant
                  : colorScheme.primary,
            ),
            label: currentVisOption.title.tr(),
            active: visibility != 0,
            showChevron: true,
          ),
        ),

        // Lifted Realm selector
        _RealmSelectorChip(
          currentRealm: realm,
          joinedRealms: userRealms.value ?? const [],
          realmPermissions: realmPermissions,
          onChanged: (value) => state.realm.value = value,
        ),

        // Active schedule indicator (opens settings to edit)
        if (scheduledAt != null)
          InkWell(
            borderRadius: BorderRadius.circular(SolRadius.chip),
            onTap: () => showComposeSettingsSheet(context, state),
            child: _MetadataPill(
              icon: Icon(
                Symbols.schedule,
                size: 15,
                color: colorScheme.primary,
              ),
              label: DateFormat.MMMd().add_Hm().format(scheduledAt.toLocal()),
              active: true,
              onClear: () => state.scheduledAt.value = null,
            ),
          ),
      ],
    );
  }
}

class _RealmSelectorChip extends StatelessWidget {
  final SnRealm? currentRealm;
  final List<SnRealm> joinedRealms;
  final Map<String, RealmEffectivePermissions> realmPermissions;
  final ValueChanged<SnRealm?> onChanged;

  const _RealmSelectorChip({
    required this.currentRealm,
    required this.joinedRealms,
    required this.realmPermissions,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    // Sentinel id for unlinking a realm in PopupMenuButton (which ignores null).
    const unlinkSentinel = '__unlink_realm__';

    final allRealms = <SnRealm>[
      if (currentRealm != null &&
          !joinedRealms.any((r) => r.id == currentRealm!.id))
        currentRealm!,
      ...joinedRealms,
    ];

    return PopupMenuButton<String>(
      tooltip: 'realm'.tr(),
      onSelected: (selectedId) {
        if (selectedId == unlinkSentinel) {
          onChanged(null);
          return;
        }
        final picked = allRealms.where((r) => r.id == selectedId).firstOrNull;
        onChanged(picked);
      },
      itemBuilder: (context) => [
        PopupMenuItem<String>(
          value: unlinkSentinel,
          child: Row(
            children: [
              Icon(
                Symbols.link_off,
                size: 18,
                color: currentRealm == null
                    ? colorScheme.primary
                    : colorScheme.onSurfaceVariant,
              ),
              const Gap(SolSpace.md),
              Expanded(
                child: Text(
                  'postUnlinkRealm'.tr(),
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: currentRealm == null ? FontWeight.w600 : null,
                    color: currentRealm == null ? colorScheme.primary : null,
                  ),
                ),
              ),
              if (currentRealm == null)
                Icon(Symbols.check, size: 16, color: colorScheme.primary),
            ],
          ),
        ),
        if (allRealms.isNotEmpty) const PopupMenuDivider(),
        ...allRealms.map((realm) {
          final isSelected = currentRealm?.id == realm.id;
          final canPost = realmPermissions[realm.id]?.canPostCreate ?? true;
          return PopupMenuItem<String>(
            value: realm.id,
            enabled: canPost,
            child: Row(
              children: [
                Opacity(
                  opacity: canPost ? 1.0 : 0.45,
                  child: ProfilePictureWidget(
                    file: realm.picture,
                    fallbackIcon: Symbols.workspaces,
                    radius: 12,
                  ),
                ),
                const Gap(SolSpace.md),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        realm.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          fontWeight: isSelected ? FontWeight.w600 : null,
                          color: !canPost
                              ? theme.disabledColor
                              : isSelected
                              ? colorScheme.primary
                              : null,
                        ),
                      ),
                      if (!canPost)
                        Text(
                          'realmNoPostPermission'.tr(),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodySmall?.copyWith(
                            fontSize: 11,
                            color: theme.disabledColor,
                          ),
                        ),
                    ],
                  ),
                ),
                if (!canPost) ...[
                  const Gap(SolSpace.sm),
                  Icon(Symbols.lock, size: 15, color: theme.disabledColor),
                ] else if (isSelected) ...[
                  const Gap(SolSpace.sm),
                  Icon(Symbols.check, size: 16, color: colorScheme.primary),
                ],
              ],
            ),
          );
        }),
      ],
      child: _MetadataPill(
        icon: currentRealm != null
            ? ProfilePictureWidget(
                file: currentRealm!.picture,
                fallbackIcon: Symbols.workspaces,
                radius: 8,
              )
            : Icon(
                Symbols.workspaces,
                size: 15,
                color: colorScheme.onSurfaceVariant,
              ),
        label: currentRealm?.name ?? 'realm'.tr(),
        active: currentRealm != null,
        showChevron: currentRealm == null,
        onClear: currentRealm != null ? () => onChanged(null) : null,
      ),
    );
  }
}

/// Lifted inline Tags & Categories section placed directly in the main compose
/// form so users can add tags and categories without opening Settings.
class ComposeInlineMetadataFields extends HookConsumerWidget {
  final ComposeState state;
  final bool enabled;

  const ComposeInlineMetadataFields({
    super.key,
    required this.state,
    this.enabled = true,
  });

  Future<List<SnPostTag>> _fetchTagSuggestions(
    String query,
    WidgetRef ref,
  ) async {
    final cleaned = query.trim().replaceFirst(RegExp(r'^#+'), '');
    if (cleaned.isEmpty) return [];
    try {
      final client = ref.read(solarNetworkClientProvider);
      final response = await client.dio.get(
        '/sphere/posts/tags',
        queryParameters: {'query': cleaned},
      );
      return response.data
          .map<SnPostTag>((json) => SnPostTag.fromJson(json))
          .toList();
    } catch (_) {
      return [];
    }
  }

  void _addTag(String raw, TextEditingController controller) {
    final cleaned = raw.trim().replaceFirst(RegExp(r'^#+'), '');
    if (cleaned.isEmpty) {
      controller.clear();
      return;
    }
    if (!state.tags.value.contains(cleaned)) {
      state.tags.value = [...state.tags.value, cleaned];
    }
    controller.clear();
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final currentTags = useValueListenable(state.tags);
    final currentCategories = useValueListenable(state.categories);
    final postCategories = ref.watch(postCategoriesProvider);

    final tagInputController = useTextEditingController();
    final tagSuggestionsController = useMemoized(
      () => SuggestionsController<SnPostTag>(),
      [],
    );

    final availableCategories = postCategories.value?.items ?? const [];

    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        // Tags take the majority of the horizontal space.
        Expanded(
          child: Wrap(
            spacing: SolSpace.sm,
            runSpacing: SolSpace.sm,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              for (final tag in currentTags)
                Container(
                  padding: const EdgeInsets.fromLTRB(12, 6, 8, 6),
                  decoration: BoxDecoration(
                    color: colorScheme.secondaryContainer,
                    borderRadius: BorderRadius.circular(SolRadius.chip),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        '#$tag',
                        style: theme.textTheme.labelMedium?.copyWith(
                          color: colorScheme.onSecondaryContainer,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                      const Gap(6),
                      InkWell(
                        borderRadius: BorderRadius.circular(SolRadius.pill),
                        onTap: enabled
                            ? () {
                                state.tags.value = state.tags.value
                                    .where((t) => t != tag)
                                    .toList();
                              }
                            : null,
                        child: Icon(
                          Symbols.close,
                          size: 14,
                          color: colorScheme.onSecondaryContainer,
                        ),
                      ),
                    ],
                  ),
                ),

              // Inline tag input with autocomplete
              ConstrainedBox(
                constraints: const BoxConstraints(minWidth: 120, maxWidth: 220),
                child: TypeAheadField<SnPostTag>(
                  controller: tagInputController,
                  suggestionsController: tagSuggestionsController,
                  direction: VerticalDirection.up,
                  autoFlipDirection: true,
                  constrainWidth: false,
                  constraints: const BoxConstraints(
                    minWidth: 240,
                    maxWidth: 320,
                    maxHeight: 240,
                  ),
                  hideOnEmpty: true,
                  hideOnLoading: true,
                  debounceDuration: const Duration(milliseconds: 280),
                  decorationBuilder: (context, child) => Material(
                    color: colorScheme.surfaceContainerHigh,
                    elevation: 8,
                    borderRadius: SolRadius.menuRadius,
                    clipBehavior: Clip.antiAlias,
                    child: child,
                  ),
                  builder: (context, controller, focusNode) {
                    return TypeAheadEnterHandler<SnPostTag>(
                      suggestionsController: tagSuggestionsController,
                      controller: controller,
                      onEnter: () => _addTag(controller.text, controller),
                      child: TextField(
                        controller: controller,
                        focusNode: focusNode,
                        enabled: enabled,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: colorScheme.onSurface,
                        ),
                        decoration: InputDecoration(
                          hintText: '# ${'addTag'.tr()}',
                          hintStyle: theme.textTheme.bodyMedium?.copyWith(
                            color: colorScheme.onSurfaceVariant.withValues(
                              alpha: 0.7,
                            ),
                          ),
                          border: InputBorder.none,
                          filled: false,
                          isDense: true,
                          isCollapsed: true,
                          contentPadding: const EdgeInsets.symmetric(
                            vertical: 6,
                          ),
                        ),
                        onChanged: (value) {
                          if (value.endsWith(',') || value.endsWith(' ')) {
                            final trimmed = value.substring(
                              0,
                              value.length - 1,
                            );
                            if (trimmed.trim().isNotEmpty) {
                              _addTag(trimmed, controller);
                            }
                          }
                        },
                        onSubmitted: (value) => _addTag(value, controller),
                      ),
                    );
                  },
                  suggestionsCallback: (pattern) =>
                      _fetchTagSuggestions(pattern, ref),
                  itemBuilder: (context, suggestion) {
                    return ListTile(
                      dense: true,
                      leading: Icon(
                        suggestion.isProtected ? Symbols.lock : Symbols.label,
                        size: 18,
                      ),
                      title: Text('#${suggestion.slug}'),
                      subtitle: Text('${suggestion.usage} posts'),
                    );
                  },
                  onSelected: (suggestion) {
                    _addTag(suggestion.slug, tagInputController);
                  },
                ),
              ),
            ],
          ),
        ),

        // Categories pinned to the right edge.
        if (availableCategories.isNotEmpty) ...[
          const Gap(SolSpace.md),
          PopupMenuButton<SnPostCategory>(
            enabled: enabled,
            tooltip: 'categories'.tr(),
            onSelected: (category) {
              final exists = state.categories.value.contains(category);
              state.categories.value = exists
                  ? state.categories.value.where((c) => c != category).toList()
                  : [...state.categories.value, category];
            },
            itemBuilder: (context) => availableCategories.map((category) {
              final isSelected = state.categories.value.contains(category);
              return PopupMenuItem<SnPostCategory>(
                value: category,
                child: Row(
                  children: [
                    Icon(
                      isSelected
                          ? Symbols.check_box
                          : Symbols.check_box_outline_blank,
                      size: 18,
                      color: isSelected
                          ? colorScheme.primary
                          : colorScheme.onSurfaceVariant,
                    ),
                    const Gap(SolSpace.sm),
                    Expanded(
                      child: Text(
                        category.categoryTranslationKey.tr(),
                        style: theme.textTheme.bodyMedium?.copyWith(
                          fontWeight: isSelected ? FontWeight.w600 : null,
                        ),
                      ),
                    ),
                  ],
                ),
              );
            }).toList(),
            child: _MetadataPill(
              icon: Icon(
                Symbols.category,
                size: 15,
                color: currentCategories.isNotEmpty
                    ? colorScheme.onTertiaryContainer
                    : colorScheme.onSurfaceVariant,
              ),
              label: currentCategories.isEmpty
                  ? 'categories'.tr()
                  : currentCategories.length == 1
                  ? currentCategories.first.categoryTranslationKey.tr()
                  : '${currentCategories.first.categoryTranslationKey.tr()} +${currentCategories.length - 1}',
              active: currentCategories.isNotEmpty,
              activeBackground: colorScheme.tertiaryContainer,
              activeForeground: colorScheme.onTertiaryContainer,
              showChevron: true,
            ),
          ),
        ],
      ],
    );
  }
}

class _MetadataPill extends StatelessWidget {
  final Widget icon;
  final String label;
  final bool active;
  final Color? activeBackground;
  final Color? activeForeground;
  final bool showChevron;
  final VoidCallback? onClear;

  const _MetadataPill({
    required this.icon,
    required this.label,
    required this.active,
    this.activeBackground,
    this.activeForeground,
    this.showChevron = false,
    this.onClear,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final bg = active
        ? (activeBackground ??
              colorScheme.primaryContainer.withValues(alpha: 0.8))
        : colorScheme.surfaceContainerHigh;
    final fg = active
        ? (activeForeground ?? colorScheme.onPrimaryContainer)
        : colorScheme.onSurfaceVariant;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(SolRadius.chip),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          icon,
          const Gap(6),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 136),
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.labelMedium?.copyWith(
                color: fg,
                fontWeight: active ? FontWeight.w600 : FontWeight.w500,
              ),
            ),
          ),
          if (onClear != null) ...[
            const Gap(6),
            GestureDetector(
              onTap: onClear,
              child: Icon(Symbols.close, size: 14, color: fg),
            ),
          ] else if (showChevron) ...[
            const Gap(2),
            Icon(Symbols.keyboard_arrow_down, size: 15, color: fg),
          ],
        ],
      ),
    );
  }
}
