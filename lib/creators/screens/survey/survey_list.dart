import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:material_ui/material_ui.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/creators/screens/survey/survey_editor.dart';
import 'package:island/surveys/widgets/survey_feedback.dart';
import 'package:island/core/network.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/pagination_list.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:island/shared/widgets/extended_refresh_indicator.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

part 'survey_list.g.dart';

final surveyListNotifierProvider = AsyncNotifierProvider.family.autoDispose(
  SurveyListNotifier.new,
);

class SurveyListNotifier
    extends AsyncNotifier<PaginationState<SnSurveyWithStats>>
    with AsyncPaginationController<SnSurveyWithStats> {
  static const int pageSize = 20;

  final String? arg;
  SurveyListNotifier(this.arg);

  @override
  Future<List<SnSurveyWithStats>> fetch() async {
    final client = ref.read(solarNetworkClientProvider).dio;

    final queryParams = {
      'offset': fetchedCount.toString(),
      'take': pageSize,
      if (arg != null) 'pub': arg,
    };

    final response = await client.get(
      '/sphere/surveys/me',
      queryParameters: queryParams,
    );
    totalCount = int.parse(response.headers.value('X-Total') ?? '0');
    final items = response.data
        .map((json) => SnSurveyWithStats.fromJson(json))
        .cast<SnSurveyWithStats>()
        .toList();

    return items;
  }
}

@riverpod
Future<SnSurveyWithStats> surveyWithStats(Ref ref, String id) async {
  final apiClient = ref.watch(solarNetworkClientProvider).dio;
  final resp = await apiClient.get('/sphere/surveys/$id');
  return SnSurveyWithStats.fromJson(resp.data);
}

@RoutePage()
class CreatorSurveyListScreen extends HookConsumerWidget {
  const CreatorSurveyListScreen({
    super.key,
    @PathParam("pubName") required this.pubName,
  });

  final String pubName;

  Future<void> _createSurvey(BuildContext context, WidgetRef ref) async {
    final result = await Navigator.of(context).push<SnSurvey>(
      MaterialPageRoute(
        builder: (context) => CreatorSurveyEditorScreen(publisherName: pubName),
      ),
    );
    if (result != null && context.mounted) {
      ref.invalidate(surveyListNotifierProvider(pubName));
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return AppScaffold(
      appBar: AppBar(
        leading: const AutoLeadingButton(),
        title: Text('surveys'.tr()),
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => _createSurvey(context, ref),
        icon: const Icon(Symbols.add),
        label: Text('surveyCreate'.tr()),
      ),
      body: ExtendedRefreshIndicator(
        onRefresh: () =>
            ref.refresh(surveyListNotifierProvider(pubName).future),
        child: PaginationList(
          footerSkeletonMaxWidth: 680,
          provider: surveyListNotifierProvider(pubName),
          notifier: surveyListNotifierProvider(pubName).notifier,
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 96),
          itemBuilder: (context, index, surveyWithStats) {
            return Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 680),
                child: _CreatorSurveyItem(
                  surveyWithStats: surveyWithStats,
                  pubName: pubName,
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}

class _CreatorSurveyItem extends HookConsumerWidget {
  const _CreatorSurveyItem({
    required this.surveyWithStats,
    required this.pubName,
  });

  final SnSurveyWithStats surveyWithStats;
  final String pubName;

  bool get _isEnded {
    final endedAt = surveyWithStats.endedAt;
    if (endedAt == null) return false;
    return endedAt.toUtc().isBefore(DateTime.now().toUtc());
  }

  String _statusLabel(SnSurveyStatus status) {
    return switch (status) {
      SnSurveyStatus.draft => 'surveyDraft'.tr(),
      SnSurveyStatus.published => 'surveyPublished'.tr(),
      SnSurveyStatus.archived => 'surveyArchived'.tr(),
    };
  }

  IconData _statusIcon(SnSurveyStatus status) {
    return switch (status) {
      SnSurveyStatus.draft => Symbols.edit_note,
      SnSurveyStatus.published => Symbols.check_circle,
      SnSurveyStatus.archived => Symbols.archive,
    };
  }

  Color _statusColor(SnSurveyStatus status, ThemeData theme) {
    return switch (status) {
      SnSurveyStatus.draft => theme.colorScheme.onSurfaceVariant,
      SnSurveyStatus.published => Colors.green.shade700,
      SnSurveyStatus.archived => theme.colorScheme.tertiary,
    };
  }

  Future<void> _publish(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<bool> busy,
  ) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('surveyPublishConfirmTitle'.tr()),
        content: Text('surveyPublishConfirmContent'.tr()),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text('cancel'.tr()),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text('surveyPublish'.tr()),
          ),
        ],
      ),
    );
    if (confirmed != true || !context.mounted) return;

    busy.value = true;
    try {
      final client = ref.read(solarNetworkClientProvider).dio;
      await client.post('/sphere/surveys/${surveyWithStats.id}/publish');
      ref.invalidate(surveyListNotifierProvider(pubName));
      showSnackBar('surveyPublishedSnackbar'.tr());
    } catch (e) {
      showErrorAlert(e);
    } finally {
      if (context.mounted) busy.value = false;
    }
  }

  Future<void> _archive(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<bool> busy,
  ) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('surveyArchiveConfirmTitle'.tr()),
        content: Text('surveyArchiveConfirmContent'.tr()),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text('cancel'.tr()),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text('surveyArchive'.tr()),
          ),
        ],
      ),
    );
    if (confirmed != true || !context.mounted) return;

    busy.value = true;
    try {
      final client = ref.read(solarNetworkClientProvider).dio;
      await client.post('/sphere/surveys/${surveyWithStats.id}/archive');
      ref.invalidate(surveyListNotifierProvider(pubName));
      showSnackBar('surveyArchivedSnackbar'.tr());
    } catch (e) {
      showErrorAlert(e);
    } finally {
      if (context.mounted) busy.value = false;
    }
  }

  Future<void> _clone(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<bool> busy,
  ) async {
    busy.value = true;
    try {
      final client = ref.read(solarNetworkClientProvider).dio;
      await client.post('/sphere/surveys/${surveyWithStats.id}/clone');
      ref.invalidate(surveyListNotifierProvider(pubName));
      showSnackBar('surveyClonedSnackbar'.tr());
    } catch (e) {
      showErrorAlert(e);
    } finally {
      if (context.mounted) busy.value = false;
    }
  }

  Future<void> _delete(
    BuildContext context,
    WidgetRef ref,
    ValueNotifier<bool> busy,
  ) async {
    final theme = Theme.of(context);
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('surveyDeleteTitle'.tr()),
        content: Text('surveyDeleteContent'.tr()),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text('cancel'.tr()),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: theme.colorScheme.error,
              foregroundColor: theme.colorScheme.onError,
            ),
            onPressed: () => Navigator.of(context).pop(true),
            child: Text('delete'.tr()),
          ),
        ],
      ),
    );
    if (confirmed != true || !context.mounted) return;

    busy.value = true;
    try {
      final client = ref.read(solarNetworkClientProvider).dio;
      await client.delete('/sphere/surveys/${surveyWithStats.id}');
      ref.invalidate(surveyListNotifierProvider(pubName));
      showSnackBar('surveyDeletedSuccess'.tr());
    } catch (e) {
      showErrorAlert(e);
    } finally {
      if (context.mounted) busy.value = false;
    }
  }

  Future<void> _editSurvey(BuildContext context, WidgetRef ref) async {
    final result = await Navigator.of(context).push<SnSurvey>(
      MaterialPageRoute(
        builder: (context) => CreatorSurveyEditorScreen(
          publisherName: pubName,
          surveyId: surveyWithStats.id,
        ),
      ),
    );
    if (result != null && context.mounted) {
      ref.invalidate(surveyListNotifierProvider(pubName));
    }
  }

  void _openFeedback(BuildContext context) {
    Navigator.of(context).push(
      MaterialPageRoute(
        builder: (context) => SurveyFeedbackPage(
          surveyId: surveyWithStats.id,
          title: surveyWithStats.title,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final busy = useState(false);
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final ended = surveyWithStats.endedAt;
    final endedText = ended == null
        ? 'surveyListNoEnd'.tr()
        : MaterialLocalizations.of(context).formatMediumDate(ended);
    final status = surveyWithStats.status;
    final statusColor = _statusColor(status, theme);
    final isDraft = status == SnSurveyStatus.draft;
    final title = (surveyWithStats.title ?? '').trim().isNotEmpty
        ? surveyWithStats.title!.trim()
        : 'surveyUntitledSurvey'.tr();
    final description = (surveyWithStats.description ?? '').trim();

    return Card.filled(
      margin: const EdgeInsets.symmetric(vertical: 6),
      color: colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: busy.value
            ? null
            : () {
                if (isDraft) {
                  _editSurvey(context, ref);
                } else {
                  _openFeedback(context);
                }
              },
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (busy.value) const LinearProgressIndicator(minHeight: 2),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 14, 8, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      _StatusPill(
                        icon: _statusIcon(status),
                        label: _statusLabel(status),
                        color: statusColor,
                      ),
                      if (status == SnSurveyStatus.published && _isEnded) ...[
                        const Gap(6),
                        _StatusPill(
                          icon: Symbols.event_busy,
                          label: endedText,
                          color: Colors.orange.shade700,
                        ),
                      ],
                      if (surveyWithStats.isAnonymous) ...[
                        const Gap(6),
                        Tooltip(
                          message: 'surveyAnonymousAnswers'.tr(),
                          child: Icon(
                            Symbols.shield,
                            size: 16,
                            color: colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                      if (surveyWithStats.notifySubscribers) ...[
                        const Gap(6),
                        Tooltip(
                          message: 'surveyNotifySubscribers'.tr(),
                          child: Icon(
                            Symbols.notifications_active,
                            size: 16,
                            color: colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                      const Spacer(),
                      PopupMenuButton<String>(
                        enabled: !busy.value,
                        icon: Icon(
                          Symbols.more_vert,
                          color: colorScheme.onSurfaceVariant,
                        ),
                        itemBuilder: (context) => [
                          if (isDraft)
                            PopupMenuItem(
                              onTap: () => _editSurvey(context, ref),
                              child: Row(
                                children: [
                                  const Icon(Symbols.edit, size: 20),
                                  const Gap(12),
                                  Text('edit'.tr()),
                                ],
                              ),
                            ),
                          if (isDraft)
                            PopupMenuItem(
                              onTap: () => _publish(context, ref, busy),
                              child: Row(
                                children: [
                                  Icon(
                                    Symbols.publish,
                                    size: 20,
                                    color: Colors.green.shade700,
                                  ),
                                  const Gap(12),
                                  Text(
                                    'surveyPublish'.tr(),
                                    style: TextStyle(
                                      color: Colors.green.shade700,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          if (status == SnSurveyStatus.published)
                            PopupMenuItem(
                              onTap: () => _archive(context, ref, busy),
                              child: Row(
                                children: [
                                  Icon(
                                    Symbols.archive,
                                    size: 20,
                                    color: Colors.orange.shade700,
                                  ),
                                  const Gap(12),
                                  Text(
                                    'surveyArchive'.tr(),
                                    style: TextStyle(
                                      color: Colors.orange.shade700,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          if (!isDraft)
                            PopupMenuItem(
                              onTap: () => _clone(context, ref, busy),
                              child: Row(
                                children: [
                                  const Icon(Symbols.content_copy, size: 20),
                                  const Gap(12),
                                  Text('surveyClone'.tr()),
                                ],
                              ),
                            ),
                          PopupMenuItem(
                            onTap: () => _delete(context, ref, busy),
                            child: Row(
                              children: [
                                Icon(
                                  Symbols.delete,
                                  size: 20,
                                  color: colorScheme.error,
                                ),
                                const Gap(12),
                                Text(
                                  'surveyDeleteTitle'.tr(),
                                  style: TextStyle(color: colorScheme.error),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                  const Gap(8),
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: Text(
                      title,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (description.isNotEmpty) ...[
                    const Gap(4),
                    Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: Text(
                        description,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ],
                  const Gap(12),
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: Wrap(
                      spacing: 16,
                      runSpacing: 6,
                      children: [
                        _MetaItem(
                          icon: Symbols.quiz,
                          label: 'surveyEditorQuestionsConfigured'.tr(
                            args: ['${surveyWithStats.questions.length}'],
                          ),
                        ),
                        _MetaItem(
                          icon: Symbols.schedule,
                          label: endedText,
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 14),
              child: Row(
                children: [
                  if (isDraft) ...[
                    FilledButton.tonalIcon(
                      onPressed: busy.value
                          ? null
                          : () => _publish(context, ref, busy),
                      icon: const Icon(Symbols.publish, size: 18),
                      label: Text('surveyPublish'.tr()),
                      style: FilledButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                    ),
                    const Gap(8),
                    TextButton.icon(
                      onPressed: busy.value
                          ? null
                          : () => _editSurvey(context, ref),
                      icon: const Icon(Symbols.edit, size: 18),
                      label: Text('edit'.tr()),
                      style: TextButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                    ),
                  ] else ...[
                    FilledButton.tonalIcon(
                      onPressed: busy.value
                          ? null
                          : () => _openFeedback(context),
                      icon: const Icon(Symbols.bar_chart, size: 18),
                      label: Text('surveyFeedback'.tr()),
                      style: FilledButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                      ),
                    ),
                    const Gap(8),
                    if (status == SnSurveyStatus.published)
                      TextButton.icon(
                        onPressed: busy.value
                            ? null
                            : () => _archive(context, ref, busy),
                        icon: const Icon(Symbols.archive, size: 18),
                        label: Text('surveyArchive'.tr()),
                        style: TextButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                        ),
                      )
                    else
                      TextButton.icon(
                        onPressed: busy.value
                            ? null
                            : () => _clone(context, ref, busy),
                        icon: const Icon(Symbols.content_copy, size: 18),
                        label: Text('surveyClone'.tr()),
                        style: TextButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                        ),
                      ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _StatusPill extends StatelessWidget {
  const _StatusPill({
    required this.icon,
    required this.label,
    required this.color,
  });

  final IconData icon;
  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 14, color: color),
          const Gap(5),
          Text(
            label,
            style: Theme.of(context).textTheme.labelSmall?.copyWith(
              fontWeight: FontWeight.w700,
              color: color,
            ),
          ),
        ],
      ),
    );
  }
}

class _MetaItem extends StatelessWidget {
  const _MetaItem({required this.icon, required this.label});

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    final color = Theme.of(context).colorScheme.onSurfaceVariant;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(icon, size: 15, color: color),
        const Gap(5),
        Text(
          label,
          style: Theme.of(context).textTheme.bodySmall?.copyWith(color: color),
        ),
      ],
    );
  }
}
