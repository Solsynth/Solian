import 'dart:async';
import 'dart:io';

import 'package:collection/collection.dart';
import 'package:island/core/config.dart';
import 'package:island/core/services/attachment_upload_manager.dart';
import 'package:island/posts/widgets/compose/compose_calendar_event_sheet.dart';
import 'package:island/posts/widgets/compose/compose_work_status_sheet.dart';
import 'package:island/posts/widgets/compose/compose_fund.dart';
import 'package:island/posts/widgets/compose/compose_link_attachments.dart';
import 'package:island/posts/widgets/compose/compose_location_sheet.dart';
import 'package:island/posts/widgets/compose/compose_survey.dart';
import 'package:island/posts/widgets/compose/compose_recorder.dart';
import 'package:logging/logging.dart';
import 'package:mime/mime.dart';
import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:file_picker/file_picker.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:island/core/database.dart';
import 'package:island/data/database.dart';
import 'package:island/core/network.dart';
import 'package:island/core/utils/currency.dart';
import 'package:island/tasks/app_task.dart';
import 'package:island/tasks/tasks_notifier.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/posts/compose_storage_db.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island_plugin_foundation/island_plugin_foundation.dart';
import 'package:island/drive/screens/file_pool.dart';
import 'package:pasteboard/pasteboard.dart';
import 'package:uuid/uuid.dart';

import 'package:island/core/services/analytics_service.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class ComposeState {
  final TextEditingController titleController;
  final TextEditingController descriptionController;
  final TextEditingController contentController;
  final TextEditingController slugController;
  final ValueNotifier<int> visibility;
  final ValueNotifier<String?> language;
  final ValueNotifier<List<UniversalFile>> attachments;
  final ValueNotifier<Map<int, double?>> attachmentProgress;
  final ValueNotifier<SnPublisher?> currentPublisher;
  final ValueNotifier<bool> submitting;
  final ValueNotifier<List<SnPostCategory>> categories;
  final ValueNotifier<List<String>> tags;
  final ValueNotifier<SnRealm?> realm;
  final ValueNotifier<SnPostEmbedView?> embedView;
  final ValueNotifier<DateTime?> lastOwnPostPublishedAt;
  final ValueNotifier<bool> chainWithPrevious;
  final ValueNotifier<DateTime?> scheduledAt;
  String draftId;
  final ValueNotifier<String?> cloudDraftId;
  int postType;

  // Unified embeds list (surveys, funds, calendar events, locations, notable days)
  final ValueNotifier<List<Map<String, dynamic>>> embeds;

  // Thumbnail id for article type post (nullable)
  final ValueNotifier<String?> thumbnailId;
  // Collection IDs to assign the post to on creation
  final ValueNotifier<List<String>> collectionIds;
  Timer? _autoSaveTimer;

  /// Solar block editor (Island Editor-based, Notion-like) over markdown blocks,
  /// created lazily by [ensureEditorLoaded]. Edits flow editor → markdown
  /// into [contentController]; external writes to [contentController]
  /// (draft restore, placeholder insertion, imports) re-import through
  /// [syncContentFromTextController]. Owned and disposed with the rest of
  /// the state.
  SolarEditorController? _solarEditor;

  /// Fires (true) when the editor controller is created, so the widget tree
  /// can swap from the loading placeholder to the editor.
  final ValueNotifier<bool> editorLoaded = ValueNotifier<bool>(false);

  /// The Solar editor controller, or null before [ensureEditorLoaded].
  SolarEditorController? get solarEditorController => _solarEditor;

  /// True while [contentController] and the editor are being synced, to
  /// prevent listener loops.
  bool _syncingContent = false;

  /// Set by [ComposeLogic.dispose]. Attachment uploads that outlive the
  /// composer (a background publish, or an upload the user abandoned) must not
  /// write into the disposed notifiers.
  bool disposed = false;

  /// Text of [contentController] at the last successful sync. Used to diff
  /// external changes so the editor caret lands after the edit.
  String _lastSyncedText;

  ComposeState({
    required this.titleController,
    required this.descriptionController,
    required this.contentController,
    required this.slugController,
    required this.visibility,
    required this.language,
    required this.attachments,
    required this.attachmentProgress,
    required this.currentPublisher,
    required this.submitting,
    required this.tags,
    required this.categories,
    required this.realm,
    required this.embedView,
    required this.draftId,
    String? cloudDraftId,
    DateTime? scheduledAt,
    this.postType = 0,
    List<Map<String, dynamic>>? embeds,
    String? thumbnailId,
    List<String>? collectionIds,
  }) : embeds = ValueNotifier<List<Map<String, dynamic>>>(embeds ?? []),
       thumbnailId = ValueNotifier<String?>(thumbnailId),
       collectionIds = ValueNotifier<List<String>>(collectionIds ?? []),
       lastOwnPostPublishedAt = ValueNotifier<DateTime?>(null),
       chainWithPrevious = ValueNotifier<bool>(true),
       scheduledAt = ValueNotifier<DateTime?>(scheduledAt),
       cloudDraftId = ValueNotifier<String?>(cloudDraftId),
       _lastSyncedText = contentController.text {
    contentController.addListener(_importFromContent);
  }

  /// Builds the Solar editor from [contentController]'s current markdown.
  /// Idempotent: once created, the controller lives for the composer's
  /// lifetime.
  ///
  /// [ensureEditorLoaded] is called from a widget hook, so the image picker
  /// needs a context; it is captured lazily via [editorContext] which the
  /// widget assigns on mount.
  void ensureEditorLoaded() {
    if (_solarEditor != null) return;
    final editor = SolarEditorController(
      initialMarkdown: contentController.text,
      config: SolarEditorConfig(
        placeholder: 'Start writing or use "/" to insert something',
        onPickImage: pickCloudImageForEditor,
        onPaste: () => ComposeLogic.handlePaste(editorRef!, this),
        imageUrlResolver: (context, src) {
          final uri = Uri.tryParse(src);
          if (uri == null ||
              uri.scheme != 'solian' ||
              uri.host != 'files' ||
              uri.pathSegments.isEmpty) {
            return null;
          }
          return _EditorCloudAttachment(
            fileId: uri.pathSegments.first,
            attachments: attachments,
          );
        },
      ),
    );
    editor.onChange = (markdown) {
      if (_syncingContent || disposed) return;
      _syncingContent = true;
      _lastSyncedText = markdown;
      contentController.text = markdown;
      _syncingContent = false;
    };
    _solarEditor = editor;
    editorLoaded.value = true;
  }

  /// Opens the existing cloud file picker and returns the markdown image
  /// URL for the picked file, or null when cancelled / not an image.
  Future<String?> pickCloudImageForEditor() async {
    final context = editorContext;
    if (context == null || !context.mounted) return null;
    final result = await showModalBottomSheet<Object?>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) =>
          const ComposeLinkAttachment(allowMultiSelect: false),
    );
    final cloudFile = switch (result) {
      final SnCloudFile f => f,
      final List list => list.whereType<SnCloudFile>().firstOrNull,
      _ => null,
    };
    if (cloudFile == null) return null;
    if (cloudFile.mimeType.split('/').first != 'image') return null;
    return 'solian://files/${cloudFile.id}';
  }

  /// WidgetRef the host widget assigns on mount, used by editor flows
  /// (paste upload) that need provider access without a widget parameter.
  WidgetRef? editorRef;

  /// BuildContext the editor widget assigns on mount, used by host flows
  /// (the image picker sheet) triggered from editor menu items.
  BuildContext? editorContext;

  /// Re-imports [contentController]'s markdown into the editor when it
  /// changes outside the editor (draft restore, placeholder insertion, reset).
  void _importFromContent() {
    if (_syncingContent) return;
    final newText = contentController.text;
    if (newText == _lastSyncedText) return;
    _lastSyncedText = newText;
    syncContentFromTextController();
  }

  /// Rebuilds the editor document from [contentController]'s markdown.
  /// Called by [_importFromContent] on external writes; cheap when the
  /// editor has not been created yet.
  Future<void> syncContentFromTextController() async {
    final editor = _solarEditor;
    if (editor == null) return;
    editor.setMarkdown(contentController.text);
  }

  /// Inserts [text] at the current editor selection (replacing any selected
  /// range), then syncs the resulting markdown to [contentController].
  /// Used by toolbar placeholders so the editor caret is respected exactly.
  void insertContent(String text) {
    final editor = _solarEditor;
    if (editor == null) {
      contentController.text += text;
      return;
    }
    editor.insertText(text);
  }

  /// Wraps the current editor selection with [left] and [right] delimiters
  /// for Solian's inline syntaxes (`=!spoiler!=`, `==highlight==`). A
  /// collapsed caret inserts an empty pair with the caret between the
  /// delimiters, and a range keeps the wrapped text selected.
  void wrapSelection(String left, String right) {
    final editor = _solarEditor;
    if (editor == null) return;
    editor.insertText('$left$right');
  }

  /// Inserts an image at the current selection. Image attachments are
  /// stored as markdown images (`![](solian://files/<id>)`).
  void insertImage(String url) {
    insertContent('![]($url)');
  }

  void startAutoSave(Future<void> Function(ComposeState state) saveDraft) {
    _autoSaveTimer?.cancel();
    _autoSaveTimer = Timer.periodic(const Duration(seconds: 3), (_) {
      saveDraft(this);
    });
  }

  void stopAutoSave() {
    _autoSaveTimer?.cancel();
    _autoSaveTimer = null;
  }

  bool get isEmpty =>
      attachments.value.isEmpty && contentController.text.isEmpty;
}

class ComposeSubmissionSnapshot {
  final String draftId;
  final String? cloudDraftId;
  final String title;
  final String description;
  final String content;
  final String slug;
  final int visibility;
  final String? language;
  final List<UniversalFile> attachments;
  final SnPublisher? publisher;
  final List<String> tags;
  final List<SnPostCategory> categories;
  final SnRealm? realm;
  final SnPostEmbedView? embedView;
  final int postType;
  final List<Map<String, dynamic>> embeds;
  final String? thumbnailId;
  final List<String> collectionIds;
  final String? originalPostId;
  final String? repliedPostId;
  final String? forwardedPostId;
  final String? chainedPostId;
  final bool autoChain;
  final DateTime? scheduledAt;
  final bool publishNow;

  const ComposeSubmissionSnapshot({
    required this.draftId,
    required this.cloudDraftId,
    required this.title,
    required this.description,
    required this.content,
    required this.slug,
    required this.visibility,
    required this.language,
    required this.attachments,
    required this.publisher,
    required this.tags,
    required this.categories,
    required this.realm,
    required this.embedView,
    required this.postType,
    required this.embeds,
    required this.thumbnailId,
    required this.collectionIds,
    required this.originalPostId,
    required this.repliedPostId,
    required this.forwardedPostId,
    this.chainedPostId,
    this.autoChain = true,
    this.scheduledAt,
    this.publishNow = false,
  });

  String get activeDraftId => cloudDraftId ?? draftId;

  /// True when the submission should be scheduled instead of published now.
  bool get isScheduled =>
      scheduledAt != null && scheduledAt!.isAfter(DateTime.now());

  String? get scheduledAtIso =>
      isScheduled ? scheduledAt!.toUtc().toIso8601String() : null;
}

class ComposeLogic {
  static String _taskDraftTitle(String title) {
    return title.trim().isNotEmpty ? title.trim() : 'taskPostPublishDraft'.tr();
  }

  static String _taskUploadingMessage(int attachmentCount) {
    return 'taskPostPublishUploading'.tr(
      namedArgs: {'count': attachmentCount.toString()},
    );
  }

  static String _taskUploadingProgressMessage(int current, int total) {
    return 'taskPostPublishUploadingProgress'.tr(
      namedArgs: {'current': current.toString(), 'total': total.toString()},
    );
  }

  /// The id of the server post this composer edits, or null when submitting
  /// creates a new post.
  ///
  /// A draft that only exists on this device has no server row, so it must not
  /// be patched by its local id when it is published.
  static String? serverBackedPostId(SnPost? post) {
    if (post == null) return null;
    if (post.draftedAt == null && post.publishedAt == null) return null;
    return post.id;
  }

  static ComposeState createState({
    SnPost? originalPost,
    SnPost? forwardedPost,
    SnPost? repliedPost,
    String? draftId,
    String? cloudDraftId,
    int postType = 0,
  }) {
    // A draft that exists only on this device keeps its id, so the auto-save of
    // the opened composer overwrites it instead of leaving a second copy
    // behind. Posts the server knows are addressed by their own ids.
    final serverPostId = serverBackedPostId(originalPost);
    final id =
        draftId ??
        (originalPost != null && serverPostId == null
            ? originalPost.id
            : const Uuid().v4());

    // Initialize tags from original post
    final tags =
        originalPost?.tags.map((tag) => tag.slug).toList() ?? <String>[];

    // Initialize categories from original post
    final categories = originalPost?.categories ?? <SnPostCategory>[];

    // Extract embeds from original post meta
    final embeds = (originalPost?.meta?['embeds'] is List)
        ? (originalPost!.meta!['embeds'] as List)
              .cast<Map<String, dynamic>>()
              .toList()
        : <Map<String, dynamic>>[];

    // Extract thumbnail ID from meta
    final thumbnailId = originalPost?.meta?['thumbnail'] as String?;

    // Extract collection IDs from publisher collections
    final collectionIds =
        originalPost?.publisherCollections.map((c) => c.id).toList() ??
        <String>[];

    return ComposeState(
      attachments: ValueNotifier<List<UniversalFile>>(
        originalPost?.attachments
                .map(
                  (e) => UniversalFile(
                    data: e,
                    type: switch (e.mimeType.split('/').firstOrNull) {
                      'image' => UniversalFileType.image,
                      'video' => UniversalFileType.video,
                      'audio' => UniversalFileType.audio,
                      _ => UniversalFileType.file,
                    },
                  ),
                )
                .toList() ??
            [],
      ),
      titleController: TextEditingController(text: originalPost?.title),
      descriptionController: TextEditingController(
        text: originalPost?.description,
      ),
      contentController: TextEditingController(text: originalPost?.content),
      slugController: TextEditingController(text: originalPost?.slug),
      visibility: ValueNotifier<int>(originalPost?.visibility ?? 0),
      language: ValueNotifier<String?>(originalPost?.language),
      submitting: ValueNotifier<bool>(false),
      attachmentProgress: ValueNotifier<Map<int, double?>>({}),
      currentPublisher: ValueNotifier<SnPublisher?>(originalPost?.publisher),
      tags: ValueNotifier<List<String>>(tags),
      categories: ValueNotifier<List<SnPostCategory>>(categories),
      realm: ValueNotifier(originalPost?.realm),
      embedView: ValueNotifier<SnPostEmbedView?>(originalPost?.embedView),
      draftId: id,
      cloudDraftId:
          cloudDraftId ??
          (originalPost?.draftedAt != null ? originalPost?.id : null),
      scheduledAt: scheduledTimeOf(originalPost),
      postType: postType,
      embeds: embeds,
      thumbnailId: thumbnailId,
      collectionIds: collectionIds,
    );
  }

  static ComposeState createStateFromDraft(SnPost draft, {int postType = 0}) {
    final tags = draft.tags.map((tag) => tag.slug).toList();
    final thumbnailId = draft.meta?['thumbnail'] as String?;
    final collectionIds =
        (draft.meta?['collection_ids'] as List<dynamic>?)
            ?.map((e) => e.toString())
            .toList() ??
        <String>[];

    // Extract embeds from draft meta
    final embeds = (draft.meta?['embeds'] is List)
        ? (draft.meta!['embeds'] as List).cast<Map<String, dynamic>>().toList()
        : <Map<String, dynamic>>[];

    return ComposeState(
      attachments: ValueNotifier<List<UniversalFile>>(
        draft.attachments.map((e) => UniversalFile.fromAttachment(e)).toList(),
      ),
      titleController: TextEditingController(text: draft.title),
      descriptionController: TextEditingController(text: draft.description),
      contentController: TextEditingController(text: draft.content),
      slugController: TextEditingController(text: draft.slug),
      visibility: ValueNotifier<int>(draft.visibility),
      language: ValueNotifier<String?>(draft.language),
      submitting: ValueNotifier<bool>(false),
      attachmentProgress: ValueNotifier<Map<int, double?>>({}),
      currentPublisher: ValueNotifier<SnPublisher?>(null),
      tags: ValueNotifier<List<String>>(tags),
      categories: ValueNotifier<List<SnPostCategory>>(draft.categories),
      realm: ValueNotifier(draft.realm),
      embedView: ValueNotifier<SnPostEmbedView?>(draft.embedView),
      draftId: draft.id,
      cloudDraftId: draft.draftedAt != null ? draft.id : null,
      scheduledAt: scheduledTimeOf(draft),
      postType: postType,
      embeds: embeds,
      thumbnailId: thumbnailId,
      collectionIds: collectionIds,
    );
  }

  static void applyDraftToState(ComposeState state, SnPost draft) {
    state.draftId = draft.id;
    state.cloudDraftId.value = draft.draftedAt != null ? draft.id : null;
    state.titleController.text = draft.title ?? '';
    state.descriptionController.text = draft.description ?? '';
    state.contentController.text = draft.content ?? '';
    state.slugController.text = draft.slug ?? '';
    state.visibility.value = draft.visibility;
    state.language.value = draft.language;
    state.attachments.value = draft.attachments
        .map((e) => UniversalFile.fromAttachment(e))
        .toList();
    state.tags.value = draft.tags.map((tag) => tag.slug).toList();
    state.categories.value = draft.categories;
    state.realm.value = draft.realm;
    state.embedView.value = draft.embedView;
    state.embeds.value =
        (draft.meta?['embeds'] as List<dynamic>?)
            ?.whereType<Map<String, dynamic>>()
            .toList() ??
        <Map<String, dynamic>>[];
    state.thumbnailId.value = draft.meta?['thumbnail'] as String?;
    state.collectionIds.value =
        (draft.meta?['collection_ids'] as List<dynamic>?)
            ?.map((e) => e.toString())
            .toList() ??
        <String>[];
    state.scheduledAt.value = scheduledTimeOf(draft);
  }

  /// The future [SnPost.publishedAt] of a post or draft, in local time, when it
  /// is still awaiting publication.
  static DateTime? scheduledTimeOf(SnPost? post) {
    final publishedAt = post?.publishedAt;
    if (publishedAt == null || !publishedAt.isAfter(DateTime.now())) {
      return null;
    }
    return publishedAt.toLocal();
  }

  static ComposeSubmissionSnapshot createSubmissionSnapshot(
    ComposeState state, {
    SnPost? originalPost,
    SnPost? repliedPost,
    SnPost? forwardedPost,
    SnPost? chainedPost,
    bool autoChain = true,
  }) {
    return ComposeSubmissionSnapshot(
      draftId: state.draftId,
      cloudDraftId: state.cloudDraftId.value,
      title: state.titleController.text,
      description: state.descriptionController.text,
      content: state.contentController.text,
      slug: state.slugController.text,
      visibility: state.visibility.value,
      language: state.language.value,
      attachments: List<UniversalFile>.from(state.attachments.value),
      publisher: state.currentPublisher.value,
      tags: List<String>.from(state.tags.value),
      categories: List<SnPostCategory>.from(state.categories.value),
      realm: state.realm.value,
      embedView: state.embedView.value,
      postType: state.postType,
      embeds: state.embeds.value
          .map((e) => Map<String, dynamic>.from(e))
          .toList(),
      thumbnailId: state.thumbnailId.value,
      collectionIds: List<String>.from(state.collectionIds.value),
      originalPostId: serverBackedPostId(originalPost),
      repliedPostId: repliedPost?.id,
      forwardedPostId: forwardedPost?.id,
      chainedPostId: chainedPost?.id,
      autoChain: autoChain,
      scheduledAt: state.scheduledAt.value,
      publishNow:
          ComposeLogic.scheduledTimeOf(originalPost) != null &&
          state.scheduledAt.value == null,
    );
  }

  static Future<void> saveDraft(WidgetRef ref, ComposeState state) async {
    final hasContent =
        state.titleController.text.trim().isNotEmpty ||
        state.descriptionController.text.trim().isNotEmpty ||
        state.contentController.text.trim().isNotEmpty;
    final hasAttachments = state.attachments.value.isNotEmpty;

    if (!hasContent && !hasAttachments) {
      return; // Don't save empty posts
    }

    try {
      // Persist the local draft before uploading: the uploads below are
      // network requests and must not be able to lose the draft.
      await _persistLocalDraft(ref, state);

      // Upload any local attachments first
      final uploadManager = ref.read(attachmentUploadManagerProvider);
      for (int i = 0; i < state.attachments.value.length; i++) {
        final attachment = state.attachments.value[i];
        if (attachment.data is! SnCloudFile) {
          // Auto upload already has this file in flight; it writes the cloud
          // file into the list when it settles, so uploading it here too would
          // duplicate the request (and the drive file).
          if (uploadManager.entryFor(attachment) != null) continue;
          try {
            final cloudFile = await ref
                .read(driveFileUploaderProvider)
                .createCloudFile(fileData: attachment, usage: 'post')
                .future;
            if (cloudFile != null) {
              // Update attachments list with cloud file
              final clone = List.of(state.attachments.value);
              clone[i] = UniversalFile(data: cloudFile, type: attachment.type);
              state.attachments.value = clone;
            }
          } catch (err) {
            Logger.root.severe(
              '[ComposeLogic] Failed to upload attachment: $err',
            );
            // Continue with other attachments even if one fails
          }
        }
      }

      await _saveLocalDraft(ref.read(databaseProvider), state);
      if (state.cloudDraftId.value != null) {
        await _saveCloudDraft(ref, state);
      }
    } catch (e) {
      Logger.root.severe('[ComposeLogic] Failed to save draft, error: $e');
    }
  }

  static Future<void> saveDraftWithoutUpload(
    WidgetRef ref,
    ComposeState state,
  ) async {
    final database = ref.read(databaseProvider);
    return saveDraftWithoutUploadWithDatabase(database, state);
  }

  static Future<void> saveDraftWithoutUploadWithDatabase(
    AppDatabase database,
    ComposeState state,
  ) async {
    final hasContent =
        state.titleController.text.trim().isNotEmpty ||
        state.descriptionController.text.trim().isNotEmpty ||
        state.contentController.text.trim().isNotEmpty;
    final hasAttachments = state.attachments.value.isNotEmpty;

    if (!hasContent && !hasAttachments) {
      return; // Don't save empty posts
    }

    try {
      await _saveLocalDraft(database, state);
    } catch (e) {
      Logger.root.severe(
        '[ComposeLogic] Failed to save draft without upload, error: $e',
      );
    }
  }

  /// Writes the current editor state to the local draft store. Performs no
  /// network request and never uploads attachments, so it is safe to call
  /// before (and again after a failure of) the submission requests: the draft
  /// on disk only ever converges to the content the user sees.
  static Future<void> _persistLocalDraft(
    WidgetRef ref,
    ComposeState state,
  ) async {
    try {
      await _saveLocalDraft(ref.read(databaseProvider), state);
    } catch (e) {
      Logger.root.severe('[ComposeLogic] Failed to persist local draft: $e');
    }
  }

  static Future<void> _saveLocalDraft(
    AppDatabase database,
    ComposeState state,
  ) async {
    final localId = state.cloudDraftId.value ?? state.draftId;
    final meta = <String, dynamic>{
      if (state.postType == 1 && state.thumbnailId.value != null)
        'thumbnail': state.thumbnailId.value,
      if (state.collectionIds.value.isNotEmpty)
        'collection_ids': state.collectionIds.value,
      if (state.embeds.value.isNotEmpty) 'embeds': state.embeds.value,
    };
    final draft = SnPost(
      id: localId,
      title: state.titleController.text,
      description: state.descriptionController.text,
      language: state.language.value,
      editedAt: null,
      draftedAt: state.cloudDraftId.value != null ? DateTime.now() : null,
      publishedAt: state.scheduledAt.value,
      visibility: state.visibility.value,
      content: state.contentController.text,
      slug: state.slugController.text,
      type: state.postType,
      meta: meta.isEmpty ? null : meta,
      viewsUnique: 0,
      viewsTotal: 0,
      upvotes: 0,
      downvotes: 0,
      repliesCount: 0,
      threadedPostId: null,
      threadedPost: null,
      repliedPostId: null,
      repliedPost: null,
      forwardedPostId: null,
      forwardedPost: null,
      chainedPostId: null,
      chainedPost: null,
      realmId: state.realm.value?.id,
      realm: state.realm.value,
      attachments: state.attachments.value
          .map((e) => e.data)
          .whereType<SnCloudFileReference>()
          .toList(),
      publisher: SnPublisher(
        id: state.currentPublisher.value?.id ?? '',
        type: state.currentPublisher.value?.type ?? 0,
        name: state.currentPublisher.value?.name ?? '',
        nick: state.currentPublisher.value?.nick ?? '',
        realmNick: state.currentPublisher.value?.realmNick,
        picture: state.currentPublisher.value?.picture,
        background: state.currentPublisher.value?.background,
        account: state.currentPublisher.value?.account,
        accountId: state.currentPublisher.value?.accountId,
        createdAt: state.currentPublisher.value?.createdAt ?? DateTime.now(),
        updatedAt: state.currentPublisher.value?.updatedAt ?? DateTime.now(),
        deletedAt: state.currentPublisher.value?.deletedAt,
        realmId: state.currentPublisher.value?.realmId,
        realmBio: state.currentPublisher.value?.realmBio,
        realmExperience: state.currentPublisher.value?.realmExperience,
        realmLevel: state.currentPublisher.value?.realmLevel,
        realmLevelingProgress:
            state.currentPublisher.value?.realmLevelingProgress,
        realmLabel: state.currentPublisher.value?.realmLabel,
        verification: state.currentPublisher.value?.verification,
      ),
      reactions: [],
      tags: state.tags.value
          .map(
            (tag) => SnPostTag(
              id: tag,
              slug: tag,
              name: tag,
              createdAt: DateTime.now(),
              updatedAt: DateTime.now(),
            ),
          )
          .toList(),
      categories: state.categories.value,
      collections: [],
      embedView: state.embedView.value,
      createdAt: DateTime.now(),
      updatedAt: DateTime.now(),
      deletedAt: null,
    );
    await database.addPostDraftFromPost(
      draft.copyWith(updatedAt: draft.updatedAt ?? DateTime.now()),
    );
  }

  static Future<void> _saveLocalDraftSnapshot(
    ComposeSubmissionSnapshot snapshot, {
    required List<UniversalFile> attachments,
    required Future<void> Function(SnPost draft) saveDraft,
    String? cloudDraftId,
  }) async {
    final localId = cloudDraftId ?? snapshot.draftId;
    final meta = <String, dynamic>{
      if (snapshot.postType == 1 && snapshot.thumbnailId != null)
        'thumbnail': snapshot.thumbnailId,
      if (snapshot.collectionIds.isNotEmpty)
        'collection_ids': snapshot.collectionIds,
      if (snapshot.embeds.isNotEmpty) 'embeds': snapshot.embeds,
    };
    final draft = SnPost(
      id: localId,
      title: snapshot.title,
      description: snapshot.description,
      language: snapshot.language,
      editedAt: null,
      draftedAt: cloudDraftId != null ? DateTime.now() : null,
      publishedAt: snapshot.scheduledAt,
      visibility: snapshot.visibility,
      content: snapshot.content,
      slug: snapshot.slug,
      type: snapshot.postType,
      meta: meta.isEmpty ? null : meta,
      viewsUnique: 0,
      viewsTotal: 0,
      upvotes: 0,
      downvotes: 0,
      repliesCount: 0,
      threadedPostId: null,
      threadedPost: null,
      repliedPostId: snapshot.repliedPostId,
      repliedPost: null,
      forwardedPostId: snapshot.forwardedPostId,
      forwardedPost: null,
      chainedPostId: snapshot.chainedPostId,
      chainedPost: null,
      realmId: snapshot.realm?.id,
      realm: snapshot.realm,
      attachments: attachments
          .map((e) => e.data)
          .whereType<SnCloudFileReference>()
          .toList(),
      publisher: snapshot.publisher,
      reactions: [],
      tags: snapshot.tags
          .map(
            (tag) => SnPostTag(
              id: tag,
              slug: tag,
              name: tag,
              createdAt: DateTime.now(),
              updatedAt: DateTime.now(),
            ),
          )
          .toList(),
      categories: snapshot.categories,
      collections: [],
      embedView: snapshot.embedView,
      createdAt: DateTime.now(),
      updatedAt: DateTime.now(),
      deletedAt: null,
    );
    await saveDraft(draft);
  }

  static Future<void> _saveCloudDraft(WidgetRef ref, ComposeState state) async {
    final publisherName = state.currentPublisher.value?.name;
    if (publisherName == null || publisherName.isEmpty) return;

    final client = ref.read(solarNetworkClientProvider);
    final endpoint = state.cloudDraftId.value == null
        ? '/sphere/posts'
        : '/sphere/posts/${state.cloudDraftId.value}';
    final now = DateTime.now().toUtc().toIso8601String();
    final payload = {
      'title': state.titleController.text,
      'description': state.descriptionController.text,
      'content': state.contentController.text,
      if (state.slugController.text.isNotEmpty)
        'slug': state.slugController.text,
      'visibility': state.visibility.value,
      'attachments': state.attachments.value
          .where((e) => e.isOnCloud)
          .map((e) => e.data.id)
          .toList(),
      'type': state.postType,
      'tags': state.tags.value,
      'categories': state.categories.value.map((e) => e.slug).toList(),
      if (state.realm.value != null) 'realm_id': state.realm.value?.id,
      if (state.embeds.value.isNotEmpty) 'embeds': state.embeds.value,
      if (state.postType == 1 && state.thumbnailId.value != null)
        'thumbnail_id': state.thumbnailId.value,
      if (state.embedView.value != null)
        'embed_view': state.embedView.value!.toJson(),
      if (state.collectionIds.value.isNotEmpty)
        'collection_ids': state.collectionIds.value,
      'drafted_at': now,
      'published_at': null,
    };

    // Use raw Dio call since we need custom endpoint and query parameters
    final response = await client.dio.request(
      endpoint,
      queryParameters: {'pub': publisherName},
      data: payload,
      options: Options(
        method: state.cloudDraftId.value == null ? 'POST' : 'PATCH',
      ),
    );
    final previousDraftId = state.draftId;
    final post = SnPost.fromJson(response.data);
    state.cloudDraftId.value = post.id;
    state.draftId = post.id;
    await ref.read(composeStorageProvider.notifier).saveDraft(post);
    if (previousDraftId != post.id) {
      await ref
          .read(composeStorageProvider.notifier)
          .deleteLocalDraft(previousDraftId);
    }
  }

  static Future<void> saveDraftManually(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    try {
      await saveDraft(ref, state);

      if (context.mounted) {
        showSnackBar('draftSaved'.tr());
      }
    } catch (e) {
      Logger.root.severe(
        '[ComposeLogic] Failed to save draft manually, error: $e',
      );
      if (context.mounted) {
        showSnackBar('draftSaveFailed'.tr());
      }
    }
  }

  static Future<void> deleteDraft(WidgetRef ref, String draftId) async {
    try {
      await ref.read(composeStorageProvider.notifier).deleteDraft(draftId);
    } catch (e) {
      // Silently fail
    }
  }

  static Future<SnPost?> loadDraft(WidgetRef ref, String draftId) async {
    try {
      return ref.read(composeStorageProvider.notifier).getDraft(draftId);
    } catch (e) {
      return null;
    }
  }

  static String getMimeTypeFromFileType(UniversalFileType type) {
    return switch (type) {
      UniversalFileType.image => 'image/unknown',
      UniversalFileType.video => 'video/unknown',
      UniversalFileType.audio => 'audio/unknown',
      UniversalFileType.file => 'application/octet-stream',
    };
  }

  static Future<void> pickGeneralFile(WidgetRef ref, ComposeState state) async {
    final result = await FilePicker.pickFiles(type: FileType.any);
    if (result.isEmpty) return;

    final newFiles = <UniversalFile>[];

    for (final f in result) {
      if (f.path == null) continue;

      final mimeType = lookupMimeType(f.path!) ?? 'application/octet-stream';
      final xfile = XFile(f.path!, name: f.name, mimeType: mimeType);

      final uf = UniversalFile(data: xfile, type: UniversalFileType.file);
      newFiles.add(uf);
    }

    state.attachments.value = [...state.attachments.value, ...newFiles];
    autoUploadAttachments(ref, state);
  }

  /// Converts dropped desktop files into typed [UniversalFile]s and appends them.
  /// Returns the number of files added.
  static int addDroppedFiles(
    WidgetRef ref,
    ComposeState state,
    List<XFile> files,
  ) {
    if (files.isEmpty) return 0;

    final newFiles = <UniversalFile>[];
    for (final xfile in files) {
      final provisional = UniversalFile(
        data: xfile,
        type: UniversalFileType.file,
      );
      final mimeType = FileUploader.getMimeType(provisional);
      final fileType = switch (mimeType.split('/').firstOrNull) {
        'image' => UniversalFileType.image,
        'video' => UniversalFileType.video,
        'audio' => UniversalFileType.audio,
        _ => UniversalFileType.file,
      };
      newFiles.add(UniversalFile(data: xfile, type: fileType));
    }

    if (newFiles.isEmpty) return 0;
    state.attachments.value = [...state.attachments.value, ...newFiles];
    autoUploadAttachments(ref, state);
    return newFiles.length;
  }

  /// Matches inline markdown links and images: `[text](target)` and
  /// `![alt](target)`.
  static final RegExp inlineMarkdownLinkRegex = RegExp(
    r'!?\[[^\]]*\]\(([^)]+)\)',
  );

  /// Matches reference-style link definitions: `[id]: target`.
  static final RegExp markdownReferenceDefinitionRegex = RegExp(
    r'^\s{0,3}\[[^\]]+\]:\s*(.+?)\s*$',
    multiLine: true,
  );

  /// Picks a local markdown file, loads its content into the editor and scans
  /// the markdown for links to local files (inline images/links and reference
  /// definitions). Every referenced file that exists on disk is added to the
  /// attachment list, deduplicated against existing attachments. Returns the
  /// number of attachments added.
  static Future<int> importMarkdownFile(
    WidgetRef ref,
    ComposeState state,
  ) async {
    final result = await FilePicker.pickFiles(
      type: FileType.custom,
      allowedExtensions: const ['md', 'markdown'],
    );
    if (result.isEmpty) return 0;
    final filePath = result.first.path;
    if (filePath == null) return 0;

    final markdownFile = File(filePath);
    if (!await markdownFile.exists()) return 0;

    state.contentController.text = await markdownFile.readAsString();

    final linkedPaths = resolveLocalFilesFromMarkdown(
      markdownFile.parent.path,
      state.contentController.text,
    );
    if (linkedPaths.isEmpty) return 0;

    final existingPaths = state.attachments.value
        .where((e) => e.data is XFile)
        .map((e) => (e.data as XFile).path)
        .where((p) => p.isNotEmpty)
        .toSet();

    final newFiles = <UniversalFile>[];
    for (final path in linkedPaths) {
      if (!existingPaths.add(path)) continue;
      final file = File(path);
      if (!await file.exists()) continue;
      final name = path.split('/').last;
      final xfile = XFile(
        path,
        name: name.isEmpty ? filePath : name,
        mimeType: lookupMimeType(path) ?? 'application/octet-stream',
      );
      final provisional = UniversalFile(
        data: xfile,
        type: UniversalFileType.file,
      );
      final fileType = switch (FileUploader.getMimeType(
        provisional,
      ).split('/').firstOrNull) {
        'image' => UniversalFileType.image,
        'video' => UniversalFileType.video,
        'audio' => UniversalFileType.audio,
        _ => UniversalFileType.file,
      };
      newFiles.add(UniversalFile(data: xfile, type: fileType));
    }
    if (newFiles.isEmpty) return 0;
    state.attachments.value = [...state.attachments.value, ...newFiles];
    autoUploadAttachments(ref, state);
    return newFiles.length;
  }

  /// Collects existing local file paths referenced by [content], resolved
  /// against [baseDirectory] (the directory of the imported markdown file).
  /// Remote URLs, anchors and data URIs are ignored.
  static Set<String> resolveLocalFilesFromMarkdown(
    String baseDirectory,
    String content,
  ) {
    final targets = <String>[
      for (final m in inlineMarkdownLinkRegex.allMatches(content)) m.group(1)!,
      for (final m in markdownReferenceDefinitionRegex.allMatches(content))
        m.group(1)!,
    ];

    final resolved = <String>{};
    for (var target in targets) {
      target = target.trim();
      // `[text](<path>)` — strip wrapping angle brackets.
      if (target.length > 2 && target.startsWith('<') && target.endsWith('>')) {
        target = target.substring(1, target.length - 1).trim();
      }
      // `path "title"` / `path 'title'` — strip the trailing title.
      target = target.replaceFirst(RegExp(r'\s+["\x27].*["\x27]$'), '');
      if (!_isLocalFileTarget(target)) continue;
      // Normalize Windows separators so absolute/resolution logic is uniform.
      target = target.replaceAll('\\', '/');
      if (target.startsWith('/')) {
        resolved.add(target);
        continue;
      }
      resolved.add('$baseDirectory/$target');
    }
    return resolved;
  }

  /// True when [target] points at a local filesystem path rather than a
  /// remote URL, anchor or data URI.
  static bool _isLocalFileTarget(String target) {
    if (target.isEmpty || target.startsWith('#')) return false;
    if (target.startsWith('data:')) return false;
    final colon = target.indexOf(':');
    if (colon > 0) {
      final scheme = target.substring(0, colon);
      final rest = target.substring(colon + 1);
      // A single-letter scheme followed by a slash is a Windows drive path.
      final isWindowsDrive =
          scheme.length == 1 && (rest.startsWith('/') || rest.startsWith('\\'));
      if (!isWindowsDrive) return false;
    }
    return true;
  }

  static Future<void> pickPhotoMedia(WidgetRef ref, ComposeState state) async {
    final ImagePicker picker = ImagePicker();
    final List<XFile> results = await picker.pickMultiImage();
    if (results.isEmpty) return;
    state.attachments.value = [
      ...state.attachments.value,
      ...results.map(
        (xfile) => UniversalFile(data: xfile, type: UniversalFileType.image),
      ),
    ];
    autoUploadAttachments(ref, state);
  }

  static Future<void> pickVideoMedia(WidgetRef ref, ComposeState state) async {
    final result = await FilePicker.pickFiles(type: FileType.video);
    if (result.isEmpty) return;
    state.attachments.value = [
      ...state.attachments.value,
      ...result.map(
        (e) => UniversalFile(data: e.xFile, type: UniversalFileType.video),
      ),
    ];
    autoUploadAttachments(ref, state);
  }

  static Future<void> recordAudioMedia(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    final audioPath = await showModalBottomSheet<String?>(
      context: context,
      builder: (context) => ComposeRecorder(),
    );
    if (audioPath == null) return;

    state.attachments.value = [
      ...state.attachments.value,
      UniversalFile(
        data: XFile(audioPath, mimeType: 'audio/m4a'),
        type: UniversalFileType.audio,
      ),
    ];
    autoUploadAttachments(ref, state);
  }

  static Future<void> linkAttachment(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    final result = await showModalBottomSheet<Object?>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) => const ComposeLinkAttachment(allowMultiSelect: true),
    );
    if (result == null) return;

    final cloudFiles = result is SnCloudFile
        ? [result]
        : result is List
        ? result.whereType<SnCloudFile>().toList(growable: false)
        : const <SnCloudFile>[];
    if (cloudFiles.isEmpty) return;

    final existingCloudIds = state.attachments.value
        .where((item) => item.isOnCloud)
        .map((item) => item.data.id)
        .toSet();

    final linkedAttachments = <UniversalFile>[];
    for (final cloudFile in cloudFiles) {
      if (!existingCloudIds.add(cloudFile.id)) continue;
      linkedAttachments.add(
        UniversalFile(
          data: cloudFile,
          type: switch (cloudFile.mimeType.split('/').firstOrNull) {
            'image' => UniversalFileType.image,
            'video' => UniversalFileType.video,
            'audio' => UniversalFileType.audio,
            _ => UniversalFileType.file,
          },
          isLink: true,
        ),
      );
    }
    if (linkedAttachments.isEmpty) return;

    state.attachments.value = [
      ...state.attachments.value,
      ...linkedAttachments,
    ];
    autoUploadAttachments(ref, state);
  }

  static void updateAttachment(
    WidgetRef ref,
    ComposeState state,
    UniversalFile value,
    int index,
  ) {
    state.attachments.value = state.attachments.value.mapIndexed((idx, ele) {
      if (idx == index) return value;
      return ele;
    }).toList();
    // A replaced attachment (image editor, re-pick) is a new local file.
    autoUploadAttachments(ref, state);
  }

  /// Writes [progress] for [attachment] into [ComposeState.attachmentProgress].
  ///
  /// The attachment is looked up by identity so the bar follows the card when
  /// attachments are reordered or removed while the upload is running.
  static void _reportAttachmentProgress(
    ComposeState state,
    UniversalFile attachment, {
    required double? progress,
  }) {
    if (state.disposed) return;
    final index = state.attachments.value.indexOf(attachment);
    if (index == -1) return;
    state.attachmentProgress.value = {
      ...state.attachmentProgress.value,
      // The uploader reports `null` between phases; the card keeps showing a
      // (0%) progress bar until the upload settles.
      index: progress ?? 0.0,
    };
  }

  /// Drops the progress row of [attachment] once its upload settled.
  ///
  /// The attachment is usually replaced by its cloud file at this point, so
  /// the row is cleared before the list changes; rows that no longer belong to
  /// an uploading attachment are removed as a fallback (the card may have been
  /// reordered or deleted while the upload ran).
  static void _clearAttachmentProgress(
    ComposeState state,
    UniversalFile attachment, {
    int? index,
  }) {
    if (state.disposed) return;
    final attachments = state.attachments.value;
    final next = Map<int, double?>.from(state.attachmentProgress.value);
    if (index != null) {
      next.remove(index);
    }
    final attachmentIndex = attachments.indexOf(attachment);
    if (attachmentIndex != -1) {
      next.remove(attachmentIndex);
    }
    next.removeWhere(
      (key, _) =>
          key < 0 || key >= attachments.length || attachments[key].isOnCloud,
    );
    state.attachmentProgress.value = next;
  }

  /// Uploads [entry]'s file, stores the resulting cloud file in [state] and
  /// completes with it so send flows joining the entry get the file.
  static Future<SnCloudFile?> _runAttachmentUpload(
    WidgetRef ref,
    ComposeState state,
    AttachmentUploadEntry entry, {
    String? poolId,
    bool? imageCompressionEnabled,
    int? imageCompressionQuality,
  }) async {
    final attachment = entry.file;
    try {
      final pools = await ref.read(poolsProvider.future);
      final selectedPoolId = resolveDefaultPoolId(
        ref.read(appSettingsProvider),
        pools,
      );

      final cloudFile = await ref
          .read(driveFileUploaderProvider)
          .createCloudFile(
            fileData: attachment,
            poolId: poolId ?? selectedPoolId,
            usage: 'post',
            mode: attachment.type == UniversalFileType.file
                ? FileUploadMode.generic
                : FileUploadMode.mediaSafe,
            imageCompressionEnabled: imageCompressionEnabled,
            imageCompressionQuality: imageCompressionQuality,
            cancelToken: entry.cancelToken,
            onProgress: (progress, _) => entry.report(progress),
          )
          .future;

      if (cloudFile == null) {
        throw ArgumentError('Failed to upload the file...');
      }

      if (state.disposed || !state.attachments.value.contains(attachment)) {
        return cloudFile;
      }
      final index = state.attachments.value.indexOf(attachment);
      final clone = List.of(state.attachments.value);
      clone[index] = UniversalFile(data: cloudFile, type: attachment.type);
      _clearAttachmentProgress(state, attachment, index: index);
      state.attachments.value = clone;
      return cloudFile;
    } finally {
      _clearAttachmentProgress(state, attachment);
    }
  }

  /// Uploads the attachment at [index], joining the upload that is already
  /// running for it (auto upload, or a send that already took it over).
  static Future<void> uploadAttachment(
    WidgetRef ref,
    ComposeState state,
    int index, {
    String? poolId,
    bool? imageCompressionEnabled,
    int? imageCompressionQuality,
  }) async {
    final attachment = state.attachments.value[index];
    if (attachment.isOnCloud) return;

    final manager = ref.read(attachmentUploadManagerProvider);
    final startedHere = manager.entryFor(attachment) == null;
    final entry = manager.start(
      attachment,
      onProgress: (progress) =>
          _reportAttachmentProgress(state, attachment, progress: progress),
      upload: (entry) => _runAttachmentUpload(
        ref,
        state,
        entry,
        poolId: poolId,
        imageCompressionEnabled: imageCompressionEnabled,
        imageCompressionQuality: imageCompressionQuality,
      ),
    );

    if (startedHere) {
      _reportAttachmentProgress(state, attachment, progress: 0.0);
    }

    // Joining (instead of returning early) is what lets the publish flow wait
    // for an upload that auto upload already started.
    try {
      final cloudFile = await entry.completer.future;
      if (cloudFile == null) {
        throw ArgumentError('Failed to upload the file...');
      }
    } catch (err) {
      // Cancelling an upload is a user action, and an upload taken over by the
      // send process reports its own failures there.
      if (startedHere && !entry.isCancelled && !entry.isAdopted) {
        showErrorAlert(err);
      }
    }
  }

  /// Starts uploads for every local attachment that is not uploading yet.
  ///
  /// Called whenever attachments are added; gated by the "auto upload
  /// attachments" setting. Picking the same file twice, sending while an
  /// upload is running, or re-picking after a cancel all converge here and on
  /// [uploadAttachment] joining the running entry.
  static void autoUploadAttachments(WidgetRef ref, ComposeState state) {
    if (state.disposed) return;
    if (!ref.read(appSettingsProvider).autoUploadAttachments) return;

    final manager = ref.read(attachmentUploadManagerProvider);
    final attachments = state.attachments.value;
    for (var index = 0; index < attachments.length; index++) {
      final attachment = attachments[index];
      if (attachment.isOnCloud) continue;
      if (manager.entryFor(attachment) != null) continue;
      unawaited(uploadAttachment(ref, state, index));
    }
  }

  /// Cancels the upload running for the attachment at [index].
  ///
  /// The file stays attached and can be uploaded again (or picked up by the
  /// publish flow) afterwards.
  static void cancelAttachmentUpload(
    WidgetRef ref,
    ComposeState state,
    int index,
  ) {
    final attachment = state.attachments.value[index];
    ref.read(attachmentUploadManagerProvider).cancel(attachment);
    _clearAttachmentProgress(state, attachment, index: index);
  }

  static List<UniversalFile> moveAttachment(
    List<UniversalFile> attachments,
    int idx,
    int delta,
  ) {
    if (idx + delta < 0 || idx + delta >= attachments.length) {
      return attachments;
    }
    final clone = List.of(attachments);
    clone.insert(idx + delta, clone.removeAt(idx));
    return clone;
  }

  static void reorderAttachment(
    ComposeState state,
    int oldIndex,
    int newIndex,
  ) {
    final oldList = state.attachments.value;
    if (oldIndex < 0 || oldIndex >= oldList.length) return;
    if (newIndex > oldIndex) newIndex -= 1;
    if (newIndex < 0 || newIndex >= oldList.length || newIndex == oldIndex) {
      return;
    }

    final newList = List.of(oldList);
    final moved = newList.removeAt(oldIndex);
    newList.insert(newIndex, moved);
    state.attachments.value = newList;

    final progress = state.attachmentProgress.value;
    if (progress.isNotEmpty) {
      final remapped = <int, double?>{};
      for (final entry in progress.entries) {
        if (entry.key < 0 || entry.key >= oldList.length) continue;
        final mappedIdx = newList.indexOf(oldList[entry.key]);
        if (mappedIdx != -1) {
          remapped[mappedIdx] = entry.value;
        }
      }
      state.attachmentProgress.value = remapped;
    }
  }

  static Future<void> deleteAttachment(
    WidgetRef ref,
    ComposeState state,
    int index,
  ) async {
    final attachment = state.attachments.value[index];
    if (attachment.isOnCloud && !attachment.isLink) {
      final client = ref.watch(solarNetworkClientProvider);
      try {
        await client.drive.deleteFile(attachment.data.id);
      } catch (e) {
        // Silently fail, we will attempt to delete the cloud file again on upload if it still exists
      }
    }
    ref.read(attachmentUploadManagerProvider).cancel(attachment);
    final clone = List.of(state.attachments.value);
    clone.removeAt(index);
    state.attachments.value = clone;
  }

  static void insertAttachment(WidgetRef ref, ComposeState state, int index) {
    final attachment = state.attachments.value[index];
    if (!attachment.isOnCloud) {
      return;
    }
    final cloudFile = attachment.data as IDisplayableCloudFile;
    state.insertImage('solian://files/${cloudFile.id}');
  }

  static void setEmbedView(ComposeState state, SnPostEmbedView embedView) {
    state.embedView.value = embedView;
  }

  static void updateEmbedView(ComposeState state, SnPostEmbedView embedView) {
    state.embedView.value = embedView;
  }

  static void deleteEmbedView(ComposeState state) {
    state.embedView.value = null;
  }

  // --- Embed helpers for the unified embeds list ---

  static bool hasEmbed(ComposeState state, String type) {
    return state.embeds.value.any((e) => e['type'] == type);
  }

  static void addEmbed(ComposeState state, Map<String, dynamic> embed) {
    state.embeds.value = [...state.embeds.value, embed];
  }

  static void removeEmbed(ComposeState state, String type) {
    state.embeds.value = state.embeds.value
        .where((e) => e['type'] != type)
        .toList();
  }

  static void updateEmbed(
    ComposeState state,
    String type,
    Map<String, dynamic> embed,
  ) {
    state.embeds.value = [
      for (final e in state.embeds.value)
        if (e['type'] == type) embed else e,
    ];
  }

  static void setThumbnail(ComposeState state, String? thumbnailId) {
    state.thumbnailId.value = thumbnailId;
  }

  static Future<void> pickSurvey(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    if (hasEmbed(state, 'survey')) {
      removeEmbed(state, 'survey');
      return;
    }

    final survey = await showModalBottomSheet(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) =>
          ComposeSurveySheet(pub: state.currentPublisher.value),
    );

    if (survey == null) return;
    addEmbed(state, {
      'type': 'survey',
      'id': survey.id,
      if (survey.title?.trim().isNotEmpty ?? false) 'title': survey.title,
    });
  }

  static Future<void> pickFund(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    if (hasEmbed(state, 'fund')) {
      removeEmbed(state, 'fund');
      return;
    }

    final fund = await showModalBottomSheet(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) => const ComposeFundSheet(),
    );

    if (fund == null) return;
    final message = fund.message?.trim();
    addEmbed(state, {
      'type': 'fund',
      'id': fund.id,
      'title': (message == null || message.isEmpty)
          ? '${fund.totalAmount} ${walletCurrencyShort(fund.currency)}'
          : message,
    });
  }

  static Future<void> pickLocation(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    if (hasEmbed(state, 'location')) {
      removeEmbed(state, 'location');
      return;
    }

    final location = await showModalBottomSheet<Map<String, String?>>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) => const ComposeLocationSheet(),
    );

    if (location == null) return;
    addEmbed(state, {
      'type': 'location',
      if (location['name'] != null) 'name': location['name'],
      if (location['address'] != null) 'address': location['address'],
      if (location['wkt'] != null) 'wkt': location['wkt'],
    });
  }

  static Future<void> pickCalendarEvent(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    if (hasEmbed(state, 'calendar_event')) {
      removeEmbed(state, 'calendar_event');
      return;
    }

    final event = await showModalBottomSheet<SnUserCalendarEvent>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) => const ComposeCalendarEventSheet(),
    );

    if (event == null) return;
    addEmbed(state, {
      'type': 'calendar_event',
      'id': event.id,
      if (event.title.trim().isNotEmpty) 'title': event.title,
    });
  }

  static Future<void> pickWorkStatus(
    WidgetRef ref,
    ComposeState state,
    BuildContext context,
  ) async {
    if (hasEmbed(state, 'work_status')) {
      removeEmbed(state, 'work_status');
      return;
    }

    final workStatus = await showModalBottomSheet<Map<String, dynamic>>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      builder: (context) => const ComposeWorkStatusSheet(),
    );

    if (workStatus == null) return;
    addEmbed(state, workStatus);
  }

  /// Unified submit method that returns the created/updated post.
  static Future<SnPost> performSubmit(
    WidgetRef ref,
    ComposeState state,
    BuildContext context, {
    SnPost? originalPost,
    SnPost? repliedPost,
    SnPost? forwardedPost,
    SnPost? chainedPost,
    bool autoChain = true,
    required Function() onSuccess,
  }) async {
    if (state.submitting.value) {
      throw Exception('Already submitting');
    }

    // Don't submit empty posts (no content and no attachments)
    final hasContent =
        state.titleController.text.trim().isNotEmpty ||
        state.descriptionController.text.trim().isNotEmpty ||
        state.contentController.text.trim().isNotEmpty;
    final hasAttachments = state.attachments.value.isNotEmpty;

    if (!hasContent && !hasAttachments) {
      showErrorAlert('postContentEmpty'.tr());
      throw Exception('Post content is empty'); // Don't submit empty posts
    }

    var published = false;

    try {
      state.submitting.value = true;

      // Persist the draft before the first web request: a failed upload or
      // publish must never cost the user their content.
      await _persistLocalDraft(ref, state);

      final localAttachments = state.attachments.value
          .asMap()
          .entries
          .where((entry) => entry.value.isOnDevice)
          .toList();

      // Create a task for tracking
      final tasks = ref.read(tasksProvider.notifier);
      final taskId = tasks.addTask(
        title: _taskDraftTitle(state.titleController.text),
        type: AppTaskType.postPublish,
        status: AppTaskStatus.inProgress,
        metadata: PostPublishTaskMeta(
          draftId: state.cloudDraftId.value,
          attachmentCount: localAttachments.length,
        ).toMap(),
      );

      // Upload any local attachments first. Uploads that auto upload already
      // started are joined here: their progress is handed over to this task
      // (the attachment cards in the composer stop driving it) and the bytes
      // already sent are not uploaded again.
      if (localAttachments.isNotEmpty) {
        final manager = ref.read(attachmentUploadManagerProvider);
        for (var i = 0; i < localAttachments.length; i++) {
          final index = i;
          final attachment = localAttachments[index].value;
          manager
              .entryFor(attachment)
              ?.adoptProgress(
                (progress) => tasks.updateTask(
                  taskId,
                  progress:
                      0.1 +
                      ((index + (progress ?? 0.0)) / localAttachments.length) *
                          0.5,
                  statusMessage: _taskUploadingProgressMessage(
                    index + 1,
                    localAttachments.length,
                  ),
                ),
              );
        }
        tasks.updateTask(
          taskId,
          progress: 0.1,
          statusMessage: _taskUploadingMessage(localAttachments.length),
        );
        await Future.wait(
          localAttachments.map(
            (entry) => ComposeLogic.uploadAttachment(ref, state, entry.key),
          ),
        );
      }

      tasks.updateTask(
        taskId,
        progress: 0.6,
        statusMessage: 'taskPostPublishPublishing'.tr(),
      );

      final client = ref.read(solarNetworkClientProvider);
      final serverPostId = serverBackedPostId(originalPost);
      final isNewPost = serverPostId == null;
      final endpoint =
          '/sphere${isNewPost ? '/posts' : '/posts/$serverPostId'}';

      // Create request payload
      final payload = {
        'title': state.titleController.text,
        'description': state.descriptionController.text,
        'content': state.contentController.text,
        'language': state.language.value,
        if (state.slugController.text.isNotEmpty)
          'slug': state.slugController.text,
        'visibility': state.visibility.value,
        'attachments': state.attachments.value
            .where((e) => e.isOnCloud)
            .map((e) => e.data.id)
            .toList(),
        'type': state.postType,
        if (repliedPost != null) 'replied_post_id': repliedPost.id,
        if (forwardedPost != null) 'forwarded_post_id': forwardedPost.id,
        if (chainedPost != null) 'chained_post_id': chainedPost.id,
        if (!autoChain) 'auto_chain': false,
        'tags': state.tags.value,
        'categories': state.categories.value.map((e) => e.slug).toList(),
        if (state.realm.value != null) 'realm_id': state.realm.value?.id,
        if (state.embeds.value.isNotEmpty) 'embeds': state.embeds.value,
        if (state.postType == 1 && state.thumbnailId.value != null)
          'thumbnail_id': state.thumbnailId.value,
        if (state.embedView.value != null)
          'embed_view': state.embedView.value!.toJson(),
        if (state.collectionIds.value.isNotEmpty)
          'collection_ids': state.collectionIds.value,
      };

      // Run plugin hooks before publishing
      final hookResult = PluginHooks().runBeforePostCreate(
        Map<String, dynamic>.from(payload),
      );
      if (hookResult.cancelled) {
        showSnackBar('Post blocked by plugin: ${hookResult.cancelledBy}');
        state.submitting.value = false;
        throw Exception('Post blocked by plugin');
      }
      final effectivePayload = hookResult.data ?? payload;

      final publisherName = state.currentPublisher.value?.name;
      if (publisherName == null || publisherName.isEmpty) {
        throw Exception('Publisher is required');
      }

      final scheduledAt = state.scheduledAt.value;
      final isScheduled =
          scheduledAt != null && scheduledAt.isAfter(DateTime.now());
      final scheduledAtIso = isScheduled
          ? scheduledAt.toUtc().toIso8601String()
          : null;
      if (scheduledAtIso != null) {
        effectivePayload['published_at'] = scheduledAtIso;
      } else if (scheduledTimeOf(originalPost) != null) {
        // The post was scheduled and the user chose to publish it now.
        effectivePayload['published_at'] = DateTime.now()
            .toUtc()
            .toIso8601String();
      }

      late final SnPost post;

      // Publish server-side draft directly when available.
      if (state.cloudDraftId.value != null) {
        if (isScheduled) {
          // Scheduling is a publish action: move the cloud draft to the
          // scheduled time instead of saving it back as a draft.
          final response = await client.dio.request(
            '/sphere/posts/${state.cloudDraftId.value}',
            queryParameters: {'pub': publisherName},
            data: {...effectivePayload, 'published_at': scheduledAtIso},
            options: Options(method: 'PATCH'),
          );
          post = SnPost.fromJson(response.data);
        } else {
          await client.dio.request(
            '/sphere/posts/${state.cloudDraftId.value}',
            queryParameters: {'pub': publisherName},
            data: {
              ...effectivePayload,
              'drafted_at': DateTime.now().toUtc().toIso8601String(),
              'published_at': null,
            },
            options: Options(method: 'PATCH'),
          );
          final publishResp = await client.dio.post(
            '/sphere/posts/${state.cloudDraftId.value}/publish',
            queryParameters: {'pub': publisherName},
          );
          post = SnPost.fromJson(publishResp.data);
        }
      } else {
        final response = await client.dio.request(
          endpoint,
          queryParameters: {'pub': publisherName},
          data: effectivePayload,
          options: Options(method: isNewPost ? 'POST' : 'PATCH'),
        );
        post = SnPost.fromJson(response.data);
      }

      state.scheduledAt.value = null;

      published = true;

      // Call the success callback
      onSuccess();

      tasks.updateTask(
        taskId,
        status: AppTaskStatus.completed,
        progress: 1.0,
        statusMessage: 'taskPostPublishPublished'.tr(),
      );

      final postTypeStr = state.postType == 0
          ? 'regular'
          : state.postType == 1
          ? 'article'
          : 'blog';
      final visibilityStr = state.visibility.value.toString();
      final publisherId = state.currentPublisher.value?.id ?? 'unknown';

      AnalyticsService().logPostCreated(
        postTypeStr,
        visibilityStr,
        state.attachments.value.isNotEmpty,
        publisherId,
      );

      return post;
    } catch (err) {
      // A failed publish keeps the draft: re-persist the latest state so
      // attachments that did upload and any later edits are on disk. A post
      // that already published stays published — its draft is gone by design.
      if (!published) await _persistLocalDraft(ref, state);

      // Mark task as failed if it was created
      final existingTask = ref
          .read(tasksProvider)
          .where(
            (t) =>
                t.type == AppTaskType.postPublish &&
                t.status == AppTaskStatus.inProgress,
          )
          .lastOrNull;
      if (existingTask != null) {
        ref
            .read(tasksProvider.notifier)
            .updateTask(
              existingTask.id,
              status: AppTaskStatus.failed,
              errorMessage: err.toString(),
            );
      }
      showErrorAlert(err);
      rethrow;
    } finally {
      state.submitting.value = false;
    }
  }

  static Future<void> submitInBackground(
    WidgetRef ref,
    ComposeState state, {
    SnPost? originalPost,
    SnPost? repliedPost,
    SnPost? forwardedPost,
    SnPost? chainedPost,
    bool autoChain = true,
    required VoidCallback onSubmitted,
    VoidCallback? onSuccess,
  }) async {
    if (state.submitting.value) {
      throw Exception('Already submitting');
    }

    final hasContent =
        state.titleController.text.trim().isNotEmpty ||
        state.descriptionController.text.trim().isNotEmpty ||
        state.contentController.text.trim().isNotEmpty;
    final hasAttachments = state.attachments.value.isNotEmpty;

    if (!hasContent && !hasAttachments) {
      showErrorAlert('postContentEmpty'.tr());
      throw Exception('Post content is empty');
    }

    final publisherName = state.currentPublisher.value?.name;
    if (publisherName == null || publisherName.isEmpty) {
      showErrorAlert('Publisher is required');
      throw Exception('Publisher is required');
    }

    state.submitting.value = true;

    try {
      await saveDraftWithoutUpload(ref, state);

      final snapshot = createSubmissionSnapshot(
        state,
        originalPost: originalPost,
        repliedPost: repliedPost,
        forwardedPost: forwardedPost,
        chainedPost: chainedPost,
        autoChain: autoChain,
      );
      final tasks = ref.read(tasksProvider.notifier);
      final database = ref.read(databaseProvider);
      final client = ref.read(solarNetworkClientProvider);
      final uploader = ref.read(driveFileUploaderProvider);
      final pools = await ref.read(poolsProvider.future);
      final selectedPoolId = resolveDefaultPoolId(
        ref.read(appSettingsProvider),
        pools,
      );
      final localAttachments = snapshot.attachments
          .where((attachment) => attachment.isOnDevice)
          .length;

      final taskId = tasks.addTask(
        title: _taskDraftTitle(snapshot.title),
        type: AppTaskType.postPublish,
        status: AppTaskStatus.inProgress,
        metadata: PostPublishTaskMeta(
          draftId: snapshot.activeDraftId,
          attachmentCount: localAttachments,
        ).toMap(),
      );

      onSubmitted();

      unawaited(
        _runBackgroundSubmit(
          snapshot,
          taskId,
          tasks: tasks,
          saveDraft: (draft) async {
            await database.addPostDraftFromPost(
              draft.copyWith(updatedAt: draft.updatedAt ?? DateTime.now()),
            );
          },
          deleteLocalDraft: database.deletePostDraft,
          client: client,
          uploader: uploader,
          uploadManager: ref.read(attachmentUploadManagerProvider),
          selectedPoolId: selectedPoolId,
          onSuccess: onSuccess,
        ),
      );
    } catch (_) {
      state.submitting.value = false;
      rethrow;
    }
  }

  static Future<UniversalFile> _uploadAttachmentForSnapshot(
    FileUploader uploader,
    UniversalFile attachment, {
    required String? selectedPoolId,
    required void Function(double progress) onProgress,
  }) async {
    if (attachment.isOnCloud) return attachment;

    final cloudFile = await uploader
        .createCloudFile(
          fileData: attachment,
          poolId: selectedPoolId,
          usage: 'post',
          mode: attachment.type == UniversalFileType.file
              ? FileUploadMode.generic
              : FileUploadMode.mediaSafe,
          onProgress: (progress, _) => onProgress(progress ?? 0.0),
        )
        .future;

    if (cloudFile == null) {
      throw ArgumentError('Failed to upload the file...');
    }

    return UniversalFile(data: cloudFile, type: attachment.type);
  }

  static Future<void> _runBackgroundSubmit(
    ComposeSubmissionSnapshot snapshot,
    String taskId, {
    required Tasks tasks,
    required Future<void> Function(SnPost draft) saveDraft,
    required Future<void> Function(String draftId) deleteLocalDraft,
    required dynamic client,
    required FileUploader uploader,
    required AttachmentUploadManager uploadManager,
    required String? selectedPoolId,
    VoidCallback? onSuccess,
  }) async {
    var cloudDraftId = snapshot.cloudDraftId;
    var attachments = List<UniversalFile>.from(snapshot.attachments);

    try {
      final localAttachmentIndexes = attachments
          .asMap()
          .entries
          .where((entry) => entry.value.isOnDevice)
          .map((entry) => entry.key)
          .toList();

      if (localAttachmentIndexes.isNotEmpty) {
        tasks.updateTask(
          taskId,
          progress: 0.1,
          statusMessage: _taskUploadingMessage(localAttachmentIndexes.length),
        );

        for (var i = 0; i < localAttachmentIndexes.length; i++) {
          final index = localAttachmentIndexes[i];
          final attachment = attachments[index];
          void reportProgress(double? progress) {
            final base = i / localAttachmentIndexes.length;
            final step = (progress ?? 0.0) / localAttachmentIndexes.length;
            tasks.updateTask(
              taskId,
              progress: 0.1 + ((base + step) * 0.5),
              statusMessage: _taskUploadingProgressMessage(
                i + 1,
                localAttachmentIndexes.length,
              ),
            );
          }

          // Take over an upload that auto upload already started: its progress
          // now drives this task instead of the composer's attachment card.
          final running = uploadManager.entryFor(attachment);
          if (running != null) {
            running.adoptProgress(reportProgress);
            final cloudFile = await running.completer.future;
            if (cloudFile == null) {
              throw ArgumentError('Failed to upload the file...');
            }
            attachments[index] = UniversalFile(
              data: cloudFile,
              type: attachment.type,
            );
          } else {
            attachments[index] = await _uploadAttachmentForSnapshot(
              uploader,
              attachment,
              selectedPoolId: selectedPoolId,
              onProgress: reportProgress,
            );
          }
          await _saveLocalDraftSnapshot(
            snapshot,
            attachments: attachments,
            saveDraft: saveDraft,
            cloudDraftId: cloudDraftId,
          );
        }
      } else {
        await _saveLocalDraftSnapshot(
          snapshot,
          attachments: attachments,
          saveDraft: saveDraft,
          cloudDraftId: cloudDraftId,
        );
      }

      tasks.updateTask(
        taskId,
        progress: 0.65,
        statusMessage: 'taskPostPublishPublishing'.tr(),
      );

      final payload = {
        'title': snapshot.title,
        'description': snapshot.description,
        'content': snapshot.content,
        'language': snapshot.language,
        if (snapshot.slug.isNotEmpty) 'slug': snapshot.slug,
        'visibility': snapshot.visibility,
        'attachments': attachments
            .where((e) => e.isOnCloud)
            .map((e) => e.data.id)
            .toList(),
        'type': snapshot.postType,
        if (snapshot.repliedPostId != null)
          'replied_post_id': snapshot.repliedPostId,
        if (snapshot.forwardedPostId != null)
          'forwarded_post_id': snapshot.forwardedPostId,
        if (snapshot.chainedPostId != null)
          'chained_post_id': snapshot.chainedPostId,
        if (!snapshot.autoChain) 'auto_chain': false,
        'tags': snapshot.tags,
        'categories': snapshot.categories.map((e) => e.slug).toList(),
        if (snapshot.realm != null) 'realm_id': snapshot.realm?.id,
        if (snapshot.embeds.isNotEmpty) 'embeds': snapshot.embeds,
        if (snapshot.postType == 1 && snapshot.thumbnailId != null)
          'thumbnail_id': snapshot.thumbnailId,
        if (snapshot.embedView != null)
          'embed_view': snapshot.embedView!.toJson(),
        if (snapshot.collectionIds.isNotEmpty)
          'collection_ids': snapshot.collectionIds,
        if (snapshot.scheduledAtIso != null)
          'published_at': snapshot.scheduledAtIso
        else if (snapshot.publishNow)
          'published_at': DateTime.now().toUtc().toIso8601String(),
      };

      final hookResult = PluginHooks().runBeforePostCreate(
        Map<String, dynamic>.from(payload),
      );
      if (hookResult.cancelled) {
        throw Exception('Post blocked by plugin: ${hookResult.cancelledBy}');
      }
      final effectivePayload = hookResult.data ?? payload;

      final publisherName = snapshot.publisher?.name;
      if (publisherName == null || publisherName.isEmpty) {
        throw Exception('Publisher is required');
      }

      late final SnPost post;
      final isNewPost = snapshot.originalPostId == null;
      if (isNewPost && cloudDraftId != null) {
        if (snapshot.scheduledAtIso != null) {
          final response = await client.dio.request(
            '/sphere/posts/$cloudDraftId',
            queryParameters: {'pub': publisherName},
            data: {
              ...effectivePayload,
              'published_at': snapshot.scheduledAtIso,
            },
            options: Options(method: 'PATCH'),
          );
          post = SnPost.fromJson(response.data);
        } else {
          await client.dio.request(
            '/sphere/posts/$cloudDraftId',
            queryParameters: {'pub': publisherName},
            data: {
              ...effectivePayload,
              'drafted_at': DateTime.now().toUtc().toIso8601String(),
              'published_at': null,
            },
            options: Options(method: 'PATCH'),
          );
          final publishResp = await client.dio.post(
            '/sphere/posts/$cloudDraftId/publish',
            queryParameters: {'pub': publisherName},
          );
          post = SnPost.fromJson(publishResp.data);
        }
      } else {
        final endpoint =
            '/sphere${isNewPost ? '/posts' : '/posts/${snapshot.originalPostId}'}';
        final response = await client.dio.request(
          endpoint,
          queryParameters: {'pub': publisherName},
          data: effectivePayload,
          options: Options(method: isNewPost ? 'POST' : 'PATCH'),
        );
        post = SnPost.fromJson(response.data);
      }

      final draftIds = <String>{
        snapshot.draftId,
        ...?snapshot.cloudDraftId == null ? null : {snapshot.cloudDraftId!},
        ...?cloudDraftId == null ? null : {cloudDraftId},
      };
      for (final id in draftIds) {
        await deleteLocalDraft(id);
      }

      tasks.updateTask(
        taskId,
        status: AppTaskStatus.completed,
        progress: 1.0,
        statusMessage: 'taskPostPublishPublished'.tr(),
        result: {'postId': post.id},
      );

      final postTypeStr = snapshot.postType == 0
          ? 'regular'
          : snapshot.postType == 1
          ? 'article'
          : 'blog';
      AnalyticsService().logPostCreated(
        postTypeStr,
        snapshot.visibility.toString(),
        attachments.isNotEmpty,
        snapshot.publisher?.id ?? 'unknown',
      );

      onSuccess?.call();
    } catch (err) {
      await _saveLocalDraftSnapshot(
        snapshot,
        attachments: attachments,
        saveDraft: saveDraft,
        cloudDraftId: cloudDraftId,
      );
      tasks.updateTask(
        taskId,
        status: AppTaskStatus.failed,
        errorMessage: err.toString(),
        metadata: PostPublishTaskMeta(
          draftId: cloudDraftId ?? snapshot.draftId,
          attachmentCount: attachments.where((e) => e.isOnDevice).length,
        ).toMap(),
      );
    }
  }

  static void clearSchedule(ComposeState state) {
    state.scheduledAt.value = null;
  }

  /// Opens a date + time picker and stores the chosen publish time on [state].
  /// The post is published at that time by the Sphere scheduled publish job.
  static Future<void> pickSchedule(
    BuildContext context,
    ComposeState state,
  ) async {
    final now = DateTime.now();
    final initial =
        state.scheduledAt.value ?? now.add(const Duration(hours: 1));

    final date = await showDatePicker(
      context: context,
      initialDate: initial.isBefore(now) ? now : initial,
      firstDate: now,
      lastDate: now.add(const Duration(days: 365)),
    );
    if (date == null || !context.mounted) return;

    final time = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(initial),
    );
    if (time == null) return;

    final scheduled = DateTime(
      date.year,
      date.month,
      date.day,
      time.hour,
      time.minute,
    );
    if (!scheduled.isAfter(DateTime.now())) {
      showErrorAlert('postScheduleFutureRequired'.tr());
      return;
    }
    state.scheduledAt.value = scheduled;
  }

  static Future<void> performAction(
    WidgetRef ref,
    ComposeState state,
    BuildContext context, {
    SnPost? originalPost,
    SnPost? repliedPost,
    SnPost? forwardedPost,
  }) async {
    await ComposeLogic.performSubmit(
      ref,
      state,
      context,
      originalPost: originalPost,
      repliedPost: repliedPost,
      forwardedPost: forwardedPost,
      onSuccess: () async {
        // Delete draft after successful submission
        final storage = ref.read(composeStorageProvider.notifier);
        final toDelete = <String>{
          state.draftId,
          if (state.cloudDraftId.value != null) state.cloudDraftId.value!,
        };
        for (final id in toDelete) {
          await storage.deleteLocalDraft(id);
        }

        if (context.mounted) {
          Navigator.of(context).maybePop(true);
        }
      },
    );
  }

  /// Reads clipboard images and files into the attachment list. Called from
  /// the editor's Cmd/Ctrl+V hook before its markdown text path runs — the
  /// text path can only ever see clipboard text, so any image or file on the
  /// pasteboard must be intercepted here.
  ///
  /// Returns true when something was found and attached (paste consumed),
  /// false to let the editor paste clipboard text as markdown.
  static Future<bool> handlePaste(WidgetRef ref, ComposeState state) async {
    var attached = false;

    final image = await Pasteboard.image;
    if (image != null) {
      state.attachments.value = [
        ...state.attachments.value,
        UniversalFile(
          displayName: 'image.jpeg',
          data: XFile.fromData(
            image,
            mimeType: "image/jpeg",
            name: 'image.jpeg',
          ),
          type: UniversalFileType.image,
        ),
      ];
      attached = true;
    }

    // Desktop file pastes (Finder/Explorer copies) arrive as file URLs, not
    // as image bytes. iOS returns local paths; Android returns content://
    // URIs that need a resolver, so those are skipped here.
    final files = await Pasteboard.files();
    for (final path in files) {
      if (!path.startsWith('content://') && File(path).existsSync()) {
        final xfile = XFile(path);
        final mimeType = FileUploader.getMimeType(
          UniversalFile(data: xfile, type: UniversalFileType.file),
        );
        final fileType = switch (mimeType.split('/').firstOrNull) {
          'image' => UniversalFileType.image,
          'video' => UniversalFileType.video,
          'audio' => UniversalFileType.audio,
          _ => UniversalFileType.file,
        };
        state.attachments.value = [
          ...state.attachments.value,
          UniversalFile(data: xfile, type: fileType),
        ];
        attached = true;
      }
    }

    if (attached) autoUploadAttachments(ref, state);
    return attached;
  }

  static KeyEventResult handleKeyPress(
    KeyEvent event,
    ComposeState state,
    WidgetRef ref,
    BuildContext context, {
    SnPost? originalPost,
    SnPost? repliedPost,
    SnPost? forwardedPost,
  }) {
    if (event is! KeyDownEvent) return KeyEventResult.ignored;

    // Paste is handled by the editor's own Cmd/Ctrl+V command
    // ([SolarEditorConfig.onPaste] → [ComposeLogic.handlePaste]); the
    // KeyboardListener wrapping the compose form never holds focus while the
    // editor does, so intercepting here would only double-handle it.
    final isSave = event.logicalKey == LogicalKeyboardKey.keyS;
    final isModifierPressed =
        HardwareKeyboard.instance.isMetaPressed ||
        HardwareKeyboard.instance.isControlPressed;
    final isSubmit = event.logicalKey == LogicalKeyboardKey.enter;

    if (isSave && isModifierPressed) {
      saveDraftManually(ref, state, context);
      return KeyEventResult.handled;
    } else if (isSubmit && isModifierPressed && !state.submitting.value) {
      performAction(
        ref,
        state,
        context,
        originalPost: originalPost,
        repliedPost: repliedPost,
        forwardedPost: forwardedPost,
      );
      return KeyEventResult.handled;
    }
    return KeyEventResult.ignored;
  }

  static void dispose(ComposeState state) {
    state.disposed = true;
    state.stopAutoSave();
    state.titleController.dispose();
    state.descriptionController.dispose();
    state.contentController.dispose();
    state._solarEditor?.dispose();
    state.editorLoaded.dispose();
    state.attachments.dispose();
    state.visibility.dispose();
    state.submitting.dispose();
    state.attachmentProgress.dispose();
    state.currentPublisher.dispose();
    state.tags.dispose();
    state.categories.dispose();
    state.realm.dispose();
    state.embedView.dispose();
    state.embeds.dispose();
    state.thumbnailId.dispose();
    state.collectionIds.dispose();
    state.cloudDraftId.dispose();
    state.scheduledAt.dispose();
  }
}

/// Renders a `solian://files/<id>` block inside the compose editor at its
/// actual aspect ratio so height resizes proportionally with width.
class _EditorCloudAttachment extends StatefulWidget {
  final String fileId;
  final ValueNotifier<List<UniversalFile>> attachments;

  const _EditorCloudAttachment({
    required this.fileId,
    required this.attachments,
  });

  @override
  State<_EditorCloudAttachment> createState() => _EditorCloudAttachmentState();
}

class _EditorCloudAttachmentState extends State<_EditorCloudAttachment> {
  double? _resolvedRatio;

  @override
  void didUpdateWidget(covariant _EditorCloudAttachment oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.fileId != widget.fileId) {
      _resolvedRatio = null;
    }
  }

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<List<UniversalFile>>(
      valueListenable: widget.attachments,
      builder: (context, items, _) {
        IDisplayableCloudFile? matchedFile;
        for (final item in items) {
          if (item.isOnCloud && item.data is IDisplayableCloudFile) {
            final cloud = item.data as IDisplayableCloudFile;
            if (cloud.id == widget.fileId) {
              matchedFile = cloud;
              break;
            }
          }
        }

        final metaRatio = matchedFile?.ratio;
        final knownRatio = (metaRatio != null && metaRatio > 0)
            ? metaRatio
            : null;
        final effectiveRatio = (knownRatio ?? _resolvedRatio ?? (16 / 9)).clamp(
          0.2,
          5.0,
        );

        return ClipRRect(
          borderRadius: BorderRadius.circular(8),
          child: CloudImageWidget(
            file: matchedFile,
            fileId: widget.fileId,
            aspectRatio: effectiveRatio,
            fit: BoxFit.cover,
            onAspectRatioResolved: knownRatio != null
                ? null
                : (ratio) {
                    if (!mounted || ratio <= 0) return;
                    if (_resolvedRatio == null ||
                        (_resolvedRatio! - ratio).abs() > 0.01) {
                      setState(() => _resolvedRatio = ratio);
                    }
                  },
          ),
        );
      },
    );
  }
}
