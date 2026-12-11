import 'dart:async';
import 'dart:io';
import 'dart:math' as math;
import 'dart:ui';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/widgets/content/file_action_button.dart';
import 'package:island/shared/widgets/content/media_playback.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

/// Sentinel default for [UniversalVideo.controls]: replaced in [build] with
/// Solian's custom cinema controls. An explicit `null` (i.e.
/// [NoVideoControls]) is preserved, disabling the controls.
const Widget Function(VideoState) _unsetControls = _noOpControlsForUnset;

Widget _noOpControlsForUnset(VideoState state) => const SizedBox.shrink();

class UniversalVideo extends ConsumerStatefulWidget {
  final String uri;
  final String? title;
  final double aspectRatio;
  final bool autoplay;
  final VoidCallback? onRetry;
  final Player? externalPlayer;
  final bool persistent;
  final Widget Function(VideoState)? controls;

  const UniversalVideo({
    super.key,
    required this.uri,
    this.title,
    this.aspectRatio = 16 / 9,
    this.autoplay = false,
    this.onRetry,
    this.externalPlayer,
    this.persistent = true,
    this.controls = _unsetControls,
  });

  @override
  ConsumerState<UniversalVideo> createState() => UniversalVideoState();
}

class UniversalVideoState extends ConsumerState<UniversalVideo> {
  Player? _ownPlayer;
  VideoController? _videoController;
  String? _errorMessage;
  bool _hasError = false;
  bool _isPlaying = false;
  StreamSubscription<bool>? _playingSubscription;
  StreamSubscription<String>? _errorSubscription;
  Future<void> _playerLifecycle = Future.value();
  bool _isDisposed = false;
  bool _forceAutoplay = false;
  bool _recoverQueued = false;
  MediaPlaybackController? _playbackController;

  bool get isPlaying => _isPlaying;

  Player get player => _ownPlayer ?? widget.externalPlayer!;

  /// Whether the cached player can still accept control commands.
  ///
  /// The shared [MediaPlaybackController] player is disposed whenever another
  /// media owner closes it (e.g. a chat voice message ending playback), even
  /// while this inline viewer is still mounted. Commands must not be sent to
  /// that disposed instance, otherwise media_kit throws
  /// `AssertionError('[Player] has been disposed')`.
  bool get isPlayerActive {
    final player = _ownPlayer;
    if (_isDisposed || _videoController == null || player == null) return false;
    if (widget.externalPlayer != null || !widget.persistent) return true;
    final controller = _playbackController;
    return controller != null &&
        controller.isSharedPlayer(player) &&
        controller.activeUri == widget.uri;
  }

  /// Rebuilds the player/controller after the cached one went away, so the
  /// next user interaction plays this video instead of failing silently.
  void _recoverPlayer({bool autoplay = false}) {
    if (_isDisposed) return;
    if (autoplay) _forceAutoplay = true;
    if (_recoverQueued) return;
    _recoverQueued = true;
    _queuePlayerInitialization(replacePlayer: true);
  }

  @override
  void initState() {
    super.initState();
    if (widget.persistent) {
      _playbackController ??= ref.read(mediaPlaybackProvider.notifier);
      _playbackController?.claimInline(widget.uri);
      scheduleMicrotask(() {
        if (mounted) _playbackController?.restoreInline(widget.uri);
      });
    }
    _queuePlayerInitialization();
  }

  @override
  void didUpdateWidget(UniversalVideo oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.uri != widget.uri) {
      _hasError = false;
      _errorMessage = null;
      if (widget.persistent) {
        _playbackController ??= ref.read(mediaPlaybackProvider.notifier);
        _playbackController?.claimInline(widget.uri);
      }
      _queuePlayerInitialization(replacePlayer: true);
    }
  }

  void _queuePlayerInitialization({bool replacePlayer = false}) {
    _playerLifecycle = _playerLifecycle
        // Keep the chain usable: one failed init must not wedge every later
        // initialization (or leak the error as an unhandled exception).
        .catchError((Object error, StackTrace stack) {
          debugPrint('Video player lifecycle error: $error');
        })
        .then((_) async {
          if (replacePlayer) await _disposePlayer();
          if (!_isDisposed) await _initPlayer();
        });
  }

  Future<void> _initPlayer() async {
    ensureMediaKitInitialized();

    final autoplay = widget.autoplay || _forceAutoplay;
    _forceAutoplay = false;
    _recoverQueued = false;

    final controller = _playbackController ??= ref.read(
      mediaPlaybackProvider.notifier,
    );
    final usePersistentPlayer =
        widget.externalPlayer == null && widget.persistent;
    final player =
        widget.externalPlayer ??
        (usePersistentPlayer ? controller!.player : Player());
    _ownPlayer = player;
    final reuseSharedVideoController =
        usePersistentPlayer ||
        (controller != null && controller.isSharedPlayer(player));
    _videoController = reuseSharedVideoController
        ? controller!.videoController
        : VideoController(player);
    if (mounted && !_isDisposed) setState(() {});

    _playingSubscription = player.stream.playing.listen((playing) {
      if (!mounted || _isDisposed) return;
      setState(() {
        _isPlaying = playing;
        _hasError = false;
        _errorMessage = null;
      });
    });

    _errorSubscription = player.stream.error.listen((error) {
      debugPrint('Video player error: $error');
      if (!mounted || _isDisposed) return;
      setState(() {
        _hasError = true;
        _errorMessage = error;
      });
    });

    final resolvedTitle = (widget.title?.trim().isNotEmpty ?? false)
        ? widget.title!.trim()
        : _titleFromUri(widget.uri);

    if (usePersistentPlayer) {
      // NOTE: No Authorization header is sent to media_kit on purpose. The
      // media endpoint 307-redirects to a pre-signed storage URL, and mpv's
      // HTTP stack forwards custom headers on redirects, which makes the
      // signed URL reject the request (400/403) and playback fails.
      await controller!.open(
        uri: widget.uri,
        title: resolvedTitle,
        kind: MediaPlaybackKind.video,
        autoplay: autoplay,
        aspectRatio: widget.aspectRatio,
      );
    } else if (widget.externalPlayer == null) {
      await player.open(Media(widget.uri), play: autoplay);
    }
  }

  String _titleFromUri(String uri) {
    final segments = Uri.tryParse(uri)?.pathSegments ?? const <String>[];
    return segments.isEmpty ? 'Video' : segments.last;
  }

  Future<void> _disposePlayer() async {
    await _playingSubscription?.cancel();
    await _errorSubscription?.cancel();
    _playingSubscription = null;
    _errorSubscription = null;

    final player = _ownPlayer;
    _ownPlayer = null;
    _videoController = null;

    if (player != null && widget.externalPlayer == null && !widget.persistent) {
      try {
        await player.dispose();
      } on AssertionError catch (error) {
        // Already disposed by another code path; nothing left to release.
        debugPrint('Video player already disposed: $error');
      }
    }
  }

  void _handleRetry() {
    widget.onRetry?.call();
    setState(() {
      _hasError = false;
      _errorMessage = null;
    });
    _queuePlayerInitialization(replacePlayer: true);
  }

  @override
  void dispose() {
    _isDisposed = true;
    unawaited(_playingSubscription?.cancel());
    unawaited(_errorSubscription?.cancel());
    if (widget.persistent) {
      scheduleMicrotask(() {
        _playbackController?.dockWhenReleased(widget.uri);
      });
    }
    _playerLifecycle = _playerLifecycle
        .catchError((Object error, StackTrace stack) {
          debugPrint('Video player lifecycle error: $error');
        })
        .then((_) => _disposePlayer());
    super.dispose();
  }

  Future<void> play() async {
    await player.play();
  }

  Future<void> pause() async {
    await player.pause();
  }

  Future<void> playPause() async {
    if (_isPlaying) {
      await pause();
    } else {
      await play();
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_hasError) {
      return _VideoErrorWidget(
        errorMessage: _errorMessage ?? 'Unknown playback error',
        onRetry: _handleRetry,
        aspectRatio: widget.aspectRatio,
      );
    }

    if (_videoController == null) {
      return const ColoredBox(
        color: MediaChromeTokens.stageBackground,
        child: Center(
          child: SizedBox(
            width: 28,
            height: 28,
            child: CircularProgressIndicator(
              strokeWidth: 2.2,
              color: Colors.white70,
            ),
          ),
        ),
      );
    }

    return Video(
      key: ValueKey(_videoController),
      controller: _videoController!,
      aspectRatio: widget.aspectRatio != 1 ? widget.aspectRatio : null,
      fit: BoxFit.contain,
      controls: identical(widget.controls, _unsetControls)
          ? (state) => _SolianVideoControls(state: state, owner: this)
          : widget.controls,
      fill: const Color.fromARGB(0, 0, 0, 0),
      filterQuality: FilterQuality.high,
    );
  }
}

/// Custom cinema-grade controls for [UniversalVideo], working identically in
/// inline, fullscreen viewer, lightbox, and native fullscreen routes.
class _SolianVideoControls extends StatefulWidget {
  final VideoState state;

  /// The inline viewer that owns this video, used to detect when the shared
  /// player was disposed and to rebuild it on demand.
  final UniversalVideoState? owner;

  const _SolianVideoControls({required this.state, this.owner});

  @override
  State<_SolianVideoControls> createState() => _SolianVideoControlsState();
}

class _SolianVideoControlsState extends State<_SolianVideoControls> {
  static const Duration _autoHideDelay = Duration(seconds: 3);
  static const List<double> _rates = MediaPlaybackController.playbackRates;

  late final Player _player;
  final List<StreamSubscription<dynamic>> _subs = [];

  bool _playing = false;
  bool _buffering = false;
  bool _completed = false;
  Duration _position = Duration.zero;
  Duration _duration = Duration.zero;
  Duration _buffered = Duration.zero;
  double _volume = 100.0;
  double _lastNonZeroVolume = 100.0;
  double _rate = 1.0;
  bool _looping = false;

  bool _controlsVisible = true;
  bool _hoveringBar = false;
  bool _isScrubbing = false;
  double _scrubFraction = 0.0;
  Timer? _hideTimer;

  String? _seekBadgeLabel;
  bool _seekBadgeForward = true;
  Timer? _seekBadgeTimer;

  bool get _isDesktop {
    if (kIsWeb) return true;
    return Platform.isMacOS || Platform.isWindows || Platform.isLinux;
  }

  /// The player to send commands to, or `null` when the cached instance has
  /// been disposed (e.g. the shared player was closed by another media owner).
  Player? get _activePlayer {
    final owner = widget.owner;
    if (owner != null && !owner.isPlayerActive) return null;
    return _player;
  }

  /// Runs [command] against the live player, tolerating a player disposed
  /// between the liveness check and the call. Returns `false` when no command
  /// could be delivered.
  Future<bool> _runPlayerCommand(
    Future<void> Function(Player player) command,
  ) async {
    final player = _activePlayer;
    if (player == null) return false;
    try {
      await command(player);
      return true;
    } on AssertionError catch (error) {
      debugPrint('Video controls ignored a disposed player: $error');
      return false;
    }
  }

  /// Rebuilds the player so the viewer is usable again after its player was
  /// disposed elsewhere (for example when a chat voice message took over the
  /// shared player and then ended).
  void _recoverPlayer({bool autoplay = false}) {
    widget.owner?._recoverPlayer(autoplay: autoplay);
  }

  @override
  void initState() {
    super.initState();
    _player = widget.state.widget.controller.player;
    final st = _player.state;
    _playing = st.playing;
    _buffering = st.buffering;
    _completed = st.completed;
    _position = st.position;
    _duration = st.duration;
    _buffered = st.buffer;
    _volume = st.volume;
    if (_volume > 0) _lastNonZeroVolume = _volume;
    _rate = st.rate;
    _looping = st.playlistMode == PlaylistMode.single;

    _subs.addAll([
      _player.stream.playing.listen((v) {
        if (!mounted) return;
        setState(() {
          _playing = v;
          if (v) _completed = false;
        });
        if (v) {
          _scheduleAutoHide();
        } else {
          _hideTimer?.cancel();
          if (!_controlsVisible) setState(() => _controlsVisible = true);
        }
      }),
      _player.stream.buffering.listen((v) {
        if (!mounted) return;
        setState(() => _buffering = v);
      }),
      _player.stream.completed.listen((v) {
        if (!mounted) return;
        setState(() {
          _completed = v;
          if (v) _controlsVisible = true;
        });
      }),
      _player.stream.position.listen((v) {
        if (!mounted || _isScrubbing) return;
        setState(() => _position = v);
      }),
      _player.stream.duration.listen((v) {
        if (!mounted) return;
        setState(() => _duration = v);
      }),
      _player.stream.buffer.listen((v) {
        if (!mounted) return;
        setState(() => _buffered = v);
      }),
      _player.stream.volume.listen((v) {
        if (!mounted) return;
        setState(() {
          _volume = v;
          if (v > 0) _lastNonZeroVolume = v;
        });
      }),
      _player.stream.rate.listen((v) {
        if (!mounted) return;
        setState(() => _rate = v);
      }),
    ]);

    if (_playing) _scheduleAutoHide();
  }

  @override
  void dispose() {
    _hideTimer?.cancel();
    _seekBadgeTimer?.cancel();
    for (final s in _subs) {
      unawaited(s.cancel());
    }
    super.dispose();
  }

  void _revealControls() {
    if (!_controlsVisible) {
      setState(() => _controlsVisible = true);
    }
    _scheduleAutoHide();
  }

  void _toggleControls() {
    if (_controlsVisible && _playing && !_hoveringBar) {
      _hideTimer?.cancel();
      setState(() => _controlsVisible = false);
    } else {
      _revealControls();
    }
  }

  void _scheduleAutoHide() {
    _hideTimer?.cancel();
    if (!_playing || _hoveringBar || _isScrubbing) return;
    _hideTimer = Timer(_autoHideDelay, () {
      if (!mounted || !_playing || _hoveringBar || _isScrubbing) return;
      setState(() => _controlsVisible = false);
    });
  }

  void _showSeekFeedback(Duration delta) {
    final secs = delta.inSeconds;
    _seekBadgeTimer?.cancel();
    setState(() {
      _seekBadgeForward = secs >= 0;
      _seekBadgeLabel = '${secs >= 0 ? '+' : ''}${secs}s';
    });
    _seekBadgeTimer = Timer(const Duration(milliseconds: 700), () {
      if (!mounted) return;
      setState(() => _seekBadgeLabel = null);
    });
  }

  Future<void> _seekBy(Duration delta) async {
    final totalMs = _duration.inMilliseconds;
    final targetMs = (_position + delta).inMilliseconds;
    final clampedMs = totalMs > 0
        ? targetMs.clamp(0, totalMs)
        : math.max(0, targetMs);
    final next = Duration(milliseconds: clampedMs);
    setState(() => _position = next);
    _showSeekFeedback(delta);
    await _seekTo(next);
    _revealControls();
  }

  Future<void> _seekTo(Duration target) async {
    final applied = await _runPlayerCommand((player) => player.seek(target));
    if (!applied) _recoverPlayer();
  }

  Future<void> _togglePlayPause() async {
    final applied = await _runPlayerCommand((player) async {
      if (_completed) {
        await player.seek(Duration.zero);
        await player.play();
      } else {
        await player.playOrPause();
      }
    });
    if (!applied) {
      // The player went away while this viewer was still mounted; recreate it
      // and resume playback instead of leaving a dead control surface.
      _recoverPlayer(autoplay: true);
      return;
    }
    _revealControls();
  }

  Future<void> _toggleMute() async {
    final applied = await _runPlayerCommand((player) async {
      if (_volume <= 0) {
        final restored = _lastNonZeroVolume > 0 ? _lastNonZeroVolume : 100.0;
        await player.setVolume(restored);
      } else {
        _lastNonZeroVolume = _volume;
        await player.setVolume(0);
      }
    });
    if (!applied) _recoverPlayer();
    _revealControls();
  }

  Future<void> _setVolume(double volume) async {
    final applied = await _runPlayerCommand(
      (player) => player.setVolume(volume.clamp(0, 100).toDouble()),
    );
    if (!applied) _recoverPlayer();
  }

  Future<void> _setRate(double rate) async {
    final applied = await _runPlayerCommand((player) => player.setRate(rate));
    if (!applied) _recoverPlayer();
    _revealControls();
  }

  Future<void> _toggleLoop() async {
    final next = !_looping;
    setState(() => _looping = next);
    final applied = await _runPlayerCommand(
      (player) => player.setPlaylistMode(
        next ? PlaylistMode.single : PlaylistMode.none,
      ),
    );
    if (!applied) _recoverPlayer();
    _revealControls();
  }

  KeyEventResult _handleKey(FocusNode node, KeyEvent event) {
    if (event is! KeyDownEvent) return KeyEventResult.ignored;
    final key = event.logicalKey;
    if (key == LogicalKeyboardKey.space || key == LogicalKeyboardKey.keyK) {
      unawaited(_togglePlayPause());
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.arrowLeft || key == LogicalKeyboardKey.keyJ) {
      unawaited(
        _seekBy(Duration(seconds: key == LogicalKeyboardKey.keyJ ? -10 : -5)),
      );
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.arrowRight ||
        key == LogicalKeyboardKey.keyL) {
      unawaited(
        _seekBy(Duration(seconds: key == LogicalKeyboardKey.keyL ? 10 : 5)),
      );
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.keyM) {
      unawaited(_toggleMute());
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.keyF) {
      widget.state.toggleFullscreen();
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.arrowUp) {
      unawaited(_setVolume(_volume + 10));
      _revealControls();
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.arrowDown) {
      unawaited(_setVolume(_volume - 10));
      _revealControls();
      return KeyEventResult.handled;
    }
    return KeyEventResult.ignored;
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final primary = theme.colorScheme.primary;
    final isFullscreen = widget.state.isFullscreen();
    final safeBottom = isFullscreen
        ? MediaQuery.paddingOf(context).bottom
        : 0.0;
    final showChrome = _controlsVisible || !_playing || _isScrubbing;

    final totalMs = _duration.inMilliseconds.toDouble();
    final displayPosition = _isScrubbing
        ? Duration(milliseconds: (totalMs * _scrubFraction).round())
        : _position;
    final progress = totalMs <= 0
        ? 0.0
        : (displayPosition.inMilliseconds / totalMs).clamp(0.0, 1.0).toDouble();
    final buffered = totalMs <= 0
        ? 0.0
        : (_buffered.inMilliseconds / totalMs).clamp(0.0, 1.0).toDouble();

    return Focus(
      onKeyEvent: _handleKey,
      child: MouseRegion(
        onHover: (_) => _revealControls(),
        onExit: (_) {
          _hoveringBar = false;
          _scheduleAutoHide();
        },
        child: LayoutBuilder(
          builder: (context, constraints) {
            final isCompact = constraints.maxWidth < 400;
            final showVolumeSlider = _isDesktop && constraints.maxWidth >= 500;

            return Stack(
              fit: StackFit.expand,
              children: [
                // Full-surface gesture layer: single tap & left/right double-tap seek
                Positioned.fill(
                  child: Row(
                    children: [
                      Expanded(
                        child: GestureDetector(
                          behavior: HitTestBehavior.translucent,
                          onTap: _isDesktop
                              ? _togglePlayPause
                              : _toggleControls,
                          onDoubleTap: () =>
                              _seekBy(const Duration(seconds: -10)),
                        ),
                      ),
                      Expanded(
                        child: GestureDetector(
                          behavior: HitTestBehavior.translucent,
                          onTap: _isDesktop
                              ? _togglePlayPause
                              : _toggleControls,
                          onDoubleTap: _isDesktop
                              ? widget.state.toggleFullscreen
                              : _togglePlayPause,
                        ),
                      ),
                      Expanded(
                        child: GestureDetector(
                          behavior: HitTestBehavior.translucent,
                          onTap: _isDesktop
                              ? _togglePlayPause
                              : _toggleControls,
                          onDoubleTap: () =>
                              _seekBy(const Duration(seconds: 10)),
                        ),
                      ),
                    ],
                  ),
                ),

                // Buffering spinner (only while playback is actually running,
                // so it never hides the play button of a stalled/paused video)
                if (_buffering && _playing && !_completed)
                  const Center(
                    child: IgnorePointer(
                      child: SizedBox(
                        width: 44,
                        height: 44,
                        child: CircularProgressIndicator(
                          strokeWidth: 3,
                          color: Colors.white,
                        ),
                      ),
                    ),
                  ),

                // Double-tap / keyboard seek feedback pill
                if (_seekBadgeLabel != null)
                  Align(
                    alignment: _seekBadgeForward
                        ? const Alignment(0.55, 0)
                        : const Alignment(-0.55, 0),
                    child: IgnorePointer(
                      child: MediaChromeSurface.pill(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 14,
                          vertical: 8,
                        ),
                        height: null,
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              _seekBadgeForward
                                  ? Symbols.fast_forward
                                  : Symbols.fast_rewind,
                              color: Colors.white,
                              size: 18,
                              fill: 1,
                            ),
                            const SizedBox(width: 6),
                            Text(
                              _seekBadgeLabel!,
                              style: const TextStyle(
                                color: Colors.white,
                                fontSize: 13,
                                fontWeight: FontWeight.w700,
                                fontFeatures: [FontFeature.tabularFigures()],
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),

                // Center play/replay button (only shown when paused or completed)
                if (!_playing || _completed)
                  Center(
                    child: IgnorePointer(
                      ignoring: !showChrome,
                      child: AnimatedOpacity(
                        opacity: showChrome ? 1.0 : 0.0,
                        duration: const Duration(milliseconds: 200),
                        curve: Curves.easeOut,
                        child: MediaIconButton(
                          icon: _completed
                              ? Symbols.replay
                              : Symbols.play_arrow,
                          tooltip: _completed ? 'Replay' : 'Play',
                          size: isCompact ? 50 : 60,
                          iconSize: isCompact ? 28 : 34,
                          onPressed: _togglePlayPause,
                        ),
                      ),
                    ),
                  ),

                // Floating frosted cinema control dock
                Positioned(
                  left: 0,
                  right: 0,
                  bottom: safeBottom + (isCompact ? 10 : 16),
                  child: IgnorePointer(
                    ignoring: !showChrome,
                    child: AnimatedSlide(
                      offset: showChrome ? Offset.zero : const Offset(0, 0.16),
                      duration: const Duration(milliseconds: 220),
                      curve: Curves.easeOutCubic,
                      child: AnimatedOpacity(
                        opacity: showChrome ? 1.0 : 0.0,
                        duration: const Duration(milliseconds: 200),
                        curve: Curves.easeOut,
                        child: Center(
                          child: Padding(
                            padding: EdgeInsets.symmetric(
                              horizontal: isCompact ? 10 : 20,
                            ),
                            child: ConstrainedBox(
                              constraints: const BoxConstraints(maxWidth: 680),
                              child: MouseRegion(
                                onEnter: (_) {
                                  _hoveringBar = true;
                                  _hideTimer?.cancel();
                                },
                                onExit: (_) {
                                  _hoveringBar = false;
                                  _scheduleAutoHide();
                                },
                                child: ClipRRect(
                                  borderRadius: BorderRadius.circular(
                                    SolRadius.lg,
                                  ),
                                  child: BackdropFilter(
                                    filter: ImageFilter.blur(
                                      sigmaX: 20,
                                      sigmaY: 20,
                                    ),
                                    child: Container(
                                      padding: EdgeInsets.fromLTRB(
                                        isCompact ? 12 : 16,
                                        isCompact ? 6 : 8,
                                        isCompact ? 12 : 16,
                                        isCompact ? 8 : 10,
                                      ),
                                      decoration: BoxDecoration(
                                        color: Color.alphaBlend(
                                          Theme.of(context)
                                              .colorScheme
                                              .surfaceContainerHighest
                                              .withValues(alpha: 0.22),
                                          const Color(0xFF121216),
                                        ).withValues(alpha: 0.84),
                                        borderRadius: BorderRadius.circular(
                                          SolRadius.lg,
                                        ),
                                      ),
                                      child: Column(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          _VideoScrubBar(
                                            progress: progress,
                                            buffered: buffered,
                                            duration: _duration,
                                            accentColor: primary,
                                            isScrubbing: _isScrubbing,
                                            scrubFraction: _scrubFraction,
                                            onScrubStart: (fraction) {
                                              _hideTimer?.cancel();
                                              setState(() {
                                                _isScrubbing = true;
                                                _scrubFraction = fraction;
                                              });
                                            },
                                            onScrubUpdate: (fraction) {
                                              setState(
                                                () => _scrubFraction = fraction,
                                              );
                                            },
                                            onScrubEnd: (fraction) {
                                              final target = Duration(
                                                milliseconds:
                                                    (totalMs * fraction)
                                                        .round(),
                                              );
                                              setState(() {
                                                _isScrubbing = false;
                                                _position = target;
                                              });
                                              unawaited(_seekTo(target));
                                              _scheduleAutoHide();
                                            },
                                          ),
                                          const SizedBox(height: 2),
                                          Row(
                                            children: [
                                              _BarIconButton(
                                                icon: _completed
                                                    ? Symbols.replay
                                                    : (_playing
                                                          ? Symbols.pause
                                                          : Symbols.play_arrow),
                                                fill: 1,
                                                tooltip: _playing
                                                    ? 'Pause'
                                                    : 'Play',
                                                onPressed: _togglePlayPause,
                                              ),
                                              const SizedBox(width: 2),
                                              _BarIconButton(
                                                icon: _volume <= 0
                                                    ? Symbols.volume_off
                                                    : (_volume < 50
                                                          ? Symbols.volume_down
                                                          : Symbols.volume_up),
                                                tooltip: _volume <= 0
                                                    ? 'Unmute'
                                                    : 'Mute',
                                                onPressed: _toggleMute,
                                              ),
                                              if (showVolumeSlider) ...[
                                                const SizedBox(width: 4),
                                                _CompactVolumeBar(
                                                  volume: _volume.clamp(0, 100),
                                                  accentColor: Colors.white,
                                                  onChanged: (v) {
                                                    setState(() => _volume = v);
                                                    unawaited(_setVolume(v));
                                                  },
                                                ),
                                              ],
                                              const SizedBox(width: 10),
                                              Text.rich(
                                                TextSpan(
                                                  children: [
                                                    TextSpan(
                                                      text: displayPosition
                                                          .formatCompactDuration(),
                                                      style: const TextStyle(
                                                        color: Colors.white,
                                                        fontWeight:
                                                            FontWeight.w600,
                                                      ),
                                                    ),
                                                    TextSpan(
                                                      text:
                                                          ' / ${_duration.formatCompactDuration()}',
                                                      style: TextStyle(
                                                        color: Colors.white
                                                            .withValues(
                                                              alpha: 0.55,
                                                            ),
                                                        fontWeight:
                                                            FontWeight.w500,
                                                      ),
                                                    ),
                                                  ],
                                                ),
                                                style: const TextStyle(
                                                  fontSize: 12,
                                                  fontFeatures: [
                                                    FontFeature.tabularFigures(),
                                                  ],
                                                ),
                                              ),
                                              const Spacer(),
                                              if (!isCompact)
                                                _BarIconButton(
                                                  icon: _looping
                                                      ? Symbols.repeat_one
                                                      : Symbols.repeat,
                                                  active: _looping,
                                                  accentColor: primary,
                                                  tooltip: _looping
                                                      ? 'Loop on'
                                                      : 'Loop off',
                                                  onPressed: _toggleLoop,
                                                ),
                                              PopupMenuButton<double>(
                                                tooltip: 'Playback speed',
                                                initialValue: _rate,
                                                onSelected: _setRate,
                                                itemBuilder: (context) => [
                                                  for (final r in _rates)
                                                    PopupMenuItem<double>(
                                                      value: r,
                                                      child: Row(
                                                        children: [
                                                          SizedBox(
                                                            width: 20,
                                                            child:
                                                                (r - _rate)
                                                                        .abs() <
                                                                    0.05
                                                                ? Icon(
                                                                    Symbols
                                                                        .check,
                                                                    size: 16,
                                                                    color:
                                                                        primary,
                                                                  )
                                                                : null,
                                                          ),
                                                          const SizedBox(
                                                            width: 8,
                                                          ),
                                                          Text(
                                                            r == 1.0
                                                                ? '1× (Normal)'
                                                                : formatPlaybackRate(
                                                                    r,
                                                                  ),
                                                          ),
                                                        ],
                                                      ),
                                                    ),
                                                ],
                                                child: Container(
                                                  margin:
                                                      const EdgeInsets.symmetric(
                                                        horizontal: 4,
                                                      ),
                                                  padding:
                                                      const EdgeInsets.symmetric(
                                                        horizontal: 8,
                                                        vertical: 4,
                                                      ),
                                                  decoration: BoxDecoration(
                                                    color:
                                                        (_rate - 1.0).abs() >
                                                            0.01
                                                        ? primary.withValues(
                                                            alpha: 0.22,
                                                          )
                                                        : Colors.white
                                                              .withValues(
                                                                alpha: 0.1,
                                                              ),
                                                    borderRadius:
                                                        SolRadius.pillRadius,
                                                  ),
                                                  child: Text(
                                                    formatPlaybackRate(_rate),
                                                    style: TextStyle(
                                                      color:
                                                          (_rate - 1.0).abs() >
                                                              0.01
                                                          ? primary
                                                          : Colors.white,
                                                      fontSize: 11.5,
                                                      fontWeight:
                                                          FontWeight.w700,
                                                      fontFeatures: const [
                                                        FontFeature.tabularFigures(),
                                                      ],
                                                    ),
                                                  ),
                                                ),
                                              ),
                                              _BarIconButton(
                                                icon: isFullscreen
                                                    ? Symbols.fullscreen_exit
                                                    : Symbols.fullscreen,
                                                tooltip: isFullscreen
                                                    ? 'Exit fullscreen'
                                                    : 'Fullscreen',
                                                onPressed: widget
                                                    .state
                                                    .toggleFullscreen,
                                              ),
                                            ],
                                          ),
                                        ],
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

class _VideoScrubBar extends StatefulWidget {
  final double progress;
  final double buffered;
  final Duration duration;
  final Color accentColor;
  final bool isScrubbing;
  final double scrubFraction;
  final ValueChanged<double> onScrubStart;
  final ValueChanged<double> onScrubUpdate;
  final ValueChanged<double> onScrubEnd;

  const _VideoScrubBar({
    required this.progress,
    required this.buffered,
    required this.duration,
    required this.accentColor,
    required this.isScrubbing,
    required this.scrubFraction,
    required this.onScrubStart,
    required this.onScrubUpdate,
    required this.onScrubEnd,
  });

  @override
  State<_VideoScrubBar> createState() => _VideoScrubBarState();
}

class _VideoScrubBarState extends State<_VideoScrubBar> {
  bool _hovered = false;

  double _fractionFor(double dx, double width) {
    if (width <= 0) return 0;
    return (dx / width).clamp(0.0, 1.0).toDouble();
  }

  @override
  Widget build(BuildContext context) {
    final expanded = _hovered || widget.isScrubbing;
    final trackHeight = expanded ? 5.0 : 3.5;
    final thumbRadius = expanded ? 6.5 : 0.0;
    final activeProgress = widget.isScrubbing
        ? widget.scrubFraction
        : widget.progress;

    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth;
        final thumbX = (activeProgress * width).clamp(0.0, width);
        final previewTime = Duration(
          milliseconds: (widget.duration.inMilliseconds * widget.scrubFraction)
              .round(),
        );

        return MouseRegion(
          cursor: SystemMouseCursors.click,
          onEnter: (_) => setState(() => _hovered = true),
          onExit: (_) => setState(() => _hovered = false),
          child: GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTapDown: (d) {
              final f = _fractionFor(d.localPosition.dx, width);
              widget.onScrubStart(f);
              widget.onScrubEnd(f);
            },
            onHorizontalDragStart: (d) =>
                widget.onScrubStart(_fractionFor(d.localPosition.dx, width)),
            onHorizontalDragUpdate: (d) =>
                widget.onScrubUpdate(_fractionFor(d.localPosition.dx, width)),
            onHorizontalDragEnd: (_) => widget.onScrubEnd(widget.scrubFraction),
            child: SizedBox(
              height: 24,
              child: Stack(
                clipBehavior: Clip.none,
                alignment: Alignment.centerLeft,
                children: [
                  if (widget.isScrubbing && widget.duration > Duration.zero)
                    Positioned(
                      left: (thumbX - 28).clamp(0.0, math.max(0.0, width - 56)),
                      bottom: 24,
                      child: MediaChromeSurface.pill(
                        height: null,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 4,
                        ),
                        child: Text(
                          previewTime.formatCompactDuration(),
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 11,
                            fontWeight: FontWeight.w700,
                            fontFeatures: [FontFeature.tabularFigures()],
                          ),
                        ),
                      ),
                    ),
                  // Base track
                  ClipRRect(
                    borderRadius: BorderRadius.circular(999),
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 140),
                      height: trackHeight,
                      width: width,
                      color: Colors.white.withValues(alpha: 0.24),
                      child: Stack(
                        children: [
                          FractionallySizedBox(
                            widthFactor: widget.buffered,
                            child: Container(
                              color: Colors.white.withValues(alpha: 0.42),
                            ),
                          ),
                          FractionallySizedBox(
                            widthFactor: activeProgress,
                            child: Container(color: widget.accentColor),
                          ),
                        ],
                      ),
                    ),
                  ),
                  // Thumb dot
                  Positioned(
                    left: (thumbX - thumbRadius).clamp(
                      0.0,
                      math.max(0.0, width - thumbRadius * 2),
                    ),
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 140),
                      width: thumbRadius * 2,
                      height: thumbRadius * 2,
                      decoration: BoxDecoration(
                        color: Colors.white,
                        shape: BoxShape.circle,
                        boxShadow: expanded
                            ? const [
                                BoxShadow(
                                  color: Color(0x66000000),
                                  blurRadius: 6,
                                ),
                              ]
                            : null,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }
}

class _CompactVolumeBar extends StatefulWidget {
  final double volume;
  final Color accentColor;
  final ValueChanged<double> onChanged;

  const _CompactVolumeBar({
    required this.volume,
    required this.accentColor,
    required this.onChanged,
  });

  @override
  State<_CompactVolumeBar> createState() => _CompactVolumeBarState();
}

class _CompactVolumeBarState extends State<_CompactVolumeBar> {
  static const double _width = 68;
  bool _hovered = false;
  bool _dragging = false;

  void _updateFromDx(double dx) {
    final next = ((dx / _width).clamp(0.0, 1.0) * 100.0).toDouble();
    widget.onChanged(next);
  }

  @override
  Widget build(BuildContext context) {
    final active = _hovered || _dragging;
    final fraction = (widget.volume / 100.0).clamp(0.0, 1.0);
    final thumbRadius = active ? 5.5 : 4.0;
    final thumbX = (fraction * _width).clamp(0.0, _width);

    return MouseRegion(
      cursor: SystemMouseCursors.click,
      onEnter: (_) => setState(() => _hovered = true),
      onExit: (_) => setState(() => _hovered = false),
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTapDown: (d) => _updateFromDx(d.localPosition.dx),
        onHorizontalDragStart: (d) {
          setState(() => _dragging = true);
          _updateFromDx(d.localPosition.dx);
        },
        onHorizontalDragUpdate: (d) => _updateFromDx(d.localPosition.dx),
        onHorizontalDragEnd: (_) => setState(() => _dragging = false),
        child: SizedBox(
          width: _width,
          height: 24,
          child: Stack(
            clipBehavior: Clip.none,
            alignment: Alignment.centerLeft,
            children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(999),
                child: AnimatedContainer(
                  duration: const Duration(milliseconds: 120),
                  width: _width,
                  height: active ? 4.5 : 3.5,
                  color: Colors.white.withValues(alpha: 0.24),
                  child: FractionallySizedBox(
                    alignment: Alignment.centerLeft,
                    widthFactor: fraction,
                    child: ColoredBox(color: widget.accentColor),
                  ),
                ),
              ),
              Positioned(
                left: (thumbX - thumbRadius).clamp(
                  0.0,
                  _width - thumbRadius * 2,
                ),
                child: AnimatedContainer(
                  duration: const Duration(milliseconds: 120),
                  width: thumbRadius * 2,
                  height: thumbRadius * 2,
                  decoration: const BoxDecoration(
                    color: Colors.white,
                    shape: BoxShape.circle,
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

class _BarIconButton extends StatelessWidget {
  final IconData icon;
  final VoidCallback onPressed;
  final String tooltip;
  final bool active;
  final Color? accentColor;
  final double? fill;

  const _BarIconButton({
    required this.icon,
    required this.onPressed,
    required this.tooltip,
    this.active = false,
    this.accentColor,
    this.fill,
  });

  @override
  Widget build(BuildContext context) {
    final activeBg = active
        ? (accentColor ?? Colors.white).withValues(alpha: 0.2)
        : Colors.transparent;
    return IconButton(
      tooltip: tooltip,
      onPressed: onPressed,
      visualDensity: VisualDensity.compact,
      style: IconButton.styleFrom(
        backgroundColor: activeBg,
        hoverColor: Colors.white.withValues(alpha: 0.1),
        highlightColor: Colors.white.withValues(alpha: 0.16),
      ),
      padding: const EdgeInsets.all(6),
      constraints: const BoxConstraints(minWidth: 34, minHeight: 34),
      icon: Icon(
        icon,
        size: 20,
        fill: fill ?? (active ? 1 : 0),
        color: active ? (accentColor ?? Colors.white) : Colors.white,
      ),
    );
  }
}

class _VideoErrorWidget extends StatelessWidget {
  final String errorMessage;
  final VoidCallback onRetry;
  final double aspectRatio;

  const _VideoErrorWidget({
    required this.errorMessage,
    required this.onRetry,
    required this.aspectRatio,
  });

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: MediaChromeTokens.stageBackground,
      child: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(20),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 380),
            child: Container(
              padding: const EdgeInsets.all(20),
              decoration: BoxDecoration(
                color: const Color(0xFF141418),
                borderRadius: SolRadius.cardRadius,
                border: Border.all(color: MediaChromeTokens.surfaceBorder),
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Container(
                    width: 48,
                    height: 48,
                    decoration: BoxDecoration(
                      color: Colors.white.withValues(alpha: 0.08),
                      shape: BoxShape.circle,
                    ),
                    child: const Icon(
                      Symbols.videocam_off,
                      size: 24,
                      color: Colors.white70,
                    ),
                  ),
                  const SizedBox(height: 14),
                  const Text(
                    'Unable to play video',
                    style: TextStyle(
                      color: Colors.white,
                      fontSize: 16,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    errorMessage,
                    textAlign: TextAlign.center,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: Colors.white60,
                      fontSize: 12,
                      height: 1.4,
                    ),
                  ),
                  const SizedBox(height: 18),
                  Wrap(
                    spacing: 10,
                    runSpacing: 8,
                    alignment: WrapAlignment.center,
                    children: [
                      FilledButton.icon(
                        onPressed: onRetry,
                        icon: const Icon(Symbols.refresh, size: 18),
                        label: const Text('Retry'),
                      ),
                      OutlinedButton.icon(
                        onPressed: () {
                          Clipboard.setData(ClipboardData(text: errorMessage));
                          ScaffoldMessenger.of(context).showSnackBar(
                            const SnackBar(
                              content: Text('Error details copied'),
                              duration: Duration(seconds: 2),
                            ),
                          );
                        },
                        style: OutlinedButton.styleFrom(
                          foregroundColor: Colors.white70,
                          side: const BorderSide(
                            color: MediaChromeTokens.surfaceBorder,
                          ),
                        ),
                        icon: const Icon(Symbols.content_copy, size: 16),
                        label: const Text('Copy details'),
                      ),
                    ],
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
