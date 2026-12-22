import 'dart:async';

import 'package:easy_localization/easy_localization.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/content/media_playback.dart';
import 'package:island/shared/widgets/content/video.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:media_kit_video/media_kit_video.dart' show NoVideoControls;
import 'package:island/core/multiview/multiview.dart';

/// Keeps a single native mini-player window in sync with the shared playback
/// state. Playback lives in the main isolate, so the window is only a second
/// Flutter view onto the same `MediaPlaybackController`.
class MiniPlayerWindowController {
  MiniPlayerWindowController._();

  static final MiniPlayerWindowController instance =
      MiniPlayerWindowController._();

  int? _windowId;
  MediaPlaybackKind? _kind;
  bool _opening = false;
  MediaPlaybackController? _playback;

  void bind(MediaPlaybackController controller) {
    _playback = controller;
  }

  void unbind() {
    _playback = null;
  }

  /// Opens, retargets, or closes the mini-player window for [state].
  void sync(MediaPlaybackState state) {
    unawaited(_sync(state));
  }

  Future<void> _sync(MediaPlaybackState state) async {
    if (!isMultiViewDesktopSupported) return;

    final shouldShow = state.docked && state.hasMedia;
    if (!shouldShow) {
      await close();
      return;
    }
    if (_opening) return;
    if (_windowId != null && _kind == state.kind) return;

    if (_windowId != null) {
      await close();
    }

    _opening = true;
    var opened = false;
    try {
      final kind = state.kind;
      final id = await openWindow(
        (context, viewId) => SecondaryWindowScope(
          viewId: viewId,
          child: MiniPlayerWindow(viewId: viewId),
        ),
        options: _optionsFor(state),
      );
      opened = true;
      _windowId = id;
      _kind = kind;
      desktopSetWindowTitleBarStyle(id, false, windowButtonVisibility: false);
      _configureWindow(id, kind);
      unawaited(_positionWindow(id));

      // Playback may have docked out again while the native window was being
      // created. Do not leave a stray empty window behind.
      final playback = _playback?.currentState;
      if (playback == null ||
          !playback.docked ||
          !playback.hasMedia ||
          playback.kind != kind) {
        await close();
      }
    } catch (error) {
      debugPrint('[MiniPlayer] Failed to open window: $error');
    } finally {
      _opening = false;
    }

    // If playback changed kind while the native window was being created,
    // retarget once so the window matches the live state.
    final current = _playback?.currentState;
    if (opened &&
        current != null &&
        current.docked &&
        current.hasMedia &&
        (_windowId == null || _kind != current.kind)) {
      sync(current);
    }
  }

  WindowOptions _optionsFor(MediaPlaybackState state) {
    final isVideo = state.kind == MediaPlaybackKind.video;
    final videoHeight = isVideo
        ? (360 / (state.aspectRatio <= 0 ? 16 / 9 : state.aspectRatio))
              .clamp(180.0, 420.0)
              .toDouble()
        : 104.0;
    final size = isVideo ? Size(360, videoHeight) : const Size(380, 104);
    return WindowOptions(
      size: size,
      minimumSize: isVideo ? const Size(300, 170) : size,
      maximumSize: isVideo ? const Size(760, 540) : size,
      alwaysOnTop: true,
      alignment: Alignment.bottomRight,
      backgroundColor: Colors.transparent,
      title: isVideo ? 'Picture in Picture' : 'Now Playing',
      titleBarStyle: TitleBarStyle.hidden,
      windowButtonVisibility: false,
      shellOverrides: const ViewShellOverrides(
        appearance: AppShellPatch(debugShowCheckedModeBanner: false),
      ),
    );
  }

  void _configureWindow(int id, MediaPlaybackKind kind) {
    try {
      final win = MultiViewDesktop.fromId(id);
      final isVideo = kind == MediaPlaybackKind.video;
      win.setAlwaysOnTop(true);
      win.setResizable(isVideo);
      win.setMaximizable(false);
      win.setMinimizable(false);
    } catch (error) {
      debugPrint('[MiniPlayer] Failed to configure window: $error');
    }
  }

  Future<void> _positionWindow(int id) async {
    try {
      final win = MultiViewDesktop.fromId(id);
      final rect = MultiViewDesktop.screen.primary().visibleRect;
      final size = win.getSize();
      const margin = 24.0;
      await win.setPosition(
        Offset(
          rect.right - size.width - margin,
          rect.bottom - size.height - margin,
        ),
      );
    } catch (error) {
      debugPrint('[MiniPlayer] Failed to position window: $error');
    }
  }

  Future<void> close() async {
    final id = _windowId;
    if (id == null) return;
    _windowId = null;
    _kind = null;
    try {
      await MultiViewDesktop.fromId(id).closeWindow();
    } catch (error) {
      debugPrint('[MiniPlayer] Failed to close window: $error');
    }
  }

  /// Called by the app window observer after a native window is disposed.
  void handleWindowClosed(int viewId) {
    if (_windowId != viewId) return;
    _windowId = null;
    _kind = null;

    // The user closed the mini-player window directly. Stop playback so the
    // next dock event can open a fresh window instead of resurrecting this one.
    final playback = _playback;
    if (playback != null && playback.currentState.docked) {
      unawaited(playback.close());
    }
  }
}

/// Content of the native mini-player window. The window is intentionally
/// frameless; dragging/resizing is handled by the library's native gesture
/// widgets.
class MiniPlayerWindow extends ConsumerStatefulWidget {
  final int viewId;

  const MiniPlayerWindow({super.key, required this.viewId});

  @override
  ConsumerState<MiniPlayerWindow> createState() => _MiniPlayerWindowState();
}

class _MiniPlayerWindowState extends ConsumerState<MiniPlayerWindow> {
  @override
  Widget build(BuildContext context) {
    final playback = ref.watch(mediaPlaybackProvider);
    if (!playback.hasMedia) {
      return const SizedBox.shrink();
    }

    final controller = ref.read(mediaPlaybackProvider.notifier);
    return Material(
      color: Colors.transparent,
      child: playback.kind == MediaPlaybackKind.video
          ? _VideoMiniPlayer(playback: playback, controller: controller)
          : _AudioMiniPlayer(playback: playback),
    );
  }
}

class _AudioMiniPlayer extends StatelessWidget {
  final MediaPlaybackState playback;

  const _AudioMiniPlayer({required this.playback});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(8),
      child: Column(
        children: [
          DragToMoveArea(
            child: SizedBox(
              height: 16,
              width: double.infinity,
              child: MouseRegion(
                cursor: SystemMouseCursors.move,
                child: const SizedBox.expand(),
              ),
            ),
          ),
          MediaPlaybackBar(playback: playback),
        ],
      ),
    );
  }
}

class _VideoMiniPlayer extends StatelessWidget {
  final MediaPlaybackState playback;
  final MediaPlaybackController controller;

  const _VideoMiniPlayer({required this.playback, required this.controller});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final primary = scheme.primary;
    final maxMs = playback.duration.inMilliseconds.toDouble();
    final position = playback.position.inMilliseconds.toDouble();
    final buffered = playback.buffered.inMilliseconds.toDouble();
    final value = maxMs <= 0
        ? 0.0
        : (position / maxMs).clamp(0.0, 1.0).toDouble();
    final canRestoreViewer = controller.canRestoreViewer;

    return ClipRRect(
      borderRadius: BorderRadius.circular(SolRadius.lg),
      child: ColoredBox(
        color: const Color(0xFF09090B),
        child: Stack(
          fit: StackFit.expand,
          children: [
            Positioned.fill(
              child: UniversalVideo(
                uri: playback.uri!,
                aspectRatio: playback.aspectRatio,
                externalPlayer: controller.player,
                persistent: false,
                controls: NoVideoControls,
              ),
            ),
            // Top drag / chrome bar.
            Positioned(
              left: 0,
              right: 0,
              top: 0,
              child: Container(
                height: 36,
                padding: const EdgeInsets.only(left: 10, right: 4),
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: [
                      Colors.black.withValues(alpha: 0.7),
                      Colors.transparent,
                    ],
                  ),
                ),
                child: Row(
                  children: [
                    Expanded(
                      child: DragToMoveArea(
                        child: MouseRegion(
                          cursor: SystemMouseCursors.move,
                          child: Row(
                            children: [
                              const Icon(
                                Symbols.drag_indicator,
                                size: 16,
                                fill: 1,
                                color: Colors.white54,
                              ),
                              const SizedBox(width: 6),
                              Expanded(
                                child: Text(
                                  playback.title.isEmpty
                                      ? 'Video'
                                      : playback.title,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontSize: 12,
                                    fontWeight: FontWeight.w500,
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                    IconButton(
                      onPressed: controller.toggleMute,
                      icon: Icon(
                        playback.muted ? Symbols.volume_off : Symbols.volume_up,
                        size: 16,
                        fill: 1,
                        color: Colors.white70,
                      ),
                      visualDensity: VisualDensity.compact,
                      tooltip: playback.muted ? 'Unmute' : 'Mute',
                    ),
                    if (canRestoreViewer)
                      IconButton(
                        onPressed: () {
                          try {
                            final main = MultiViewDesktop.main;
                            main.show();
                            main.focus();
                          } catch (_) {}
                          controller.restoreViewer();
                        },
                        icon: const Icon(
                          Symbols.open_in_full,
                          size: 16,
                          fill: 1,
                          color: Colors.white70,
                        ),
                        visualDensity: VisualDensity.compact,
                        tooltip: 'openInFullscreenViewer'.tr(),
                      ),
                    IconButton(
                      onPressed: controller.close,
                      icon: const Icon(
                        Symbols.close,
                        size: 16,
                        fill: 1,
                        color: Colors.white70,
                      ),
                      visualDensity: VisualDensity.compact,
                      tooltip: 'Close',
                    ),
                  ],
                ),
              ),
            ),
            // Bottom transport.
            Positioned(
              left: 0,
              right: 0,
              bottom: 0,
              child: Container(
                padding: const EdgeInsets.fromLTRB(8, 16, 8, 8),
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.bottomCenter,
                    end: Alignment.topCenter,
                    colors: [
                      Colors.black.withValues(alpha: 0.78),
                      Colors.transparent,
                    ],
                  ),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Row(
                      children: [
                        IconButton(
                          onPressed: () => controller.seekRelative(
                            const Duration(seconds: -10),
                          ),
                          icon: const Icon(
                            Symbols.replay_10,
                            size: 20,
                            color: Colors.white,
                          ),
                          visualDensity: VisualDensity.compact,
                        ),
                        IconButton.filled(
                          onPressed: () => controller.player.playOrPause(),
                          icon: Icon(
                            playback.playing
                                ? Symbols.pause
                                : Symbols.play_arrow,
                            size: 22,
                            fill: 1,
                            color: Colors.white,
                          ),
                          style: IconButton.styleFrom(
                            backgroundColor: Colors.black.withValues(
                              alpha: 0.58,
                            ),
                          ),
                        ),
                        IconButton(
                          onPressed: () => controller.seekRelative(
                            const Duration(seconds: 10),
                          ),
                          icon: const Icon(
                            Symbols.forward_10,
                            size: 20,
                            color: Colors.white,
                          ),
                          visualDensity: VisualDensity.compact,
                        ),
                        const SizedBox(width: 6),
                        Expanded(
                          child: SliderTheme(
                            data: SliderTheme.of(context).copyWith(
                              trackHeight: 3,
                              activeTrackColor: primary,
                              inactiveTrackColor: Colors.white24,
                              secondaryActiveTrackColor: Colors.white38,
                              thumbColor: primary,
                              thumbShape: const RoundSliderThumbShape(
                                enabledThumbRadius: 5,
                              ),
                              overlayShape: const RoundSliderOverlayShape(
                                overlayRadius: 10,
                              ),
                            ),
                            child: Slider(
                              value: value,
                              secondaryTrackValue: maxMs <= 0
                                  ? 0
                                  : (buffered / maxMs)
                                        .clamp(0.0, 1.0)
                                        .toDouble(),
                              max: 1,
                              onChanged: maxMs <= 0
                                  ? null
                                  : (next) => controller.player.seek(
                                      Duration(
                                        milliseconds: (next * maxMs).round(),
                                      ),
                                    ),
                              padding: EdgeInsets.zero,
                              year2023: true,
                            ),
                          ),
                        ),
                        const SizedBox(width: 6),
                        Text(
                          '${playback.position.formatCompactDuration()} / ${playback.duration.formatCompactDuration()}',
                          style: const TextStyle(
                            color: Colors.white70,
                            fontSize: 10,
                            fontWeight: FontWeight.w600,
                            fontFeatures: [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
            // Native resize handles for the frameless window.
            Positioned(
              right: 0,
              top: 36,
              bottom: 16,
              width: 6,
              child: DragToResizeArea(
                resizeEdge: ResizeEdge.right,
                child: MouseRegion(
                  cursor: SystemMouseCursors.resizeLeftRight,
                  child: const SizedBox.expand(),
                ),
              ),
            ),
            Positioned(
              left: 0,
              right: 16,
              bottom: 0,
              height: 6,
              child: DragToResizeArea(
                resizeEdge: ResizeEdge.bottom,
                child: MouseRegion(
                  cursor: SystemMouseCursors.resizeUpDown,
                  child: const SizedBox.expand(),
                ),
              ),
            ),
            Positioned(
              right: 0,
              bottom: 0,
              width: 16,
              height: 16,
              child: DragToResizeArea(
                resizeEdge: ResizeEdge.bottomRight,
                child: MouseRegion(
                  cursor: SystemMouseCursors.resizeUpLeftDownRight,
                  child: const SizedBox.expand(),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
