import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gap/gap.dart';
import 'package:island/creators/screens/survey/survey_list.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/route.gr.dart';
import 'package:island/surveys/widgets/survey_stats_widget.dart';
import 'package:island/core/network.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

const _kCardRadius = 16.0;
const _kInnerRadius = 12.0;

/// Opens a modal bottom sheet for answering or viewing results of a survey.
Future<Map<String, dynamic>?> showSurveySubmitSheet(
  BuildContext context, {
  required String surveyId,
  bool isReadonly = false,
}) {
  return showModalBottomSheet<Map<String, dynamic>>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => SurveySubmitSheet(
      surveyId: surveyId,
      isReadonly: isReadonly,
    ),
  );
}

class SurveySubmitSheet extends ConsumerWidget {
  const SurveySubmitSheet({
    super.key,
    required this.surveyId,
    this.isReadonly = false,
  });

  final String surveyId;
  final bool isReadonly;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final surveyAsync = ref.watch(surveyWithStatsProvider(surveyId));
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final titleText = surveyAsync.whenOrNull(
      data: (survey) => (survey.title ?? '').trim().isNotEmpty
          ? survey.title!.trim()
          : 'survey'.tr(),
    );
    final publisher = surveyAsync.whenOrNull(data: (survey) => survey.publisher);

    Widget? headerSliver;
    if (surveyAsync case AsyncData(value: final survey)) {
      final hasDescription = (survey.description ?? '').trim().isNotEmpty;
      final hasEndedAt = survey.endedAt != null;
      if (hasDescription || hasEndedAt) {
        headerSliver = SliverPadding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
          sliver: SliverToBoxAdapter(
            child: Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(_kCardRadius),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (hasDescription)
                    Text(
                      survey.description!.trim(),
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                        height: 1.45,
                      ),
                    ),
                  if (hasEndedAt) ...[
                    if (hasDescription) const Gap(10),
                    Wrap(
                      spacing: 8,
                      runSpacing: 6,
                      children: [
                        _MetaPill(
                          icon: Icons.schedule_outlined,
                          label: MaterialLocalizations.of(
                            context,
                          ).formatMediumDate(survey.endedAt!),
                          backgroundColor: colorScheme.surfaceContainerHighest,
                          foregroundColor: colorScheme.onSurfaceVariant,
                        ),
                        _MetaPill(
                          icon: Icons.quiz_outlined,
                          label: 'surveyEditorQuestionsConfigured'.tr(
                            args: ['${survey.questions.length}'],
                          ),
                          backgroundColor: colorScheme.surfaceContainerHighest,
                          foregroundColor: colorScheme.onSurfaceVariant,
                        ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ),
        );
      }
    }

    return SheetScaffold(
      heightFactor: 0.85,
      titleText: titleText ?? 'survey'.tr(),
      actions: [
        if (publisher != null)
          Padding(
            padding: const EdgeInsets.only(right: 4),
            child: ActionChip(
              avatar: publisher.picture != null
                  ? ClipRRect(
                      borderRadius: BorderRadius.circular(12),
                      child: SizedBox(
                        width: 20,
                        height: 20,
                        child: CloudImageWidget(
                          file: publisher.picture!,
                          fit: BoxFit.cover,
                          noBlurhash: true,
                        ),
                      ),
                    )
                  : Icon(
                      Icons.account_circle,
                      size: 18,
                      color: colorScheme.onSurfaceVariant,
                    ),
              label: Text(
                publisher.nick,
                style: theme.textTheme.labelMedium,
              ),
              backgroundColor: colorScheme.surfaceContainerHighest,
              side: BorderSide.none,
              visualDensity: VisualDensity.compact,
              onPressed: () {
                Navigator.of(context).pop();
                context.router.push(PublisherProfileRoute(name: publisher.name));
              },
            ),
          ),
      ],
      child: SurveySubmit(
        surveyId: surveyId,
        disableCollapse: true,
        isInitiallyExpanded: true,
        isReadonly: isReadonly,
        useCustomScrollView: true,
        headerSliver: headerSliver,
        visualStyle: SurveySubmitVisualStyle.fullPage,
        onSubmit: (answers) {
          Navigator.of(context).maybePop(answers);
        },
        onCancel: () {
          Navigator.of(context).maybePop();
        },
      ),
    );
  }
}

enum SurveySubmitVisualStyle { compact, fullPage }

class SurveySubmit extends ConsumerStatefulWidget {
  const SurveySubmit({
    super.key,
    required this.surveyId,
    required this.onSubmit,
    this.initialAnswers,
    this.onCancel,
    this.showProgress = true,
    this.isReadonly = false,
    this.isInitiallyExpanded = false,
    this.disableCollapse = false,
    this.visualStyle = SurveySubmitVisualStyle.compact,
    this.useCustomScrollView = false,
    this.headerSliver,
  });

  final String surveyId;

  /// Callback when user submits all answers. Map questionId -> answer.
  final void Function(Map<String, dynamic> answers) onSubmit;

  /// Optional initial answers, keyed by questionId.
  final Map<String, dynamic>? initialAnswers;

  /// Optional cancel callback.
  final VoidCallback? onCancel;

  /// Whether to show answered progress.
  final bool showProgress;

  final bool isReadonly;

  /// Whether the survey should start expanded instead of collapsed.
  final bool isInitiallyExpanded;

  /// When true, the survey cannot be collapsed and always stays expanded.
  final bool disableCollapse;

  final SurveySubmitVisualStyle visualStyle;

  /// When true, renders all questions inside a [CustomScrollView] with a
  /// pinned bottom action bar (ideal for sheets and full-height containers).
  final bool useCustomScrollView;

  /// Optional sliver placed at the top of the [CustomScrollView].
  final Widget? headerSliver;

  @override
  ConsumerState<SurveySubmit> createState() => _SurveySubmitState();
}

class _SurveySubmitState extends ConsumerState<SurveySubmit> {
  List<SnSurveyQuestion>? _questions;
  bool _submitting = false;
  bool _isModifying = false;
  bool _isCollapsed = true;

  /// Tracks which server survey/answer snapshot has been hydrated into [_answers]
  /// so provider rebuilds never clobber in-progress user edits.
  String? _hydratedSurveyId;
  DateTime? _hydratedAnswerUpdatedAt;

  /// Collected answers, keyed by questionId
  late Map<String, dynamic> _answers;

  /// Per-question text controllers for free-text questions
  final Map<String, TextEditingController> _textControllers = {};

  @override
  void initState() {
    super.initState();
    _answers = Map<String, dynamic>.from(widget.initialAnswers ?? {});
    _isCollapsed = widget.disableCollapse ? false : !widget.isInitiallyExpanded;
  }

  @override
  void didUpdateWidget(covariant SurveySubmit oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.surveyId != widget.surveyId) {
      _hydratedSurveyId = null;
      _hydratedAnswerUpdatedAt = null;
      _answers = Map<String, dynamic>.from(widget.initialAnswers ?? {});
      _isModifying = false;
      _disposeTextControllers();
    }
    if (oldWidget.disableCollapse != widget.disableCollapse &&
        widget.disableCollapse) {
      _isCollapsed = false;
    }
  }

  void _disposeTextControllers() {
    for (final controller in _textControllers.values) {
      controller.dispose();
    }
    _textControllers.clear();
  }

  @override
  void dispose() {
    _disposeTextControllers();
    super.dispose();
  }

  bool get _isFullPage =>
      widget.visualStyle == SurveySubmitVisualStyle.fullPage;

  bool _isExpired(SnSurveyWithStats survey) {
    final endedAt = survey.endedAt;
    if (endedAt == null) return false;
    return endedAt.toUtc().isBefore(DateTime.now().toUtc());
  }

  TextEditingController _controllerFor(SnSurveyQuestion q) {
    return _textControllers.putIfAbsent(q.id, () {
      final saved = _answers[q.id];
      return TextEditingController(text: saved is String ? saved : '');
    });
  }

  void _syncWithSurveyData(SnSurveyWithStats survey) {
    final sortedQuestions = [...survey.questions]
      ..sort((a, b) => a.order.compareTo(b.order));
    _questions = sortedQuestions;

    final surveyChanged = _hydratedSurveyId != survey.id;
    final answerUpdatedAt = survey.userAnswer?.updatedAt;
    final serverAnswerChanged =
        !_isModifying && answerUpdatedAt != _hydratedAnswerUpdatedAt;

    if (surveyChanged || serverAnswerChanged) {
      _hydratedSurveyId = survey.id;
      _hydratedAnswerUpdatedAt = answerUpdatedAt;
      if (survey.userAnswer != null && survey.userAnswer!.answer.isNotEmpty) {
        _answers = Map<String, dynamic>.from(survey.userAnswer!.answer);
      } else if (surveyChanged) {
        _answers = Map<String, dynamic>.from(widget.initialAnswers ?? {});
      }
      // Sync existing text controllers with hydrated answers
      for (final q in sortedQuestions) {
        if (q.type == SnSurveyQuestionType.freeText &&
            _textControllers.containsKey(q.id)) {
          final saved = _answers[q.id];
          _textControllers[q.id]!.text = saved is String ? saved : '';
        }
      }
    }
  }

  bool _isQuestionAnswered(SnSurveyQuestion q) {
    final value = _answers[q.id];
    switch (q.type) {
      case SnSurveyQuestionType.singleChoice:
        return value is String && value.isNotEmpty;
      case SnSurveyQuestionType.multipleChoice:
        return value is List && value.isNotEmpty;
      case SnSurveyQuestionType.yesNo:
        return value is bool;
      case SnSurveyQuestionType.rating:
        return value is num;
      case SnSurveyQuestionType.freeText:
        final text = _textControllers[q.id]?.text ?? (value is String ? value : '');
        return text.trim().isNotEmpty;
    }
  }

  bool _areAllRequiredAnswered() {
    if (_questions == null) return false;
    for (final q in _questions!) {
      if (q.isRequired && !_isQuestionAnswered(q)) return false;
    }
    return true;
  }

  int _answeredCount() {
    if (_questions == null) return 0;
    var count = 0;
    for (final q in _questions!) {
      if (_isQuestionAnswered(q)) count++;
    }
    return count;
  }

  void _syncTextAnswersToMap() {
    for (final entry in _textControllers.entries) {
      final text = entry.value.text.trim();
      if (text.isEmpty) {
        _answers.remove(entry.key);
      } else {
        _answers[entry.key] = text;
      }
    }
  }

  Future<void> _submitToServer(SnSurveyWithStats survey) async {
    _syncTextAnswersToMap();

    for (final q in _questions!) {
      if (q.isRequired && !_isQuestionAnswered(q)) {
        showSnackBar('${'required'.tr()}: ${q.title}');
        return;
      }
    }

    setState(() {
      _submitting = true;
    });

    try {
      final dio = ref.read(solarNetworkClientProvider).dio;

      await dio.post(
        '/sphere/surveys/${survey.id}/answer',
        data: {'answer': _answers},
      );

      ref.invalidate(surveyWithStatsProvider(widget.surveyId));

      if (mounted) {
        setState(() {
          _isModifying = false;
        });
      }

      widget.onSubmit(Map<String, dynamic>.unmodifiable(_answers));

      showSnackBar('surveyAnswerSubmitted'.tr());
      HapticFeedback.heavyImpact();
    } catch (e) {
      showErrorAlert(e);
    } finally {
      if (mounted) {
        setState(() {
          _submitting = false;
        });
      }
    }
  }

  String _questionTypeHint(SnSurveyQuestion q) {
    final selectedList = _answers[q.id];
    final selectedCount = selectedList is List ? selectedList.length : 0;
    return switch (q.type) {
      SnSurveyQuestionType.singleChoice =>
        'surveyQuestionTypeSingleChoice'.tr(),
      SnSurveyQuestionType.multipleChoice =>
        q.maxSelections != null
            ? '${'surveyQuestionTypeMultipleChoice'.tr()} · $selectedCount / ${q.maxSelections}'
            : 'surveyQuestionTypeMultipleChoice'.tr(),
      SnSurveyQuestionType.yesNo => 'surveyQuestionTypeYesNo'.tr(),
      SnSurveyQuestionType.rating => 'surveyQuestionTypeRating'.tr(),
      SnSurveyQuestionType.freeText => 'surveyQuestionTypeFreeText'.tr(),
    };
  }

  String? _formatUserAnswer(SnSurveyQuestion q, dynamic raw) {
    if (raw == null) return null;
    switch (q.type) {
      case SnSurveyQuestionType.singleChoice:
        if (raw is! String) return null;
        final match = q.options?.where((o) => o.id == raw);
        return match != null && match.isNotEmpty ? match.first.label : null;
      case SnSurveyQuestionType.multipleChoice:
        if (raw is! List) return null;
        final ids = raw.whereType<String>().toSet();
        final labels = [
          for (final o in q.options ?? const <SnSurveyOption>[])
            if (ids.contains(o.id)) o.label,
        ];
        return labels.isEmpty ? null : labels.join(', ');
      case SnSurveyQuestionType.yesNo:
        if (raw is! bool) return null;
        return raw ? 'yes'.tr() : 'no'.tr();
      case SnSurveyQuestionType.rating:
        if (raw is! num) return null;
        final max = (q.maxValue ?? 5).round();
        return '${raw.round()} / $max';
      case SnSurveyQuestionType.freeText:
        if (raw is! String || raw.trim().isEmpty) return null;
        return raw.trim();
    }
  }

  Widget _buildStatusBanner(
    BuildContext context,
    SnSurveyWithStats survey, {
    required bool canModify,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final expired = _isExpired(survey);
    final hasUserAnswer =
        survey.userAnswer != null && survey.userAnswer!.answer.isNotEmpty;

    if (!hasUserAnswer && !expired) return const SizedBox.shrink();

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      decoration: BoxDecoration(
        color: hasUserAnswer
            ? colorScheme.secondaryContainer
            : colorScheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(_kCardRadius),
      ),
      child: Row(
        children: [
          Icon(
            hasUserAnswer
                ? Icons.check_circle_outline
                : Icons.event_busy_outlined,
            size: 18,
            color: hasUserAnswer
                ? colorScheme.onSecondaryContainer
                : colorScheme.onSurfaceVariant,
          ),
          const Gap(10),
          Expanded(
            child: Text(
              hasUserAnswer
                  ? 'surveyAnswerSubmitted'.tr()
                  : MaterialLocalizations.of(
                      context,
                    ).formatMediumDate(survey.endedAt!),
              style: theme.textTheme.bodyMedium?.copyWith(
                fontWeight: FontWeight.w600,
                color: hasUserAnswer
                    ? colorScheme.onSecondaryContainer
                    : colorScheme.onSurfaceVariant,
              ),
            ),
          ),
          if (canModify && !expired) ...[
            const Gap(8),
            TextButton.icon(
              onPressed: () {
                setState(() {
                  _isModifying = true;
                });
              },
              icon: const Icon(Icons.edit, size: 16),
              label: Text('modifyAnswers'.tr()),
              style: TextButton.styleFrom(
                foregroundColor: colorScheme.onSecondaryContainer,
                visualDensity: VisualDensity.compact,
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildQuestionItem(
    BuildContext context,
    SnSurveyWithStats survey,
    SnSurveyQuestion q,
    int index, {
    required bool showResults,
    required bool wrapInCard,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final total = _questions!.length;
    final hasUserAnswer =
        survey.userAnswer != null && survey.userAnswer!.answer.isNotEmpty;
    final userAnswerText = showResults && hasUserAnswer
        ? _formatUserAnswer(q, survey.userAnswer!.answer[q.id])
        : null;

    final inner = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (total > 1 || q.isRequired || !showResults) ...[
          Wrap(
            spacing: 6,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (total > 1)
                _MetaPill(
                  label: 'Q${index + 1}',
                  backgroundColor: colorScheme.secondaryContainer,
                  foregroundColor: colorScheme.onSecondaryContainer,
                ),
              if (!showResults)
                _MetaPill(
                  label: _questionTypeHint(q),
                  backgroundColor: colorScheme.surfaceContainerHighest,
                  foregroundColor: colorScheme.onSurfaceVariant,
                ),
              if (q.isRequired && !showResults)
                _MetaPill(
                  label: 'required'.tr(),
                  backgroundColor: colorScheme.errorContainer,
                  foregroundColor: colorScheme.onErrorContainer,
                ),
            ],
          ),
          const Gap(10),
        ],
        Text(
          q.title,
          style:
              (_isFullPage
                      ? theme.textTheme.titleMedium
                      : theme.textTheme.titleSmall)
                  ?.copyWith(fontWeight: FontWeight.w700, height: 1.3),
        ),
        if (q.description != null && q.description!.trim().isNotEmpty) ...[
          const Gap(4),
          Text(
            q.description!,
            style: theme.textTheme.bodySmall?.copyWith(
              color: colorScheme.onSurfaceVariant,
              height: 1.45,
            ),
          ),
        ],
        const Gap(12),
        if (showResults) ...[
          if (userAnswerText != null) ...[
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
              decoration: BoxDecoration(
                color: colorScheme.primaryContainer.withValues(alpha: 0.55),
                borderRadius: BorderRadius.circular(_kInnerRadius),
              ),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Icon(
                    Icons.person_outline,
                    size: 16,
                    color: colorScheme.onPrimaryContainer,
                  ),
                  const Gap(8),
                  Expanded(
                    child: Text(
                      userAnswerText,
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: colorScheme.onPrimaryContainer,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ],
              ),
            ),
            const Gap(8),
          ],
          SurveyStatsWidget(question: q, stats: survey.stats),
        ] else
          _buildQuestionInput(context, q),
      ],
    );

    if (!wrapInCard) return inner;

    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(_kCardRadius),
      ),
      child: inner,
    );
  }

  Widget _buildQuestionInput(BuildContext context, SnSurveyQuestion q) {
    switch (q.type) {
      case SnSurveyQuestionType.singleChoice:
        return _buildSingleChoice(context, q);
      case SnSurveyQuestionType.multipleChoice:
        return _buildMultipleChoice(context, q);
      case SnSurveyQuestionType.yesNo:
        return _buildYesNo(context, q);
      case SnSurveyQuestionType.rating:
        return _buildRating(context, q);
      case SnSurveyQuestionType.freeText:
        return _buildFreeText(context, q);
    }
  }

  Widget _buildSingleChoice(BuildContext context, SnSurveyQuestion q) {
    final options = [...?q.options]..sort((a, b) => a.order.compareTo(b.order));
    final selected = _answers[q.id] as String?;

    return Column(
      children: [
        for (var i = 0; i < options.length; i++) ...[
          if (i > 0) const Gap(8),
          _AnswerTile(
            compact: !_isFullPage,
            selected: selected == options[i].id,
            onTap: () {
              HapticFeedback.selectionClick();
              setState(() {
                _answers[q.id] = options[i].id;
              });
            },
            leading: Icon(
              selected == options[i].id
                  ? Icons.radio_button_checked
                  : Icons.radio_button_off,
            ),
            title: options[i].label,
            subtitle: options[i].description,
          ),
        ],
      ],
    );
  }

  Widget _buildMultipleChoice(BuildContext context, SnSurveyQuestion q) {
    final options = [...?q.options]..sort((a, b) => a.order.compareTo(b.order));
    final raw = _answers[q.id];
    final selectedSet = raw is List
        ? raw.whereType<String>().toSet()
        : <String>{};
    final maxSelections = q.maxSelections;
    final atLimit =
        maxSelections != null && selectedSet.length >= maxSelections;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var i = 0; i < options.length; i++) ...[
          if (i > 0) const Gap(8),
          Builder(
            builder: (context) {
              final opt = options[i];
              final isSelected = selectedSet.contains(opt.id);
              final isDisabled = !isSelected && atLimit;
              return _AnswerTile(
                compact: !_isFullPage,
                selected: isSelected,
                disabled: isDisabled,
                onTap: isDisabled
                    ? null
                    : () {
                        HapticFeedback.selectionClick();
                        setState(() {
                          final next = {...selectedSet};
                          if (isSelected) {
                            next.remove(opt.id);
                          } else {
                            next.add(opt.id);
                          }
                          if (next.isEmpty) {
                            _answers.remove(q.id);
                          } else {
                            _answers[q.id] = next.toList(growable: false);
                          }
                        });
                      },
                leading: Icon(
                  isSelected ? Icons.check_box : Icons.check_box_outline_blank,
                ),
                title: opt.label,
                subtitle: opt.description,
              );
            },
          ),
        ],
      ],
    );
  }

  Widget _buildYesNo(BuildContext context, SnSurveyQuestion q) {
    final selected = _answers[q.id] as bool?;
    return Row(
      children: [
        Expanded(
          child: _AnswerTile(
            compact: !_isFullPage,
            selected: selected == true,
            onTap: () {
              HapticFeedback.selectionClick();
              setState(() {
                _answers[q.id] = true;
              });
            },
            leading: const Icon(Icons.thumb_up_alt_outlined),
            title: 'yes'.tr(),
          ),
        ),
        const Gap(8),
        Expanded(
          child: _AnswerTile(
            compact: !_isFullPage,
            selected: selected == false,
            onTap: () {
              HapticFeedback.selectionClick();
              setState(() {
                _answers[q.id] = false;
              });
            },
            leading: const Icon(Icons.thumb_down_alt_outlined),
            title: 'no'.tr(),
          ),
        ),
      ],
    );
  }

  Widget _buildRating(BuildContext context, SnSurveyQuestion q) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final min = (q.minValue ?? 1).round();
    final max = (q.maxValue ?? 5).round();
    final count = (max - min + 1).clamp(1, 20);
    final useStars = count <= 5;
    final raw = _answers[q.id];
    final selected = raw is num ? raw.round() : null;

    return Container(
      width: double.infinity,
      padding: EdgeInsets.symmetric(
        horizontal: _isFullPage ? 16 : 12,
        vertical: _isFullPage ? 14 : 10,
      ),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLowest,
        borderRadius: BorderRadius.circular(_kInnerRadius),
      ),
      child: Column(
        children: [
          Wrap(
            alignment: WrapAlignment.center,
            spacing: useStars ? 4 : 8,
            runSpacing: 8,
            children: [
              for (var value = min; value <= max; value++)
                if (useStars)
                  IconButton(
                    tooltip: '$value',
                    iconSize: _isFullPage ? 32 : 28,
                    onPressed: () {
                      HapticFeedback.selectionClick();
                      setState(() {
                        _answers[q.id] = value;
                      });
                    },
                    icon: AnimatedScale(
                      duration: const Duration(milliseconds: 140),
                      scale: selected == value ? 1.15 : 1.0,
                      child: Icon(
                        (selected ?? min - 1) >= value
                            ? Icons.star_rounded
                            : Icons.star_outline_rounded,
                        color: (selected ?? min - 1) >= value
                            ? Colors.amber.shade600
                            : colorScheme.onSurfaceVariant,
                      ),
                    ),
                  )
                else
                  Material(
                    color: selected == value
                        ? colorScheme.primaryContainer
                        : colorScheme.surfaceContainerHighest,
                    borderRadius: BorderRadius.circular(_kInnerRadius),
                    clipBehavior: Clip.antiAlias,
                    child: InkWell(
                      onTap: () {
                        HapticFeedback.selectionClick();
                        setState(() {
                          _answers[q.id] = value;
                        });
                      },
                      child: SizedBox(
                        width: 40,
                        height: 40,
                        child: Center(
                          child: Text(
                            '$value',
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                              color: selected == value
                                  ? colorScheme.onPrimaryContainer
                                  : colorScheme.onSurface,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
            ],
          ),
          if (selected != null) ...[
            const Gap(6),
            _MetaPill(
              label: '$selected / $max',
              backgroundColor: colorScheme.secondaryContainer,
              foregroundColor: colorScheme.onSecondaryContainer,
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildFreeText(BuildContext context, SnSurveyQuestion q) {
    final controller = _controllerFor(q);
    return TextField(
      controller: controller,
      minLines: _isFullPage ? 3 : 2,
      maxLines: _isFullPage ? 6 : 4,
      maxLength: q.maxLength,
      decoration: InputDecoration(
        hintText: 'surveyQuestionTypeFreeText'.tr(),
        alignLabelWithHint: true,
      ),
      onChanged: (value) {
        setState(() {
          if (value.trim().isEmpty) {
            _answers.remove(q.id);
          } else {
            _answers[q.id] = value.trim();
          }
        });
      },
    );
  }

  Widget _buildSubmitBar(BuildContext context, SnSurveyWithStats survey) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final canSubmit = _areAllRequiredAnswered() && !_submitting;
    final total = _questions!.length;
    final answered = _answeredCount();

    return Row(
      children: [
        if (_isModifying)
          TextButton(
            onPressed: _submitting
                ? null
                : () {
                    setState(() {
                      _isModifying = false;
                    });
                  },
            child: Text('cancel'.tr()),
          )
        else if (widget.showProgress && total > 1)
          _MetaPill(
            label: '$answered / $total',
            backgroundColor: colorScheme.surfaceContainerHighest,
            foregroundColor: colorScheme.onSurfaceVariant,
          ),
        const Spacer(),
        FilledButton.icon(
          icon: _submitting
              ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Icons.check, size: 18),
          label: Text('submit'.tr()),
          onPressed: canSubmit ? () => _submitToServer(survey) : null,
        ),
      ],
    );
  }

  Widget _buildCollapsedView(BuildContext context, SnSurveyWithStats survey) {
    if (_isFullPage && widget.disableCollapse) {
      return const SizedBox.shrink();
    }

    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final hasUserAnswer =
        survey.userAnswer != null && survey.userAnswer!.answer.isNotEmpty;

    final showTitle =
        survey.title != null &&
        !_isFullPage &&
        !(_questions!.length == 1 &&
            !_isCollapsed &&
            survey.title!.trim() == _questions!.first.title.trim());
    final showDescription =
        survey.description != null &&
        survey.description!.isNotEmpty &&
        !_isFullPage;
    final showQuestionCount =
        !showDescription &&
        !_isFullPage &&
        (_isCollapsed || _questions!.length > 1);

    if (!showTitle &&
        !showDescription &&
        !showQuestionCount &&
        widget.disableCollapse) {
      return const SizedBox.shrink();
    }

    final content = Padding(
      padding: EdgeInsets.symmetric(
        horizontal: _isCollapsed ? 4 : 0,
        vertical: 4,
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (showTitle)
                  Text(
                    survey.title!,
                    style: theme.textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                if (showDescription) ...[
                  if (showTitle) const Gap(2),
                  Text(
                    survey.description!,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                ] else if (showQuestionCount) ...[
                  if (showTitle) const Gap(2),
                  Text(
                    'surveyEditorQuestionsConfigured'.tr(
                      args: ['${_questions!.length}'],
                    ),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
          ),
          if (_isCollapsed && hasUserAnswer) ...[
            const Gap(8),
            Icon(Icons.check_circle, size: 18, color: colorScheme.primary),
          ],
          if (!widget.disableCollapse) ...[
            const Gap(4),
            Icon(
              _isCollapsed ? Icons.expand_more : Icons.expand_less,
              size: 20,
              color: colorScheme.onSurfaceVariant,
            ),
          ],
        ],
      ),
    );

    if (widget.disableCollapse) return content;

    return InkWell(
      borderRadius: BorderRadius.circular(_kInnerRadius),
      onTap: () {
        setState(() {
          _isCollapsed = !_isCollapsed;
        });
      },
      child: content,
    );
  }

  @override
  Widget build(BuildContext context) {
    final surveyAsync = ref.watch(surveyWithStatsProvider(widget.surveyId));
    final colorScheme = Theme.of(context).colorScheme;

    return surveyAsync.when(
      loading: () => const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: CircularProgressIndicator(),
        ),
      ),
      error: (error, stack) => EmptyState(
        compact: !_isFullPage,
        icon: Icons.error_outline,
        iconColor: colorScheme.error,
        title: 'Failed to load survey',
        description: '$error',
        action: FilledButton.tonalIcon(
          onPressed: () =>
              ref.invalidate(surveyWithStatsProvider(widget.surveyId)),
          icon: const Icon(Icons.refresh, size: 18),
          label: Text('retry'.tr()),
        ),
      ),
      data: (survey) {
        _syncWithSurveyData(survey);

        if (_questions == null || _questions!.isEmpty) {
          return const SizedBox.shrink();
        }

        final expired = _isExpired(survey);
        final hasUserAnswer =
            survey.userAnswer != null && survey.userAnswer!.answer.isNotEmpty;
        final showResults =
            widget.isReadonly || expired || (hasUserAnswer && !_isModifying);
        final canModify = !widget.isReadonly && !expired && hasUserAnswer;

        if (widget.useCustomScrollView) {
          final statusBanner = showResults
              ? _buildStatusBanner(context, survey, canModify: canModify)
              : const SizedBox.shrink();
          final hasBanner = statusBanner is! SizedBox;

          return Column(
            children: [
              Expanded(
                child: CustomScrollView(
                  slivers: [
                    if (widget.headerSliver != null) widget.headerSliver!,
                    if (hasBanner)
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
                        sliver: SliverToBoxAdapter(child: statusBanner),
                      ),
                    SliverPadding(
                      padding: EdgeInsets.fromLTRB(
                        16,
                        0,
                        16,
                        showResults ? 24 : 16,
                      ),
                      sliver: SliverList.separated(
                        itemCount: _questions!.length,
                        separatorBuilder: (_, _) => const Gap(12),
                        itemBuilder: (context, index) => _buildQuestionItem(
                          context,
                          survey,
                          _questions![index],
                          index,
                          showResults: showResults,
                          wrapInCard: true,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              if (!showResults)
                Material(
                  color: colorScheme.surfaceContainer,
                  child: SafeArea(
                    top: false,
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
                      child: _buildSubmitBar(context, survey),
                    ),
                  ),
                ),
            ],
          );
        }

        if (_isCollapsed) {
          return _buildCollapsedView(context, survey);
        }

        final showHeaderRow = !(_isFullPage && widget.disableCollapse);
        final headerRow = showHeaderRow
            ? _buildCollapsedView(context, survey)
            : const SizedBox.shrink();
        final hasVisibleHeader = showHeaderRow && headerRow is! SizedBox;
        final wrapEachQuestion = _questions!.length > 1;

        final statusBanner = showResults
            ? _buildStatusBanner(context, survey, canModify: canModify)
            : const SizedBox.shrink();
        final hasBanner = statusBanner is! SizedBox;

        final content = Column(
          key: ValueKey(showResults ? 'results' : 'answering'),
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (hasBanner) ...[
              statusBanner,
              const Gap(12),
            ],
            for (var i = 0; i < _questions!.length; i++) ...[
              if (i > 0) const Gap(12),
              _buildQuestionItem(
                context,
                survey,
                _questions![i],
                i,
                showResults: showResults,
                wrapInCard: wrapEachQuestion,
              ),
            ],
            if (!showResults) ...[
              const Gap(16),
              _buildSubmitBar(context, survey),
            ],
          ],
        );

        return AnimatedSize(
          duration: const Duration(milliseconds: 260),
          curve: Curves.easeOutCubic,
          alignment: Alignment.topCenter,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (hasVisibleHeader) ...[
                headerRow,
                const Gap(12),
              ],
              AnimatedSwitcher(
                duration: const Duration(milliseconds: 240),
                switchInCurve: Curves.easeOutCubic,
                switchOutCurve: Curves.easeInCubic,
                layoutBuilder: (currentChild, previousChildren) => Stack(
                  alignment: Alignment.topCenter,
                  children: [
                    ...previousChildren,
                    ?currentChild,
                  ],
                ),
                transitionBuilder: (child, anim) {
                  final slide = Tween<Offset>(
                    begin: const Offset(0, 0.04),
                    end: Offset.zero,
                  ).animate(anim);
                  return FadeTransition(
                    opacity: anim,
                    child: SlideTransition(position: slide, child: child),
                  );
                },
                child: content,
              ),
            ],
          ),
        );
      },
    );
  }
}

class _MetaPill extends StatelessWidget {
  const _MetaPill({
    this.icon,
    required this.label,
    required this.backgroundColor,
    required this.foregroundColor,
  });

  final IconData? icon;
  final String label;
  final Color backgroundColor;
  final Color foregroundColor;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(999),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 14, color: foregroundColor),
            const Gap(5),
          ],
          Text(
            label,
            style: Theme.of(context).textTheme.labelSmall?.copyWith(
              color: foregroundColor,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

class _AnswerTile extends StatelessWidget {
  const _AnswerTile({
    required this.selected,
    required this.onTap,
    required this.leading,
    required this.title,
    this.subtitle,
    this.compact = false,
    this.disabled = false,
  });

  final bool selected;
  final VoidCallback? onTap;
  final Widget leading;
  final String title;
  final String? subtitle;
  final bool compact;
  final bool disabled;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final radius = BorderRadius.circular(_kInnerRadius);

    return AnimatedOpacity(
      duration: const Duration(milliseconds: 160),
      opacity: disabled ? 0.45 : 1.0,
      child: Material(
        color: selected
            ? colorScheme.primaryContainer
            : colorScheme.surfaceContainerLowest,
        borderRadius: radius,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          borderRadius: radius,
          child: Padding(
            padding: EdgeInsets.symmetric(
              horizontal: compact ? 12 : 14,
              vertical: compact ? 11 : 13,
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Padding(
                  padding: const EdgeInsets.only(top: 1),
                  child: IconTheme(
                    data: IconThemeData(
                      color: selected
                          ? colorScheme.onPrimaryContainer
                          : colorScheme.onSurfaceVariant,
                      size: 20,
                    ),
                    child: leading,
                  ),
                ),
                const Gap(12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        title,
                        style: theme.textTheme.bodyLarge?.copyWith(
                          fontWeight: selected
                              ? FontWeight.w700
                              : FontWeight.w500,
                          color: selected
                              ? colorScheme.onPrimaryContainer
                              : colorScheme.onSurface,
                        ),
                      ),
                      if (subtitle != null && subtitle!.isNotEmpty) ...[
                        const Gap(3),
                        Text(
                          subtitle!,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: selected
                                ? colorScheme.onPrimaryContainer.withValues(
                                    alpha: 0.8,
                                  )
                                : colorScheme.onSurfaceVariant,
                            height: 1.35,
                          ),
                        ),
                      ],
                    ],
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
