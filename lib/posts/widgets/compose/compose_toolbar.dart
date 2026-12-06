import 'dart:math' as math;

import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/posts/compose_storage_db.dart';
import 'package:island/drive/widgets/upload_menu.dart';
import 'package:island/posts/widgets/compose/compose_embed_sheet.dart';

import 'package:island/posts/widgets/compose/compose_shared.dart';
import 'package:island/posts/widgets/compose/draft_manager.dart';
import 'package:island/stickers/widgets/stickers/sticker_picker.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:island/core/theme.dart';

const _kStickerExpandHeight = 280.0;

class ComposeToolbar extends HookConsumerWidget {
  final ComposeState state;
  final SnPost? originalPost;
  final bool useSafeArea;
  final bool isDock;
  final Widget? trailing;
  final VoidCallback? onAttachmentAdded;

  /// Upper bound for the expanded sticker picker's height. The host passes the
  /// space the composer actually has so a short dock never lets the panel eat
  /// the writing area (or overflow it).
  final double? maxExpandedHeight;

  /// When [onToggleStickers] is provided the host owns the expanded picker —
  /// it renders the panel in its own scroll view and only reads/flips this
  /// state here. Without it the toolbar keeps the panel inline (article and
  /// other hosts).
  final bool? stickersExpanded;
  final VoidCallback? onToggleStickers;
  final double maxContentWidth;

  const ComposeToolbar({
    super.key,
    required this.state,
    this.originalPost,
    this.useSafeArea = true,
    this.isDock = false,
    this.trailing,
    this.onAttachmentAdded,
    this.maxExpandedHeight,
    this.stickersExpanded,
    this.onToggleStickers,
    this.maxContentWidth = 680,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    void insertPlaceholder(String placeholder) {
      state.insertContent(placeholder);
    }

    void pickPhotoMedia() async {
      final oldCount = state.attachments.value.length;
      await ComposeLogic.pickPhotoMedia(ref, state);
      if (state.attachments.value.length > oldCount) {
        onAttachmentAdded?.call();
      }
    }

    void pickVideoMedia() async {
      final oldCount = state.attachments.value.length;
      await ComposeLogic.pickVideoMedia(ref, state);
      if (state.attachments.value.length > oldCount) {
        onAttachmentAdded?.call();
      }
    }

    void pickGeneralFile() async {
      final oldCount = state.attachments.value.length;
      await ComposeLogic.pickGeneralFile(ref, state);
      if (state.attachments.value.length > oldCount) {
        onAttachmentAdded?.call();
      }
    }

    void addAudio() async {
      final oldCount = state.attachments.value.length;
      await ComposeLogic.recordAudioMedia(ref, state, context);
      if (state.attachments.value.length > oldCount) {
        onAttachmentAdded?.call();
      }
    }

    void linkAttachment() async {
      final oldCount = state.attachments.value.length;
      await ComposeLogic.linkAttachment(ref, state, context);
      if (state.attachments.value.length > oldCount) {
        onAttachmentAdded?.call();
      }
    }

    void saveDraft() {
      ComposeLogic.saveDraftManually(ref, state, context);
    }

    void pickSurvey() {
      ComposeLogic.pickSurvey(ref, state, context);
    }

    void pickFund() {
      ComposeLogic.pickFund(ref, state, context);
    }

    void showEmbedSheet() {
      showModalBottomSheet(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (context) => ComposeEmbedSheet(state: state),
      );
    }

    void pickLocation() {
      ComposeLogic.pickLocation(ref, state, context);
    }

    void pickCalendarEvent() {
      ComposeLogic.pickCalendarEvent(ref, state, context);
    }

    void pickWorkStatus() {
      ComposeLogic.pickWorkStatus(ref, state, context);
    }

    void showDraftManager() {
      showModalBottomSheet(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (context) => DraftManagerSheet(
          onDraftSelected: (draftId) {
            final draft = ref.read(composeStorageProvider)[draftId];
            if (draft != null) {
              ComposeLogic.applyDraftToState(state, draft);
            }
          },
        ),
      );
    }

    final uploadMenuItems = [
      UploadMenuItemData(Symbols.add_a_photo, 'addPhoto', pickPhotoMedia),
      UploadMenuItemData(Symbols.videocam, 'addVideo', pickVideoMedia),
      UploadMenuItemData(Symbols.mic, 'addAudio', addAudio),
      UploadMenuItemData(Symbols.file_upload, 'uploadFile', pickGeneralFile),
      UploadMenuItemData(Symbols.attach_file, 'linkAttachment', linkAttachment),
    ];

    final internalStickersExpanded = useState(false);
    final isStickerExpanded =
        stickersExpanded ?? internalStickersExpanded.value;
    final hostOwnsStickerPanel = onToggleStickers != null;
    final colorScheme = Theme.of(context).colorScheme;

    void toggleStickers() {
      if (onToggleStickers != null) {
        onToggleStickers!();
      } else {
        internalStickersExpanded.value = !internalStickersExpanded.value;
      }
    }

    // Never taller than the panel's natural size, never taller than the host
    // allows, and never so short the picker becomes unusable.
    final stickerHeight = math.min(
      _kStickerExpandHeight,
      (maxExpandedHeight ?? _kStickerExpandHeight).clamp(80.0, double.infinity),
    );

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        AnimatedSwitcher(
          duration: const Duration(milliseconds: 200),
          switchInCurve: Curves.easeOutCubic,
          switchOutCurve: Curves.easeInCubic,
          transitionBuilder: (Widget child, Animation<double> animation) {
            return SlideTransition(
              position: Tween<Offset>(
                begin: const Offset(0, -0.25),
                end: Offset.zero,
              ).animate(animation),
              child: FadeTransition(
                opacity: animation,
                child: SizeTransition(
                  sizeFactor: animation,
                  axisAlignment: -1.0,
                  child: child,
                ),
              ),
            );
          },
          child: !hostOwnsStickerPanel && isStickerExpanded
              ? Container(
                  key: const ValueKey('sticker-picker'),
                  height: stickerHeight,
                  // Edge to edge: the picker's surface has to fill the whole
                  // band, otherwise the composer's base tone shows through the
                  // margins and rounded corners as an incomplete fill.
                  decoration: BoxDecoration(
                    color: Theme.of(context).colorScheme.surfaceContainer,
                  ),
                  child: StickerPickerEmbedded(
                    height: stickerHeight,
                    onPick: (pack, sticker) {
                      insertPlaceholder(':${pack.prefix}+${sticker.slug}:');
                    },
                    onLongPress: (pack, sticker) {
                      insertPlaceholder(':${pack.prefix}+${sticker.slug}:');
                    },
                  ),
                )
              : const SizedBox.shrink(key: ValueKey('sticker-collapsed')),
        ),
        Material(
          elevation: 0,
          color: Theme.of(context).colorScheme.surfaceContainer,
          child: Center(
            child: ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: isDock ? double.infinity : maxContentWidth,
              ),
              child:
                  Row(
                    children: [
                      // Primary media upload menu
                      UploadMenu(items: uploadMenuItems),

                      // Stickers toggle
                      IconButton(
                        onPressed: toggleStickers,
                        icon: const Icon(Symbols.sticky_note_2),
                        color: isStickerExpanded
                            ? colorScheme.primary
                            : colorScheme.onSurfaceVariant,
                        style: isStickerExpanded
                            ? ButtonStyle(
                                backgroundColor: WidgetStatePropertyAll(
                                  colorScheme.primary.withValues(alpha: 0.14),
                                ),
                              )
                            : null,
                        tooltip: 'stickers'.tr(),
                      ),

                      // Grouped rich embeds / insert menu
                      ListenableBuilder(
                        listenable: Listenable.merge([
                          state.embeds,
                          state.embedView,
                        ]),
                        builder: (context, _) {
                          final embeds = state.embeds.value;
                          final hasSurvey = embeds.any(
                            (e) => e['type'] == 'survey',
                          );
                          final hasLocation = embeds.any(
                            (e) => e['type'] == 'location',
                          );
                          final hasFund = embeds.any(
                            (e) => e['type'] == 'fund',
                          );
                          final hasCalendar = embeds.any(
                            (e) => e['type'] == 'calendar_event',
                          );
                          final hasWorkStatus = embeds.any(
                            (e) => e['type'] == 'work_status',
                          );
                          final hasEmbedView = state.embedView.value != null;
                          final activeCount =
                              (hasSurvey ? 1 : 0) +
                              (hasLocation ? 1 : 0) +
                              (hasFund ? 1 : 0) +
                              (hasCalendar ? 1 : 0) +
                              (hasWorkStatus ? 1 : 0) +
                              (hasEmbedView ? 1 : 0);

                          PopupMenuItem<String> buildInsertItem({
                            required String value,
                            required IconData icon,
                            required String label,
                            bool active = false,
                          }) {
                            return PopupMenuItem<String>(
                              value: value,
                              child: Row(
                                children: [
                                  Icon(
                                    icon,
                                    size: 20,
                                    color: active
                                        ? colorScheme.primary
                                        : colorScheme.onSurfaceVariant,
                                  ),
                                  const SizedBox(width: 12),
                                  Expanded(
                                    child: Text(
                                      label,
                                      style: TextStyle(
                                        fontWeight: active
                                            ? FontWeight.w600
                                            : null,
                                        color: active
                                            ? colorScheme.primary
                                            : null,
                                      ),
                                    ),
                                  ),
                                  if (active)
                                    Icon(
                                      Symbols.check,
                                      size: 16,
                                      color: colorScheme.primary,
                                    ),
                                ],
                              ),
                            );
                          }

                          return PopupMenuButton<String>(
                            tooltip: 'insert'.tr(),
                            onSelected: (value) async {
                              switch (value) {
                                case 'survey':
                                  pickSurvey();
                                case 'location':
                                  pickLocation();
                                case 'fund':
                                  pickFund();
                                case 'calendar':
                                  pickCalendarEvent();
                                case 'work_status':
                                  pickWorkStatus();
                                case 'embed':
                                  showEmbedSheet();
                                case 'markdown':
                                  final added =
                                      await ComposeLogic.importMarkdownFile(
                                        ref,
                                        state,
                                      );
                                  if (added > 0) {
                                    onAttachmentAdded?.call();
                                  }
                              }
                            },
                            itemBuilder: (context) => [
                              buildInsertItem(
                                value: 'survey',
                                icon: Symbols.how_to_vote,
                                label: 'survey'.tr(),
                                active: hasSurvey,
                              ),
                              buildInsertItem(
                                value: 'location',
                                icon: Symbols.location_on,
                                label: 'location'.tr(),
                                active: hasLocation,
                              ),
                              buildInsertItem(
                                value: 'fund',
                                icon: Symbols.account_balance_wallet,
                                label: 'fund'.tr(),
                                active: hasFund,
                              ),
                              buildInsertItem(
                                value: 'calendar',
                                icon: Symbols.calendar_month,
                                label: 'calendarEvent'.tr(),
                                active: hasCalendar,
                              ),
                              buildInsertItem(
                                value: 'work_status',
                                icon: Symbols.checklist,
                                label: 'pulsarWorkStatuses'.tr(),
                                active: hasWorkStatus,
                              ),
                              buildInsertItem(
                                value: 'embed',
                                icon: Symbols.iframe,
                                label: 'embedView'.tr(),
                                active: hasEmbedView,
                              ),
                              if (state.postType == 1)
                                buildInsertItem(
                                  value: 'markdown',
                                  icon: Symbols.markdown,
                                  label: 'importMarkdown'.tr(),
                                ),
                            ],
                            child: Padding(
                              padding: const EdgeInsets.all(8),
                              child: Badge(
                                isLabelVisible: activeCount > 0,
                                label: Text('$activeCount'),
                                child: Icon(
                                  Symbols.add_circle,
                                  color: activeCount > 0
                                      ? colorScheme.primary
                                      : colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ),
                          );
                        },
                      ),

                      // Grouped drafts menu (Save / Open drafts)
                      if (originalPost == null)
                        PopupMenuButton<String>(
                          tooltip: 'drafts'.tr(),
                          onSelected: (value) {
                            if (value == 'save') {
                              saveDraft();
                            } else if (value == 'open') {
                              showDraftManager();
                            }
                          },
                          itemBuilder: (context) => [
                            PopupMenuItem<String>(
                              value: 'save',
                              enabled: !state.isEmpty,
                              child: Row(
                                children: [
                                  Icon(
                                    Symbols.save,
                                    size: 20,
                                    color: state.isEmpty
                                        ? Theme.of(context).disabledColor
                                        : colorScheme.onSurfaceVariant,
                                  ),
                                  const SizedBox(width: 12),
                                  Text('saveDraft'.tr()),
                                ],
                              ),
                            ),
                            PopupMenuItem<String>(
                              value: 'open',
                              child: Row(
                                children: [
                                  Icon(
                                    Symbols.draft,
                                    size: 20,
                                    color: colorScheme.onSurfaceVariant,
                                  ),
                                  const SizedBox(width: 12),
                                  Text('drafts'.tr()),
                                ],
                              ),
                            ),
                          ],
                          child: Padding(
                            padding: const EdgeInsets.all(8),
                            child: Icon(
                              Symbols.draft,
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                        ),

                      const Spacer(),

                      ?trailing,
                    ],
                  ).padding(
                    bottom:
                        (useSafeArea
                            ? MediaQuery.of(context).padding.bottom
                            : 0) +
                        SolSpace.md,
                    horizontal: isDock ? SolSpace.lg : SolSpace.xl,
                    top: SolSpace.md,
                  ),
            ),
          ),
        ),
      ],
    );
  }
}
