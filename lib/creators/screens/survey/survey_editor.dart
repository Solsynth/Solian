import 'package:auto_route/auto_route.dart';
import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:gap/gap.dart';
import 'package:uuid/uuid.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:island/core/network.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

const _emptyGuid = '00000000-0000-0000-0000-000000000000';
const _uuid = Uuid();

class CreatorSurveyEditorScreen extends ConsumerStatefulWidget {
  const CreatorSurveyEditorScreen({
    super.key,
    required this.publisherName,
    this.surveyId,
  });

  final String publisherName;
  final String? surveyId;

  @override
  ConsumerState<CreatorSurveyEditorScreen> createState() =>
      _CreatorSurveyEditorScreenState();
}

class _CreatorSurveyEditorScreenState
    extends ConsumerState<CreatorSurveyEditorScreen> {
  final _formKey = GlobalKey<FormState>();
  final _scrollController = ScrollController();
  final Set<String> _collapsedQuestionIds = {};

  late SurveyEditorDraft _draft;
  bool _loading = true;
  bool _saving = false;
  bool _isDirty = false;
  bool _allowPop = false;
  int _loadEpoch = 0;

  bool get _isEditing =>
      widget.surveyId != null && widget.surveyId!.trim().isNotEmpty;

  @override
  void initState() {
    super.initState();
    _draft = SurveyEditorDraft.empty(publisherName: widget.publisherName);
    WidgetsBinding.instance.addPostFrameCallback((_) => _loadInitialData());
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _loadInitialData() async {
    if (!_isEditing) {
      setState(() {
        _loading = false;
      });
      return;
    }

    try {
      final dio = ref.read(solarNetworkClientProvider).dio;
      final res = await dio.get('/sphere/surveys/${widget.surveyId}');
      final json = _extractPayloadMap(res.data);
      final survey = SnSurvey.fromJson(json);
      final draft = SurveyEditorDraft.fromSurvey(
        survey,
        publisherName: widget.publisherName,
        hideResults: json['hide_results'] as bool? ?? false,
      );
      if (!mounted) return;
      setState(() {
        _draft = draft;
        _loadEpoch++;
        _loading = false;
        _isDirty = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
      });
      showErrorAlert(e);
    }
  }

  Map<String, dynamic> _extractPayloadMap(dynamic payload) {
    if (payload is Map && payload['data'] is Map<String, dynamic>) {
      return Map<String, dynamic>.from(payload['data'] as Map<String, dynamic>);
    }
    return Map<String, dynamic>.from(payload as Map);
  }

  Future<void> _pickEndAt() async {
    final now = DateTime.now();
    final initial = _draft.endedAt != null && _draft.endedAt!.isAfter(now)
        ? _draft.endedAt!
        : now.add(const Duration(days: 1));
    final pickedDate = await showDatePicker(
      context: context,
      initialDate: initial,
      firstDate: now,
      lastDate: now.add(const Duration(days: 3650)),
    );
    if (pickedDate == null || !mounted) return;

    final pickedTime = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(initial),
      builder: (context, child) {
        return MediaQuery(
          data: MediaQuery.of(context).copyWith(alwaysUse24HourFormat: true),
          child: child!,
        );
      },
    );
    if (!mounted) return;

    _setDraft(
      _draft.copyWith(
        endedAt: DateTime(
          pickedDate.year,
          pickedDate.month,
          pickedDate.day,
          pickedTime?.hour ?? 23,
          pickedTime?.minute ?? 59,
        ),
      ),
    );
  }

  void _setEndAtPreset(Duration offset) {
    final target = DateTime.now().add(offset);
    _setDraft(_draft.copyWith(endedAt: target));
  }

  void _setDraft(SurveyEditorDraft value) {
    setState(() {
      _draft = value;
      _isDirty = true;
    });
  }

  void _updateQuestion(int index, SurveyQuestionDraft question) {
    final next = [..._draft.questions];
    next[index] = question.copyWith(order: index);
    _setDraft(_draft.copyWith(questions: _normalizeQuestions(next)));
  }

  void _addQuestion(SnSurveyQuestionType type) {
    final questions = [..._draft.questions];
    final created = SurveyQuestionDraft.create(
      type: type,
      order: questions.length,
    );
    questions.add(created);
    _collapsedQuestionIds.remove(created.id);
    _setDraft(_draft.copyWith(questions: questions));
    HapticFeedback.selectionClick();

    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_scrollController.hasClients) {
        _scrollController.animateTo(
          _scrollController.position.maxScrollExtent,
          duration: const Duration(milliseconds: 280),
          curve: Curves.easeOutCubic,
        );
      }
    });
  }

  void _duplicateQuestion(int index) {
    final source = _draft.questions[index];
    final duplicated = source.duplicate(order: index + 1);
    final questions = [..._draft.questions]..insert(index + 1, duplicated);
    _collapsedQuestionIds.remove(duplicated.id);
    _setDraft(_draft.copyWith(questions: _normalizeQuestions(questions)));
    HapticFeedback.selectionClick();
  }

  void _removeQuestion(int index) {
    final removed = _draft.questions[index];
    final questions = [..._draft.questions]..removeAt(index);
    _collapsedQuestionIds.remove(removed.id);
    _setDraft(_draft.copyWith(questions: _normalizeQuestions(questions)));
  }

  void _moveQuestion(int oldIndex, int newIndex) {
    final questions = [..._draft.questions];
    if (newIndex > oldIndex) newIndex -= 1;
    if (oldIndex == newIndex ||
        oldIndex < 0 ||
        newIndex < 0 ||
        oldIndex >= questions.length ||
        newIndex >= questions.length) {
      return;
    }
    final item = questions.removeAt(oldIndex);
    questions.insert(newIndex, item);
    _setDraft(_draft.copyWith(questions: _normalizeQuestions(questions)));
  }

  void _toggleQuestionCollapsed(String id) {
    setState(() {
      if (!_collapsedQuestionIds.remove(id)) {
        _collapsedQuestionIds.add(id);
      }
    });
  }

  void _toggleAllCollapsed() {
    final allCollapsed =
        _draft.questions.isNotEmpty &&
        _draft.questions.every((q) => _collapsedQuestionIds.contains(q.id));
    setState(() {
      if (allCollapsed) {
        _collapsedQuestionIds.clear();
      } else {
        _collapsedQuestionIds
          ..clear()
          ..addAll(_draft.questions.map((q) => q.id));
      }
    });
  }

  List<SurveyQuestionDraft> _normalizeQuestions(
    List<SurveyQuestionDraft> questions,
  ) {
    return [
      for (var i = 0; i < questions.length; i++)
        questions[i].copyWith(order: i),
    ];
  }

  Future<bool> _confirmDiscard() async {
    if (!_isDirty || _saving) return true;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('cancel'.tr()),
        content: Text('surveyConfirmDiscard'.tr()),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text('cancel'.tr()),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: Theme.of(context).colorScheme.error,
              foregroundColor: Theme.of(context).colorScheme.onError,
            ),
            onPressed: () => Navigator.of(context).pop(true),
            child: Text('confirm'.tr()),
          ),
        ],
      ),
    );
    return confirmed == true;
  }

  Future<void> _handleCancel() async {
    final shouldLeave = await _confirmDiscard();
    if (!shouldLeave || !mounted) return;
    setState(() {
      _allowPop = true;
    });
    Navigator.of(context).pop();
  }

  String? _validateDraft() {
    if ((_draft.title ?? '').trim().isEmpty) {
      return 'surveyTitleRequired'.tr();
    }
    if (_draft.questions.isEmpty) {
      return 'surveyValidationMinOneQuestion'.tr();
    }

    for (var i = 0; i < _draft.questions.length; i++) {
      final q = _draft.questions[i];
      final label = q.title.trim().isEmpty
          ? 'surveyQuestionN'.tr(args: ['${i + 1}'])
          : '${'surveyQuestionN'.tr(args: ['${i + 1}'])}: ${q.title.trim()}';
      if (q.title.trim().isEmpty) {
        _collapsedQuestionIds.remove(q.id);
        return 'surveyValidationQuestionTitleRequired'.tr(args: [label]);
      }
      if (q.isChoice) {
        if (q.options.length < 2) {
          _collapsedQuestionIds.remove(q.id);
          return 'surveyValidationMinTwoOptions'.tr(args: [label]);
        }
        if (q.options.any((option) => option.label.trim().isEmpty)) {
          _collapsedQuestionIds.remove(q.id);
          return 'surveyValidationEmptyOptionLabel'.tr(args: [label]);
        }
        if (q.type == SnSurveyQuestionType.multipleChoice &&
            q.maxSelections != null) {
          if (q.maxSelections! <= 0) {
            _collapsedQuestionIds.remove(q.id);
            return 'surveyValidationInvalidMaxSelections'.tr(args: [label]);
          }
          if (q.maxSelections! > q.options.length) {
            _collapsedQuestionIds.remove(q.id);
            return 'surveyValidationMoreSelectionsThanOptions'.tr(
              args: [label],
            );
          }
        }
      }
      if (q.type == SnSurveyQuestionType.freeText &&
          q.maxLength != null &&
          q.maxLength! <= 0) {
        _collapsedQuestionIds.remove(q.id);
        return 'surveyValidationInvalidTextLimit'.tr(args: [label]);
      }
      if (q.type == SnSurveyQuestionType.rating) {
        if (q.minValue == null || q.maxValue == null) {
          _collapsedQuestionIds.remove(q.id);
          return 'surveyValidationRatingMinMax'.tr(args: [label]);
        }
        if (q.minValue! >= q.maxValue!) {
          _collapsedQuestionIds.remove(q.id);
          return 'surveyValidationMinMaxOrder'.tr(args: [label]);
        }
      }
    }

    return null;
  }

  Future<void> _submit() async {
    FocusScope.of(context).unfocus();

    final validationError = _validateDraft();
    if (validationError != null) {
      setState(() {}); // Ensure any uncollapsed invalid question renders open
      showSnackBar(validationError);
      return;
    }

    if (!_formKey.currentState!.validate()) return;

    setState(() {
      _saving = true;
    });

    final dio = ref.read(solarNetworkClientProvider).dio;
    final body = _draft.toRequestBody(includeClearEndedAt: _isEditing);

    try {
      final Response res = _isEditing
          ? await dio.patch(
              '/sphere/surveys/${_draft.id}',
              queryParameters: {'pub': widget.publisherName},
              data: body,
            )
          : await dio.post(
              '/sphere/surveys',
              queryParameters: {'pub': widget.publisherName},
              data: body,
            );

      if (!mounted) return;
      _allowPop = true;
      _isDirty = false;
      showSnackBar(_isEditing ? 'surveyUpdated'.tr() : 'surveyCreated'.tr());
      HapticFeedback.mediumImpact();
      Navigator.of(
        context,
      ).pop(SnSurvey.fromJson(_extractPayloadMap(res.data)));
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final allCollapsed =
        _draft.questions.isNotEmpty &&
        _draft.questions.every((q) => _collapsedQuestionIds.contains(q.id));

    return PopScope(
      canPop: _allowPop || !_isDirty,
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        await _handleCancel();
      },
      child: AppScaffold(
        appBar: AppBar(
          leading: const AutoLeadingButton(),
          title: Text(_isEditing ? 'surveyEdit'.tr() : 'surveyCreate'.tr()),
        ),
        body: _loading
            ? const Center(child: CircularProgressIndicator())
            : Column(
                children: [
                  Expanded(
                    child: Form(
                      key: _formKey,
                      child: ListView(
                        controller: _scrollController,
                        padding: const EdgeInsets.fromLTRB(16, 16, 16, 48),
                        children: [
                          Center(
                            child: ConstrainedBox(
                              constraints: const BoxConstraints(maxWidth: 840),
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.stretch,
                                children: [
                                  _OverviewCard(
                                    key: ValueKey('overview_$_loadEpoch'),
                                    draft: _draft,
                                    onTitleChanged: (value) => _setDraft(
                                      _draft.copyWith(
                                        title: value,
                                        clearTitle: value.trim().isEmpty,
                                      ),
                                    ),
                                    onDescriptionChanged: (value) => _setDraft(
                                      _draft.copyWith(
                                        description: value,
                                        clearDescription: value.trim().isEmpty,
                                      ),
                                    ),
                                    onPickEndedAt: _pickEndAt,
                                    onSelectEndPreset: _setEndAtPreset,
                                    onClearEndedAt: () => _setDraft(
                                      _draft.copyWith(clearEndedAt: true),
                                    ),
                                    onNotifySubscribersChanged: (value) =>
                                        _setDraft(
                                          _draft.copyWith(
                                            notifySubscribers: value,
                                          ),
                                        ),
                                    onAnonymousChanged: (value) => _setDraft(
                                      _draft.copyWith(isAnonymous: value),
                                    ),
                                    onHideResultsChanged: (value) => _setDraft(
                                      _draft.copyWith(hideResults: value),
                                    ),
                                  ),
                                  const Gap(24),
                                  _QuestionsHeader(
                                    totalQuestions: _draft.questions.length,
                                    allCollapsed: allCollapsed,
                                    onToggleAllCollapsed:
                                        _draft.questions.length >= 2
                                        ? _toggleAllCollapsed
                                        : null,
                                  ),
                                  const Gap(12),
                                  if (_draft.questions.isEmpty)
                                    _QuestionEmptyState(
                                      onAddQuestion: _addQuestion,
                                    )
                                  else ...[
                                    ReorderableListView.builder(
                                      shrinkWrap: true,
                                      physics:
                                          const NeverScrollableScrollPhysics(),
                                      buildDefaultDragHandles: false,
                                      itemCount: _draft.questions.length,
                                      onReorder: _moveQuestion,
                                      itemBuilder: (context, index) {
                                        final question =
                                            _draft.questions[index];
                                        final isCollapsed =
                                            _collapsedQuestionIds.contains(
                                              question.id,
                                            );
                                        return Padding(
                                          key: ValueKey(question.id),
                                          padding: const EdgeInsets.only(
                                            bottom: 12,
                                          ),
                                          child: _QuestionCard(
                                            index: index,
                                            total: _draft.questions.length,
                                            question: question,
                                            isCollapsed: isCollapsed,
                                            onToggleCollapse: () =>
                                                _toggleQuestionCollapsed(
                                                  question.id,
                                                ),
                                            onChanged: (next) =>
                                                _updateQuestion(index, next),
                                            onDuplicate: () =>
                                                _duplicateQuestion(index),
                                            onMoveUp: index > 0
                                                ? () => _moveQuestion(
                                                    index,
                                                    index - 1,
                                                  )
                                                : null,
                                            onMoveDown:
                                                index <
                                                    _draft.questions.length - 1
                                                ? () => _moveQuestion(
                                                    index,
                                                    index + 2,
                                                  )
                                                : null,
                                            onDelete: () =>
                                                _removeQuestion(index),
                                          ),
                                        );
                                      },
                                    ),
                                    const Gap(4),
                                    _QuickAddQuestionBar(
                                      onAddQuestion: _addQuestion,
                                    ),
                                  ],
                                ],
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                  Material(
                    color: colorScheme.surfaceContainer,
                    elevation: 2,
                    child: SafeArea(
                      top: false,
                      child: Padding(
                        padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
                        child: Center(
                          child: ConstrainedBox(
                            constraints: const BoxConstraints(maxWidth: 840),
                            child: Row(
                              children: [
                                Icon(
                                  _draft.questions.isEmpty
                                      ? Icons.info_outline
                                      : Icons.check_circle_outline,
                                  size: 18,
                                  color: _draft.questions.isEmpty
                                      ? colorScheme.onSurfaceVariant
                                      : colorScheme.primary,
                                ),
                                const Gap(8),
                                Expanded(
                                  child: Text(
                                    _draft.questions.isEmpty
                                        ? 'surveyNoQuestionsYet'.tr()
                                        : 'surveyEditorQuestionsReady'.tr(
                                            args: [
                                              '${_draft.questions.length}',
                                            ],
                                          ),
                                    style: theme.textTheme.bodyMedium?.copyWith(
                                      color: colorScheme.onSurfaceVariant,
                                    ),
                                    overflow: TextOverflow.ellipsis,
                                  ),
                                ),
                                const Gap(12),
                                TextButton(
                                  onPressed: _saving ? null : _handleCancel,
                                  child: Text('cancel'.tr()),
                                ),
                                const Gap(8),
                                FilledButton.icon(
                                  onPressed: _saving ? null : _submit,
                                  icon: _saving
                                      ? const SizedBox(
                                          width: 16,
                                          height: 16,
                                          child: CircularProgressIndicator(
                                            strokeWidth: 2,
                                          ),
                                        )
                                      : const Icon(
                                          Icons.cloud_upload_outlined,
                                          size: 18,
                                        ),
                                  label: Text(
                                    _isEditing ? 'update'.tr() : 'create'.tr(),
                                  ),
                                ),
                              ],
                            ),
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

@immutable
class SurveyEditorDraft {
  const SurveyEditorDraft({
    required this.publisherName,
    this.id,
    this.title,
    this.description,
    this.endedAt,
    required this.notifySubscribers,
    required this.isAnonymous,
    required this.hideResults,
    required this.questions,
  });

  final String publisherName;
  final String? id;
  final String? title;
  final String? description;
  final DateTime? endedAt;
  final bool notifySubscribers;
  final bool isAnonymous;
  final bool hideResults;
  final List<SurveyQuestionDraft> questions;

  factory SurveyEditorDraft.empty({required String publisherName}) {
    return SurveyEditorDraft(
      publisherName: publisherName,
      notifySubscribers: false,
      isAnonymous: false,
      hideResults: false,
      questions: const [],
    );
  }

  factory SurveyEditorDraft.fromSurvey(
    SnSurvey survey, {
    required String publisherName,
    required bool hideResults,
  }) {
    final sorted = [...survey.questions]
      ..sort((a, b) => a.order.compareTo(b.order));
    return SurveyEditorDraft(
      publisherName: publisherName,
      id: survey.id,
      title: survey.title,
      description: survey.description,
      endedAt: survey.endedAt,
      notifySubscribers: survey.notifySubscribers,
      isAnonymous: survey.isAnonymous,
      hideResults: hideResults,
      questions: [
        for (final question in sorted)
          SurveyQuestionDraft.fromQuestion(question),
      ],
    );
  }

  SurveyEditorDraft copyWith({
    String? id,
    String? title,
    bool clearTitle = false,
    String? description,
    bool clearDescription = false,
    DateTime? endedAt,
    bool clearEndedAt = false,
    bool? notifySubscribers,
    bool? isAnonymous,
    bool? hideResults,
    List<SurveyQuestionDraft>? questions,
  }) {
    return SurveyEditorDraft(
      publisherName: publisherName,
      id: id ?? this.id,
      title: clearTitle ? null : (title ?? this.title),
      description: clearDescription ? null : (description ?? this.description),
      endedAt: clearEndedAt ? null : (endedAt ?? this.endedAt),
      notifySubscribers: notifySubscribers ?? this.notifySubscribers,
      isAnonymous: isAnonymous ?? this.isAnonymous,
      hideResults: hideResults ?? this.hideResults,
      questions: questions ?? this.questions,
    );
  }

  Map<String, dynamic> toRequestBody({required bool includeClearEndedAt}) {
    return {
      'title': title?.trim(),
      'description': description?.trim().isEmpty == true
          ? null
          : description?.trim(),
      'ended_at': endedAt?.toUtc().toIso8601String(),
      if (includeClearEndedAt && endedAt == null) 'clear_ended_at': true,
      'notify_subscribers': notifySubscribers,
      'is_anonymous': isAnonymous,
      'hide_results': hideResults,
      'questions': [for (final question in questions) question.toRequestBody()],
    };
  }
}

@immutable
class SurveyQuestionDraft {
  const SurveyQuestionDraft({
    required this.id,
    required this.type,
    required this.title,
    this.description,
    required this.order,
    required this.isRequired,
    required this.options,
    this.maxSelections,
    this.maxLength,
    this.minValue,
    this.maxValue,
  });

  final String id;
  final SnSurveyQuestionType type;
  final String title;
  final String? description;
  final int order;
  final bool isRequired;
  final List<SurveyOptionDraft> options;
  final int? maxSelections;
  final int? maxLength;
  final double? minValue;
  final double? maxValue;

  bool get isChoice =>
      type == SnSurveyQuestionType.singleChoice ||
      type == SnSurveyQuestionType.multipleChoice;

  factory SurveyQuestionDraft.create({
    required SnSurveyQuestionType type,
    required int order,
  }) {
    return SurveyQuestionDraft(
      id: _uuid.v4(),
      type: type,
      title: '',
      order: order,
      isRequired: false,
      options:
          type == SnSurveyQuestionType.singleChoice ||
              type == SnSurveyQuestionType.multipleChoice
          ? [
              SurveyOptionDraft.create(
                order: 0,
                label: 'surveyOptionDefault'.tr(args: ['1']),
              ),
              SurveyOptionDraft.create(
                order: 1,
                label: 'surveyOptionDefault'.tr(args: ['2']),
              ),
            ]
          : const [],
      minValue: type == SnSurveyQuestionType.rating ? 1 : null,
      maxValue: type == SnSurveyQuestionType.rating ? 5 : null,
    );
  }

  factory SurveyQuestionDraft.fromQuestion(SnSurveyQuestion question) {
    final sortedOptions = [...?question.options]
      ..sort((a, b) => a.order.compareTo(b.order));
    return SurveyQuestionDraft(
      id: question.id,
      type: question.type,
      title: question.title,
      description: question.description,
      order: question.order,
      isRequired: question.isRequired,
      options: [
        for (final option in sortedOptions)
          SurveyOptionDraft.fromOption(option),
      ],
      maxSelections: question.maxSelections,
      maxLength: question.maxLength,
      minValue: question.minValue,
      maxValue: question.maxValue,
    );
  }

  SurveyQuestionDraft duplicate({required int order}) {
    return SurveyQuestionDraft(
      id: _uuid.v4(),
      type: type,
      title: title,
      description: description,
      order: order,
      isRequired: isRequired,
      options: [
        for (final opt in options)
          SurveyOptionDraft(
            clientKey: _uuid.v4(),
            id: _emptyGuid,
            label: opt.label,
            description: opt.description,
            order: opt.order,
          ),
      ],
      maxSelections: maxSelections,
      maxLength: maxLength,
      minValue: minValue,
      maxValue: maxValue,
    );
  }

  SurveyQuestionDraft copyWith({
    String? id,
    SnSurveyQuestionType? type,
    String? title,
    String? description,
    bool clearDescription = false,
    int? order,
    bool? isRequired,
    List<SurveyOptionDraft>? options,
    int? maxSelections,
    bool clearMaxSelections = false,
    int? maxLength,
    bool clearMaxLength = false,
    double? minValue,
    bool clearMinValue = false,
    double? maxValue,
    bool clearMaxValue = false,
  }) {
    return SurveyQuestionDraft(
      id: id ?? this.id,
      type: type ?? this.type,
      title: title ?? this.title,
      description: clearDescription ? null : (description ?? this.description),
      order: order ?? this.order,
      isRequired: isRequired ?? this.isRequired,
      options: options ?? this.options,
      maxSelections: clearMaxSelections
          ? null
          : (maxSelections ?? this.maxSelections),
      maxLength: clearMaxLength ? null : (maxLength ?? this.maxLength),
      minValue: clearMinValue ? null : (minValue ?? this.minValue),
      maxValue: clearMaxValue ? null : (maxValue ?? this.maxValue),
    );
  }

  Map<String, dynamic> toRequestBody() {
    return {
      'id': id.isEmpty ? _emptyGuid : id,
      'type': type.index,
      'options': isChoice
          ? [for (final option in options) option.toRequestBody()]
          : null,
      'title': title.trim(),
      'description': description?.trim().isEmpty == true
          ? null
          : description?.trim(),
      'order': order,
      'is_required': isRequired,
      'max_selections': type == SnSurveyQuestionType.multipleChoice
          ? maxSelections
          : null,
      'max_length': type == SnSurveyQuestionType.freeText ? maxLength : null,
      'min_value': type == SnSurveyQuestionType.rating ? minValue : null,
      'max_value': type == SnSurveyQuestionType.rating ? maxValue : null,
    };
  }
}

@immutable
class SurveyOptionDraft {
  const SurveyOptionDraft({
    required this.clientKey,
    required this.id,
    required this.label,
    this.description,
    required this.order,
  });

  /// Stable local identity so reordering/deleting new options preserves text state.
  final String clientKey;
  final String id;
  final String label;
  final String? description;
  final int order;

  factory SurveyOptionDraft.create({
    required int order,
    required String label,
  }) {
    return SurveyOptionDraft(
      clientKey: _uuid.v4(),
      id: _emptyGuid,
      label: label,
      order: order,
    );
  }

  factory SurveyOptionDraft.fromOption(SnSurveyOption option) {
    return SurveyOptionDraft(
      clientKey: option.id.isNotEmpty && option.id != _emptyGuid
          ? option.id
          : _uuid.v4(),
      id: option.id,
      label: option.label,
      description: option.description,
      order: option.order,
    );
  }

  SurveyOptionDraft copyWith({
    String? id,
    String? label,
    String? description,
    bool clearDescription = false,
    int? order,
  }) {
    return SurveyOptionDraft(
      clientKey: clientKey,
      id: id ?? this.id,
      label: label ?? this.label,
      description: clearDescription ? null : (description ?? this.description),
      order: order ?? this.order,
    );
  }

  Map<String, dynamic> toRequestBody() {
    return {
      'id': id.isEmpty ? _emptyGuid : id,
      'label': label.trim(),
      'description': description?.trim().isEmpty == true
          ? null
          : description?.trim(),
      'order': order,
    };
  }
}

class _OverviewCard extends StatelessWidget {
  const _OverviewCard({
    super.key,
    required this.draft,
    required this.onTitleChanged,
    required this.onDescriptionChanged,
    required this.onPickEndedAt,
    required this.onSelectEndPreset,
    required this.onClearEndedAt,
    required this.onNotifySubscribersChanged,
    required this.onAnonymousChanged,
    required this.onHideResultsChanged,
  });

  final SurveyEditorDraft draft;
  final ValueChanged<String> onTitleChanged;
  final ValueChanged<String> onDescriptionChanged;
  final VoidCallback onPickEndedAt;
  final ValueChanged<Duration> onSelectEndPreset;
  final VoidCallback onClearEndedAt;
  final ValueChanged<bool> onNotifySubscribersChanged;
  final ValueChanged<bool> onAnonymousChanged;
  final ValueChanged<bool> onHideResultsChanged;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final endedAtLabel = draft.endedAt == null
        ? 'surveyEditorNoEndDate'.tr()
        : '${MaterialLocalizations.of(context).formatMediumDate(draft.endedAt!)} · ${MaterialLocalizations.of(context).formatTimeOfDay(TimeOfDay.fromDateTime(draft.endedAt!), alwaysUse24HourFormat: true)}';

    return Card.filled(
      margin: EdgeInsets.zero,
      color: colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              draft.title?.trim().isNotEmpty == true
                  ? draft.title!.trim()
                  : 'surveyUntitledSurvey'.tr(),
              style: theme.textTheme.headlineSmall?.copyWith(
                fontWeight: FontWeight.w700,
              ),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
            ),
            const Gap(4),
            Text(
              'surveyEditorSubtitle'.tr(),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
            const Gap(20),
            TextFormField(
              initialValue: draft.title ?? '',
              decoration: InputDecoration(labelText: 'surveyFieldTitle'.tr()),
              maxLength: 256,
              textInputAction: TextInputAction.next,
              validator: (value) {
                if (value == null || value.trim().isEmpty) {
                  return 'surveyTitleRequired'.tr();
                }
                return null;
              },
              onChanged: onTitleChanged,
            ),
            const Gap(12),
            TextFormField(
              initialValue: draft.description ?? '',
              decoration: InputDecoration(
                labelText: 'surveyFieldDescription'.tr(),
                alignLabelWithHint: true,
              ),
              maxLength: 4096,
              minLines: 2,
              maxLines: 4,
              onChanged: onDescriptionChanged,
            ),
            const Gap(16),
            Text(
              'surveyEndDateOptional'.tr(),
              style: theme.textTheme.labelLarge?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
            const Gap(8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                FilledButton.tonalIcon(
                  onPressed: onPickEndedAt,
                  icon: const Icon(Icons.event_outlined, size: 18),
                  label: Text(endedAtLabel),
                ),
                ActionChip(
                  label: const Text('+1d'),
                  side: BorderSide.none,
                  backgroundColor: colorScheme.surfaceContainerHighest,
                  onPressed: () => onSelectEndPreset(const Duration(days: 1)),
                  visualDensity: VisualDensity.compact,
                ),
                ActionChip(
                  label: const Text('+7d'),
                  side: BorderSide.none,
                  backgroundColor: colorScheme.surfaceContainerHighest,
                  onPressed: () => onSelectEndPreset(const Duration(days: 7)),
                  visualDensity: VisualDensity.compact,
                ),
                ActionChip(
                  label: const Text('+30d'),
                  side: BorderSide.none,
                  backgroundColor: colorScheme.surfaceContainerHighest,
                  onPressed: () => onSelectEndPreset(const Duration(days: 30)),
                  visualDensity: VisualDensity.compact,
                ),
                if (draft.endedAt != null)
                  IconButton(
                    tooltip: 'clear'.tr(),
                    onPressed: onClearEndedAt,
                    icon: const Icon(Icons.close, size: 18),
                    visualDensity: VisualDensity.compact,
                  ),
              ],
            ),
            const Gap(16),
            SegmentedListSection(
              color: colorScheme.surface,
              children: [
                SwitchListTile(
                  secondary: const Icon(Icons.notifications_active_outlined),
                  title: Text('surveyNotifySubscribers'.tr()),
                  subtitle: Text('surveyNotifySubscribersHint'.tr()),
                  value: draft.notifySubscribers,
                  onChanged: onNotifySubscribersChanged,
                ),
                SwitchListTile(
                  secondary: const Icon(Icons.shield_outlined),
                  title: Text('surveyAnonymousAnswers'.tr()),
                  subtitle: Text('surveyAnonymousAnswersHint'.tr()),
                  value: draft.isAnonymous,
                  onChanged: onAnonymousChanged,
                ),
                SwitchListTile(
                  secondary: const Icon(Icons.bar_chart_outlined),
                  title: Text('surveyHideResults'.tr()),
                  subtitle: Text('surveyHideResultsSubtitle'.tr()),
                  value: draft.hideResults,
                  onChanged: onHideResultsChanged,
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _QuestionsHeader extends StatelessWidget {
  const _QuestionsHeader({
    required this.totalQuestions,
    required this.allCollapsed,
    required this.onToggleAllCollapsed,
  });

  final int totalQuestions;
  final bool allCollapsed;
  final VoidCallback? onToggleAllCollapsed;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Text(
                    'surveyQuestions'.tr(),
                    style: theme.textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  if (totalQuestions > 0) ...[
                    const Gap(8),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 8,
                        vertical: 2,
                      ),
                      decoration: BoxDecoration(
                        color: colorScheme.secondaryContainer,
                        borderRadius: BorderRadius.circular(999),
                      ),
                      child: Text(
                        '$totalQuestions',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: colorScheme.onSecondaryContainer,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
              const Gap(2),
              Text(
                totalQuestions == 0
                    ? 'surveyEditorQuestionsSubtitle'.tr()
                    : 'surveyEditorQuestionsConfigured'.tr(
                        args: ['$totalQuestions'],
                      ),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
        if (onToggleAllCollapsed != null)
          TextButton.icon(
            onPressed: onToggleAllCollapsed,
            icon: Icon(
              allCollapsed ? Icons.unfold_more : Icons.unfold_less,
              size: 18,
            ),
            label: Text(allCollapsed ? 'expand'.tr() : 'collapse'.tr()),
          ),
      ],
    );
  }
}

class _QuestionEmptyState extends StatelessWidget {
  const _QuestionEmptyState({required this.onAddQuestion});

  final ValueChanged<SnSurveyQuestionType> onAddQuestion;

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Card.filled(
      margin: EdgeInsets.zero,
      color: colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      child: EmptyState(
        compact: true,
        icon: Icons.quiz_outlined,
        title: 'surveyNoQuestionsYet'.tr(),
        description: 'surveyNoQuestionsHint'.tr(),
        action: Wrap(
          alignment: WrapAlignment.center,
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final type in SnSurveyQuestionType.values)
              FilledButton.tonalIcon(
                onPressed: () => onAddQuestion(type),
                icon: Icon(_iconForType(type), size: 18),
                label: Text(_labelForType(type)),
              ),
          ],
        ),
      ),
    );
  }
}

class _QuickAddQuestionBar extends StatelessWidget {
  const _QuickAddQuestionBar({required this.onAddQuestion});

  final ValueChanged<SnSurveyQuestionType> onAddQuestion;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    return Card.filled(
      margin: EdgeInsets.zero,
      color: colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  Icons.add_circle_outline,
                  size: 18,
                  color: colorScheme.primary,
                ),
                const Gap(8),
                Text(
                  'surveyAddQuestion'.tr(),
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
            const Gap(12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final type in SnSurveyQuestionType.values)
                  ActionChip(
                    avatar: Icon(_iconForType(type), size: 16),
                    label: Text(_labelForType(type)),
                    side: BorderSide.none,
                    backgroundColor: colorScheme.surfaceContainerHighest,
                    onPressed: () => onAddQuestion(type),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _QuestionCard extends StatefulWidget {
  const _QuestionCard({
    required this.index,
    required this.total,
    required this.question,
    required this.isCollapsed,
    required this.onToggleCollapse,
    required this.onChanged,
    required this.onDuplicate,
    required this.onMoveUp,
    required this.onMoveDown,
    required this.onDelete,
  });

  final int index;
  final int total;
  final SurveyQuestionDraft question;
  final bool isCollapsed;
  final VoidCallback onToggleCollapse;
  final ValueChanged<SurveyQuestionDraft> onChanged;
  final VoidCallback onDuplicate;
  final VoidCallback? onMoveUp;
  final VoidCallback? onMoveDown;
  final VoidCallback onDelete;

  @override
  State<_QuestionCard> createState() => _QuestionCardState();
}

class _QuestionCardState extends State<_QuestionCard> {
  late bool _showDescription;

  @override
  void initState() {
    super.initState();
    _showDescription = (widget.question.description ?? '').trim().isNotEmpty;
  }

  @override
  void didUpdateWidget(covariant _QuestionCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    if ((widget.question.description ?? '').trim().isNotEmpty &&
        !_showDescription) {
      _showDescription = true;
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final question = widget.question;

    return Card.filled(
      margin: EdgeInsets.zero,
      color: colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            onTap: widget.onToggleCollapse,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(12, 12, 12, 12),
              child: Row(
                children: [
                  ReorderableDragStartListener(
                    index: widget.index,
                    child: Padding(
                      padding: const EdgeInsets.all(6),
                      child: Icon(
                        Icons.drag_indicator,
                        size: 20,
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                  const Gap(4),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 3,
                    ),
                    decoration: BoxDecoration(
                      color: colorScheme.primaryContainer,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text(
                      'Q${widget.index + 1}',
                      style: theme.textTheme.labelMedium?.copyWith(
                        color: colorScheme.onPrimaryContainer,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                  ),
                  const Gap(10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Flexible(
                              child: Text(
                                question.title.trim().isEmpty
                                    ? 'surveyUntitledQuestion'.tr()
                                    : question.title.trim(),
                                style: theme.textTheme.titleSmall?.copyWith(
                                  fontWeight: FontWeight.w700,
                                  color: question.title.trim().isEmpty
                                      ? colorScheme.onSurfaceVariant
                                      : null,
                                ),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                            if (question.isRequired)
                              Padding(
                                padding: const EdgeInsets.only(left: 4),
                                child: Text(
                                  '*',
                                  style: theme.textTheme.titleSmall?.copyWith(
                                    color: colorScheme.error,
                                    fontWeight: FontWeight.w700,
                                  ),
                                ),
                              ),
                          ],
                        ),
                        const Gap(2),
                        Row(
                          children: [
                            Icon(
                              _iconForType(question.type),
                              size: 13,
                              color: colorScheme.onSurfaceVariant,
                            ),
                            const Gap(4),
                            Text(
                              _labelForType(question.type),
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                              ),
                            ),
                            if (question.isChoice) ...[
                              Text(
                                ' · ${question.options.length}',
                                style: theme.textTheme.bodySmall?.copyWith(
                                  color: colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ],
                          ],
                        ),
                      ],
                    ),
                  ),
                  if (widget.total > 1) ...[
                    IconButton(
                      tooltip: 'Move up',
                      onPressed: widget.onMoveUp,
                      icon: const Icon(Icons.keyboard_arrow_up, size: 20),
                      visualDensity: VisualDensity.compact,
                    ),
                    IconButton(
                      tooltip: 'Move down',
                      onPressed: widget.onMoveDown,
                      icon: const Icon(Icons.keyboard_arrow_down, size: 20),
                      visualDensity: VisualDensity.compact,
                    ),
                  ],
                  IconButton(
                    tooltip: 'surveyClone'.tr(),
                    onPressed: widget.onDuplicate,
                    icon: const Icon(Icons.content_copy_outlined, size: 18),
                    visualDensity: VisualDensity.compact,
                  ),
                  IconButton(
                    tooltip: 'delete'.tr(),
                    onPressed: widget.onDelete,
                    icon: Icon(
                      Icons.delete_outline,
                      size: 20,
                      color: colorScheme.error,
                    ),
                    visualDensity: VisualDensity.compact,
                  ),
                  Icon(
                    widget.isCollapsed ? Icons.expand_more : Icons.expand_less,
                    color: colorScheme.onSurfaceVariant,
                  ),
                  const Gap(4),
                ],
              ),
            ),
          ),
          AnimatedCrossFade(
            duration: const Duration(milliseconds: 200),
            crossFadeState: widget.isCollapsed
                ? CrossFadeState.showFirst
                : CrossFadeState.showSecond,
            firstChild: const SizedBox.shrink(),
            secondChild: Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      for (final type in SnSurveyQuestionType.values)
                        ChoiceChip(
                          avatar: Icon(_iconForType(type), size: 16),
                          label: Text(_labelForType(type)),
                          selected: question.type == type,
                          showCheckmark: false,
                          side: BorderSide.none,
                          backgroundColor: colorScheme.surfaceContainerHighest,
                          visualDensity: VisualDensity.compact,
                          onSelected: (selected) {
                            if (!selected) return;
                            widget.onChanged(
                              _switchQuestionType(question, type),
                            );
                          },
                        ),
                    ],
                  ),
                  const Gap(16),
                  TextFormField(
                    initialValue: question.title,
                    decoration: InputDecoration(
                      labelText: 'surveyQuestionTitle'.tr(),
                    ),
                    maxLength: 1024,
                    buildCounter:
                        (
                          context, {
                          required currentLength,
                          required isFocused,
                          required maxLength,
                        }) => isFocused
                        ? Text(
                            '$currentLength / $maxLength',
                            style: theme.textTheme.labelSmall,
                          )
                        : null,
                    validator: (value) {
                      if (value == null || value.trim().isEmpty) {
                        return 'surveyQuestionTitleRequired'.tr();
                      }
                      return null;
                    },
                    onChanged: (value) =>
                        widget.onChanged(question.copyWith(title: value)),
                  ),
                  const Gap(12),
                  if (_showDescription)
                    TextFormField(
                      initialValue: question.description ?? '',
                      decoration: InputDecoration(
                        alignLabelWithHint: true,
                        labelText: 'surveyQuestionDescriptionOptional'.tr(),
                      ),
                      minLines: 2,
                      maxLines: 3,
                      maxLength: 4096,
                      buildCounter:
                          (
                            context, {
                            required currentLength,
                            required isFocused,
                            required maxLength,
                          }) => isFocused
                          ? Text(
                              '$currentLength / $maxLength',
                              style: theme.textTheme.labelSmall,
                            )
                          : null,
                      onChanged: (value) => widget.onChanged(
                        question.copyWith(
                          description: value,
                          clearDescription: value.trim().isEmpty,
                        ),
                      ),
                    )
                  else
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton.icon(
                        onPressed: () {
                          setState(() {
                            _showDescription = true;
                          });
                        },
                        icon: const Icon(Icons.notes_outlined, size: 16),
                        label: Text('surveyQuestionDescriptionOptional'.tr()),
                        style: TextButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 4,
                          ),
                        ),
                      ),
                    ),
                  const Gap(16),
                  _QuestionCapabilitySection(
                    question: question,
                    onChanged: widget.onChanged,
                  ),
                  const Gap(16),
                  Material(
                    color: colorScheme.surface,
                    borderRadius: BorderRadius.circular(12),
                    clipBehavior: Clip.antiAlias,
                    child: SwitchListTile(
                      dense: true,
                      secondary: Icon(
                        Icons.check_circle_outlined,
                        size: 20,
                        color: colorScheme.onSurfaceVariant,
                      ),
                      title: Text('required'.tr()),
                      value: question.isRequired,
                      onChanged: (value) => widget.onChanged(
                        question.copyWith(isRequired: value),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  SurveyQuestionDraft _switchQuestionType(
    SurveyQuestionDraft question,
    SnSurveyQuestionType type,
  ) {
    if (type == question.type) return question;
    final isChoice =
        type == SnSurveyQuestionType.singleChoice ||
        type == SnSurveyQuestionType.multipleChoice;
    return question.copyWith(
      type: type,
      options: isChoice
          ? (question.options.length >= 2
                ? [
                    for (var i = 0; i < question.options.length; i++)
                      question.options[i].copyWith(order: i),
                  ]
                : [
                    SurveyOptionDraft.create(
                      order: 0,
                      label: 'surveyOptionDefault'.tr(args: ['1']),
                    ),
                    SurveyOptionDraft.create(
                      order: 1,
                      label: 'surveyOptionDefault'.tr(args: ['2']),
                    ),
                  ])
          : const [],
      clearMaxSelections: type != SnSurveyQuestionType.multipleChoice,
      clearMaxLength: type != SnSurveyQuestionType.freeText,
      clearMinValue: type != SnSurveyQuestionType.rating,
      clearMaxValue: type != SnSurveyQuestionType.rating,
      minValue: type == SnSurveyQuestionType.rating
          ? (question.minValue ?? 1)
          : null,
      maxValue: type == SnSurveyQuestionType.rating
          ? (question.maxValue ?? 5)
          : null,
    );
  }
}

class _QuestionCapabilitySection extends StatelessWidget {
  const _QuestionCapabilitySection({
    required this.question,
    required this.onChanged,
  });

  final SurveyQuestionDraft question;
  final ValueChanged<SurveyQuestionDraft> onChanged;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (question.isChoice) ...[
          _OptionsSection(question: question, onChanged: onChanged),
        ],
        if (question.type == SnSurveyQuestionType.multipleChoice) ...[
          const Gap(12),
          _NumericField(
            label: 'surveyMultipleChoiceMaxSelections'.tr(),
            helperText: 'surveyMultipleChoiceMaxSelectionsHelper'.tr(),
            value: question.maxSelections,
            onChanged: (value) => onChanged(
              question.copyWith(
                maxSelections: value,
                clearMaxSelections: value == null,
              ),
            ),
          ),
        ],
        if (question.type == SnSurveyQuestionType.freeText) ...[
          _NumericField(
            label: 'surveyFreeTextMaxLength'.tr(),
            helperText: 'surveyFreeTextMaxLengthHelper'.tr(),
            value: question.maxLength,
            onChanged: (value) => onChanged(
              question.copyWith(
                maxLength: value,
                clearMaxLength: value == null,
              ),
            ),
          ),
        ],
        if (question.type == SnSurveyQuestionType.rating) ...[
          _RatingConfigSection(question: question, onChanged: onChanged),
        ],
      ],
    );
  }
}

class _RatingConfigSection extends StatelessWidget {
  const _RatingConfigSection({required this.question, required this.onChanged});

  final SurveyQuestionDraft question;
  final ValueChanged<SurveyQuestionDraft> onChanged;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final minVal = (question.minValue ?? 1).round();
    final maxVal = (question.maxValue ?? 5).round();
    final count = (maxVal - minVal + 1).clamp(0, 12);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            ChoiceChip(
              label: const Text('1 – 5'),
              selected: minVal == 1 && maxVal == 5,
              side: BorderSide.none,
              backgroundColor: colorScheme.surfaceContainerHighest,
              visualDensity: VisualDensity.compact,
              onSelected: (_) => onChanged(
                question.copyWith(minValue: 1, maxValue: 5),
              ),
            ),
            ChoiceChip(
              label: const Text('1 – 10'),
              selected: minVal == 1 && maxVal == 10,
              side: BorderSide.none,
              backgroundColor: colorScheme.surfaceContainerHighest,
              visualDensity: VisualDensity.compact,
              onSelected: (_) => onChanged(
                question.copyWith(minValue: 1, maxValue: 10),
              ),
            ),
          ],
        ),
        const Gap(12),
        Row(
          children: [
            Expanded(
              child: _NumericField(
                key: ValueKey('min_${question.id}_$minVal'),
                label: 'surveyRatingMinLabel'.tr(),
                value: question.minValue?.round(),
                onChanged: (value) => onChanged(
                  question.copyWith(
                    minValue: value?.toDouble(),
                    clearMinValue: value == null,
                  ),
                ),
              ),
            ),
            const Gap(12),
            Expanded(
              child: _NumericField(
                key: ValueKey('max_${question.id}_$maxVal'),
                label: 'surveyRatingMaxLabel'.tr(),
                value: question.maxValue?.round(),
                onChanged: (value) => onChanged(
                  question.copyWith(
                    maxValue: value?.toDouble(),
                    clearMaxValue: value == null,
                  ),
                ),
              ),
            ),
          ],
        ),
        if (count > 0 && minVal < maxVal) ...[
          const Gap(12),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: colorScheme.surface,
              borderRadius: BorderRadius.circular(12),
            ),
            child: Wrap(
              alignment: WrapAlignment.center,
              spacing: 6,
              runSpacing: 6,
              children: count <= 5
                  ? [
                      for (var v = minVal; v <= maxVal; v++)
                        Icon(
                          Icons.star_outline,
                          color: Colors.amber.shade700,
                          size: 24,
                        ),
                    ]
                  : [
                      for (var v = minVal; v <= maxVal; v++)
                        Container(
                          width: 30,
                          height: 30,
                          alignment: Alignment.center,
                          decoration: BoxDecoration(
                            color: colorScheme.surfaceContainerHighest,
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: Text(
                            '$v',
                            style: theme.textTheme.labelMedium,
                          ),
                        ),
                    ],
            ),
          ),
        ],
      ],
    );
  }
}

class _OptionsSection extends StatelessWidget {
  const _OptionsSection({required this.question, required this.onChanged});

  final SurveyQuestionDraft question;
  final ValueChanged<SurveyQuestionDraft> onChanged;

  @override
  Widget build(BuildContext context) {
    final options = question.options;
    final isMultiple = question.type == SnSurveyQuestionType.multipleChoice;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'options'.tr(),
          style: Theme.of(context).textTheme.labelLarge?.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const Gap(8),
        for (final entry in options.asMap().entries)
          Padding(
            key: ValueKey(entry.value.clientKey),
            padding: const EdgeInsets.only(bottom: 8),
            child: _OptionEditor(
              option: entry.value,
              index: entry.key,
              isMultiple: isMultiple,
              onChanged: (option) {
                final next = [...options];
                next[entry.key] = option.copyWith(order: entry.key);
                onChanged(question.copyWith(options: next));
              },
              onMoveUp: entry.key == 0
                  ? null
                  : () {
                      final next = [...options];
                      final item = next.removeAt(entry.key);
                      next.insert(entry.key - 1, item);
                      onChanged(
                        question.copyWith(options: _normalizeOptions(next)),
                      );
                    },
              onMoveDown: entry.key == options.length - 1
                  ? null
                  : () {
                      final next = [...options];
                      final item = next.removeAt(entry.key);
                      next.insert(entry.key + 1, item);
                      onChanged(
                        question.copyWith(options: _normalizeOptions(next)),
                      );
                    },
              onDelete: options.length <= 2
                  ? null
                  : () {
                      final next = [...options]..removeAt(entry.key);
                      onChanged(
                        question.copyWith(options: _normalizeOptions(next)),
                      );
                    },
            ),
          ),
        const Gap(4),
        FilledButton.tonalIcon(
          onPressed: () {
            final next = [...options];
            next.add(
              SurveyOptionDraft.create(
                order: next.length,
                label: 'surveyOptionDefault'.tr(args: ['${next.length + 1}']),
              ),
            );
            onChanged(question.copyWith(options: _normalizeOptions(next)));
          },
          icon: const Icon(Icons.add, size: 18),
          label: Text('surveyAddOption'.tr()),
        ),
      ],
    );
  }

  List<SurveyOptionDraft> _normalizeOptions(List<SurveyOptionDraft> options) {
    return [
      for (var i = 0; i < options.length; i++) options[i].copyWith(order: i),
    ];
  }
}

class _OptionEditor extends StatefulWidget {
  const _OptionEditor({
    required this.option,
    required this.index,
    required this.isMultiple,
    required this.onChanged,
    required this.onMoveUp,
    required this.onMoveDown,
    required this.onDelete,
  });

  final SurveyOptionDraft option;
  final int index;
  final bool isMultiple;
  final ValueChanged<SurveyOptionDraft> onChanged;
  final VoidCallback? onMoveUp;
  final VoidCallback? onMoveDown;
  final VoidCallback? onDelete;

  @override
  State<_OptionEditor> createState() => _OptionEditorState();
}

class _OptionEditorState extends State<_OptionEditor> {
  late bool _showDescription;

  @override
  void initState() {
    super.initState();
    _showDescription = (widget.option.description ?? '').trim().isNotEmpty;
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final option = widget.option;

    return Material(
      color: colorScheme.surface,
      borderRadius: BorderRadius.circular(12),
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 8, 8, 8),
        child: Column(
          children: [
            Row(
              children: [
                Icon(
                  widget.isMultiple
                      ? Icons.check_box_outline_blank
                      : Icons.radio_button_unchecked,
                  size: 18,
                  color: colorScheme.onSurfaceVariant,
                ),
                const Gap(10),
                Expanded(
                  child: TextFormField(
                    initialValue: option.label,
                    decoration: InputDecoration(
                      hintText: 'surveyOptionLabel'.tr(),
                      isDense: true,
                      filled: false,
                      border: InputBorder.none,
                      enabledBorder: InputBorder.none,
                      focusedBorder: InputBorder.none,
                      contentPadding: const EdgeInsets.symmetric(vertical: 8),
                    ),
                    inputFormatters: [LengthLimitingTextInputFormatter(1024)],
                    validator: (value) {
                      if (value == null || value.trim().isEmpty) {
                        return 'surveyOptionLabelRequired'.tr();
                      }
                      return null;
                    },
                    onChanged: (value) =>
                        widget.onChanged(option.copyWith(label: value)),
                  ),
                ),
                IconButton(
                  tooltip: 'surveyOptionDescriptionLabel'.tr(),
                  onPressed: () {
                    setState(() {
                      _showDescription = !_showDescription;
                    });
                  },
                  icon: Icon(
                    Icons.notes_outlined,
                    size: 18,
                    color: _showDescription
                        ? colorScheme.primary
                        : colorScheme.onSurfaceVariant,
                  ),
                  visualDensity: VisualDensity.compact,
                ),
                IconButton(
                  onPressed: widget.onMoveUp,
                  icon: const Icon(Icons.arrow_upward, size: 18),
                  visualDensity: VisualDensity.compact,
                ),
                IconButton(
                  onPressed: widget.onMoveDown,
                  icon: const Icon(Icons.arrow_downward, size: 18),
                  visualDensity: VisualDensity.compact,
                ),
                IconButton(
                  onPressed: widget.onDelete,
                  icon: const Icon(Icons.close, size: 18),
                  visualDensity: VisualDensity.compact,
                ),
              ],
            ),
            if (_showDescription)
              Padding(
                padding: const EdgeInsets.only(left: 28, right: 8, top: 2),
                child: TextFormField(
                  initialValue: option.description ?? '',
                  decoration: InputDecoration(
                    hintText: 'surveyOptionDescriptionLabel'.tr(),
                    isDense: true,
                    filled: false,
                    border: InputBorder.none,
                    enabledBorder: InputBorder.none,
                    focusedBorder: InputBorder.none,
                    contentPadding: const EdgeInsets.symmetric(vertical: 6),
                  ),
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                  maxLines: 2,
                  inputFormatters: [LengthLimitingTextInputFormatter(4096)],
                  onChanged: (value) => widget.onChanged(
                    option.copyWith(
                      description: value,
                      clearDescription: value.trim().isEmpty,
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

class _NumericField extends StatelessWidget {
  const _NumericField({
    super.key,
    required this.label,
    this.helperText,
    required this.value,
    required this.onChanged,
  });

  final String label;
  final String? helperText;
  final int? value;
  final ValueChanged<int?> onChanged;

  @override
  Widget build(BuildContext context) {
    return TextFormField(
      initialValue: value?.toString() ?? '',
      decoration: InputDecoration(
        labelText: label,
        helperText: helperText,
        isDense: true,
      ),
      keyboardType: TextInputType.number,
      inputFormatters: [FilteringTextInputFormatter.digitsOnly],
      onChanged: (value) =>
          onChanged(value.trim().isEmpty ? null : int.tryParse(value.trim())),
    );
  }
}

IconData _iconForType(SnSurveyQuestionType type) {
  return switch (type) {
    SnSurveyQuestionType.singleChoice => Icons.radio_button_checked,
    SnSurveyQuestionType.multipleChoice => Icons.check_box_outlined,
    SnSurveyQuestionType.yesNo => Icons.toggle_on_outlined,
    SnSurveyQuestionType.rating => Icons.star_outline,
    SnSurveyQuestionType.freeText => Icons.short_text,
  };
}

String _labelForType(SnSurveyQuestionType type) {
  return switch (type) {
    SnSurveyQuestionType.singleChoice => 'surveyQuestionTypeSingleChoice'.tr(),
    SnSurveyQuestionType.multipleChoice =>
      'surveyQuestionTypeMultipleChoice'.tr(),
    SnSurveyQuestionType.yesNo => 'surveyQuestionTypeYesNo'.tr(),
    SnSurveyQuestionType.rating => 'surveyQuestionTypeRating'.tr(),
    SnSurveyQuestionType.freeText => 'surveyQuestionTypeFreeText'.tr(),
  };
}
