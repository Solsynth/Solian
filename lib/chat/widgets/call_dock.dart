import 'dart:async';
import 'dart:io' show Platform;

import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/pods/call_participants.dart';
import 'package:island/chat/widgets/call_button.dart'
    show activeCallParticipantCountProvider;
import 'package:island/chat/widgets/call_chrome.dart';
import 'package:island/chat/widgets/call_overlay.dart';
import 'package:island/chat/widgets/call_overlay_window.dart';
import 'package:island/chat/widgets/call_participant_tile.dart';
import 'package:island/chat/widgets/call_window.dart'
    show callWindowOpenNotifier;
import 'package:island/core/desktop_multiview.dart';
import 'package:island/drive/widgets/cloud_files.dart'
    show ProfilePictureWidget;
import 'package:island/shared/widgets/alert.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

/// Whether the dock should render its compact, status-bar style variant.
///
/// On desktop the pointer is precise and vertical space is precious, so the
/// dock trades the phone-sized touch targets for a slim bar.
bool get _isDesktopPlatform =>
    !kIsWeb && (Platform.isMacOS || Platform.isWindows || Platform.isLinux);

/// Everything the dock's bars render, resolved once per build so the mobile
/// and desktop variants stay purely presentational.
class _CallDockModel {
  final bool isReconnecting;
  final bool isMicrophoneEnabled;
  final bool isCameraEnabled;
  final bool isScreenSharing;
  final DateTime? joinedAt;
  final int reconnectAttempt;
  final String roomTitle;
  final List<CallParticipantLive> participants;
  final CallParticipantLive? featured;
  final String? speakingName;
  final List<CallParticipantLive> strip;
  final int stripOverflow;
  final VoidCallback openCall;
  final VoidCallback toggleMicrophone;
  final Future<void> Function() confirmLeave;

  const _CallDockModel({
    required this.isReconnecting,
    required this.isMicrophoneEnabled,
    required this.isCameraEnabled,
    required this.isScreenSharing,
    required this.joinedAt,
    required this.reconnectAttempt,
    required this.roomTitle,
    required this.participants,
    required this.featured,
    required this.speakingName,
    required this.strip,
    required this.stripOverflow,
    required this.openCall,
    required this.toggleMicrophone,
    required this.confirmLeave,
  });
}

_CallDockModel _resolveCallDockModel(
  WidgetRef ref, {
  required bool isReconnecting,
  required bool isMicrophoneEnabled,
  required bool isCameraEnabled,
  required bool isScreenSharing,
  required DateTime? joinedAt,
  required int reconnectAttempt,
}) {
  final callNotifier = ref.read(callProvider.notifier);
  final participants = callNotifier.participants;
  final room = callNotifier.chatRoom;
  final userInfo = ref.watch(userInfoProvider).value;

  final roomTitle =
      room?.name ??
      (room?.members ?? const [])
          .where((m) => m.accountId != userInfo?.id)
          .map((m) => m.nick ?? m.account.nick)
          .firstOrNull ??
      'call'.tr();

  final speakingParticipant = participants
      .where((p) => p.isSpeaking)
      .fold<CallParticipantLive?>(null, (prev, curr) {
        if (prev == null) return curr;
        return curr.remoteParticipant.audioLevel >
                prev.remoteParticipant.audioLevel
            ? curr
            : prev;
      });

  final featuredParticipant =
      speakingParticipant ??
      participants
          .where((p) => p.remoteParticipant.lastSpokeAt != null)
          .fold<CallParticipantLive?>(null, (prev, curr) {
            if (prev == null) return curr;
            return curr.remoteParticipant.lastSpokeAt!.compareTo(
                      prev.remoteParticipant.lastSpokeAt!,
                    ) >
                    0
                ? curr
                : prev;
          }) ??
      participants.firstOrNull;

  final speakingAccount = speakingParticipant == null
      ? null
      : ref
            .watch(
              callParticipantAccountProvider(
                speakingParticipant.participant.identity,
              ),
            )
            .value;
  final speakingName = speakingParticipant == null
      ? null
      : (speakingAccount?.nick ??
            (speakingParticipant.participant.name.isNotEmpty
                ? speakingParticipant.participant.name
                : speakingParticipant.participant.identity));

  // Everyone except the featured speaker, most-recent speakers first, so
  // the trailing strip previews who else is active without repeating the
  // leading avatar.
  final otherParticipants =
      participants.where((p) => p != featuredParticipant).toList()
        ..sort((a, b) {
          final aTime = a.remoteParticipant.lastSpokeAt;
          final bTime = b.remoteParticipant.lastSpokeAt;
          if (aTime == null && bTime == null) return 0;
          if (aTime == null) return 1;
          if (bTime == null) return -1;
          return bTime.compareTo(aTime);
        });
  const maxStripAvatars = 3;
  final stripParticipants = otherParticipants.take(maxStripAvatars).toList();
  final stripOverflowCount =
      otherParticipants.length - stripParticipants.length;

  return _CallDockModel(
    isReconnecting: isReconnecting,
    isMicrophoneEnabled: isMicrophoneEnabled,
    isCameraEnabled: isCameraEnabled,
    isScreenSharing: isScreenSharing,
    joinedAt: joinedAt,
    reconnectAttempt: reconnectAttempt,
    roomTitle: roomTitle,
    participants: participants,
    featured: featuredParticipant,
    speakingName: speakingName,
    strip: stripParticipants,
    stripOverflow: stripOverflowCount,
    openCall: () {
      final target = callNotifier.chatRoom;
      if (target == null) return;
      unawaited(pushCallScreenOnce(ref, target));
    },
    toggleMicrophone: () => callNotifier.toggleMicrophone(),
    confirmLeave: () async {
      final confirmed = await showConfirmAlert(
        'Are you sure you want to leave this call?',
        'callLeave'.tr(),
        icon: Symbols.logout,
        isDanger: true,
      );
      if (!confirmed) return;
      final roomId = callNotifier.roomId;
      unawaited(callNotifier.leave());
      if (roomId != null && roomId.isNotEmpty) {
        ref.invalidate(activeCallParticipantCountProvider(roomId));
      }
    },
  );
}

/// Docked in-call status bar shown at the bottom of [WindowScaffold] while an
/// active call is minimized to other pages.
///
/// Shares the same visual family and slide-in/out transition as
/// [MediaPlaybackDock] so active calls sit cleanly in the app shell instead of
/// floating over page content. On desktop it collapses into a slim status-bar
/// variant.
class CallDock extends ConsumerStatefulWidget {
  const CallDock({super.key});

  @override
  ConsumerState<CallDock> createState() => _CallDockState();
}

class _CallDockState extends ConsumerState<CallDock>
    with SingleTickerProviderStateMixin {
  static const double _dockHeight = 68;
  static const double _verticalInset = 20; // top 8 + bottom 12 padding
  static const double _compactDockHeight = 40;
  static const double _compactVerticalInset = 16; // top 6 + bottom 10 padding
  static const Duration _animationDuration = Duration(milliseconds: 300);

  late final AnimationController _slide = AnimationController(
    vsync: this,
    duration: _animationDuration,
  );

  @override
  void initState() {
    super.initState();
    callScreenActiveNotifier.addListener(_onCallSurfaceChanged);
    callWindowOpenNotifier.addListener(_onCallSurfaceChanged);
    CallOverlayWindowController.instance.isOpenNotifier.addListener(
      _onCallSurfaceChanged,
    );
  }

  void _onCallSurfaceChanged() {
    if (mounted) setState(() {});
  }

  @override
  void dispose() {
    callScreenActiveNotifier.removeListener(_onCallSurfaceChanged);
    callWindowOpenNotifier.removeListener(_onCallSurfaceChanged);
    CallOverlayWindowController.instance.isOpenNotifier.removeListener(
      _onCallSurfaceChanged,
    );
    _slide.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final callSlice = ref.watch(
      callProvider.select(
        (s) => (
          isConnected: s.isConnected,
          isReconnecting: s.isReconnecting,
          isMicrophoneEnabled: s.isMicrophoneEnabled,
          isCameraEnabled: s.isCameraEnabled,
          isScreenSharing: s.isScreenSharing,
          joinedAt: s.joinedAt,
          reconnectAttempt: s.reconnectAttempt,
          participantSyncVersion: s.participantSyncVersion,
        ),
      ),
    );

    final visible =
        !callScreenActiveNotifier.value &&
        !callWindowOpenNotifier.value &&
        !CallOverlayWindowController.instance.isOpenNotifier.value &&
        (callSlice.isConnected || callSlice.isReconnecting);

    if (visible) {
      if (!_slide.isCompleted) _slide.forward();
    } else {
      if (!_slide.isDismissed) _slide.reverse();
    }
    if (!visible && _slide.isDismissed) return const SizedBox.shrink();

    final curved = CurvedAnimation(
      parent: _slide,
      curve: Curves.easeOutCubic,
      reverseCurve: Curves.easeInCubic,
    );

    final compact = _isDesktopPlatform;
    final dockHeight = compact ? _compactDockHeight : _dockHeight;
    final verticalInset = compact ? _compactVerticalInset : _verticalInset;
    final surfaceColor = Theme.of(context).colorScheme.surface;

    final model = _resolveCallDockModel(
      ref,
      isReconnecting: callSlice.isReconnecting,
      isMicrophoneEnabled: callSlice.isMicrophoneEnabled,
      isCameraEnabled: callSlice.isCameraEnabled,
      isScreenSharing: callSlice.isScreenSharing,
      joinedAt: callSlice.joinedAt,
      reconnectAttempt: callSlice.reconnectAttempt,
    );

    return AnimatedBuilder(
      animation: curved,
      builder: (context, child) {
        final shadowColor = Theme.of(context).colorScheme.shadow;
        return DecoratedBox(
          // The dock is a full-width band at the bottom of the shell, so its
          // shadow only reads along its top edge: cast it upward over the page
          // content, and scale it with the slide so a collapsing dock does not
          // leave a floating shadow line behind.
          decoration: BoxDecoration(
            color: surfaceColor,
            boxShadow: [
              BoxShadow(
                color: shadowColor.withValues(alpha: 0.16 * curved.value),
                blurRadius: 20 * curved.value,
                offset: Offset(0, -8 * curved.value),
              ),
            ],
          ),
          child: SizedBox(
            height: curved.value * (dockHeight + verticalInset),
            child: ClipRect(
              child: Stack(
                children: [
                  Positioned(
                    top: 0,
                    left: 0,
                    right: 0,
                    child: FractionalTranslation(
                      translation: Offset(0, 1 - curved.value),
                      child: child,
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      },
      child: Padding(
        padding: compact
            ? const EdgeInsets.fromLTRB(12, 6, 12, 10)
            : const EdgeInsets.fromLTRB(12, 8, 12, 12),
        child: compact
            ? _CompactCallDockBar(model: model)
            : _CallDockBar(model: model),
      ),
    );
  }
}

/// The leading avatar slot: the featured (usually speaking) participant, or a
/// placeholder circle while nobody has joined/is reconnecting.
///
/// Identity changes cross-fade instead of popping.
class _DockFeaturedSlot extends StatelessWidget {
  final _CallDockModel model;
  final double circleSize;
  final double avatarSize;
  final double slotHeight;

  /// Ripple style (mobile). When false the avatar takes a hairline ring that
  /// lights up with the theme's primary while that person speaks.
  final bool useRipple;

  const _DockFeaturedSlot({
    required this.model,
    required this.circleSize,
    required this.avatarSize,
    required this.slotHeight,
    this.useRipple = true,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final featured = model.featured;

    Widget child;
    if (model.isReconnecting && featured == null) {
      child = Container(
        width: circleSize,
        height: circleSize,
        decoration: BoxDecoration(
          color: colorScheme.secondaryContainer,
          shape: BoxShape.circle,
        ),
        alignment: Alignment.center,
        child: SizedBox(
          width: circleSize * 0.46,
          height: circleSize * 0.46,
          child: CircularProgressIndicator(
            strokeWidth: 2.4,
            color: colorScheme.onSecondaryContainer,
          ),
        ),
      );
    } else if (featured != null && useRipple) {
      child = SpeakingRippleAvatar(live: featured, size: avatarSize);
    } else if (featured != null) {
      final isSpeaking = featured.remoteParticipant.isSpeaking;
      child = Container(
        width: avatarSize + 4,
        height: avatarSize + 4,
        padding: const EdgeInsets.all(1.5),
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: colorScheme.surfaceContainerLow,
          border: Border.all(
            color: isSpeaking
                ? colorScheme.primary
                : colorScheme.outlineVariant,
            width: isSpeaking ? 2 : 1,
          ),
        ),
        child: ClipOval(
          child: _DockParticipantAvatar(live: featured, size: avatarSize + 1),
        ),
      );
    } else {
      child = Container(
        width: circleSize,
        height: circleSize,
        decoration: BoxDecoration(
          color: colorScheme.primaryContainer,
          shape: BoxShape.circle,
        ),
        child: Icon(
          Symbols.call,
          size: circleSize * 0.46,
          color: colorScheme.onPrimaryContainer,
        ),
      );
    }

    return SizedBox(
      height: slotHeight,
      child: Center(
        child: AnimatedSwitcher(
          duration: const Duration(milliseconds: 200),
          child: KeyedSubtree(
            key: ValueKey(
              'dock-featured-${featured?.participant.identity ?? (model.isReconnecting ? 'reconnecting' : 'idle')}',
            ),
            child: child,
          ),
        ),
      ),
    );
  }
}

/// The phone-sized dock bar. Sized so its content fills the bar exactly —
/// the taller element (the rippling avatar) defines the inner height, with no
/// dead space under the text rows.
class _CallDockBar extends StatelessWidget {
  final _CallDockModel model;

  const _CallDockBar({required this.model});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final reconnectingLabel = model.reconnectAttempt > 0
        ? '${'reconnecting'.tr()} (${model.reconnectAttempt}/${CallNotifier.maxReconnectAttempts})'
        : 'reconnecting'.tr();

    return Material(
      elevation: 4,
      shadowColor: Colors.black26,
      borderRadius: BorderRadius.circular(18),
      color: colorScheme.surfaceContainerLow,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: model.openCall,
        borderRadius: BorderRadius.circular(18),
        child: SizedBox(
          height: _CallDockState._dockHeight,
          child: Padding(
            // Vertical 6 + the 56px rippling avatar exactly fills the 68px bar.
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
            child: Center(
              child: Row(
                children: [
                  SizedBox(
                    height: 56,
                    child: Center(
                      child: _DockFeaturedSlot(
                        model: model,
                        circleSize: 48,
                        avatarSize: 48,
                        slotHeight: 56,
                      ),
                    ),
                  ),
                  const Gap(12),
                  Expanded(
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Container(
                              width: 8,
                              height: 8,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                color: model.isReconnecting
                                    ? Colors.amber
                                    : Colors.green,
                              ),
                            ),
                            const Gap(6),
                            Expanded(
                              child: Text(
                                model.roomTitle,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.titleSmall?.copyWith(
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                            const Gap(8),
                            if (model.isReconnecting)
                              Text(
                                reconnectingLabel,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.tertiary,
                                  fontWeight: FontWeight.w600,
                                ),
                              )
                            else
                              CallDurationText(
                                joinedAt: model.joinedAt,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.onSurfaceVariant,
                                  fontFeatures: const [
                                    FontFeature.tabularFigures(),
                                  ],
                                ),
                              ),
                          ],
                        ),
                        const Gap(3),
                        Row(
                          children: [
                            if (model.speakingName != null) ...[
                              Icon(
                                Symbols.graphic_eq,
                                size: 14,
                                color: colorScheme.primary,
                              ),
                              const Gap(4),
                              Flexible(
                                child: Text(
                                  model.speakingName!,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: theme.textTheme.bodySmall?.copyWith(
                                    color: colorScheme.primary,
                                    fontWeight: FontWeight.w500,
                                  ),
                                ),
                              ),
                              const Gap(8),
                            ],
                            Icon(
                              Symbols.group,
                              size: 14,
                              color: colorScheme.onSurfaceVariant,
                            ),
                            const Gap(3),
                            Text(
                              '${model.participants.length}',
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            if (model.isCameraEnabled) ...[
                              const Gap(8),
                              Icon(
                                Symbols.videocam,
                                size: 14,
                                color: colorScheme.onSurfaceVariant,
                              ),
                            ],
                            if (model.isScreenSharing) ...[
                              const Gap(6),
                              Icon(
                                Symbols.screen_share,
                                size: 14,
                                color: colorScheme.primary,
                              ),
                            ],
                          ],
                        ),
                      ],
                    ),
                  ),
                  if (model.strip.isNotEmpty) ...[
                    const Gap(10),
                    AnimatedSize(
                      duration: const Duration(milliseconds: 200),
                      curve: Curves.easeOutCubic,
                      child: _DockParticipantStrip(
                        participants: model.strip,
                        overflowCount: model.stripOverflow,
                      ),
                    ),
                  ],
                  const Gap(12),
                  IconButton.filledTonal(
                    onPressed: model.toggleMicrophone,
                    tooltip: model.isMicrophoneEnabled ? 'Mute' : 'Unmute',
                    style: IconButton.styleFrom(
                      fixedSize: const Size.square(44),
                      backgroundColor: model.isMicrophoneEnabled
                          ? colorScheme.surfaceContainerHighest
                          : colorScheme.errorContainer,
                      foregroundColor: model.isMicrophoneEnabled
                          ? colorScheme.onSurface
                          : colorScheme.onErrorContainer,
                    ),
                    icon: Icon(
                      model.isMicrophoneEnabled ? Symbols.mic : Symbols.mic_off,
                      size: 20,
                    ),
                  ),
                  const Gap(6),
                  IconButton.filled(
                    onPressed: model.confirmLeave,
                    tooltip: 'callLeave'.tr(),
                    style: IconButton.styleFrom(
                      fixedSize: const Size.square(44),
                      backgroundColor: colorScheme.error,
                      foregroundColor: colorScheme.onError,
                    ),
                    icon: const Icon(Symbols.call_end, size: 20),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// The desktop variant: a slim, single-line status bar. The pointer is
/// precise, so controls shrink and the whole thing stays out of the way.
class _CompactCallDockBar extends StatelessWidget {
  final _CallDockModel model;

  const _CompactCallDockBar({required this.model});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final reconnectingLabel = model.reconnectAttempt > 0
        ? '${'reconnecting'.tr()} (${model.reconnectAttempt}/${CallNotifier.maxReconnectAttempts})'
        : 'reconnecting'.tr();

    Widget micButton = IconButton.filledTonal(
      onPressed: model.toggleMicrophone,
      tooltip: model.isMicrophoneEnabled ? 'Mute' : 'Unmute',
      style: IconButton.styleFrom(
        fixedSize: const Size.square(28),
        padding: EdgeInsets.zero,
        minimumSize: Size.zero,
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        backgroundColor: model.isMicrophoneEnabled
            ? colorScheme.surfaceContainerHighest
            : colorScheme.errorContainer,
        foregroundColor: model.isMicrophoneEnabled
            ? colorScheme.onSurface
            : colorScheme.onErrorContainer,
      ),
      icon: Icon(
        model.isMicrophoneEnabled ? Symbols.mic : Symbols.mic_off,
        size: 14,
      ),
    );

    Widget leaveButton = IconButton.filled(
      onPressed: model.confirmLeave,
      tooltip: 'callLeave'.tr(),
      style: IconButton.styleFrom(
        fixedSize: const Size.square(28),
        padding: EdgeInsets.zero,
        minimumSize: Size.zero,
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        backgroundColor: colorScheme.error,
        foregroundColor: colorScheme.onError,
      ),
      icon: const Icon(Symbols.call_end, size: 14),
    );

    return Material(
      elevation: 4,
      shadowColor: Colors.black26,
      borderRadius: BorderRadius.circular(12),
      color: colorScheme.surfaceContainerLow,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: model.openCall,
        borderRadius: BorderRadius.circular(12),
        child: SizedBox(
          height: _CallDockState._compactDockHeight,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
            child: Center(
              child: Row(
                children: [
                  _DockFeaturedSlot(
                    model: model,
                    circleSize: 26,
                    avatarSize: 22,
                    slotHeight: 30,
                    useRipple: false,
                  ),
                  const Gap(8),
                  Expanded(
                    child: Row(
                      children: [
                        Flexible(
                          child: Text(
                            model.roomTitle,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.bodySmall?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                        if (model.speakingName != null) ...[
                          const Gap(6),
                          Icon(
                            Symbols.graphic_eq,
                            size: 12,
                            color: colorScheme.primary,
                          ),
                          const Gap(3),
                          Flexible(
                            child: Text(
                              model.speakingName!,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.primary,
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                  const Gap(8),
                  if (model.isReconnecting)
                    Text(
                      reconnectingLabel,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: colorScheme.tertiary,
                        fontWeight: FontWeight.w600,
                      ),
                    )
                  else
                    CallDurationText(
                      joinedAt: model.joinedAt,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  const Gap(8),
                  Icon(
                    Symbols.group,
                    size: 12,
                    color: colorScheme.onSurfaceVariant,
                  ),
                  const Gap(2),
                  Text(
                    '${model.participants.length}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  if (model.isCameraEnabled) ...[
                    const Gap(6),
                    Icon(
                      Symbols.videocam,
                      size: 13,
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ],
                  if (model.isScreenSharing) ...[
                    const Gap(5),
                    Icon(
                      Symbols.screen_share,
                      size: 13,
                      color: colorScheme.primary,
                    ),
                  ],
                  if (multiViewDesktopEnabled) ...[
                    const Gap(6),
                    ValueListenableBuilder<bool>(
                      valueListenable:
                          CallOverlayWindowController.instance.isOpenNotifier,
                      builder: (context, isOpen, _) => IconButton.filledTonal(
                        onPressed: () => unawaited(
                          CallOverlayWindowController.instance.toggle(),
                        ),
                        tooltip: isOpen
                            ? 'callOverlayHide'.tr()
                            : 'callOverlayShow'.tr(),
                        style: IconButton.styleFrom(
                          fixedSize: const Size.square(28),
                          padding: EdgeInsets.zero,
                          minimumSize: Size.zero,
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          backgroundColor: isOpen
                              ? colorScheme.primaryContainer
                              : colorScheme.surfaceContainerHighest,
                          foregroundColor: isOpen
                              ? colorScheme.onPrimaryContainer
                              : colorScheme.onSurface,
                        ),
                        icon: const Icon(
                          Symbols.picture_in_picture_alt,
                          size: 14,
                        ),
                      ),
                    ),
                    const Gap(4),
                  ] else
                    const Gap(10),
                  micButton,
                  const Gap(4),
                  leaveButton,
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// Compact preview of who else is in the call, drawn as an overlapping avatar
/// cluster with a `+N` chip when more people are present than fit. The most
/// recently active participant sits leftmost and topmost.
class _DockParticipantStrip extends StatelessWidget {
  final List<CallParticipantLive> participants;
  final int overflowCount;

  const _DockParticipantStrip({
    required this.participants,
    required this.overflowCount,
  });

  static const double _avatarSize = 34;
  static const double _overlap = 12;

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final itemCount = participants.length + (overflowCount > 0 ? 1 : 0);
    final width = itemCount <= 1
        ? _avatarSize + 3
        : _avatarSize + 3 + (itemCount - 1) * (_avatarSize - _overlap);

    Widget ring(Widget child) => Container(
      width: _avatarSize,
      height: _avatarSize,
      padding: const EdgeInsets.all(1.5),
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        // The ring takes the bar's own surface so overlapping avatars read as
        // cut out of the dock, with a hairline to separate them from it.
        color: colorScheme.surfaceContainerLow,
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: ClipOval(child: child),
    );

    return SizedBox(
      width: width,
      height: _avatarSize + 3,
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          // Later children paint on top, so iterate from the last item to the
          // first to leave the leading avatar unoccluded.
          for (var i = itemCount - 1; i >= 0; i--)
            Positioned(
              left: i * (_avatarSize - _overlap),
              top: 0,
              child: i < participants.length
                  ? ring(
                      _DockParticipantAvatar(
                        live: participants[i],
                        size: _avatarSize,
                      ),
                    )
                  : ring(
                      Container(
                        color: colorScheme.surfaceContainerHighest,
                        alignment: Alignment.center,
                        child: Text(
                          '+$overflowCount',
                          style: Theme.of(context).textTheme.labelSmall
                              ?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                                fontWeight: FontWeight.w600,
                              ),
                        ),
                      ),
                    ),
            ),
        ],
      ),
    );
  }
}

class _DockParticipantAvatar extends ConsumerWidget {
  final CallParticipantLive live;
  final double size;

  const _DockParticipantAvatar({required this.live, required this.size});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final colorScheme = Theme.of(context).colorScheme;
    final account = ref.watch(
      callParticipantAccountProvider(live.participant.identity),
    );
    return account.when(
      data: (value) => ProfilePictureWidget(
        file: value.profile.picture,
        fallbackName: value.nick,
        radius: size / 2,
      ),
      loading: () => CircleAvatar(
        radius: size / 2,
        backgroundColor: colorScheme.surfaceContainerHighest,
        child: SizedBox(
          width: size * 0.5,
          height: size * 0.5,
          child: const CircularProgressIndicator(strokeWidth: 1.8),
        ),
      ),
      error: (_, _) => CircleAvatar(
        radius: size / 2,
        backgroundColor: colorScheme.surfaceContainerHighest,
        child: Icon(Symbols.question_mark, size: size * 0.5),
      ),
    );
  }
}
