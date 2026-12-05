import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/theme.dart';
import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// A single attached embed resolved to what its preview tile shows.
typedef _EmbedPreview = ({
  IconData icon,
  String type,
  String? brief,
  VoidCallback remove,
});

/// List tiles for the rich embeds attached to the post — survey, location,
/// fund, calendar event, work status and embed view — shown above the
/// attachment strip so an attached embed stays visible and removable without
/// opening the insert menu again.
///
/// Each tile reads like the post renderer's embed cards: the type on the first
/// line, a one-line brief of the content on the second.
class ComposeEmbedPreviews extends HookConsumerWidget {
  final ComposeState state;

  const ComposeEmbedPreviews({super.key, required this.state});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final embeds = useValueListenable(state.embeds);
    final embedView = useValueListenable(state.embedView);

    final previews = <_EmbedPreview>[
      for (final embed in embeds) _describe(embed),
      if (embedView != null)
        (
          icon: Symbols.iframe,
          type: 'embedView'.tr(),
          brief: _embedViewBrief(embedView),
          remove: () => ComposeLogic.deleteEmbedView(state),
        ),
    ];
    if (previews.isEmpty) {
      return const SizedBox.shrink();
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var index = 0; index < previews.length; index++) ...[
          if (index > 0) const Gap(SolSpace.xs),
          _EmbedPreviewTile(preview: previews[index]),
        ],
      ],
    );
  }

  _EmbedPreview _describe(Map<String, dynamic> embed) {
    final type = embed['type'];
    final title = (embed['title'] as String?)?.trim();
    switch (type) {
      case 'survey':
        return (
          icon: Symbols.how_to_vote,
          type: 'survey'.tr(),
          brief: title,
          remove: () => ComposeLogic.removeEmbed(state, 'survey'),
        );
      case 'location':
        final name = (embed['name'] as String?)?.trim();
        final address = (embed['address'] as String?)?.trim();
        return (
          icon: Symbols.location_on,
          type: 'location'.tr(),
          brief: (name == null || name.isEmpty) ? address : name,
          remove: () => ComposeLogic.removeEmbed(state, 'location'),
        );
      case 'fund':
        return (
          icon: Symbols.account_balance_wallet,
          type: 'fund'.tr(),
          brief: title,
          remove: () => ComposeLogic.removeEmbed(state, 'fund'),
        );
      case 'calendar_event':
        return (
          icon: Symbols.calendar_month,
          type: 'calendarEvent'.tr(),
          brief: title,
          remove: () => ComposeLogic.removeEmbed(state, 'calendar_event'),
        );
      case 'work_status':
        final subtitle = (embed['subtitle'] as String?)?.trim();
        final collection = (embed['collection_name'] as String?)?.trim();
        return (
          icon: Symbols.checklist,
          type: 'pulsarWorkStatuses'.tr(),
          brief: title ?? subtitle ?? collection,
          remove: () => ComposeLogic.removeEmbed(state, 'work_status'),
        );
      default:
        return (
          icon: Symbols.widgets,
          type: 'embedView'.tr(),
          brief: type?.toString(),
          remove: () {
            if (type != null) ComposeLogic.removeEmbed(state, type.toString());
          },
        );
    }
  }

  String? _embedViewBrief(SnPostEmbedView embedView) {
    final uri = Uri.tryParse(embedView.uri);
    final host = uri?.host;
    if (host == null || host.isEmpty) return embedView.uri;
    final path = uri!.path;
    return path.isEmpty || path == '/' ? host : '$host$path';
  }
}

class _EmbedPreviewTile extends StatelessWidget {
  final _EmbedPreview preview;

  const _EmbedPreviewTile({required this.preview});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final brief = preview.brief?.trim();

    return Container(
      padding: const EdgeInsets.fromLTRB(8, 5, 6, 5),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(SolRadius.sm),
      ),
      child: Row(
        children: [
          Container(
            width: 24,
            height: 24,
            decoration: BoxDecoration(
              color: colorScheme.primary.withValues(alpha: 0.12),
              borderRadius: BorderRadius.circular(SolRadius.xs),
            ),
            child: Icon(preview.icon, size: 14, color: colorScheme.primary),
          ),
          const Gap(SolSpace.sm),
          Expanded(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  preview.type,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: colorScheme.onSurface,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                if (brief != null && brief.isNotEmpty)
                  Text(
                    brief,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
              ],
            ),
          ),
          const Gap(SolSpace.xs),
          InkWell(
            borderRadius: BorderRadius.circular(SolRadius.pill),
            onTap: preview.remove,
            child: Padding(
              padding: const EdgeInsets.all(4),
              child: Icon(
                Symbols.close,
                size: 15,
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
