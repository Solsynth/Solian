import 'dart:async';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/pods/call_participants.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/widgets/call_button.dart';
import 'package:island/chat/widgets/call_chrome.dart';
import 'package:island/chat/widgets/call_participant_tile.dart';
import 'package:island/core/theme.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/main.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:logging/logging.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:livekit_client/livekit_client.dart';
import 'package:collection/collection.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

OverlayEntry? _callOverlayEntry;
Timer? _callOverlayRetryTimer;
bool _callOverlayInsertionScheduled = false;
SnChatRoom? _pendingCallOverlayRoom;
final ProviderContainer _overlayContainer = ProviderContainer();

// Track if the full-screen CallScreen is active to prevent overlay/dock from showing
final ValueNotifier<bool> callScreenActiveNotifier = ValueNotifier<bool>(false);
bool get _isCallScreenActive => callScreenActiveNotifier.value;
String? _pendingCallScreenRoomId;

/// Which call screen instance currently owns the active state.
///
/// Each owner gets a token and only its own clear is honored, so a screen
/// that is popping cannot cancel a newer one that already mounted (and the
/// other way around). A plain boolean here once got stuck `true` when push
/// and pop overlapped, which kept the docked bar hidden forever.
int _callScreenOwnerSeq = 0;
int? _callScreenOwnerToken;

/// Marks the full-screen call UI active and hides the floating overlay.
///
/// Returns a token the caller must pass to [clearCallScreenActive] when the
/// screen goes away.
int markCallScreenActive() {
  final token = ++_callScreenOwnerSeq;
  _callScreenOwnerToken = token;
  if (!callScreenActiveNotifier.value) {
    callScreenActiveNotifier.value = true;
  }
  hideCallOverlay();
  return token;
}

/// Releases the active state previously claimed by [markCallScreenActive].
///
/// Ignored when a newer call screen has already taken ownership.
void clearCallScreenActive(int token) {
  if (_callScreenOwnerToken != token) return;
  _callScreenOwnerToken = null;
  if (callScreenActiveNotifier.value) {
    callScreenActiveNotifier.value = false;
  }
}

/// Check if the full-screen CallScreen is currently active.
bool isCallScreenActive() => _isCallScreenActive;

Future<bool> pushCallScreenOnce(
  WidgetRef ref,
  SnChatRoom room, {
  bool cameraEnabled = false,
  bool microphoneEnabled = true,
}) async {
  final router = ref.read(routerProvider);
  if (_isCallScreenActive ||
      _pendingCallScreenRoomId == room.id ||
      router.current.name == CallRoute.name) {
    return true;
  }
  _pendingCallScreenRoomId = room.id;
  // Wait for the current frame to settle so any closing modal bottom sheet
  // (e.g. PendingJoinSheet) finishes popping before AutoRoute pushes CallRoute.
  await WidgetsBinding.instance.endOfFrame;
  if (_isCallScreenActive || router.current.name == CallRoute.name) {
    _pendingCallScreenRoomId = null;
    return true;
  }
  // Pre-mark so the dock starts collapsing while the route transition runs:
  // the dock lives in the shell below the pushed page, so waiting for the
  // screen's own effect would leave the docked bar visible underneath the
  // expanding call screen. The screen replaces this owner with its own token
  // when it mounts; if the push never produces a screen, the whenComplete
  // below releases the pre-mark so the dock is not stuck hidden.
  final pendingToken = markCallScreenActive();
  unawaited(
    router
        .push(
          CallRoute(
            room: room,
            cameraEnabled: cameraEnabled,
            microphoneEnabled: microphoneEnabled,
          ),
        )
        .whenComplete(() {
          if (_pendingCallScreenRoomId == room.id) {
            _pendingCallScreenRoomId = null;
          }
          clearCallScreenActive(pendingToken);
        }),
  );
  return true;
}

final _callOverlayStateProvider =
    NotifierProvider<_CallOverlayStateNotifier, _CallOverlayState>(
      _CallOverlayStateNotifier.new,
    );

class _CallOverlayState {
  final Offset position;
  final Size size;
  final bool isExpanded;
  final SnChatRoom? room;

  const _CallOverlayState({
    this.position = const Offset(8, 80),
    this.size = const Size(320, 420),
    this.isExpanded = true,
    this.room,
  });

  _CallOverlayState copyWith({
    Offset? position,
    Size? size,
    bool? isExpanded,
    SnChatRoom? room,
  }) {
    return _CallOverlayState(
      position: position ?? this.position,
      size: size ?? this.size,
      isExpanded: isExpanded ?? this.isExpanded,
      room: room ?? this.room,
    );
  }
}

class _CallOverlayStateNotifier extends Notifier<_CallOverlayState> {
  @override
  _CallOverlayState build() => const _CallOverlayState();

  void updatePosition(Offset delta) {
    state = state.copyWith(
      position: Offset(
        state.position.dx + delta.dx,
        state.position.dy + delta.dy,
      ),
    );
  }

  void setPosition(Offset position) {
    state = state.copyWith(position: position);
  }

  void updateSize(Size delta) {
    const minWidth = 280.0;
    const minHeight = 300.0;
    const maxWidth = 600.0;
    const maxHeight = 800.0;

    final newWidth = (state.size.width + delta.width).clamp(minWidth, maxWidth);
    final newHeight = (state.size.height + delta.height).clamp(
      minHeight,
      maxHeight,
    );
    state = state.copyWith(size: Size(newWidth, newHeight));
  }

  void setExpanded(bool value) {
    state = state.copyWith(isExpanded: value);
  }

  void setRoom(SnChatRoom room) {
    state = state.copyWith(room: room);
  }
}

void _scheduleCallOverlayRetry(SnChatRoom room) {
  if (_isCallScreenActive) return;
  _callOverlayRetryTimer?.cancel();
  _callOverlayRetryTimer = Timer(const Duration(milliseconds: 150), () {
    _callOverlayRetryTimer = null;
    if (!_isCallScreenActive) showCallOverlay(room);
  });
}

void showCallOverlay(SnChatRoom room) {
  if (_isCallScreenActive) {
    Logger.root.info(
      '[CallOverlay] Not showing overlay - CallScreen is active',
    );
    return;
  }

  _callOverlayRetryTimer?.cancel();
  _callOverlayRetryTimer = null;

  // A single entry owns the floating call UI for the whole app. Never use
  // `OverlayEntry.mounted` to detect whether it is already shown: `mounted`
  // stays false between `Overlay.insert` and the next build, so checking it
  // here used to drop a reference to an already inserted entry and insert a
  // second, orphaned panel (duplicates that `hideCallOverlay` could no longer
  // remove). The reference itself is the source of truth; only
  // `hideCallOverlay` clears it, and it always removes the entry first.
  final existingEntry = _callOverlayEntry;
  if (existingEntry != null) {
    _pendingCallOverlayRoom = null;
    _overlayContainer.read(_callOverlayStateProvider.notifier).setRoom(room);
    existingEntry.markNeedsBuild();
    return;
  }

  _pendingCallOverlayRoom = room;
  if (_callOverlayInsertionScheduled) return;
  _callOverlayInsertionScheduled = true;

  WidgetsBinding.instance.addPostFrameCallback((_) {
    _callOverlayInsertionScheduled = false;
    final pendingRoom = _pendingCallOverlayRoom;
    _pendingCallOverlayRoom = null;
    if (pendingRoom == null || _isCallScreenActive) return;

    final overlay = globalOverlay.currentState;
    if (overlay == null) {
      _scheduleCallOverlayRetry(pendingRoom);
      return;
    }

    // If an entry appeared while this insertion was scheduled (for example
    // through the retry timer), reuse it rather than inserting a second one.
    final existingEntry = _callOverlayEntry;
    if (existingEntry != null) {
      _overlayContainer
          .read(_callOverlayStateProvider.notifier)
          .setRoom(pendingRoom);
      existingEntry.markNeedsBuild();
      return;
    }

    final state = _overlayContainer.read(_callOverlayStateProvider);
    _overlayContainer
        .read(_callOverlayStateProvider.notifier)
        .setRoom(pendingRoom);
    _callOverlayEntry = OverlayEntry(
      builder: (context) => _CallOverlayPanel(
        initialPosition: state.position,
        initialSize: state.size,
        initialExpanded: state.isExpanded,
        initialRoom: pendingRoom,
      ),
    );
    overlay.insert(_callOverlayEntry!);
  });
  WidgetsBinding.instance.ensureVisualUpdate();
}

void hideCallOverlay() {
  _pendingCallOverlayRoom = null;
  _callOverlayRetryTimer?.cancel();
  _callOverlayRetryTimer = null;
  _callOverlayEntry?.remove();
  _callOverlayEntry = null;
}

void toggleCallOverlay(SnChatRoom room) {
  if (_callOverlayEntry != null) {
    hideCallOverlay();
  } else {
    showCallOverlay(room);
  }
}

/// The floating call panel's chrome: a rounded, elevated surface on the app's
/// own container role with the theme's shadow.
///
/// The panel floats over arbitrary pages, so it borrows the menu elevation
/// language (surface container, one shadow scaled from `colorScheme.shadow`)
/// instead of stacking three hand-mixed black shadows.
Widget _buildCallPanelShell(
  BuildContext context,
  ThemeData theme, {
  required Widget child,
  double? width,
}) {
  final colorScheme = theme.colorScheme;
  return Container(
    width: width,
    clipBehavior: Clip.antiAlias,
    decoration: BoxDecoration(
      color: colorScheme.surfaceContainerHigh,
      borderRadius: SolRadius.cardRadius,
      border: Border.all(color: colorScheme.outlineVariant),
      boxShadow: [
        BoxShadow(
          color: colorScheme.shadow.withValues(alpha: 0.18),
          blurRadius: 28,
          offset: const Offset(0, 10),
        ),
      ],
    ),
    child: ClipRRect(borderRadius: SolRadius.cardRadius, child: child),
  );
}

class _CallOverlayPanel extends ConsumerStatefulWidget {
  final Offset initialPosition;
  final Size initialSize;
  final bool initialExpanded;
  final SnChatRoom initialRoom;

  const _CallOverlayPanel({
    required this.initialPosition,
    required this.initialSize,
    required this.initialExpanded,
    required this.initialRoom,
  });

  @override
  ConsumerState<_CallOverlayPanel> createState() => _CallOverlayPanelState();
}

class _CallOverlayPanelState extends ConsumerState<_CallOverlayPanel>
    with SingleTickerProviderStateMixin {
  late Offset _position;
  late bool _isExpanded;
  late SnChatRoom _room;
  late AnimationController _animController;
  late Animation<double> _expandAnim;

  @override
  void initState() {
    super.initState();
    _position = widget.initialPosition;
    _isExpanded = widget.initialExpanded;
    _room = widget.initialRoom;
    _animController = AnimationController(
      duration: const Duration(milliseconds: 280),
      vsync: this,
      value: _isExpanded ? 1.0 : 0.0,
    );
    _expandAnim = CurvedAnimation(
      parent: _animController,
      curve: Curves.easeOutCubic,
      reverseCurve: Curves.easeInCubic,
    );
  }

  @override
  void dispose() {
    _animController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final callState = ref.watch(callProvider);
    final isConnected = callState.isConnected;
    final isReconnecting = callState.isReconnecting;
    final joinedAt = callState.joinedAt;
    final isMicrophoneEnabled = callState.isMicrophoneEnabled;
    final callNotifier = ref.read(callProvider.notifier);
    final participants = callNotifier.participants;

    final lastSpeaker = (() {
      if (participants.isEmpty) return null;

      final speakers = participants.where(
        (element) => element.remoteParticipant.lastSpokeAt != null,
      );

      if (speakers.isEmpty) return participants.first;

      return speakers.fold<CallParticipantLive?>(null, (previous, current) {
        if (previous == null) return current;
        return current.remoteParticipant.lastSpokeAt!.compareTo(
                  previous.remoteParticipant.lastSpokeAt!,
                ) >
                0
            ? current
            : previous;
      });
    })();

    final overlayState = ref.watch(_callOverlayStateProvider);
    final room = overlayState.room;
    final userInfo = ref.watch(userInfoProvider).value!;

    String chatRoomName;
    final r = callNotifier.chatRoom;
    if (r == null) {
      chatRoomName = 'unnamed'.tr();
    } else {
      chatRoomName =
          r.name ??
          (r.members ?? [])
              .where((element) => element.accountId != userInfo.id)
              .map((element) => element.nick ?? element.account.nick)
              .firstOrNull ??
          'unnamed'.tr();
    }

    final activeParticipantCount = ref.watch(
      activeCallParticipantCountProvider(room?.id ?? ''),
    );
    final hasActiveCall = activeParticipantCount.maybeWhen(
      data: (count) => count > 0,
      orElse: () => false,
    );
    final shouldShowJoinPrompt =
        !callState.hasJoined &&
        !isConnected &&
        !isReconnecting &&
        hasActiveCall;

    if (!isConnected && !isReconnecting && !shouldShowJoinPrompt) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        hideCallOverlay();
      });
      return const SizedBox.shrink();
    }

    return Positioned(
      left: _position.dx,
      top: _position.dy,
      child: Material(
        color: Colors.transparent,
        child: GestureDetector(
          onPanUpdate: (details) {
            final screenSize = MediaQuery.of(context).size;
            final overlayWidth = shouldShowJoinPrompt
                ? 320.0
                : isReconnecting
                ? 220.0
                : 140.0;
            final overlayHeight = shouldShowJoinPrompt
                ? 180.0
                : isReconnecting
                ? 120.0
                : 140.0;

            setState(() {
              _position = Offset(
                (_position.dx + details.delta.dx).clamp(
                  0,
                  screenSize.width - overlayWidth,
                ),
                (_position.dy + details.delta.dy).clamp(
                  0,
                  screenSize.height - overlayHeight,
                ),
              );
            });
            ref
                .read(_callOverlayStateProvider.notifier)
                .updatePosition(details.delta);
          },
          child: AnimatedBuilder(
            animation: _expandAnim,
            builder: (context, child) {
              if (shouldShowJoinPrompt) {
                return _buildJoinPrompt(context, ref, room, theme);
              }

              if (lastSpeaker == null) {
                if (isReconnecting) {
                  return _buildReconnectingCard(
                    theme,
                    callState.reconnectAttempt,
                  );
                }
                return const SizedBox.shrink();
              }

              return _buildOverlayContent(
                context,
                ref,
                theme,
                chatRoomName,
                joinedAt,
                participants,
                lastSpeaker,
                callNotifier,
                isMicrophoneEnabled,
                _room,
              );
            },
          ),
        ),
      ),
    );
  }

  Widget _buildJoinPrompt(
    BuildContext context,
    WidgetRef ref,
    SnChatRoom? room,
    ThemeData theme,
  ) {
    return Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 320),
        child: _JoinPromptWidget(room: room, theme: theme),
      ),
    );
  }

  Widget _buildReconnectingCard(ThemeData theme, int reconnectAttempt) {
    return Container(
      width: 220,
      height: 120,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: theme.colorScheme.surface.withOpacity(0.92),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: theme.colorScheme.outline.withOpacity(0.2)),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SizedBox(
            width: 20,
            height: 20,
            child: CircularProgressIndicator(strokeWidth: 2.4),
          ),
          const Gap(12),
          Text(
            reconnectAttempt > 0
                ? 'Reconnecting... ($reconnectAttempt/${CallNotifier.maxReconnectAttempts})'
                : 'Reconnecting...',
            style: theme.textTheme.titleSmall,
          ),
        ],
      ),
    );
  }

  Widget _buildOverlayContent(
    BuildContext context,
    WidgetRef ref,
    ThemeData theme,
    String chatRoomName,
    DateTime? joinedAt,
    List<CallParticipantLive> participants,
    CallParticipantLive lastSpeaker,
    CallNotifier callNotifier,
    bool isMicrophoneEnabled,
    SnChatRoom? room,
  ) {
    return GestureDetector(
      onTap: () {
        // The overlay state can be overwritten by whichever room screen was
        // last focused; always expand into the room the call session
        // actually belongs to. Since the overlay belongs to the main engine's
        // live CallNotifier, always re-open CallScreen in this engine rather
        // than spawning a duplicate separate window.
        final target = callNotifier.chatRoom ?? room;
        if (target == null) return;
        hideCallOverlay();
        pushCallScreenOnce(ref, target);
      },
      child: _buildPanelContainer(
        context,
        theme,
        child: Container(
          width: 140,
          height: 140,
          padding: const EdgeInsets.all(12),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              SpeakingRippleAvatar(live: lastSpeaker, size: 48),
              const Gap(6),
              Text(
                chatRoomName,
                style: theme.textTheme.bodySmall?.copyWith(
                  fontWeight: FontWeight.bold,
                ),
                overflow: TextOverflow.ellipsis,
                maxLines: 1,
              ),
              const Gap(2),
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Icon(
                    isMicrophoneEnabled ? Icons.mic : Icons.mic_off,
                    size: 12,
                    color: isMicrophoneEnabled
                        ? theme.colorScheme.primary
                        : theme.colorScheme.error,
                  ),
                  const Gap(4),
                  CallDurationText(
                    joinedAt: joinedAt,
                    style: theme.textTheme.bodySmall?.copyWith(fontSize: 11),
                  ),
                  const Gap(4),
                  Icon(
                    Symbols.group,
                    size: 12,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                  const Gap(2),
                  Text(
                    '${participants.length}',
                    style: theme.textTheme.bodySmall?.copyWith(fontSize: 11),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildPanelContainer(
    BuildContext context,
    ThemeData theme, {
    required Widget child,
  }) {
    return _buildCallPanelShell(context, theme, child: child);
  }
}

/// The call's action row.
///
/// Every control is the same tonal circle from the theme's own surface roles,
/// with a single semantic rule on top: an active capability (camera on, mic
/// open, screen shared) is neutral, a capability that is *off* or in a warning
/// state takes the error container, and ending the call is the only filled
/// error control. The row used to be hardcoded near-black discs with white
/// glyphs, which only made sense on the old dark gradient scrim and read as a
/// foreign widget anywhere else.
class CallControlsBar extends HookConsumerWidget {
  final bool isCompact;
  final bool popOnLeaves;
  final bool showSpeakerToggle;
  final bool showViewToggle;
  const CallControlsBar({
    super.key,
    this.isCompact = false,
    this.popOnLeaves = false,
    this.showSpeakerToggle = true,
    this.showViewToggle = true,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final controls = ref.watch(
      callProvider.select(
        (s) => (
          isCameraEnabled: s.isCameraEnabled,
          isScreenSharing: s.isScreenSharing,
          isMicrophoneEnabled: s.isMicrophoneEnabled,
          isSpeakerphone: s.isSpeakerphone,
          viewMode: s.viewMode,
        ),
      ),
    );
    final callNotifier = ref.read(callProvider.notifier);

    return LayoutBuilder(
      builder: (context, constraints) {
        // Six controls do not always fit a phone-width capsule. Shrinking the
        // row a step keeps every control reachable instead of wrapping into a
        // second line that the capsule's fixed height would clip.
        final size = isCompact || constraints.maxWidth < 340
            ? kCallControlCompactSize
            : kCallControlSize;

        return Wrap(
          alignment: WrapAlignment.center,
          runSpacing: SolSpace.md,
          spacing: SolSpace.md,
          children: [
            _CallControlButton(
              size: size,
              icon: controls.isCameraEnabled
                  ? Symbols.videocam
                  : Symbols.videocam_off,
              tone: controls.isCameraEnabled
                  ? _CallControlTone.neutral
                  : _CallControlTone.muted,
              tooltip: controls.isCameraEnabled
                  ? 'Turn camera off'
                  : 'Turn camera on',
              onPressed: callNotifier.toggleCamera,
              onPickDevice: () =>
                  _showDeviceSelectionDialog(context, ref, 'videoinput'),
            ),
            _CallControlButton(
              size: size,
              icon: controls.isScreenSharing
                  ? Symbols.stop_screen_share
                  : Symbols.screen_share,
              tone: controls.isScreenSharing
                  ? _CallControlTone.active
                  : _CallControlTone.neutral,
              tooltip: controls.isScreenSharing
                  ? 'Stop sharing screen'
                  : 'Share screen',
              onPressed: () => callNotifier.toggleScreenShare(context),
            ),
            _CallControlButton(
              size: size,
              icon: controls.isMicrophoneEnabled
                  ? Symbols.mic
                  : Symbols.mic_off,
              tone: controls.isMicrophoneEnabled
                  ? _CallControlTone.neutral
                  : _CallControlTone.muted,
              tooltip: controls.isMicrophoneEnabled ? 'Mute' : 'Unmute',
              onPressed: callNotifier.toggleMicrophone,
              onPickDevice: () =>
                  _showDeviceSelectionDialog(context, ref, 'audioinput'),
            ),
            if (showSpeakerToggle)
              _CallControlButton(
                size: size,
                icon: controls.isSpeakerphone
                    ? Symbols.mobile_speaker
                    : Symbols.ear_sound,
                tone: controls.isSpeakerphone
                    ? _CallControlTone.active
                    : _CallControlTone.neutral,
                tooltip: controls.isSpeakerphone
                    ? 'Use earpiece'
                    : 'Use speaker',
                onPressed: callNotifier.toggleSpeakerphone,
              ),
            if (showViewToggle)
              _CallControlButton(
                size: size,
                icon: controls.viewMode == ViewMode.grid
                    ? Symbols.grid_view
                    : Symbols.view_list,
                tone: _CallControlTone.neutral,
                tooltip: controls.viewMode == ViewMode.grid
                    ? 'Stage view'
                    : 'Grid view',
                onPressed: callNotifier.toggleViewMode,
              ),
            _CallControlButton(
              size: size,
              icon: Symbols.call_end,
              tone: _CallControlTone.danger,
              tooltip: 'callLeave'.tr(),
              onPressed: () => _leaveCall(context, ref),
            ),
          ],
        );
      },
    );
  }

  Future<void> _leaveCall(BuildContext context, WidgetRef ref) async {
    final callNotifier = ref.read(callProvider.notifier);
    final confirmed = await showConfirmAlert(
      'Are you sure you want to leave this call?',
      'callLeave'.tr(),
      icon: Symbols.logout,
      isDanger: true,
    );
    if (!confirmed || !context.mounted) return;

    final roomId = callNotifier.roomId;
    // Optimistically leave and dismiss the UI immediately while LiveKit
    // teardown and server notification finish concurrently in the background.
    unawaited(callNotifier.leave());
    if (roomId != null && roomId.isNotEmpty) {
      ref.invalidate(activeCallParticipantCountProvider(roomId));
    }
    if (context.mounted && popOnLeaves) {
      final router = ref.read(routerProvider);
      if (router.canPop()) {
        unawaited(router.maybePop());
      }
    }
  }

  Future<void> _showDeviceSelectionDialog(
    BuildContext context,
    WidgetRef ref,
    String deviceType,
  ) async {
    final navContext = context;

    try {
      final devices = await Hardware.instance.enumerateDevices(
        type: deviceType,
      );

      if (!context.mounted) return;

      showModalBottomSheet(
        context: navContext,
        isScrollControlled: true,
        builder: (BuildContext dialogContext) {
          return SheetScaffold(
            titleText: deviceType == 'videoinput'
                ? 'selectCamera'.tr()
                : 'selectMicrophone'.tr(),
            child: ListView.builder(
              itemCount: devices.length,
              itemBuilder: (context, index) {
                final device = devices[index];
                return ListTile(
                  title: Text(
                    device.label.isNotEmpty
                        ? device.label
                        : '${'device'.tr()} ${index + 1}',
                  ),
                  onTap: () {
                    Navigator.of(dialogContext).pop();
                    _switchDevice(context, ref, device, deviceType);
                  },
                );
              },
            ),
          );
        },
      );
    } catch (e) {
      showErrorAlert(e);
    }
  }

  Future<void> _switchDevice(
    BuildContext context,
    WidgetRef ref,
    MediaDevice device,
    String deviceType,
  ) async {
    try {
      final callNotifier = ref.read(callProvider.notifier);

      if (deviceType == 'videoinput') {
        // Switch camera device
        final localParticipant = callNotifier.room?.localParticipant;
        final videoTrack =
            localParticipant?.videoTrackPublications.firstOrNull?.track;

        if (videoTrack is LocalVideoTrack) {
          await videoTrack.switchCamera(device.deviceId);
        }
      } else if (deviceType == 'audioinput') {
        // Switch microphone device
        final localParticipant = callNotifier.room?.localParticipant;
        final audioTrack =
            localParticipant?.audioTrackPublications.firstOrNull?.track;

        if (audioTrack is LocalAudioTrack) {
          // For audio devices, we need to restart the track with new device
          await audioTrack.restartTrack(
            AudioCaptureOptions(deviceId: device.deviceId),
          );
        }
      }

      if (context.mounted) {
        showSnackBar(
          'switchedTo'.tr(
            args: [device.label.isNotEmpty ? device.label : 'device'],
          ),
        );
      }
    } catch (err) {
      showErrorAlert(err);
    }
  }
}

enum _CallControlTone {
  /// Capability available, nothing to report.
  neutral,

  /// Capability on and worth seeing at a glance (sharing, speaker).
  active,

  /// Capability switched off — the call is still running without it.
  muted,

  /// Ends the call.
  danger,
}

/// One circular call control, with an optional device-picker tab.
///
/// The tab hangs off the control's lower-right corner rather than being a
/// separate row: it belongs to *that* device, and a second row of arrows in a
/// capsule this tight reads as unrelated chrome.
class _CallControlButton extends StatelessWidget {
  final double size;
  final IconData icon;
  final _CallControlTone tone;
  final String tooltip;
  final VoidCallback onPressed;

  /// Opens the device picker for the control's own device class. Null leaves
  /// the control without the picker tab.
  final VoidCallback? onPickDevice;

  const _CallControlButton({
    required this.size,
    required this.icon,
    required this.tone,
    required this.tooltip,
    required this.onPressed,
    this.onPickDevice,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final (background, foreground) = switch (tone) {
      _CallControlTone.neutral => (
        colorScheme.surfaceContainerHighest,
        colorScheme.onSurface,
      ),
      _CallControlTone.active => (
        colorScheme.secondaryContainer,
        colorScheme.onSecondaryContainer,
      ),
      _CallControlTone.muted => (
        colorScheme.errorContainer,
        colorScheme.onErrorContainer,
      ),
      _CallControlTone.danger => (colorScheme.error, colorScheme.onError),
    };

    final button = IconButton(
      onPressed: onPressed,
      tooltip: tooltip,
      icon: Icon(icon, size: size * 0.46),
      style: IconButton.styleFrom(
        fixedSize: Size.square(size),
        backgroundColor: background,
        foregroundColor: foreground,
      ),
    );
    final onPickDevice = this.onPickDevice;
    if (onPickDevice == null) return button;

    final tabSize = size * 0.42;
    return Stack(
      clipBehavior: Clip.none,
      children: [
        button,
        Positioned(
          right: -2,
          bottom: -2,
          child: IconButton(
            onPressed: onPickDevice,
            tooltip: 'devices'.tr(),
            icon: Icon(Symbols.expand_more, size: tabSize * 0.72),
            style: IconButton.styleFrom(
              fixedSize: Size.square(tabSize),
              padding: EdgeInsets.zero,
              minimumSize: Size.zero,
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              backgroundColor: colorScheme.surfaceContainerHigh,
              foregroundColor: colorScheme.onSurfaceVariant,
              side: BorderSide(color: colorScheme.outlineVariant),
            ),
          ),
        ),
      ],
    );
  }
}

class CallOverlayBar extends ConsumerStatefulWidget {
  final SnChatRoom room;
  const CallOverlayBar({super.key, required this.room});

  @override
  ConsumerState<CallOverlayBar> createState() => _CallOverlayBarState();
}

class _CallOverlayBarState extends ConsumerState<CallOverlayBar> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _checkAndShowOverlay();
    });
  }

  void _checkAndShowOverlay() {
    // Don't show overlay if CallScreen is active
    if (_isCallScreenActive) return;

    final callState = ref.read(callProvider);
    final activeParticipantCount = ref.read(
      activeCallParticipantCountProvider(widget.room.id),
    );
    final hasActiveCall = activeParticipantCount.maybeWhen(
      data: (count) => count > 0,
      orElse: () => false,
    );
    final shouldShowJoinPrompt =
        !callState.isConnected &&
        !callState.isReconnecting &&
        !callState.hasJoined &&
        hasActiveCall;

    if (shouldShowJoinPrompt) {
      showCallOverlay(widget.room);
    }
  }

  @override
  Widget build(BuildContext context) {
    final callFlags = ref.watch(
      callProvider.select((s) => (s.isConnected, s.isReconnecting, s.hasJoined)),
    );
    final activeParticipantCount = ref.watch(
      activeCallParticipantCountProvider(widget.room.id),
    );
    final hasActiveCall = activeParticipantCount.maybeWhen(
      data: (count) => count > 0,
      orElse: () => false,
    );
    final shouldShowJoinPrompt =
        !callFlags.$1 && !callFlags.$2 && !callFlags.$3 && hasActiveCall;

    ref.listen(callProvider, (previous, current) {
      if (current.isConnected || current.isReconnecting) {
        hideCallOverlay();
      }
    });

    if (!_isCallScreenActive && shouldShowJoinPrompt) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (_callOverlayEntry == null) {
          showCallOverlay(widget.room);
        }
      });
    }

    return const SizedBox.shrink();
  }
}

class _JoinPromptWidget extends HookConsumerWidget {
  final SnChatRoom? room;
  final ThemeData theme;

  const _JoinPromptWidget({required this.room, required this.theme});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final activeParticipants = ref.watch(
      activeCallParticipantsProvider(room?.id ?? ''),
    );
    final participantsPreview = activeParticipants.maybeWhen(
      data: (value) => value,
      orElse: () => const <CallParticipant>[],
    );
    final isLoading = useState(false);

    return _buildPanelContainerStatic(
      context,
      theme,
      width: 320,
      child: Card(
        margin: EdgeInsets.zero,
        color: theme.colorScheme.surfaceContainerHighest,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              children: [
                if (participantsPreview.isNotEmpty)
                  _CallPreviewParticipantsStrip(
                    participants: participantsPreview,
                    maxVisible: 3,
                  )
                else
                  Container(
                    padding: const EdgeInsets.all(8),
                    decoration: BoxDecoration(
                      color: theme.colorScheme.primary,
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      Icons.videocam,
                      color: theme.colorScheme.onPrimary,
                      size: 20,
                    ),
                  ),
                const Gap(12),
                Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text('Call in progress').bold(),
                    Text(
                      participantsPreview.isEmpty
                          ? 'Tap to join'
                          : '${participantsPreview.length} participants online',
                      style: theme.textTheme.bodySmall,
                    ),
                  ],
                ),
                const Spacer(),
                if (isLoading.value)
                  const SizedBox(
                    width: 24,
                    height: 24,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  ).padding(right: 8)
                else
                  FilledButton.icon(
                    onPressed: room != null
                        ? () async {
                            isLoading.value = true;
                            try {
                              await ref
                                  .read(callProvider.notifier)
                                  .joinRoom(room!);
                            } catch (e) {
                              showErrorAlert(e);
                            } finally {
                              isLoading.value = false;
                            }
                          }
                        : null,
                    icon: const Icon(Icons.call, size: 18),
                    label: const Text('Join'),
                    style: FilledButton.styleFrom(
                      visualDensity: VisualDensity.compact,
                    ),
                  ),
              ],
            ),
          ],
        ).padding(all: 12),
      ),
    );
  }

  Widget _buildPanelContainerStatic(
    BuildContext context,
    ThemeData theme, {
    required double width,
    required Widget child,
  }) {
    return _buildCallPanelShell(context, theme, child: child, width: width);
  }
}

class _CallPreviewParticipantsStrip extends StatelessWidget {
  final List<CallParticipant> participants;
  final int maxVisible;

  const _CallPreviewParticipantsStrip({
    required this.participants,
    required this.maxVisible,
  });

  @override
  Widget build(BuildContext context) {
    final hasOverflow = participants.length > maxVisible;
    final avatarSlots = hasOverflow ? (maxVisible - 1) : maxVisible;
    final visible = participants.take(avatarSlots).toList();
    final overflow = participants.length - visible.length;

    return SizedBox(
      height: 34,
      child: Row(
        children:
            [
                ...visible.map(
                  (participant) =>
                      _CallPreviewParticipantAvatar(participant: participant),
                ),
                if (overflow > 0)
                  Container(
                    width: 28,
                    height: 28,
                    alignment: Alignment.center,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: Theme.of(
                        context,
                      ).colorScheme.surfaceContainerHighest,
                    ),
                    child: Text(
                      '+$overflow',
                      style: Theme.of(context).textTheme.labelSmall,
                    ),
                  ),
              ].expand((widget) => [widget, const Gap(6)]).toList()
              ..removeLast(), // Remove the last Gap to avoid trailing separator
      ),
    );
  }
}

class _CallPreviewParticipantAvatar extends HookConsumerWidget {
  final CallParticipant participant;

  const _CallPreviewParticipantAvatar({required this.participant});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final account = ref.watch(
      callParticipantAccountProvider(participant.identity),
    );
    return account.when(
      data: (value) => ProfilePictureWidget(
        file: value.profile.picture,
        fallbackName: value.nick,
        radius: 17,
      ),
      loading: () => CircleAvatar(
        radius: 14,
        backgroundColor: Theme.of(context).colorScheme.surfaceContainerHighest,
        child: SizedBox(
          width: 12,
          height: 12,
          child: CircularProgressIndicator(strokeWidth: 1.8),
        ),
      ),
      error: (_, _) => CircleAvatar(
        radius: 14,
        backgroundColor: Theme.of(context).colorScheme.surfaceContainerHighest,
        child: Text(
          avatarFallbackText(participant.name) ?? '?',
          style: Theme.of(context).textTheme.labelSmall,
        ),
      ),
    );
  }
}
