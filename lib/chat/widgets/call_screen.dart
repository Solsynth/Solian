import 'dart:async';

import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart' hide ConnectionState;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:flutter/services.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/e2ee_message_display.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/pods/chat_room.dart';
import 'package:island/chat/pods/native_call_bridge.dart';
import 'package:island/chat/widgets/call_button.dart';
import 'package:island/chat/widgets/call_chrome.dart';
import 'package:island/chat/widgets/call_content.dart';
import 'package:island/chat/widgets/call_invite_sheet.dart';
import 'package:island/chat/widgets/call_overlay.dart';
import 'package:island/chat/widgets/call_overlay_window.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/event_bus.dart';
import 'package:island/core/theme.dart';
import 'package:island/drive/widgets/cloud_files.dart'
    show ProfilePictureWidget;
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/pill_surface.dart';
import 'package:livekit_client/livekit_client.dart';
import 'package:logging/logging.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

String _normalizedCallIdentity(String? value) =>
    value?.trim().toLowerCase() ?? '';

bool _isMemberAlreadyInCall(
  SnChatMember member,
  Iterable<CallParticipantLive> participants,
) {
  final activeKeys = <String>{
    for (final live in participants) ...[
      _normalizedCallIdentity(live.participant.identity),
      _normalizedCallIdentity(live.participant.name),
    ],
  }..remove('');

  return activeKeys.contains(_normalizedCallIdentity(member.account.name)) ||
      activeKeys.contains(_normalizedCallIdentity(member.account.nick)) ||
      activeKeys.contains(_normalizedCallIdentity(member.nick));
}

@RoutePage()
class CallScreen extends HookConsumerWidget {
  final SnChatRoom room;
  final bool cameraEnabled;
  final bool microphoneEnabled;
  const CallScreen({
    super.key,
    required this.room,
    this.cameraEnabled = false,
    this.microphoneEnabled = true,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final mediaQuery = MediaQuery.of(context);
    final ongoingCall = ref.watch(ongoingCallProvider(room.id));
    final roomState = ref.watch(chatRoomProvider(room.id));
    final callState = ref.watch(callProvider);
    final currentUserId = ref.watch(userInfoProvider).value?.id;
    ref.watch(callProvider.select((state) => state.participantSyncVersion));
    final callNotifier = ref.read(callProvider.notifier);

    final controlsVisible = useState(true);
    final unreadMessages = useState<List<SnChatMessage>>(const []);
    final previewVisible = useState(false);
    final previewTimerRef = useRef<Timer?>(null);
    final seenMessageIdsRef = useRef<Set<String>>(<String>{});
    final currentUserIdRef = useRef<String?>(currentUserId);
    currentUserIdRef.value = currentUserId;
    // Both bands are derived from the chrome that paints into them
    // ([kCallHeaderBandHeight], [kCallControlsHeight]) rather than guessed, so
    // the stage clears the chrome exactly and nothing hides behind it at rest.
    final statusTop = mediaQuery.padding.top;
    final topOverlayInset = controlsVisible.value
        ? statusTop + kCallHeaderBandHeight
        : 0.0;
    final bottomOverlayInset = controlsVisible.value
        ? mediaQuery.padding.bottom + kCallControlsHeight
        : 0.0;
    final toolParticipants = callNotifier.participants
        .where(isToolCallParticipant)
        .toList();

    useEffect(() {
      // Mark CallScreen as active and hide the floating overlay. The token
      // makes the minimize/restore pairing instance-safe: a screen that is
      // popping cannot cancel a newer one that already mounted.
      final screenToken = markCallScreenActive();

      // Re-entering from the floating overlay: a session for this room may
      // already be live (connected, connecting or reconnecting). Attach to it
      // instead of negotiating a new join, which would surface a spurious
      // 'Call already connected' override prompt.
      final lkRoom = callNotifier.room;
      final alreadyAttached =
          callNotifier.roomId == room.id &&
          lkRoom != null &&
          !lkRoom.isDisposed &&
          lkRoom.connectionState != ConnectionState.disconnected;
      if (alreadyAttached) {
        Logger.root.info(
          '[Call] Session for ${room.id} is already active, attaching',
        );
        return () => clearCallScreenActive(screenToken);
      }

      Logger.root.info('[Call] Joining the call...');
      callNotifier
          .joinRoom(
            room,
            cameraEnabled: cameraEnabled,
            microphoneEnabled: microphoneEnabled,
          )
          .catchError((_) {
            showConfirmAlert(
              'Seems there already has a call connected, do you want override it?',
              'Call already connected',
            ).then((value) async {
              if (value != true) return;
              Logger.root.info('[Call] Joining the call... with overrides');
              await callNotifier.leave(notifyServer: false);
              await callNotifier.joinRoom(
                room,
                cameraEnabled: cameraEnabled,
                microphoneEnabled: microphoneEnabled,
              );
            });
          });
      return () => clearCallScreenActive(screenToken);
    }, []);

    useEffect(() {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
      return null;
    }, []);

    useEffect(() {
      final sub = eventBus.on<ChatMessageNewEvent>().listen((event) {
        final message = event.message;
        if (message.chatRoomId != room.id) return;
        if (message.type == 'placeholder' ||
            message.type.startsWith('messages.') ||
            message.type.startsWith('system.')) {
          return;
        }
        final selfId = currentUserIdRef.value;
        if (selfId != null && message.sender.accountId == selfId) return;
        if (!seenMessageIdsRef.value.add(message.id)) return;

        unreadMessages.value = [...unreadMessages.value, message];
        previewVisible.value = true;
        previewTimerRef.value?.cancel();
        previewTimerRef.value = Timer(const Duration(seconds: 6), () {
          previewVisible.value = false;
        });
      });

      return () {
        sub.cancel();
        previewTimerRef.value?.cancel();
        previewTimerRef.value = null;
      };
    }, [room.id]);

    useEffect(() {
      if (!isNativeCallAvailable) return null;
      final sub = ref.listenManual(nativeCallBridgeProvider, (
        previous,
        current,
      ) {
        final nativeEnded =
            current.systemEndedAt != null &&
            current.systemEndedAt != previous?.systemEndedAt;
        if (!nativeEnded || !context.mounted) return;
        Logger.root.info('[Call] Native/system call ended, leaving CallScreen');
        unawaited(() async {
          await callNotifier.disconnect();
          if (context.mounted) await context.router.maybePop();
        }());
      });
      return sub.close;
    }, []);

    // Auto-pop when an active call disconnects (e.g. left from the desktop
    // overlay or another window). Keep the screen open when an error is shown
    // so the user can retry.
    useEffect(() {
      final sub = ref.listenManual(callProvider, (previous, current) {
        if (previous == null) return;
        final wasActive = previous.isConnected || previous.isReconnecting;
        final nowDisconnected = !current.isConnected && !current.isReconnecting;
        final hadJoined = previous.hasJoined || current.hasJoined;
        if (wasActive &&
            nowDisconnected &&
            hadJoined &&
            current.error == null &&
            context.mounted) {
          Logger.root.info('[Call] Call disconnected, auto-popping CallScreen');
          unawaited(
            StackRouterScope.of(context)?.controller.maybePop() ??
                Future<void>.value(),
          );
        }
      });
      return sub.close;
    }, []);

    // Resolve room title: prefer explicit name, then other DM member's name
    final roomForTitle = roomState.value ?? room;
    final roomTitle =
        ongoingCall.value?.room.name ??
        roomForTitle.name ??
        (roomForTitle.members ?? [])
            .where((m) => m.accountId != currentUserId)
            .map((m) => m.nick ?? m.account.nick)
            .firstOrNull ??
        'call'.tr();
    // Prefer callState over livekit room state to avoid stale 'connecting'
    final showDuration =
        (callState.isConnected ||
            (!callState.isReconnecting && callState.hasJoined)) &&
        callState.joinedAt != null;
    final statusText = callState.isReconnecting
        ? 'reconnecting'.tr()
        : (switch (callNotifier.room?.connectionState) {
            ConnectionState.connected => 'connected',
            ConnectionState.connecting => 'connecting',
            ConnectionState.reconnecting => 'reconnecting',
            _ => 'disconnected',
          }).tr();
    final showReconnectBanner =
        callState.isReconnecting && callState.error == null;
    Future<void> inviteToCall() async {
      final currentRoom = roomState.value ?? room;
      var members = currentRoom.members ?? const <SnChatMember>[];

      // Fetch members if not available
      if (members.isEmpty) {
        showLoadingModal(context);
        try {
          final apiClient = ref.read(apiClientProvider);
          final resp = await apiClient.get(
            '/messager/chat/${room.id}/members',
            queryParameters: {'take': '100', 'withStatus': 'true'},
          );
          members = (resp.data as List)
              .map((e) => SnChatMember.fromJson(e as Map<String, dynamic>))
              .toList();
        } catch (err) {
          showErrorAlert(err);
        } finally {
          if (context.mounted) hideLoadingModal(context);
        }
      }

      final inviteCandidates = members.where((member) {
        if (member.joinedAt == null) return false;
        if (member.accountId == currentUserId) return false;
        return !_isMemberAlreadyInCall(member, callNotifier.participants);
      }).toList();

      if (inviteCandidates.isEmpty) {
        showErrorAlert('noMembersToInvite'.tr());
        return;
      }

      if (!context.mounted) return;
      final target = await showModalBottomSheet<SnChatMember>(
        context: context,
        useSafeArea: true,
        isScrollControlled: true,
        builder: (ctx) => CallInviteSheet(candidates: inviteCandidates),
      );
      if (target == null) return;

      try {
        final apiClient = ref.read(apiClientProvider);
        await apiClient.post(
          '/messager/chat/realtime/${room.id}/invite/${target.accountId}',
        );
        showSnackBar(
          'inviteSentTo'.tr(args: [target.nick ?? target.account.nick]),
        );
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> retryJoin() async {
      await callNotifier.leave(notifyServer: false);
      await callNotifier.joinRoom(
        room,
        cameraEnabled: cameraEnabled,
        microphoneEnabled: microphoneEnabled,
      );
    }

    final theme = Theme.of(context);
    final stageColor = theme.colorScheme.surface;

    return AnnotatedRegion<SystemUiOverlayStyle>(
      // The status bar follows the stage it sits on, not a fixed light style:
      // the stage is the app's own surface, so it can be a light page.
      value: theme.brightness == Brightness.dark
          ? SystemUiOverlayStyle.light
          : SystemUiOverlayStyle.dark,
      child: Scaffold(
        backgroundColor: stageColor,
        body: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: () => controlsVisible.value = !controlsVisible.value,
          child: Stack(
            children: [
              SafeArea(
                bottom: false,
                child: AnimatedPadding(
                  duration: const Duration(milliseconds: 180),
                  curve: Curves.easeOutCubic,
                  padding: EdgeInsets.only(
                    top: topOverlayInset,
                    bottom: bottomOverlayInset,
                  ),
                  child: callState.error != null
                      ? _CallErrorState(
                          error: callState.error!,
                          onRetry: retryJoin,
                        )
                      : CallContent(outerMaxHeight: mediaQuery.size.height),
                ),
              ),
              // Identity and call-level actions float over the stage as a
              // liquid glass capsule matching the app's pill header surface.
              AnimatedPositioned(
                duration: const Duration(milliseconds: 180),
                curve: Curves.easeOutCubic,
                top: controlsVisible.value
                    ? 0
                    : -(statusTop + kCallHeaderBandHeight),
                left: 0,
                right: 0,
                child: CallHeaderPill(
                  statusTop: statusTop,
                  title: roomTitle,
                  status: statusText,
                  statusWidget: showDuration
                      ? CallDurationText(joinedAt: callState.joinedAt)
                      : null,
                  onBack: () => context.router.maybePop(),
                  actions: [
                    if (unreadMessages.value.isNotEmpty)
                      IconButton(
                        onPressed: () => context.router.maybePop(),
                        tooltip:
                            'Unread messages (${unreadMessages.value.length})',
                        icon: Badge.count(
                          count: unreadMessages.value.length,
                          child: const Icon(Symbols.chat, size: 20),
                        ),
                        visualDensity: VisualDensity.compact,
                      ),
                    IconButton(
                      onPressed: callNotifier.toggleViewMode,
                      tooltip: callState.viewMode == ViewMode.grid
                          ? 'Stage view'
                          : 'Grid view',
                      icon: Icon(
                        callState.viewMode == ViewMode.grid
                            ? Symbols.view_list
                            : Symbols.grid_view,
                      ),
                      visualDensity: VisualDensity.compact,
                    ),
                    if (toolParticipants.isNotEmpty)
                      IconButton(
                        onPressed: () => showToolParticipantsSheet(
                          context,
                          toolParticipants,
                        ),
                        tooltip: 'toolsInCall'.tr(),
                        icon: Badge.count(
                          count: toolParticipants.length,
                          child: const Icon(Symbols.terminal, size: 20),
                        ),
                        visualDensity: VisualDensity.compact,
                      ),
                    if (multiViewDesktopEnabled)
                      ValueListenableBuilder<bool>(
                        valueListenable:
                            CallOverlayWindowController.instance.isOpenNotifier,
                        builder: (context, isOpen, _) => IconButton(
                          onPressed: () => unawaited(
                            CallOverlayWindowController.instance.toggle(),
                          ),
                          tooltip: isOpen
                              ? 'callOverlayHide'.tr()
                              : 'callOverlayShow'.tr(),
                          icon: Icon(
                            Symbols.picture_in_picture_alt,
                            size: 20,
                            color: isOpen
                                ? Theme.of(context).colorScheme.primary
                                : null,
                          ),
                          visualDensity: VisualDensity.compact,
                        ),
                      ),
                    IconButton(
                      onPressed: inviteToCall,
                      tooltip: 'inviteToCall'.tr(),
                      icon: const Icon(Symbols.person_add, size: 20),
                      visualDensity: VisualDensity.compact,
                    ),
                  ],
                ),
              ),
              // Reconnection is a state of the session, not of the chrome: the
              // banner stays put while the controls are hidden so the reason
              // for the silence is always visible.
              Positioned(
                top: statusTop + kCallHeaderBandHeight + SolSpace.sm,
                left: kCallChromeGutter,
                right: kCallChromeGutter,
                child: IgnorePointer(
                  ignoring: !showReconnectBanner,
                  child: AnimatedOpacity(
                    duration: const Duration(milliseconds: 180),
                    opacity: showReconnectBanner ? 1 : 0,
                    child: Center(
                      child: CallStatusPill(
                        loading: true,
                        message: callState.reconnectAttempt > 0
                            ? 'Reconnecting... (${callState.reconnectAttempt}/${CallNotifier.maxReconnectAttempts})'
                            : 'Reconnecting...',
                      ),
                    ),
                  ),
                ),
              ),
              // Floating preview for new chat messages arriving while the call
              // is full screen (separate desktop CallWindow does not render
              // CallScreen and is intentionally excluded).
              if (unreadMessages.value.isNotEmpty)
                AnimatedPositioned(
                  duration: const Duration(milliseconds: 220),
                  curve: Curves.easeOutCubic,
                  left: kCallChromeGutter,
                  right: kCallChromeGutter,
                  bottom: controlsVisible.value
                      ? mediaQuery.padding.bottom +
                            kCallControlsHeight +
                            SolSpace.xs
                      : mediaQuery.padding.bottom + SolSpace.lg,
                  child: IgnorePointer(
                    ignoring: !previewVisible.value,
                    child: AnimatedOpacity(
                      duration: const Duration(milliseconds: 180),
                      opacity: previewVisible.value ? 1 : 0,
                      child: Center(
                        child: ConstrainedBox(
                          constraints: const BoxConstraints(maxWidth: 440),
                          child: _CallMessagePreviewBanner(
                            message: unreadMessages.value.last,
                            unreadCount: unreadMessages.value.length,
                            onOpenChat: () => context.router.maybePop(),
                            onDismiss: () {
                              previewTimerRef.value?.cancel();
                              previewVisible.value = false;
                            },
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              // The controls are not wrapped in a surface: they are the only
              // actions on the page and the tiles already carry their own
              // contrast, so a capsule around them would be a second frame
              // around the same row.
              AnimatedPositioned(
                duration: const Duration(milliseconds: 180),
                curve: Curves.easeOutCubic,
                bottom: controlsVisible.value
                    ? 0
                    : -(mediaQuery.padding.bottom + kCallControlsHeight),
                left: 0,
                right: 0,
                child: Padding(
                  padding: EdgeInsets.only(
                    left: kCallChromeGutter,
                    right: kCallChromeGutter,
                    top: SolSpace.md,
                    bottom: mediaQuery.padding.bottom + SolSpace.lg,
                  ),
                  child: const Center(
                    child: CallControlsBar(
                      popOnLeaves: true,
                      showViewToggle: false,
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

String _formatCallMessagePreview(SnChatMessage message) {
  if (message.deletedAt != null) {
    return 'messageDeleted'.tr();
  }
  if (message.meta['redirect'] is Map) {
    return 'Forwarded a message';
  }
  final resolved = resolveE2eeDisplayContentForMessage(message);
  final text = resolved.content?.trim() ?? '';
  final attachmentCount = message.attachments.length;
  final attachmentLabel = attachmentCount == 1
      ? 'Attachment'
      : '$attachmentCount attachments';

  if (text.isNotEmpty && attachmentCount > 0) {
    return '$text • $attachmentLabel';
  }
  if (text.isNotEmpty) {
    return text;
  }
  if (attachmentCount > 0) {
    return attachmentLabel;
  }
  return 'New message';
}

class _CallMessagePreviewBanner extends StatelessWidget {
  final SnChatMessage message;
  final int unreadCount;
  final VoidCallback onOpenChat;
  final VoidCallback onDismiss;

  const _CallMessagePreviewBanner({
    required this.message,
    required this.unreadCount,
    required this.onOpenChat,
    required this.onDismiss,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final senderName = message.sender.nick?.isNotEmpty == true
        ? message.sender.nick!
        : message.sender.account.nick;
    final preview = _formatCallMessagePreview(message);

    return PillSurface(
      t: 1.0,
      radius: SolRadius.cardRadius,
      contentPadding: EdgeInsets.zero,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onOpenChat,
          borderRadius: SolRadius.cardRadius,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(
              SolSpace.md,
              SolSpace.sm,
              SolSpace.xs,
              SolSpace.sm,
            ),
            child: Row(
              children: [
                ProfilePictureWidget(
                  file: message.sender.account.profile.picture,
                  fallbackName: senderName,
                  radius: 16,
                ),
                const Gap(SolSpace.sm),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              senderName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelMedium?.copyWith(
                                fontWeight: FontWeight.w600,
                                color: colorScheme.onSurface,
                              ),
                            ),
                          ),
                          if (unreadCount > 1) ...[
                            const Gap(SolSpace.xs),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 1,
                              ),
                              decoration: BoxDecoration(
                                color: colorScheme.primaryContainer,
                                borderRadius: SolRadius.pillRadius,
                              ),
                              child: Text(
                                '$unreadCount',
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.onPrimaryContainer,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                          ],
                        ],
                      ),
                      Text(
                        preview,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  onPressed: onDismiss,
                  tooltip: 'close'.tr(),
                  visualDensity: VisualDensity.compact,
                  icon: Icon(
                    Symbols.close,
                    size: 18,
                    color: colorScheme.onSurfaceVariant,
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

/// The call's failure placeholder.
///
/// Shown in the stage's own area, so the header pill keeps describing which
/// call failed and the retry stays the single next action.
class _CallErrorState extends StatelessWidget {
  final String error;
  final VoidCallback onRetry;

  const _CallErrorState({required this.error, required this.onRetry});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Center(
      child: Padding(
        padding: const EdgeInsets.all(SolSpace.xxl),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 360),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Symbols.error_outline, size: 40, color: colorScheme.error),
              const Gap(SolSpace.md),
              Text(
                error,
                textAlign: TextAlign.center,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              const Gap(SolSpace.lg),
              FilledButton.tonalIcon(
                onPressed: onRetry,
                icon: const Icon(Symbols.refresh),
                label: Text('retry'.tr()),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
