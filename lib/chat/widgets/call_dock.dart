import 'dart:async';

import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/pods/call_participants.dart';
import 'package:island/chat/widgets/call_button.dart';
import 'package:island/chat/widgets/call_chrome.dart';
import 'package:island/chat/widgets/call_overlay.dart';
import 'package:island/chat/widgets/call_participant_tile.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

/// Docked in-call status bar shown at the bottom of [WindowScaffold] while an
/// active call is minimized to other pages.
///
/// Shares the same visual family and slide-in/out transition as
/// [MediaPlaybackDock] so active calls sit cleanly in the app shell instead of
/// floating over page content.
class CallDock extends ConsumerStatefulWidget {
  const CallDock({super.key});

  @override
  ConsumerState<CallDock> createState() => _CallDockState();
}

class _CallDockState extends ConsumerState<CallDock>
    with SingleTickerProviderStateMixin {
  static const double _dockHeight = 68;
  static const double _verticalInset = 20; // top 8 + bottom 12 padding
  static const Duration _animationDuration = Duration(milliseconds: 300);

  late final AnimationController _slide = AnimationController(
    vsync: this,
    duration: _animationDuration,
  );

  @override
  void initState() {
    super.initState();
    callScreenActiveNotifier.addListener(_onCallScreenActiveChanged);
  }

  void _onCallScreenActiveChanged() {
    if (mounted) setState(() {});
  }

  @override
  void dispose() {
    callScreenActiveNotifier.removeListener(_onCallScreenActiveChanged);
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

    final surfaceColor = Theme.of(context).colorScheme.surface;
    return AnimatedBuilder(
      animation: curved,
      builder: (context, child) => ColoredBox(
        color: surfaceColor,
        child: SizedBox(
          height: curved.value * (_dockHeight + _verticalInset),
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
      ),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
        child: _CallDockBar(
          isConnected: callSlice.isConnected,
          isReconnecting: callSlice.isReconnecting,
          isMicrophoneEnabled: callSlice.isMicrophoneEnabled,
          isCameraEnabled: callSlice.isCameraEnabled,
          isScreenSharing: callSlice.isScreenSharing,
          joinedAt: callSlice.joinedAt,
          reconnectAttempt: callSlice.reconnectAttempt,
        ),
      ),
    );
  }
}

class _CallDockBar extends ConsumerWidget {
  const _CallDockBar({
    required this.isConnected,
    required this.isReconnecting,
    required this.isMicrophoneEnabled,
    required this.isCameraEnabled,
    required this.isScreenSharing,
    required this.joinedAt,
    required this.reconnectAttempt,
  });

  final bool isConnected;
  final bool isReconnecting;
  final bool isMicrophoneEnabled;
  final bool isCameraEnabled;
  final bool isScreenSharing;
  final DateTime? joinedAt;
  final int reconnectAttempt;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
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

    Future<void> openCall() async {
      final target = callNotifier.chatRoom;
      if (target == null) return;
      await pushCallScreenOnce(ref, target);
    }

    Future<void> confirmLeave() async {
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
    }

    return Material(
      elevation: 4,
      shadowColor: Colors.black26,
      borderRadius: BorderRadius.circular(16),
      color: colorScheme.surfaceContainerLow,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: openCall,
        borderRadius: BorderRadius.circular(16),
        child: SizedBox(
          height: _CallDockState._dockHeight,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            child: Row(
              children: [
                if (isReconnecting && featuredParticipant == null)
                  Container(
                    width: 44,
                    height: 44,
                    decoration: BoxDecoration(
                      color: colorScheme.secondaryContainer,
                      shape: BoxShape.circle,
                    ),
                    alignment: Alignment.center,
                    child: SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(
                        strokeWidth: 2.2,
                        color: colorScheme.onSecondaryContainer,
                      ),
                    ),
                  )
                else if (featuredParticipant != null)
                  SpeakingRippleAvatar(live: featuredParticipant, size: 42)
                else
                  Container(
                    width: 44,
                    height: 44,
                    decoration: BoxDecoration(
                      color: colorScheme.primaryContainer,
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      Symbols.call,
                      size: 20,
                      color: colorScheme.onPrimaryContainer,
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
                              color: isReconnecting
                                  ? Colors.amber
                                  : Colors.green,
                            ),
                          ),
                          const Gap(6),
                          Expanded(
                            child: Text(
                              roomTitle,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelLarge?.copyWith(
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ),
                          const Gap(8),
                          if (isReconnecting)
                            Text(
                              reconnectAttempt > 0
                                  ? '${'reconnecting'.tr()} ($reconnectAttempt/${CallNotifier.maxReconnectAttempts})'
                                  : 'reconnecting'.tr(),
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: colorScheme.tertiary,
                                fontWeight: FontWeight.w600,
                              ),
                            )
                          else
                            CallDurationText(
                              joinedAt: joinedAt,
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                                fontFeatures: const [
                                  FontFeature.tabularFigures(),
                                ],
                              ),
                            ),
                        ],
                      ),
                      const Gap(2),
                      Row(
                        children: [
                          if (speakingName != null) ...[
                            Icon(
                              Symbols.graphic_eq,
                              size: 14,
                              color: colorScheme.primary,
                            ),
                            const Gap(4),
                            Flexible(
                              child: Text(
                                speakingName,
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
                            size: 13,
                            color: colorScheme.onSurfaceVariant,
                          ),
                          const Gap(3),
                          Text(
                            '${participants.length}',
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ),
                          if (isCameraEnabled) ...[
                            const Gap(8),
                            Icon(
                              Symbols.videocam,
                              size: 14,
                              color: colorScheme.onSurfaceVariant,
                            ),
                          ],
                          if (isScreenSharing) ...[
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
                const Gap(8),
                IconButton.filledTonal(
                  onPressed: callNotifier.toggleMicrophone,
                  tooltip: isMicrophoneEnabled ? 'Mute' : 'Unmute',
                  style: IconButton.styleFrom(
                    backgroundColor: isMicrophoneEnabled
                        ? colorScheme.surfaceContainerHighest
                        : colorScheme.errorContainer,
                    foregroundColor: isMicrophoneEnabled
                        ? colorScheme.onSurface
                        : colorScheme.onErrorContainer,
                    visualDensity: VisualDensity.compact,
                  ),
                  icon: Icon(
                    isMicrophoneEnabled ? Symbols.mic : Symbols.mic_off,
                    size: 18,
                  ),
                ),
                const Gap(4),
                IconButton.filled(
                  onPressed: confirmLeave,
                  tooltip: 'callLeave'.tr(),
                  style: IconButton.styleFrom(
                    backgroundColor: colorScheme.error,
                    foregroundColor: colorScheme.onError,
                    visualDensity: VisualDensity.compact,
                  ),
                  icon: const Icon(Symbols.call_end, size: 18),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
