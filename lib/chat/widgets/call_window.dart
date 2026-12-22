import 'dart:async';
import 'dart:convert';
import 'dart:io' show Platform;
import 'package:island/core/desktop_multiview.dart';
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:flutter/material.dart' as legacy_material;
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/widgets/call_chrome.dart';
import 'package:island/chat/widgets/call_content.dart';
import 'package:island/chat/widgets/call_invite_sheet.dart';
import 'package:island/chat/widgets/call_overlay.dart' show CallControlsBar;
import 'package:island/chat/widgets/call_overlay_window.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/core/multiview/multiview.dart' as mvd;
import 'package:logging/logging.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

// ── Args / Channel ──────────────────────────────────────────────────────────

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

class CallWindowArgs {
  final String roomId;
  final String? roomName;
  final bool cameraEnabled;
  final bool microphoneEnabled;

  const CallWindowArgs({
    required this.roomId,
    this.roomName,
    this.cameraEnabled = false,
    this.microphoneEnabled = true,
  });

  factory CallWindowArgs.fromJson(Map<String, dynamic> json) => CallWindowArgs(
    roomId: json['roomId'] as String,
    roomName: json['roomName'] as String?,
    cameraEnabled: json['cameraEnabled'] as bool? ?? false,
    microphoneEnabled: json['microphoneEnabled'] as bool? ?? true,
  );

  Map<String, dynamic> toJson() => {
    'roomId': roomId,
    'roomName': roomName,
    'cameraEnabled': cameraEnabled,
    'microphoneEnabled': microphoneEnabled,
  };
  String encode() => jsonEncode(toJson());
  static CallWindowArgs decode(String raw) =>
      CallWindowArgs.fromJson(jsonDecode(raw) as Map<String, dynamic>);
}

/// Keeps a single native call window open at a time.
int? _callWindowViewId;

/// Reactive state indicating whether the external native call window is open.
final ValueNotifier<bool> callWindowOpenNotifier = ValueNotifier<bool>(false);

Future<int> createCallWindow(
  SnChatRoom room, {
  bool cameraEnabled = false,
  bool microphoneEnabled = true,
}) async {
  if (!multiViewDesktopEnabled) return -1;

  final existingId = _callWindowViewId;
  if (existingId != null) {
    try {
      final existing = mvd.MultiViewDesktop.fromId(existingId);
      existing.show();
      existing.focus();
      return existingId;
    } catch (_) {
      _callWindowViewId = null;
      callWindowOpenNotifier.value = false;
    }
  }

  final args = CallWindowArgs(
    roomId: room.id,
    roomName: room.name,
    cameraEnabled: cameraEnabled,
    microphoneEnabled: microphoneEnabled,
  );

  final prefs = await SharedPreferences.getInstance();
  final savedSize = _readCallWindowSize(prefs);
  final usesCustomFrame = Platform.isMacOS;
  final id = await mvd.openWindow(
    (context, viewId) => SecondaryWindowScope(
      viewId: viewId,
      child: CallWindowApp(args: args),
    ),
    options: mvd.WindowOptions(
      size: savedSize,
      minimumSize: const Size(720, 520),
      maximumSize: const Size(1200, 900),
      alwaysOnTop: false,
      alignment: Alignment.center,
      backgroundColor: usesCustomFrame
          ? Colors.transparent
          : const Color(0xFF111318),
      title: 'Call - ${args.roomName ?? args.roomId}',
      titleBarStyle: usesCustomFrame
          ? mvd.TitleBarStyle.hidden
          : mvd.TitleBarStyle.normal,
      windowButtonVisibility: true,
      shellOverrides: const mvd.ViewShellOverrides(
        appearance: mvd.AppShellPatch(debugShowCheckedModeBanner: false),
      ),
    ),
  );
  _callWindowViewId = id;
  desktopSetWindowTitleBarStyle(id, !usesCustomFrame);
  callWindowOpenNotifier.value = true;
  Logger.root.info('[CallWindow] Created call window for room ${room.id}');
  return id;
}

/// Called by the app window observer when a native window is disposed.
void handleCallWindowClosed(int viewId) {
  if (_callWindowViewId == viewId) {
    _callWindowViewId = null;
    if (callWindowOpenNotifier.value) {
      callWindowOpenNotifier.value = false;
    }
  }
}

Size _readCallWindowSize(SharedPreferences prefs) {
  const fallback = Size(1100, 760);
  final saved = prefs.getString('callWindowSize');
  if (saved == null) return fallback;
  try {
    final parts = saved.split(',');
    if (parts.length == 2) {
      return Size(double.parse(parts[0]), double.parse(parts[1]));
    }
  } catch (_) {}
  return fallback;
}

// ── App ─────────────────────────────────────────────────────────────────────

class CallWindowApp extends HookConsumerWidget {
  final CallWindowArgs args;
  const CallWindowApp({super.key, required this.args});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = ref.watch(themeProvider);
    final settings = ref.watch(appSettingsProvider);

    ThemeMode getThemeMode() {
      switch (settings.themeMode ?? 'system') {
        case 'light':
          return ThemeMode.light;
        case 'dark':
          return ThemeMode.dark;
        default:
          return ThemeMode.system;
      }
    }

    final overlayKey = useMemoized(() => GlobalKey<OverlayState>());

    return EasyLocalization(
      supportedLocales: const [
        Locale('en', 'US'),
        Locale('zh', 'CN'),
        Locale('zh', 'TW'),
        Locale('zh', 'OG'),
        Locale('ja', 'JP'),
        Locale('ko', 'KR'),
        Locale('es', 'ES'),
      ],
      path: 'assets/i18n',
      fallbackLocale: const Locale('en', 'US'),
      useFallbackTranslations: true,
      child: Builder(
        builder: (context) => MaterialApp(
          title: 'Call - ${args.roomName ?? args.roomId}',
          debugShowCheckedModeBanner: false,
          theme: theme.light,
          darkTheme: theme.dark,
          themeMode: getThemeMode(),
          supportedLocales: context.supportedLocales,
          locale: context.locale,
          localizationsDelegates: [
            ...context.localizationDelegates,
            ...material_ui.GlobalMaterialLocalizations.delegates,
            flutter_localizations.GlobalMaterialLocalizations.delegate,
            flutter_localizations.GlobalCupertinoLocalizations.delegate,
          ],
          builder: (context, child) {
            // ignore: deprecated_member_use
            return MaterialUiCompatibilityBridge(
              child: legacy_material.Material(
                type: legacy_material.MaterialType.transparency,
                child: Overlay(
                  key: overlayKey,
                  initialEntries: [
                    OverlayEntry(
                      builder: (_) => child ?? const SizedBox.shrink(),
                    ),
                  ],
                ),
              ),
            );
          },
          home: _CallWindowHome(args: args),
        ),
      ),
    );
  }
}

// ── Home ────────────────────────────────────────────────────────────────────

class _CallWindowHome extends HookConsumerWidget {
  final CallWindowArgs args;
  const _CallWindowHome({required this.args});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final apiClient = ref.watch(apiClientProvider);
    final callNotifier = ref.read(callProvider.notifier);
    final chatRoom = useState<SnChatRoom?>(null);
    final joinError = useState<String?>(null);

    // Join the call immediately while fetching room metadata in parallel.
    useEffect(() {
      if (multiViewDesktopEnabled) {
        try {
          final win = mvd.MultiViewDesktop.of(context);
          win.setAlwaysOnTop(false);
          win.setPreventClose(true);
          win.setResizable(true);
          win.setMaximizable(false);
        } catch (e) {
          Logger.root.warning('[CallWindow] window setup failed: $e');
        }
      }

      final now = DateTime.now();
      final stubRoom = SnChatRoom(
        id: args.roomId,
        name: args.roomName,
        description: null,
        type: 0,
        picture: null,
        background: null,
        realmId: null,
        accountId: null,
        realm: null,
        createdAt: now,
        updatedAt: now,
        deletedAt: null,
        members: null,
      );

      // The call state is shared with the main window now. Re-entering the
      // window attaches to an already-live session instead of negotiating a
      // second join.
      final attachedRoom = callNotifier.room;
      final alreadyAttached =
          callNotifier.roomId == args.roomId &&
          attachedRoom != null &&
          !attachedRoom.isDisposed;
      if (!alreadyAttached) {
        unawaited(() async {
          try {
            await callNotifier.joinRoom(
              stubRoom,
              cameraEnabled: args.cameraEnabled,
              microphoneEnabled: args.microphoneEnabled,
            );
          } catch (e) {
            Logger.root.severe('[CallWindow] Failed to join: $e');
            joinError.value = e.toString();
          }
        }());
      }

      unawaited(() async {
        try {
          final resp = await apiClient.get('/messager/chat/${args.roomId}');
          var room = SnChatRoom.fromJson(resp.data);
          if (room.members == null || room.members!.isEmpty) {
            try {
              final membersResp = await apiClient.get(
                '/messager/chat/${args.roomId}/members',
                queryParameters: {'take': '100', 'withStatus': 'true'},
              );
              final members = (membersResp.data as List)
                  .map((e) => SnChatMember.fromJson(e as Map<String, dynamic>))
                  .toList();
              room = room.copyWith(members: members);
            } catch (_) {}
          }
          chatRoom.value = room;
        } catch (e) {
          Logger.root.warning('[CallWindow] Failed to fetch room details: $e');
        }
      }());

      if (!multiViewDesktopEnabled) return null;

      int? viewId;
      _CallWindowListener? listener;
      try {
        viewId = mvd.MultiViewDesktop.getIdByContext(context);
        listener = _CallWindowListener(notifier: callNotifier, viewId: viewId);
        mvd.MultiViewDesktop.addListenerForView(viewId, listener);
      } catch (e) {
        Logger.root.warning('[CallWindow] listener setup failed: $e');
      }
      return () {
        if (viewId != null && listener != null) {
          mvd.MultiViewDesktop.removeListenerForView(viewId, listener);
        }
      };
    }, []);

    useEffect(() {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
      return null;
    }, []);

    // Auto-close when call disconnects
    useEffect(() {
      final sub = ref.listenManual(callProvider, (prev, next) {
        if (prev != null &&
            prev.isConnected &&
            !next.isConnected &&
            (prev.hasJoined || next.hasJoined)) {
          _closeWindow(context);
        }
      });
      return sub.close;
    }, []);

    final userInfo = ref.watch(userInfoProvider).value;
    final callError = ref.watch(callProvider.select((s) => s.error));
    final effectiveError = joinError.value ?? callError;
    final roomForTitle = chatRoom.value;
    final roomTitle =
        roomForTitle?.name ??
        args.roomName ??
        (roomForTitle?.members ?? [])
            .where((m) => m.accountId != userInfo?.id)
            .map((m) => m.nick ?? m.account.nick)
            .firstOrNull ??
        'Call';

    return Material(
      color: Theme.of(context).colorScheme.surface,
      child: Column(
        crossAxisAlignment: .stretch,
        children: [
          // ── Title bar (matches main app WindowScaffold) ──
          _TitleBar(title: roomTitle),
          // ── Call body ──
          Expanded(
            child: effectiveError != null
                ? Center(
                    child: Padding(
                      padding: const EdgeInsets.all(24),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Symbols.error_outline,
                            size: 48,
                            color: Theme.of(context).colorScheme.error,
                          ),
                          const SizedBox(height: 8),
                          Text(effectiveError, textAlign: TextAlign.center),
                          const SizedBox(height: 12),
                          Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              FilledButton.tonal(
                                onPressed: () {
                                  joinError.value = null;
                                  final room =
                                      chatRoom.value ??
                                      SnChatRoom(
                                        id: args.roomId,
                                        name: args.roomName,
                                        description: null,
                                        type: 0,
                                        picture: null,
                                        background: null,
                                        realmId: null,
                                        accountId: null,
                                        realm: null,
                                        createdAt: DateTime.now(),
                                        updatedAt: DateTime.now(),
                                        deletedAt: null,
                                        members: null,
                                      );
                                  unawaited(
                                    callNotifier.joinRoom(
                                      room,
                                      cameraEnabled: args.cameraEnabled,
                                      microphoneEnabled: args.microphoneEnabled,
                                    ),
                                  );
                                },
                                child: const Text('Retry'),
                              ),
                              const SizedBox(width: 8),
                              OutlinedButton(
                                onPressed: () => _closeWindow(context),
                                child: const Text('Close'),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  )
                : _CallBody(args: args, chatRoom: chatRoom),
          ),
        ],
      ),
    );
  }
}

// ── Title bar ───────────────────────────────────────────────────────────────

class _TitleBar extends StatelessWidget {
  final String title;
  const _TitleBar({required this.title});

  @override
  Widget build(BuildContext context) {
    // Linux and Windows use the native frame configured during startup.
    // Keeping a second Flutter title bar there leaves no reliable close
    // affordance when the native frame is hidden.
    if (!Platform.isMacOS) return const SizedBox.shrink();

    final content = Container(
      height: 32,
      color: Theme.of(context).colorScheme.surfaceContainer,
      alignment: Alignment.center,
      child: Text(
        title,
        textAlign: TextAlign.center,
        style: TextStyle(
          color: Theme.of(context).colorScheme.onSurface,
          fontSize: 12,
        ),
      ),
    );
    if (!multiViewDesktopEnabled) return content;
    return mvd.DragToMoveArea(child: content);
  }
}

// ── Call body (in-call overlay + content + controls) ─────────────────────────

class _CallBody extends HookConsumerWidget {
  final CallWindowArgs args;
  final ValueNotifier<SnChatRoom?> chatRoom;
  const _CallBody({required this.args, required this.chatRoom});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final callState = ref.watch(callProvider);
    ref.watch(callProvider.select((state) => state.participantSyncVersion));
    final controlsVisible = useState(true);
    final mediaQuery = MediaQuery.of(context);
    final topOverlayInset = controlsVisible.value ? kCallHeaderBandHeight : 0.0;
    final bottomOverlayInset = controlsVisible.value
        ? mediaQuery.padding.bottom + kCallControlsHeight
        : 0.0;
    final toolParticipants = ref
        .read(callProvider.notifier)
        .participants
        .where(isToolCallParticipant)
        .toList();

    final showDuration =
        (callState.isConnected ||
            (!callState.isReconnecting && callState.hasJoined)) &&
        callState.joinedAt != null;
    final statusText = callState.isReconnecting ? 'Reconnecting' : 'Connecting';

    final userInfo = ref.watch(userInfoProvider).value;
    final roomForTitle = chatRoom.value;
    final roomTitle =
        roomForTitle?.name ??
        args.roomName ??
        (roomForTitle?.members ?? [])
            .where((m) => m.accountId != userInfo?.id)
            .map((m) => m.nick ?? m.account.nick)
            .firstOrNull ??
        'Call';

    final stageColor = Theme.of(context).colorScheme.surface;

    return Material(
      color: stageColor,
      child: GestureDetector(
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
                child: const CallContent(),
              ),
            ),
            AnimatedPositioned(
              duration: const Duration(milliseconds: 180),
              curve: Curves.easeOutCubic,
              top: controlsVisible.value ? 0 : -kCallHeaderBandHeight,
              left: 0,
              right: 0,
              child: CallHeaderPill(
                // The window has an OS title bar of its own, so the capsule
                // only carries the session state, not a second leave action.
                statusTop: 0,
                title: roomTitle,
                status: statusText,
                statusWidget: showDuration
                    ? CallDurationText(joinedAt: callState.joinedAt)
                    : null,
                actions: [
                  IconButton(
                    onPressed: () =>
                        ref.read(callProvider.notifier).toggleViewMode(),
                    tooltip: callState.viewMode == ViewMode.grid
                        ? 'Stage view'
                        : 'Grid view',
                    icon: Icon(
                      callState.viewMode == ViewMode.grid
                          ? Symbols.view_list
                          : Symbols.grid_view,
                      size: 20,
                    ),
                    visualDensity: VisualDensity.compact,
                  ),
                  if (toolParticipants.isNotEmpty)
                    IconButton(
                      onPressed: () =>
                          showToolParticipantsSheet(context, toolParticipants),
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
                    onPressed: () => _doInvite(context, ref, chatRoom.value),
                    tooltip: 'inviteToCall'.tr(),
                    icon: const Icon(Symbols.person_add, size: 20),
                    visualDensity: VisualDensity.compact,
                  ),
                ],
              ),
            ),
            AnimatedPositioned(
              duration: const Duration(milliseconds: 180),
              curve: Curves.easeOutCubic,
              bottom: controlsVisible.value ? 0 : -kCallControlsHeight,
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
                    showSpeakerToggle: false,
                    showViewToggle: false,
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _doInvite(
    BuildContext context,
    WidgetRef ref,
    SnChatRoom? room,
  ) async {
    if (room == null) return;
    final apiClient = ref.read(apiClientProvider);
    final currentUserId = ref.read(userInfoProvider).value?.id;
    final callNotifier = ref.read(callProvider.notifier);
    var members = room.members ?? const <SnChatMember>[];

    // Fetch members if not available
    if (members.isEmpty) {
      try {
        final resp = await apiClient.get(
          '/messager/chat/${room.id}/members',
          queryParameters: {'take': '100', 'withStatus': 'true'},
        );
        members = (resp.data as List)
            .map((e) => SnChatMember.fromJson(e as Map<String, dynamic>))
            .toList();
      } catch (_) {}
    }

    final candidates = members.where((m) {
      if (m.joinedAt == null) return false;
      if (m.accountId == currentUserId) return false;
      return !_isMemberAlreadyInCall(m, callNotifier.participants);
    }).toList();

    if (candidates.isEmpty) {
      showErrorAlert('noMembersToInvite'.tr());
      return;
    }

    if (!context.mounted) return;
    final target = await showModalBottomSheet<SnChatMember>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      builder: (ctx) => CallInviteSheet(candidates: candidates),
    );
    if (target == null) return;
    try {
      await apiClient.post(
        '/messager/chat/realtime/${room.id}/invite/${target.accountId}',
      );
      showSnackBar(
        'inviteSentTo'.tr(args: [target.nick ?? target.account.nick]),
      );
    } catch (e) {
      showErrorAlert(e);
    }
  }
}

// ── Listener ────────────────────────────────────────────────────────────────

Future<void> _closeWindow(BuildContext context) async {
  if (!multiViewDesktopEnabled) return;
  try {
    final win = mvd.MultiViewDesktop.of(context);
    try {
      final size = win.getSize();
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString('callWindowSize', '${size.width},${size.height}');
    } catch (_) {}
    win.setPreventClose(false);
    await win.closeWindow();
  } catch (e) {
    Logger.root.warning('[CallWindow] Failed to close window: $e');
  }
}

class _CallWindowListener implements mvd.WindowListenerCallbacks {
  final CallNotifier notifier;
  final int viewId;
  bool _closed = false;

  _CallWindowListener({required this.notifier, required this.viewId});

  @override
  FutureOr<bool> onWindowClose() async {
    if (_closed) return true;
    _closed = true;
    try {
      final size = mvd.MultiViewDesktop.fromId(viewId).getSize();
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString('callWindowSize', '${size.width},${size.height}');
    } catch (_) {}
    // The call state is shared with the main window, so leaving here also
    // updates the main window's call dock.
    unawaited(notifier.leave());
    try {
      final win = mvd.MultiViewDesktop.fromId(viewId);
      win.setPreventClose(false);
      unawaited(win.closeWindow());
    } catch (_) {}
    return true;
  }

  @override
  void onWindowFocus() {}

  @override
  void onWindowBlur() {}

  @override
  void onWindowMaximize() {}

  @override
  void onWindowUnmaximize() {}

  @override
  void onWindowMinimize() {}

  @override
  void onWindowRestore() {}

  @override
  void onWindowResize() {}

  @override
  void onWindowResized() {}

  @override
  void onWindowMove() {}

  @override
  void onWindowMoved() {}

  @override
  void onWindowEnterFullScreen() {}

  @override
  void onWindowLeaveFullScreen() {}

  @override
  void onWindowEvent(String eventName) {}
}
