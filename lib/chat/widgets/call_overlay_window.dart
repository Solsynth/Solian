import 'dart:async';
import 'dart:io' show Platform;

import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart' as legacy_material;
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/pods/call_participants.dart';
import 'package:island/chat/widgets/call_button.dart'
    show activeCallParticipantCountProvider;
import 'package:island/chat/widgets/call_chrome.dart';
import 'package:island/chat/widgets/call_content.dart'
    show isToolCallParticipant;
import 'package:island/chat/widgets/call_overlay.dart' show pushCallScreenOnce;
import 'package:island/chat/widgets/call_window.dart' show createCallWindow;
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_overlay_passthrough.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/theme.dart';
import 'package:island/drive/widgets/cloud_files.dart'
    show ProfilePictureWidget;
import 'package:livekit_client/livekit_client.dart' as lk;
import 'package:logging/logging.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart' hide GlobalMaterialLocalizations;
import 'package:material_ui/material_ui.dart'
    as material_ui
    show GlobalMaterialLocalizations;
import 'package:island/core/multiview/multiview.dart' as mvd;
import 'package:shared_preferences/shared_preferences.dart';

const String _kCallOverlayPosPrefKey = 'callOverlayWindowPosition';
const String _kCallOverlaySizePrefKey = 'callOverlayWindowSize';
const Size _kOverlayDefaultSize = Size(260, 340);
const Size _kOverlayMinSize = Size(180, 108);
const Size _kOverlayMaxSize = Size(960, 800);

/// Decides whether the overlay should lay out participants vertically or
/// horizontally based on the current window dimensions.
Axis resolveCallOverlayAxis(Size size) {
  if (size.width > size.height * 1.15) {
    return Axis.horizontal;
  }
  return Axis.vertical;
}

/// Manages a single frameless, always-on-top desktop call overlay window via
/// `multiview_desktop`.
///
/// Designed for streaming and screen recording: at rest the window is fully
/// transparent with only floating speaker avatars and name pills. Hovering
/// reveals the window frame, drag/resize handles, and quick call controls.
class CallOverlayWindowController {
  CallOverlayWindowController._();

  static final CallOverlayWindowController instance =
      CallOverlayWindowController._();

  int? _windowId;
  bool _opening = false;
  _CallOverlayWindowListener? _listener;
  final OverlayHitTestRegistry _hitTestRegistry = OverlayHitTestRegistry();
  DesktopOverlayPassthroughController? _passthrough;

  /// Reactive state for UI buttons (e.g. CallDock / CallScreen / CallWindow)
  /// to reflect whether the desktop overlay window is currently open.
  final ValueNotifier<bool> isOpenNotifier = ValueNotifier<bool>(false);

  bool get isOpen => _windowId != null;

  Future<int> open() async {
    if (!multiViewDesktopEnabled || !isMultiViewDesktopSupported) return -1;

    final existingId = _windowId;
    if (existingId != null) {
      try {
        final existing = mvd.MultiViewDesktop.fromId(existingId);
        existing.show();
        return existingId;
      } catch (_) {
        _clearWindowState();
      }
    }

    if (_opening) return _windowId ?? -1;
    _opening = true;

    try {
      final prefs = await SharedPreferences.getInstance();
      final savedSize = _readSavedSize(prefs) ?? _kOverlayDefaultSize;
      final id = await mvd.openWindow(
        (context, viewId) => SecondaryWindowScope(
          viewId: viewId,
          child: CallOverlayWindowApp(
            viewId: viewId,
            hitTestRegistry: _hitTestRegistry,
          ),
        ),
        options: mvd.WindowOptions(
          size: savedSize,
          minimumSize: _kOverlayMinSize,
          maximumSize: _kOverlayMaxSize,
          alwaysOnTop: true,
          alignment: Alignment.topLeft,
          backgroundColor: Colors.transparent,
          title: 'Call Overlay',
          titleBarStyle: mvd.TitleBarStyle.hidden,
          windowButtonVisibility: false,
          shellOverrides: const mvd.ViewShellOverrides(
            appearance: mvd.AppShellPatch(debugShowCheckedModeBanner: false),
          ),
        ),
      );
      _windowId = id;
      desktopSetWindowTitleBarStyle(id, false, windowButtonVisibility: false);
      isOpenNotifier.value = true;
      _configureWindow(id);
      _passthrough?.dispose();
      _passthrough = DesktopOverlayPassthroughController(
        viewId: id,
        registry: _hitTestRegistry,
      )..start();
      _attachListener(id);
      unawaited(_positionWindow(id, prefs));
      Logger.root.info('[CallOverlayWindow] Opened desktop overlay window $id');
      return id;
    } catch (e) {
      Logger.root.warning('[CallOverlayWindow] Failed to open overlay: $e');
      return -1;
    } finally {
      _opening = false;
    }
  }

  Future<void> toggle() async {
    if (isOpen) {
      await close();
    } else {
      await open();
    }
  }

  Future<void> close() async {
    final id = _windowId;
    if (id == null) return;
    await _saveWindowBounds(id);
    _clearWindowState();
    try {
      await mvd.MultiViewDesktop.fromId(id).closeWindow();
    } catch (e) {
      Logger.root.warning('[CallOverlayWindow] Failed to close overlay: $e');
    }
  }

  /// Persists the current overlay window position and size.
  Future<void> saveBounds() async {
    final id = _windowId;
    if (id == null) return;
    await _saveWindowBounds(id);
  }

  /// Called by [SolianWindowObserver] when a native window is disposed.
  void handleWindowClosed(int viewId) {
    if (_windowId != viewId) return;
    _clearWindowState();
  }

  void _clearWindowState() {
    _passthrough?.dispose();
    _passthrough = null;
    _hitTestRegistry.clear();
    final id = _windowId;
    final listener = _listener;
    if (id != null && listener != null) {
      try {
        mvd.MultiViewDesktop.removeListenerForView(id, listener);
      } catch (_) {}
    }
    _listener = null;
    _windowId = null;
    if (isOpenNotifier.value) {
      isOpenNotifier.value = false;
    }
  }

  void _configureWindow(int id) {
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      win.setAlwaysOnTop(true);
      win.setResizable(true);
      win.setMaximizable(false);
      win.setMinimizable(false);
      win.setHasShadow(false);
      if (Platform.isMacOS) {
        win.macos.setVisibleOnAllWorkspaces(true, visibleOnFullScreen: true);
        win.macos.hideFromCollection(true);
      } else {
        // On macOS, hideCurrentAppTabFromTaskbar switches the whole process
        // to NSApplication.ActivationPolicy.accessory (hiding the Dock icon
        // and menu bar). Windows/Linux hide only this window's taskbar tab.
        win.hideCurrentAppTabFromTaskbar(true);
      }
    } catch (e) {
      Logger.root.warning(
        '[CallOverlayWindow] Failed to configure overlay window: $e',
      );
    }
  }

  void _attachListener(int id) {
    try {
      final listener = _CallOverlayWindowListener(
        viewId: id,
        onBoundsChanged: () => unawaited(_saveWindowBounds(id)),
      );
      _listener = listener;
      mvd.MultiViewDesktop.addListenerForView(id, listener);
    } catch (e) {
      Logger.root.warning(
        '[CallOverlayWindow] Failed to attach window listener: $e',
      );
    }
  }

  Future<void> _positionWindow(int id, SharedPreferences prefs) async {
    try {
      final win = mvd.MultiViewDesktop.fromId(id);
      final rect = mvd.MultiViewDesktop.screen.primary().visibleRect;
      final size = win.getSize();
      const edgeMargin = 20.0;

      final saved = _readSavedPosition(prefs);
      final target = saved != null
          ? Offset(
              saved.dx
                  .clamp(
                    rect.left,
                    (rect.right - size.width).clamp(rect.left, rect.right),
                  )
                  .toDouble(),
              saved.dy
                  .clamp(
                    rect.top,
                    (rect.bottom - size.height).clamp(rect.top, rect.bottom),
                  )
                  .toDouble(),
            )
          : Offset(rect.left + edgeMargin, rect.top + edgeMargin);
      await win.setPosition(target);
    } catch (e) {
      Logger.root.fine('[CallOverlayWindow] Failed to position overlay: $e');
    }
  }

  Future<void> _saveWindowBounds(int id) async {
    try {
      final bounds = mvd.MultiViewDesktop.fromId(id).getBounds();
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(
        _kCallOverlayPosPrefKey,
        '${bounds.left},${bounds.top}',
      );
      await prefs.setString(
        _kCallOverlaySizePrefKey,
        '${bounds.width},${bounds.height}',
      );
    } catch (_) {}
  }

  Offset? _readSavedPosition(SharedPreferences prefs) {
    final raw = prefs.getString(_kCallOverlayPosPrefKey);
    if (raw == null) return null;
    final parts = raw.split(',');
    if (parts.length != 2) return null;
    final dx = double.tryParse(parts[0]);
    final dy = double.tryParse(parts[1]);
    if (dx == null || dy == null) return null;
    return Offset(dx, dy);
  }

  Size? _readSavedSize(SharedPreferences prefs) {
    final raw = prefs.getString(_kCallOverlaySizePrefKey);
    if (raw == null) return null;
    final parts = raw.split(',');
    if (parts.length != 2) return null;
    final w = double.tryParse(parts[0]);
    final h = double.tryParse(parts[1]);
    if (w == null || h == null) return null;
    return Size(
      w.clamp(_kOverlayMinSize.width, _kOverlayMaxSize.width).toDouble(),
      h.clamp(_kOverlayMinSize.height, _kOverlayMaxSize.height).toDouble(),
    );
  }
}

class _CallOverlayWindowListener implements mvd.WindowListenerCallbacks {
  final int viewId;
  final VoidCallback onBoundsChanged;

  _CallOverlayWindowListener({
    required this.viewId,
    required this.onBoundsChanged,
  });

  @override
  FutureOr<bool> onWindowClose() => true;

  @override
  void onWindowMoved() => onBoundsChanged();

  @override
  void onWindowResized() => onBoundsChanged();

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
  void onWindowMove() {}

  @override
  void onWindowEnterFullScreen() {}

  @override
  void onWindowLeaveFullScreen() {}

  @override
  void onWindowEvent(String eventName) {}
}

/// Root widget for the native desktop call overlay window.
class CallOverlayWindowApp extends HookConsumerWidget {
  final int viewId;
  final OverlayHitTestRegistry? hitTestRegistry;

  const CallOverlayWindowApp({
    super.key,
    required this.viewId,
    this.hitTestRegistry,
  });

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
          title: 'callOverlay'.tr(),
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
          home: hitTestRegistry != null
              ? OverlayHitTestScope(
                  registry: hitTestRegistry!,
                  child: const DesktopCallOverlayBody(),
                )
              : const DesktopCallOverlayBody(),
        ),
      ),
    );
  }
}

/// Sort participants so active speakers appear first (loudest first),
/// followed by most recently spoken, then alphabetical.
List<CallParticipantLive> sortOverlayParticipants(
  List<CallParticipantLive> participants,
) {
  final sorted = List<CallParticipantLive>.of(participants);
  sorted.sort((a, b) {
    if (a.isSpeaking != b.isSpeaking) {
      return a.isSpeaking ? -1 : 1;
    }
    if (a.isSpeaking && b.isSpeaking) {
      final levelCmp = b.remoteParticipant.audioLevel.compareTo(
        a.remoteParticipant.audioLevel,
      );
      if (levelCmp != 0) return levelCmp;
    }
    final aTime = a.remoteParticipant.lastSpokeAt;
    final bTime = b.remoteParticipant.lastSpokeAt;
    if (aTime != null && bTime != null) {
      final timeCmp = bTime.compareTo(aTime);
      if (timeCmp != 0) return timeCmp;
    } else if (aTime != null) {
      return -1;
    } else if (bTime != null) {
      return 1;
    }
    final aName = a.participant.name.isNotEmpty
        ? a.participant.name
        : a.participant.identity;
    final bName = b.participant.name.isNotEmpty
        ? b.participant.name
        : b.participant.identity;
    return aName.toLowerCase().compareTo(bName.toLowerCase());
  });
  return sorted;
}

/// Transparent streamer/recording HUD rendered inside [CallOverlayWindowApp].
///
/// - At rest: completely transparent window with floating speaker avatars and
///   dark name pills.
/// - On hover: fades in a translucent frame, drag-to-move bar, resize handles,
///   room/duration info, speakers-only toggle, and quick call controls without
///   shifting participant positions.
/// - Responsive: switches automatically between a vertical list and a
///   horizontal strip as the user resizes the window.
class DesktopCallOverlayBody extends HookConsumerWidget {
  const DesktopCallOverlayBody({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isHovered = useState(false);
    final speakersOnly = useState(false);
    final hitTestRegistry = OverlayHitTestScope.maybeOf(context);

    useEffect(() {
      if (hitTestRegistry == null) return null;
      void onInteractiveChanged() {
        if (!hitTestRegistry.isInteractiveNotifier.value && isHovered.value) {
          hitTestRegistry.forceInteractive = false;
          isHovered.value = false;
        }
      }

      hitTestRegistry.isInteractiveNotifier.addListener(onInteractiveChanged);
      return () => hitTestRegistry.isInteractiveNotifier.removeListener(
        onInteractiveChanged,
      );
    }, [hitTestRegistry]);

    final callSlice = ref.watch(
      callProvider.select(
        (s) => (
          isConnected: s.isConnected,
          isReconnecting: s.isReconnecting,
          isMicrophoneEnabled: s.isMicrophoneEnabled,
          isCameraEnabled: s.isCameraEnabled,
          isScreenSharing: s.isScreenSharing,
          joinedAt: s.joinedAt,
          participantSyncVersion: s.participantSyncVersion,
        ),
      ),
    );
    final callNotifier = ref.read(callProvider.notifier);
    final userInfo = ref.watch(userInfoProvider).value;
    final useSeparateCallWindow = ref.watch(
      desktopUseSeparateCallWindowProvider,
    );
    final overlayOpacity = ref.watch(desktopCallOverlayOpacityProvider);
    final overlayScale = ref.watch(desktopCallOverlayScaleProvider);

    final participants = sortOverlayParticipants(
      callNotifier.participants
          .where((p) => !isToolCallParticipant(p))
          .toList(),
    );
    final topSpeaker = participants.where((p) => p.isSpeaking).firstOrNull;
    final topSpeakerAccount = topSpeaker == null
        ? null
        : ref
              .watch(
                callParticipantAccountProvider(topSpeaker.participant.identity),
              )
              .value;
    final currentSpeakerName = topSpeaker == null
        ? null
        : (topSpeakerAccount?.nick ??
              (topSpeaker.participant.name.isNotEmpty
                  ? topSpeaker.participant.name
                  : topSpeaker.participant.identity));
    final visibleList = speakersOnly.value
        ? participants.where((p) => p.isSpeaking).toList()
        : participants;

    final room = callNotifier.chatRoom;
    final roomTitle =
        room?.name ??
        (room?.members ?? const [])
            .where((m) => m.accountId != userInfo?.id)
            .map((m) => m.nick ?? m.account.nick)
            .firstOrNull ??
        'call'.tr();

    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    Future<void> openMainCall() async {
      final target = callNotifier.chatRoom;
      if (target == null) return;
      if (useSeparateCallWindow && multiViewDesktopEnabled) {
        await createCallWindow(target);
      } else {
        if (multiViewDesktopEnabled) {
          try {
            final main = mvd.MultiViewDesktop.main;
            main.show();
            main.focus();
          } catch (_) {}
        }
        await pushCallScreenOnce(ref, target);
      }
    }

    Future<void> leaveCall() async {
      final roomId = callNotifier.roomId;
      unawaited(callNotifier.leave());
      if (roomId != null && roomId.isNotEmpty) {
        ref.invalidate(activeCallParticipantCountProvider(roomId));
      }
      await CallOverlayWindowController.instance.close();
    }

    return MouseRegion(
      onEnter: (_) {
        hitTestRegistry?.forceInteractive = true;
        isHovered.value = true;
      },
      onExit: (_) {
        hitTestRegistry?.forceInteractive = false;
        isHovered.value = false;
      },
      child: LayoutBuilder(
        builder: (context, constraints) {
          final size = Size(constraints.maxWidth, constraints.maxHeight);
          final axis = resolveCallOverlayAxis(size);
          final isHorizontal = axis == Axis.horizontal;
          final isSlimHorizontal = isHorizontal && size.height < 148;
          final hovered = isHovered.value;

          final participantContent = visibleList.isEmpty
              ? (hovered
                    ? Center(
                        child: Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 12),
                          child: Text(
                            speakersOnly.value
                                ? 'callOverlayNoOneSpeaking'.tr()
                                : callSlice.isReconnecting
                                ? 'reconnecting'.tr()
                                : 'callOverlayWaiting'.tr(),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: Colors.white70,
                            ),
                          ),
                        ),
                      )
                    : const SizedBox.shrink())
              : ListView.separated(
                  scrollDirection: axis,
                  padding: EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: isSlimHorizontal ? 4 : 6,
                  ),
                  itemCount: visibleList.length,
                  separatorBuilder: (_, _) => SizedBox(
                    width: isHorizontal ? 10 : 0,
                    height: isHorizontal ? 0 : 8,
                  ),
                  itemBuilder: (context, index) {
                    return OverlayInteractiveRegion(
                      hitPadding: const EdgeInsets.all(4),
                      child: _StreamerParticipantBadge(
                        live: visibleList[index],
                        axis: axis,
                        slimHorizontal: isSlimHorizontal,
                        scale: overlayScale,
                        opacity: overlayOpacity,
                      ),
                    );
                  },
                );

          return Material(
            color: Colors.transparent,
            child: Stack(
              fit: StackFit.expand,
              children: [
                // Hover-only translucent window frame; controls live in a
                // Column above/below the participant list so they never
                // overlap avatars or video even while hovered.
                AnimatedContainer(
                  duration: const Duration(milliseconds: 160),
                  curve: Curves.easeOutCubic,
                  decoration: BoxDecoration(
                    color: hovered
                        ? const Color(0xFF111318).withValues(alpha: 0.72)
                        : Colors.transparent,
                    borderRadius: BorderRadius.circular(SolRadius.lg),
                    border: Border.all(
                      color: hovered
                          ? Colors.white.withValues(alpha: 0.22)
                          : Colors.transparent,
                      width: 1,
                    ),
                  ),
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(SolRadius.lg),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Padding(
                          padding: const EdgeInsets.fromLTRB(6, 6, 6, 0),
                          child: IgnorePointer(
                            ignoring: !hovered,
                            child: AnimatedOpacity(
                              duration: const Duration(milliseconds: 150),
                              opacity: hovered ? 1.0 : 0.0,
                              child: _OverlayHoverTopBar(
                                roomTitle: roomTitle,
                                currentSpeakerName: currentSpeakerName,
                                isConnected: callSlice.isConnected,
                                isReconnecting: callSlice.isReconnecting,
                                joinedAt: callSlice.joinedAt,
                                speakersOnly: speakersOnly.value,
                                showInlineCallControls: isSlimHorizontal,
                                isMicrophoneEnabled:
                                    callSlice.isMicrophoneEnabled,
                                isCameraEnabled: callSlice.isCameraEnabled,
                                onToggleSpeakersOnly: () =>
                                    speakersOnly.value = !speakersOnly.value,
                                onOpenCall: () => unawaited(openMainCall()),
                                onCloseOverlay: () => unawaited(
                                  CallOverlayWindowController.instance.close(),
                                ),
                                onToggleMicrophone: () =>
                                    unawaited(callNotifier.toggleMicrophone()),
                                onToggleCamera: () =>
                                    unawaited(callNotifier.toggleCamera()),
                                onLeave: () => unawaited(leaveCall()),
                                colorScheme: colorScheme,
                              ),
                            ),
                          ),
                        ),
                        Expanded(child: participantContent),
                        if (!isSlimHorizontal)
                          Padding(
                            padding: const EdgeInsets.fromLTRB(6, 0, 6, 6),
                            child: IgnorePointer(
                              ignoring: !hovered,
                              child: AnimatedOpacity(
                                duration: const Duration(milliseconds: 150),
                                opacity: hovered ? 1.0 : 0.0,
                                child: _OverlayHoverBottomBar(
                                  participantCount: participants.length,
                                  isMicrophoneEnabled:
                                      callSlice.isMicrophoneEnabled,
                                  isCameraEnabled: callSlice.isCameraEnabled,
                                  onToggleMicrophone: () => unawaited(
                                    callNotifier.toggleMicrophone(),
                                  ),
                                  onToggleCamera: () =>
                                      unawaited(callNotifier.toggleCamera()),
                                  onLeave: () => unawaited(leaveCall()),
                                ),
                              ),
                            ),
                          ),
                      ],
                    ),
                  ),
                ),

                // Native frameless resize edges & corner handles.
                if (multiViewDesktopEnabled) ..._buildResizeHandles(hovered),
              ],
            ),
          );
        },
      ),
    );
  }

  List<Widget> _buildResizeHandles(bool hovered) {
    const edgeThickness = 8.0;
    const cornerSize = 16.0;
    return [
      Positioned(
        left: 0,
        top: cornerSize,
        bottom: cornerSize,
        width: edgeThickness,
        child: const _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.left,
          cursor: SystemMouseCursors.resizeLeftRight,
        ),
      ),
      Positioned(
        right: 0,
        top: cornerSize,
        bottom: cornerSize,
        width: edgeThickness,
        child: const _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.right,
          cursor: SystemMouseCursors.resizeLeftRight,
        ),
      ),
      Positioned(
        top: 0,
        left: cornerSize,
        right: cornerSize,
        height: edgeThickness,
        child: const _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.top,
          cursor: SystemMouseCursors.resizeUpDown,
        ),
      ),
      Positioned(
        bottom: 0,
        left: cornerSize,
        right: cornerSize,
        height: edgeThickness,
        child: const _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.bottom,
          cursor: SystemMouseCursors.resizeUpDown,
        ),
      ),
      Positioned(
        right: 0,
        bottom: 0,
        width: cornerSize,
        height: cornerSize,
        child: _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.bottomRight,
          cursor: SystemMouseCursors.resizeUpLeftDownRight,
          child: AnimatedOpacity(
            duration: const Duration(milliseconds: 150),
            opacity: hovered ? 0.75 : 0.0,
            child: const Align(
              alignment: Alignment.bottomRight,
              child: Padding(
                padding: EdgeInsets.all(2),
                child: Icon(
                  Symbols.drag_handle,
                  size: 10,
                  color: Colors.white54,
                ),
              ),
            ),
          ),
        ),
      ),
      const Positioned(
        left: 0,
        bottom: 0,
        width: cornerSize,
        height: cornerSize,
        child: _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.bottomLeft,
          cursor: SystemMouseCursors.resizeUpRightDownLeft,
        ),
      ),
      const Positioned(
        left: 0,
        top: 0,
        width: cornerSize,
        height: cornerSize,
        child: _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.topLeft,
          cursor: SystemMouseCursors.resizeUpLeftDownRight,
        ),
      ),
      const Positioned(
        right: 0,
        top: 0,
        width: cornerSize,
        height: cornerSize,
        child: _OverlayResizeHandle(
          resizeEdge: mvd.ResizeEdge.topRight,
          cursor: SystemMouseCursors.resizeUpRightDownLeft,
        ),
      ),
    ];
  }
}

/// Cross-platform frameless window resize handle.
///
/// `multiview_desktop`'s native `startResizing` is a no-op on macOS, so on
/// macOS we track global cursor deltas and update window bounds directly.
class _OverlayResizeHandle extends StatefulWidget {
  final mvd.ResizeEdge resizeEdge;
  final MouseCursor cursor;
  final Widget? child;

  const _OverlayResizeHandle({
    required this.resizeEdge,
    required this.cursor,
    this.child,
  });

  @override
  State<_OverlayResizeHandle> createState() => _OverlayResizeHandleState();
}

class _OverlayResizeHandleState extends State<_OverlayResizeHandle> {
  Rect? _startBounds;
  Offset? _startCursor;
  OverlayHitTestRegistry? _lockedRegistry;

  bool get _affectsLeft =>
      widget.resizeEdge == mvd.ResizeEdge.left ||
      widget.resizeEdge == mvd.ResizeEdge.topLeft ||
      widget.resizeEdge == mvd.ResizeEdge.bottomLeft;

  bool get _affectsRight =>
      widget.resizeEdge == mvd.ResizeEdge.right ||
      widget.resizeEdge == mvd.ResizeEdge.topRight ||
      widget.resizeEdge == mvd.ResizeEdge.bottomRight;

  bool get _affectsTop =>
      widget.resizeEdge == mvd.ResizeEdge.top ||
      widget.resizeEdge == mvd.ResizeEdge.topLeft ||
      widget.resizeEdge == mvd.ResizeEdge.topRight;

  bool get _affectsBottom =>
      widget.resizeEdge == mvd.ResizeEdge.bottom ||
      widget.resizeEdge == mvd.ResizeEdge.bottomLeft ||
      widget.resizeEdge == mvd.ResizeEdge.bottomRight;

  void _onPanStart(DragStartDetails _) {
    try {
      final win = mvd.MultiViewDesktop.of(context);
      _startBounds = win.getBounds();
      _startCursor = mvd.MultiViewDesktop.screen.cursorPoint();
      _lockedRegistry = OverlayHitTestScope.maybeOf(context);
      _lockedRegistry?.lockInteractive();
    } catch (_) {
      _startBounds = null;
      _startCursor = null;
    }
  }

  void _onPanUpdate(DragUpdateDetails _) {
    final startBounds = _startBounds;
    final startCursor = _startCursor;
    if (startBounds == null || startCursor == null) return;

    try {
      final cursor = mvd.MultiViewDesktop.screen.cursorPoint();
      final dx = cursor.dx - startCursor.dx;
      final dy = cursor.dy - startCursor.dy;

      double left = startBounds.left;
      double top = startBounds.top;
      double width = startBounds.width;
      double height = startBounds.height;

      if (_affectsRight) {
        width = (startBounds.width + dx)
            .clamp(_kOverlayMinSize.width, _kOverlayMaxSize.width)
            .toDouble();
      } else if (_affectsLeft) {
        width = (startBounds.width - dx)
            .clamp(_kOverlayMinSize.width, _kOverlayMaxSize.width)
            .toDouble();
        left = startBounds.right - width;
      }

      if (_affectsBottom) {
        height = (startBounds.height + dy)
            .clamp(_kOverlayMinSize.height, _kOverlayMaxSize.height)
            .toDouble();
      } else if (_affectsTop) {
        height = (startBounds.height - dy)
            .clamp(_kOverlayMinSize.height, _kOverlayMaxSize.height)
            .toDouble();
        top = startBounds.bottom - height;
      }

      final win = mvd.MultiViewDesktop.of(context);
      if (_affectsLeft || _affectsTop) {
        unawaited(win.setPosition(Offset(left, top)));
      }
      unawaited(win.setSize(Size(width, height)));
    } catch (_) {}
  }

  void _releaseGestureLock() {
    _lockedRegistry?.unlockInteractive();
    _lockedRegistry = null;
  }

  void _onPanEnd(DragEndDetails _) {
    _startBounds = null;
    _startCursor = null;
    _releaseGestureLock();
    unawaited(CallOverlayWindowController.instance.saveBounds());
  }

  void _onPanCancel() {
    _startBounds = null;
    _startCursor = null;
    _releaseGestureLock();
  }

  @override
  void dispose() {
    _releaseGestureLock();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final content = MouseRegion(
      cursor: widget.cursor,
      child: widget.child ?? const SizedBox.expand(),
    );

    if (Platform.isMacOS) {
      return GestureDetector(
        behavior: HitTestBehavior.translucent,
        onPanStart: _onPanStart,
        onPanUpdate: _onPanUpdate,
        onPanEnd: _onPanEnd,
        onPanCancel: _onPanCancel,
        child: content,
      );
    }

    return mvd.DragToResizeArea(resizeEdge: widget.resizeEdge, child: content);
  }
}

/// Floating streamer-style participant item: circular avatar with speaking
/// ring + dark translucent rounded name tag.
class _StreamerParticipantBadge extends HookConsumerWidget {
  final CallParticipantLive live;
  final Axis axis;
  final bool slimHorizontal;
  final double scale;
  final double opacity;

  const _StreamerParticipantBadge({
    required this.live,
    required this.axis,
    required this.slimHorizontal,
    required this.scale,
    required this.opacity,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final account = ref.watch(
      callParticipantAccountProvider(live.participant.identity),
    );
    final callNotifier = ref.read(callProvider.notifier);

    final isSpeaking = live.isSpeaking;
    final isMuted = live.isMuted;
    final isLocallyMuted = callNotifier.isParticipantLocallyMuted(live);
    final activeVideoTrack = live.activeVideoTrack;
    final videoQuarterTurns = callNotifier.getParticipantVideoQuarterTurns(
      live,
    );
    final audioLevel = live.remoteParticipant.audioLevel.clamp(0.0, 1.0);
    final displayName =
        account.value?.nick ??
        (live.participant.name.isNotEmpty
            ? live.participant.name
            : live.participant.identity);

    const speakingRingColor = Color(0xFF43B581);

    Widget buildNameLabel({required double fontSize}) {
      final textStyle = TextStyle(
        color: Colors.white,
        fontSize: fontSize,
        fontWeight: FontWeight.w600,
        height: 1.15,
      );
      final resolvedAccount = account.value;
      if (resolvedAccount != null) {
        return AccountName(
          account: resolvedAccount,
          style: textStyle,
          hideOverlay: true,
        );
      }
      return Text(
        displayName,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: textStyle,
      );
    }

    if (activeVideoTrack != null) {
      final ringWidth = 2.4 * scale;
      final cardRadius = 10.0 * scale;
      final videoCard = AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        curve: Curves.easeOutCubic,
        decoration: BoxDecoration(
          color: const Color(0xFF111318),
          borderRadius: BorderRadius.circular(cardRadius),
          border: Border.all(
            color: isSpeaking
                ? speakingRingColor.withValues(
                    alpha: (0.85 + 0.15 * audioLevel).clamp(0.0, 1.0),
                  )
                : Colors.white.withValues(alpha: 0.12),
            width: ringWidth,
          ),
          boxShadow: [
            if (isSpeaking)
              BoxShadow(
                color: speakingRingColor.withValues(alpha: 0.4),
                blurRadius: 8 * scale,
                spreadRadius: 1,
              )
            else
              BoxShadow(
                color: Colors.black.withValues(alpha: 0.35),
                blurRadius: 6,
                offset: const Offset(0, 2),
              ),
          ],
        ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(
            (cardRadius - ringWidth).clamp(2.0, cardRadius),
          ),
          child: AspectRatio(
            aspectRatio: 16 / 9,
            child: Stack(
              fit: StackFit.expand,
              children: [
                RepaintBoundary(
                  child: RotatedBox(
                    quarterTurns: videoQuarterTurns,
                    child: lk.VideoTrackRenderer(
                      key: ValueKey(
                        activeVideoTrack.sid ??
                            activeVideoTrack.mediaStreamTrack.id,
                      ),
                      activeVideoTrack,
                      renderMode: lk.VideoRenderMode.auto,
                      fit: live.isScreenSharing
                          ? lk.VideoViewFit.contain
                          : lk.VideoViewFit.cover,
                    ),
                  ),
                ),
                Positioned(
                  left: 6 * scale,
                  bottom: 6 * scale,
                  right: 6 * scale,
                  child: Align(
                    alignment: Alignment.bottomLeft,
                    child: Container(
                      padding: EdgeInsets.symmetric(
                        horizontal: 6 * scale,
                        vertical: 3 * scale,
                      ),
                      decoration: BoxDecoration(
                        color: const Color(0xFF1E2126).withValues(alpha: 0.86),
                        borderRadius: BorderRadius.circular(6 * scale),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          if (live.isScreenSharing) ...[
                            Icon(
                              Symbols.screen_share,
                              size: 11 * scale,
                              color: speakingRingColor,
                            ),
                            Gap(4 * scale),
                          ],
                          Flexible(
                            child: buildNameLabel(
                              fontSize: (slimHorizontal ? 10.5 : 11.5) * scale,
                            ),
                          ),
                          if (isMuted || isLocallyMuted) ...[
                            Gap(4 * scale),
                            Icon(
                              isLocallyMuted
                                  ? Symbols.volume_off
                                  : Symbols.mic_off,
                              size: 11 * scale,
                              color: const Color(0xFFF28B82),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      );

      if (opacity >= 0.999) return videoCard;
      return Opacity(opacity: opacity.clamp(0.2, 1.0), child: videoCard);
    }

    final avatarRadius = (slimHorizontal ? 16.0 : 20.0) * scale;
    final ringWidth = 2.8 * scale;
    final ringPadding = 2.0 * scale;
    final totalAvatarSize = (avatarRadius + ringPadding + ringWidth) * 2;
    final badgeSize = (16.0 * scale).clamp(14.0, 24.0);

    // Fixed outer box and constant border width so the avatar never changes
    // size or jitters when speaking toggles on and off.
    final avatar = SizedBox(
      width: totalAvatarSize,
      height: totalAvatarSize,
      child: Stack(
        clipBehavior: Clip.none,
        alignment: Alignment.center,
        children: [
          AnimatedContainer(
            duration: const Duration(milliseconds: 140),
            curve: Curves.easeOutCubic,
            width: totalAvatarSize,
            height: totalAvatarSize,
            padding: EdgeInsets.all(ringPadding),
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              border: Border.all(
                color: isSpeaking
                    ? speakingRingColor.withValues(
                        alpha: (0.85 + 0.15 * audioLevel).clamp(0.0, 1.0),
                      )
                    : Colors.transparent,
                width: ringWidth,
              ),
              boxShadow: [
                if (isSpeaking)
                  BoxShadow(
                    color: speakingRingColor.withValues(alpha: 0.45),
                    blurRadius: 8 * scale,
                    spreadRadius: 1,
                  )
                else
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.35),
                    blurRadius: 4,
                    offset: const Offset(0, 1),
                  ),
              ],
            ),
            child: account.when(
              data: (value) => ProfilePictureWidget(
                file: value.profile.picture,
                fallbackName: value.nick,
                radius: avatarRadius,
              ),
              error: (_, _) => CircleAvatar(
                radius: avatarRadius,
                backgroundColor: const Color(0xFF2B2D31),
                child: Icon(
                  Symbols.person,
                  size: avatarRadius,
                  color: Colors.white,
                ),
              ),
              loading: () => CircleAvatar(
                radius: avatarRadius,
                backgroundColor: const Color(0xFF2B2D31),
                child: Text(
                  displayName.isNotEmpty ? displayName[0].toUpperCase() : '?',
                  style: TextStyle(
                    color: Colors.white,
                    fontSize: 13 * scale,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ),
          ),
          if (isMuted || isLocallyMuted)
            Positioned(
              right: 0,
              bottom: 0,
              child: Container(
                width: badgeSize,
                height: badgeSize,
                decoration: BoxDecoration(
                  color: const Color(0xFFDA373C),
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: const Color(0xFF181A1F),
                    width: 1.5,
                  ),
                ),
                child: Icon(
                  isLocallyMuted ? Symbols.volume_off : Symbols.mic_off,
                  size: badgeSize * 0.62,
                  color: Colors.white,
                ),
              ),
            ),
        ],
      ),
    );

    final namePill = Container(
      constraints: BoxConstraints(
        maxWidth:
            (axis == Axis.horizontal && !slimHorizontal ? 128.0 : 200.0) *
            scale,
      ),
      padding: EdgeInsets.symmetric(horizontal: 8 * scale, vertical: 4 * scale),
      decoration: BoxDecoration(
        color: const Color(0xFF1E2126).withValues(alpha: 0.88),
        borderRadius: BorderRadius.circular(6 * scale),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.35),
            blurRadius: 6,
            offset: const Offset(0, 2),
          ),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            child: buildNameLabel(
              fontSize: (slimHorizontal ? 12.0 : 13.0) * scale,
            ),
          ),
          if (live.isScreenSharing) ...[
            Gap(4 * scale),
            Icon(
              Symbols.screen_share,
              size: 12 * scale,
              color: speakingRingColor,
            ),
          ],
        ],
      ),
    );

    final content = axis == Axis.horizontal && !slimHorizontal
        ? Column(
            mainAxisSize: MainAxisSize.min,
            mainAxisAlignment: MainAxisAlignment.center,
            children: [avatar, Gap(4 * scale), namePill],
          )
        : Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              avatar,
              Gap(8 * scale),
              Flexible(child: namePill),
            ],
          );

    if (opacity >= 0.999) return content;
    return Opacity(opacity: opacity.clamp(0.2, 1.0), child: content);
  }
}

class _OverlayHoverTopBar extends StatelessWidget {
  final String roomTitle;
  final String? currentSpeakerName;
  final bool isConnected;
  final bool isReconnecting;
  final DateTime? joinedAt;
  final bool speakersOnly;
  final bool showInlineCallControls;
  final bool isMicrophoneEnabled;
  final bool isCameraEnabled;
  final VoidCallback onToggleSpeakersOnly;
  final VoidCallback onOpenCall;
  final VoidCallback onCloseOverlay;
  final VoidCallback onToggleMicrophone;
  final VoidCallback onToggleCamera;
  final VoidCallback onLeave;
  final ColorScheme colorScheme;

  const _OverlayHoverTopBar({
    required this.roomTitle,
    required this.currentSpeakerName,
    required this.isConnected,
    required this.isReconnecting,
    required this.joinedAt,
    required this.speakersOnly,
    required this.showInlineCallControls,
    required this.isMicrophoneEnabled,
    required this.isCameraEnabled,
    required this.onToggleSpeakersOnly,
    required this.onOpenCall,
    required this.onCloseOverlay,
    required this.onToggleMicrophone,
    required this.onToggleCamera,
    required this.onLeave,
    required this.colorScheme,
  });

  @override
  Widget build(BuildContext context) {
    final dragStrip = Row(
      children: [
        const Icon(Symbols.drag_indicator, size: 14, color: Colors.white54),
        const Gap(4),
        Container(
          width: 6,
          height: 6,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: isReconnecting
                ? colorScheme.tertiary
                : isConnected
                ? const Color(0xFF43B581)
                : Colors.white38,
          ),
        ),
        const Gap(6),
        Expanded(
          child: Text(
            currentSpeakerName != null
                ? '$roomTitle • $currentSpeakerName'
                : roomTitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: Colors.white,
              fontSize: 11,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
        if (joinedAt != null && !isReconnecting) ...[
          const Gap(6),
          CallDurationText(
            joinedAt: joinedAt,
            style: const TextStyle(
              color: Colors.white60,
              fontSize: 10,
              fontFeatures: [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ],
    );

    final bar = Container(
      height: 30,
      padding: const EdgeInsets.only(left: 6, right: 4),
      decoration: BoxDecoration(
        color: const Color(0xFF181B20).withValues(alpha: 0.92),
        borderRadius: BorderRadius.circular(SolRadius.md),
        border: Border.all(color: Colors.white.withValues(alpha: 0.14)),
      ),
      child: Row(
        children: [
          Expanded(
            child: multiViewDesktopEnabled
                ? mvd.DragToMoveArea(
                    child: MouseRegion(
                      cursor: SystemMouseCursors.move,
                      child: dragStrip,
                    ),
                  )
                : dragStrip,
          ),
          if (showInlineCallControls) ...[
            _OverlayMiniAction(
              icon: isMicrophoneEnabled ? Symbols.mic : Symbols.mic_off,
              color: isMicrophoneEnabled
                  ? Colors.white70
                  : const Color(0xFFF28B82),
              tooltip: isMicrophoneEnabled ? 'Mute' : 'Unmute',
              onPressed: onToggleMicrophone,
            ),
            _OverlayMiniAction(
              icon: isCameraEnabled ? Symbols.videocam : Symbols.videocam_off,
              color: isCameraEnabled ? const Color(0xFF43B581) : Colors.white70,
              tooltip: isCameraEnabled ? 'Turn off camera' : 'Turn on camera',
              onPressed: onToggleCamera,
            ),
            _OverlayMiniAction(
              icon: Symbols.call_end,
              color: const Color(0xFFF28B82),
              tooltip: 'callLeave'.tr(),
              onPressed: onLeave,
            ),
          ],
          _OverlayMiniAction(
            icon: speakersOnly ? Symbols.record_voice_over : Symbols.group,
            color: speakersOnly ? const Color(0xFF43B581) : Colors.white70,
            tooltip: speakersOnly
                ? 'callOverlayExpand'.tr()
                : 'callOverlayCompact'.tr(),
            onPressed: onToggleSpeakersOnly,
          ),
          _OverlayMiniAction(
            icon: Symbols.open_in_full,
            tooltip: 'callOverlayOpenCall'.tr(),
            onPressed: onOpenCall,
          ),
          _OverlayMiniAction(
            icon: Symbols.close,
            tooltip: 'close'.tr(),
            onPressed: onCloseOverlay,
          ),
        ],
      ),
    );

    return bar;
  }
}

class _OverlayHoverBottomBar extends StatelessWidget {
  final int participantCount;
  final bool isMicrophoneEnabled;
  final bool isCameraEnabled;
  final VoidCallback onToggleMicrophone;
  final VoidCallback onToggleCamera;
  final VoidCallback onLeave;

  const _OverlayHoverBottomBar({
    required this.participantCount,
    required this.isMicrophoneEnabled,
    required this.isCameraEnabled,
    required this.onToggleMicrophone,
    required this.onToggleCamera,
    required this.onLeave,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 34,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: const Color(0xFF181B20).withValues(alpha: 0.92),
        borderRadius: BorderRadius.circular(SolRadius.md),
        border: Border.all(color: Colors.white.withValues(alpha: 0.14)),
      ),
      child: Row(
        children: [
          const Icon(Symbols.group, size: 13, color: Colors.white60),
          const Gap(4),
          Text(
            '$participantCount',
            style: const TextStyle(
              color: Colors.white70,
              fontSize: 11,
              fontWeight: FontWeight.w600,
              fontFeatures: [FontFeature.tabularFigures()],
            ),
          ),
          const Spacer(),
          _OverlayMiniAction(
            icon: isMicrophoneEnabled ? Symbols.mic : Symbols.mic_off,
            color: isMicrophoneEnabled ? Colors.white : const Color(0xFFF28B82),
            tooltip: isMicrophoneEnabled ? 'Mute' : 'Unmute',
            onPressed: onToggleMicrophone,
          ),
          const Gap(2),
          _OverlayMiniAction(
            icon: isCameraEnabled ? Symbols.videocam : Symbols.videocam_off,
            color: isCameraEnabled ? const Color(0xFF43B581) : Colors.white70,
            tooltip: isCameraEnabled ? 'Turn off camera' : 'Turn on camera',
            onPressed: onToggleCamera,
          ),
          const Gap(2),
          _OverlayMiniAction(
            icon: Symbols.call_end,
            color: const Color(0xFFF28B82),
            tooltip: 'callLeave'.tr(),
            onPressed: onLeave,
          ),
        ],
      ),
    );
  }
}

class _OverlayMiniAction extends StatelessWidget {
  final IconData icon;
  final String tooltip;
  final VoidCallback onPressed;
  final Color? color;

  const _OverlayMiniAction({
    required this.icon,
    required this.tooltip,
    required this.onPressed,
    this.color,
  });

  @override
  Widget build(BuildContext context) {
    return IconButton(
      onPressed: onPressed,
      tooltip: tooltip,
      icon: Icon(icon, size: 14, color: color ?? Colors.white70),
      style: IconButton.styleFrom(
        fixedSize: const Size.square(24),
        minimumSize: Size.zero,
        padding: EdgeInsets.zero,
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
      ),
    );
  }
}
