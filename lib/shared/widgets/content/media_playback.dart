import 'dart:async';
import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/content/video.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

enum MediaPlaybackKind { audio, video }

class MediaPlaybackState {
  const MediaPlaybackState({
    this.uri,
    this.title = '',
    this.kind = MediaPlaybackKind.audio,
    this.aspectRatio = 16 / 9,
    this.docked = false,
    this.playing = false,
    this.buffering = false,
    this.completed = false,
    this.position = Duration.zero,
    this.duration = Duration.zero,
    this.buffered = Duration.zero,
    this.volume = 100.0,
    this.muted = false,
    this.rate = 1.0,
    this.looping = false,
    this.source,
    this.fileId,
  });

  final String? uri;
  final String title;
  final MediaPlaybackKind kind;
  final double aspectRatio;
  final bool docked;
  final bool playing;
  final bool buffering;
  final bool completed;
  final Duration position;
  final Duration duration;
  final Duration buffered;
  final double volume;
  final bool muted;
  final double rate;
  final bool looping;

  /// Optional tag identifying who opened the media (e.g. `chat:<roomId>`
  /// for chat voice messages), used to tear playback down with its owner.
  final String? source;

  /// Optional cloud file identifier associated with the active media.
  final String? fileId;

  bool get hasMedia => uri != null;

  MediaPlaybackState copyWith({
    String? uri,
    String? title,
    MediaPlaybackKind? kind,
    double? aspectRatio,
    bool? docked,
    bool? playing,
    bool? buffering,
    bool? completed,
    Duration? position,
    Duration? duration,
    Duration? buffered,
    double? volume,
    bool? muted,
    double? rate,
    bool? looping,
    String? source,
    String? fileId,
  }) => MediaPlaybackState(
    uri: uri ?? this.uri,
    title: title ?? this.title,
    kind: kind ?? this.kind,
    aspectRatio: aspectRatio ?? this.aspectRatio,
    docked: docked ?? this.docked,
    playing: playing ?? this.playing,
    buffering: buffering ?? this.buffering,
    completed: completed ?? this.completed,
    position: position ?? this.position,
    duration: duration ?? this.duration,
    buffered: buffered ?? this.buffered,
    volume: volume ?? this.volume,
    muted: muted ?? this.muted,
    rate: rate ?? this.rate,
    looping: looping ?? this.looping,
    source: source ?? this.source,
    fileId: fileId ?? this.fileId,
  );
}

final mediaPlaybackProvider =
    NotifierProvider<MediaPlaybackController, MediaPlaybackState>(
      MediaPlaybackController.new,
    );

class MediaPlaybackController extends Notifier<MediaPlaybackState> {
  static const Duration _dockPauseGrace = Duration(milliseconds: 350);
  static const Duration _firstPlaybackKickDelay = Duration(milliseconds: 1200);
  static const Duration _firstPlaybackKickSeek = Duration(milliseconds: 100);
  static const List<double> playbackRates = [0.5, 0.75, 1.0, 1.25, 1.5, 2.0];

  Player? _player;
  VideoController? _videoController;
  Player? _firstPlaybackKickedPlayer;
  Timer? _firstPlaybackKickTimer;
  DateTime? _dockedAt;
  String? _activeInlineUri;
  int _sessionId = 0;

  /// URI of the video whose full viewer registered [_viewerRestore].
  String? _viewerRestoreUri;

  /// Reopens the full viewer (the lightbox) that produced the docked video.
  VoidCallback? _viewerRestore;
  double _lastNonZeroVolume = 100.0;
  final List<StreamSubscription<dynamic>> _subscriptions = [];

  bool _isWithinDockGracePeriod() {
    final dockedAt = _dockedAt;
    if (dockedAt == null) return false;
    return DateTime.now().difference(dockedAt) <= _dockPauseGrace;
  }

  /// Lazily creates the shared [Player] on first actual media use so app
  /// startup does not allocate libmpv native memory and threads when no media
  /// is being played.
  Player get player => _ensurePlayer();

  /// Lazily creates the single [VideoController] bound to the shared [player].
  ///
  /// libmpv forbids attaching multiple render contexts to the same mpv handle,
  /// so inline viewers and the floating dock must reuse this controller instead
  /// of constructing `VideoController(player)` per widget mount.
  VideoController get videoController =>
      _videoController ??= VideoController(player);

  /// True when [candidate] is this controller's shared [Player] instance.
  bool isSharedPlayer(Player candidate) => identical(_player, candidate);

  /// URI of the media currently loaded in the shared player, if any.
  ///
  /// Widgets holding an inline player can compare this against their own URI to
  /// detect that playback was taken over (or torn down) by another owner.
  String? get activeUri => state.uri;

  /// Snapshot of the current playback state for code that holds the notifier
  /// rather than a `WidgetRef` (for example the mini-player window controller).
  MediaPlaybackState get currentState => state;

  /// The very first playback on a freshly created libmpv instance can stall
  /// before the decoder/render loop produces anything (the shared player
  /// reports `playing` but position stays at zero and no audio is heard).
  /// Seeking unblocks it, so nudge the player once per instance if the first
  /// media has not started after a short grace period.
  void _scheduleFirstPlaybackKick(Player player) {
    if (identical(_firstPlaybackKickedPlayer, player)) return;
    _firstPlaybackKickedPlayer = player;
    _firstPlaybackKickTimer?.cancel();
    _firstPlaybackKickTimer = Timer(_firstPlaybackKickDelay, () async {
      if (!identical(_player, player)) return;
      if (player.state.position > Duration.zero) return;
      if (!player.state.playing) {
        // Paused before it could stall; let the next play arm a fresh kick.
        if (identical(_firstPlaybackKickedPlayer, player)) {
          _firstPlaybackKickedPlayer = null;
        }
        return;
      }
      debugPrint('[media] First playback stalled; seeking to kick the decoder');
      try {
        await player.seek(_firstPlaybackKickSeek);
      } catch (error) {
        // The player may have been disposed while we were waiting.
        debugPrint('[media] Stalled playback kick failed: $error');
      }
    });
  }

  @visibleForTesting
  Player createPlayer() {
    ensureMediaKitInitialized();
    return Player(
      configuration: const PlayerConfiguration(bufferSize: 8 * 1024 * 1024),
    );
  }

  void _tryListen<T>(Stream<T> Function() getter, void Function(T) onData) {
    try {
      _subscriptions.add(getter().listen(onData));
    } catch (_) {
      // Test fakes may only implement core playback streams.
    }
  }

  Player _ensurePlayer() {
    final existing = _player;
    if (existing != null) return existing;

    final created = createPlayer();
    _player = created;
    _subscriptions.addAll([
      created.stream.playing.listen((value) {
        if (!value && state.docked && _isWithinDockGracePeriod()) {
          unawaited(close());
          return;
        }
        state = state.copyWith(
          playing: value,
          completed: value ? false : state.completed,
        );
        // Also covers the first manual play (media opened paused).
        if (value) _scheduleFirstPlaybackKick(created);
      }),
      created.stream.completed.listen((value) {
        if (value && state.docked && !state.looping) {
          unawaited(close());
          return;
        }
        state = state.copyWith(
          completed: value,
          playing: value ? false : state.playing,
        );
      }),
      created.stream.position.listen(
        (value) => state = state.copyWith(position: value),
      ),
      created.stream.duration.listen(
        (value) => state = state.copyWith(duration: value),
      ),
      created.stream.buffer.listen(
        (value) => state = state.copyWith(buffered: value),
      ),
    ]);
    _tryListen(
      () => created.stream.buffering,
      (value) => state = state.copyWith(buffering: value),
    );
    _tryListen(() => created.stream.volume, (value) {
      if (value > 0) _lastNonZeroVolume = value;
      state = state.copyWith(volume: value, muted: value <= 0);
    });
    _tryListen(
      () => created.stream.rate,
      (value) => state = state.copyWith(rate: value),
    );
    return created;
  }

  Future<void> _disposePlayer() async {
    final subscriptions = List<StreamSubscription<dynamic>>.of(_subscriptions);
    _subscriptions.clear();
    for (final sub in subscriptions) {
      await sub.cancel();
    }
    final existing = _player;
    _player = null;
    _videoController = null;
    _firstPlaybackKickedPlayer = null;
    _firstPlaybackKickTimer?.cancel();
    _firstPlaybackKickTimer = null;
    if (existing != null) {
      await existing.dispose();
    }
  }

  /// True when the current media was opened by a chat room's voice message.
  bool isChatVoiceOf(String roomId) => state.source == 'chat:$roomId';

  @override
  MediaPlaybackState build() {
    ref.onDispose(() {
      unawaited(_disposePlayer());
    });
    return const MediaPlaybackState();
  }

  Future<void> open({
    required String uri,
    required String title,
    required MediaPlaybackKind kind,
    required bool autoplay,
    double aspectRatio = 16 / 9,
    String? source,
    String? fileId,
  }) async {
    _sessionId++;
    _dockedAt = null;
    final activePlayer = _ensurePlayer();
    if (state.uri == uri) {
      state = state.copyWith(
        title: title.isNotEmpty ? title : state.title,
        docked: false,
        completed: autoplay ? false : state.completed,
        fileId: fileId ?? state.fileId,
      );
      if (autoplay) {
        await activePlayer.play();
        _scheduleFirstPlaybackKick(activePlayer);
      }
      return;
    }

    state = MediaPlaybackState(
      uri: uri,
      title: title,
      kind: kind,
      aspectRatio: aspectRatio,
      volume: state.volume,
      muted: state.muted,
      rate: 1.0,
      looping: false,
      source: source,
      fileId: fileId,
    );
    await activePlayer.open(Media(uri), play: autoplay);
    if (autoplay) _scheduleFirstPlaybackKick(activePlayer);
  }

  Future<void> setVolume(double volume) async {
    final clamped = volume.clamp(0.0, 100.0).toDouble();
    if (clamped > 0) _lastNonZeroVolume = clamped;
    state = state.copyWith(volume: clamped, muted: clamped <= 0);
    await _player?.setVolume(clamped);
  }

  Future<void> toggleMute() async {
    if (state.muted || state.volume <= 0) {
      final restored = _lastNonZeroVolume > 0 ? _lastNonZeroVolume : 100.0;
      await setVolume(restored);
    } else {
      _lastNonZeroVolume = state.volume;
      await setVolume(0.0);
    }
  }

  Future<void> setRate(double rate) async {
    final clamped = rate.clamp(0.25, 4.0).toDouble();
    state = state.copyWith(rate: clamped);
    await _player?.setRate(clamped);
  }

  Future<void> cycleRate() async {
    final currentIndex = playbackRates.indexWhere(
      (r) => (r - state.rate).abs() < 0.05,
    );
    final nextRate = currentIndex == -1
        ? 1.0
        : playbackRates[(currentIndex + 1) % playbackRates.length];
    await setRate(nextRate);
  }

  Future<void> toggleLoop() async {
    final next = !state.looping;
    state = state.copyWith(looping: next);
    await _player?.setPlaylistMode(
      next ? PlaylistMode.single : PlaylistMode.none,
    );
  }

  Future<void> seekRelative(Duration delta) async {
    final activePlayer = _player;
    if (activePlayer == null) return;
    final totalMs = state.duration.inMilliseconds;
    final targetMs = (state.position + delta).inMilliseconds;
    final clampedMs = totalMs > 0
        ? targetMs.clamp(0, totalMs)
        : math.max(0, targetMs);
    await activePlayer.seek(Duration(milliseconds: clampedMs));
  }

  /// Explicitly docks the active playback into the mini-player / PiP dock.
  ///
  /// Pass [uri] to dock only the media the caller is showing. Returns true
  /// when the dock now owns the playback.
  bool dockNow({String? uri}) {
    if (!state.hasMedia) return false;
    if (uri != null && state.uri != uri) return false;
    _dockedAt = null;
    state = state.copyWith(docked: true);
    return true;
  }

  /// Synchronously claims the shared player for an inline viewer so a pending
  /// [dockWhenReleased] microtask from a previous viewer cannot dispose the
  /// player underneath the newly mounted one.
  void claimInline(String uri) {
    _activeInlineUri = uri;
    _sessionId++;
  }

  /// Called when an inline viewer releases the shared player.
  ///
  /// Video never enters the dock on its own: closing the viewer stops the
  /// video unless the viewer explicitly asked for picture-in-picture with
  /// [dockNow]. Audio keeps its hands-off behavior and continues in the dock.
  void dockWhenReleased(String uri) {
    // Another inline viewer has already claimed the shared player.
    if (_activeInlineUri != null && _activeInlineUri != uri) return;
    if (_activeInlineUri == uri) _activeInlineUri = null;
    if (state.uri != uri) return;
    // The viewer already handed playback to the dock; keep it there.
    if (state.docked) return;
    final activePlayer = _player;
    final isActivelyPlaying =
        activePlayer != null &&
        state.playing &&
        activePlayer.state.playing &&
        !state.completed &&
        !activePlayer.state.completed;
    if (state.kind == MediaPlaybackKind.audio && isActivelyPlaying) {
      _dockedAt = DateTime.now();
      state = state.copyWith(docked: true);
    } else {
      unawaited(close());
    }
  }

  void restoreInline(String uri) {
    _activeInlineUri = uri;
    if (state.uri == uri) {
      _dockedAt = null;
      state = state.copyWith(docked: false);
    }
  }

  /// Registers how to return [uri]'s docked video to its full viewer.
  ///
  /// The lightbox owns the gallery the video came from, so it is the only
  /// place that can rebuild that route at the right page. The floating dock
  /// calls [restoreViewer] when the PiP is tapped instead of leaving the user
  /// with a mini player that can only be closed.
  void setViewerRestore(String uri, VoidCallback restore) {
    _viewerRestoreUri = uri;
    _viewerRestore = restore;
  }

  /// True when the docked video can go back to the viewer that opened it.
  bool get canRestoreViewer =>
      _viewerRestore != null && _viewerRestoreUri == state.uri;

  /// Reopens the full viewer for the docked video.
  void restoreViewer() {
    if (!canRestoreViewer) return;
    _viewerRestore!();
  }

  Future<void> close() async {
    final closingSession = ++_sessionId;
    _dockedAt = null;
    _activeInlineUri = null;
    _viewerRestore = null;
    _viewerRestoreUri = null;
    state = const MediaPlaybackState();
    // Wait briefly so any mounted `Video` widget (e.g. FloatingVideoDock)
    // unmounts before `Player.dispose()` disposes `PlatformVideoController.id`.
    await Future<void>.delayed(const Duration(milliseconds: 60));
    if (_sessionId != closingSession) return;
    await _disposePlayer();
  }
}

/// Formats playback speed cleanly (`1×`, `1.25×`, `1.5×`, `2×`).
String formatPlaybackRate(double rate) {
  if ((rate - rate.roundToDouble()).abs() < 0.01) {
    return '${rate.round()}×';
  }
  final twoDecimals = rate.toStringAsFixed(2);
  final trimmed = twoDecimals.endsWith('0')
      ? twoDecimals.substring(0, twoDecimals.length - 1)
      : twoDecimals;
  return '$trimmed×';
}

/// Height of the compact audio transport used by the in-app dock and the
/// separate desktop mini-player window.
const double kMediaPlaybackBarHeight = 72;

class MediaPlaybackDock extends ConsumerStatefulWidget {
  const MediaPlaybackDock({super.key});

  @override
  ConsumerState<MediaPlaybackDock> createState() => _MediaPlaybackDockState();
}

class _MediaPlaybackDockState extends ConsumerState<MediaPlaybackDock>
    with SingleTickerProviderStateMixin {
  static const double _dockHeight = kMediaPlaybackBarHeight;
  static const double _verticalInset = 20; // top 8 + bottom 12 padding
  static const Duration _animationDuration = Duration(milliseconds: 300);

  late final AnimationController _slide = AnimationController(
    vsync: this,
    duration: _animationDuration,
  )..addStatusListener(_handleAnimationStatus);

  void _handleAnimationStatus(AnimationStatus status) {
    if (status == AnimationStatus.dismissed && mounted) {
      setState(() {});
    }
  }

  @override
  void dispose() {
    _slide.removeStatusListener(_handleAnimationStatus);
    _slide.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final playback = ref.watch(mediaPlaybackProvider);
    // Video keeps playing in a floating overlay (see [FloatingVideoDock]);
    // only audio stays docked as a bottom bar.
    final visible =
        playback.docked &&
        playback.hasMedia &&
        playback.kind != MediaPlaybackKind.video;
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
      child: IgnorePointer(
        ignoring: !visible,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
          child: MediaPlaybackBar(playback: playback),
        ),
      ),
    );
  }
}

class MediaPlaybackBar extends ConsumerWidget {
  const MediaPlaybackBar({super.key, required this.playback});

  final MediaPlaybackState playback;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final controller = ref.read(mediaPlaybackProvider.notifier);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final primary = scheme.primary;
    final maxMs = playback.duration.inMilliseconds.toDouble();
    final value = playback.position.inMilliseconds
        .toDouble()
        .clamp(0.0, maxMs <= 0 ? 1.0 : maxMs)
        .toDouble();
    final buffered = playback.buffered.inMilliseconds
        .toDouble()
        .clamp(0.0, maxMs <= 0 ? 1.0 : maxMs)
        .toDouble();
    final isWide = MediaQuery.sizeOf(context).width >= 520;

    return Container(
      height: kMediaPlaybackBarHeight,
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: SolRadius.cardRadius,
        border: Border.all(
          color: scheme.outlineVariant.withValues(alpha: 0.35),
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        child: Row(
          children: [
            SizedBox(
              width: 42,
              height: 42,
              child: FilledButton(
                onPressed: playback.hasMedia
                    ? () => controller.player.playOrPause()
                    : null,
                style: FilledButton.styleFrom(
                  padding: EdgeInsets.zero,
                  shape: const CircleBorder(),
                ),
                child: playback.buffering
                    ? SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: scheme.onPrimary,
                        ),
                      )
                    : Icon(
                        playback.playing ? Symbols.pause : Symbols.play_arrow,
                        fill: 1,
                        size: 22,
                      ),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          playback.title.isEmpty ? 'Audio' : playback.title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.labelLarge?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '${playback.position.formatCompactDuration()} / ${playback.duration.formatCompactDuration()}',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 2),
                  SliderTheme(
                    data: SliderTheme.of(context).copyWith(
                      trackHeight: 3,
                      activeTrackColor: primary,
                      inactiveTrackColor: primary.withValues(alpha: 0.18),
                      secondaryActiveTrackColor: primary.withValues(
                        alpha: 0.36,
                      ),
                      thumbColor: primary,
                      thumbShape: const RoundSliderThumbShape(
                        enabledThumbRadius: 5.5,
                      ),
                      overlayShape: const RoundSliderOverlayShape(
                        overlayRadius: 12,
                      ),
                    ),
                    child: Slider(
                      value: value,
                      secondaryTrackValue: buffered,
                      max: maxMs <= 0 ? 1.0 : maxMs,
                      onChanged: maxMs <= 0
                          ? null
                          : (next) => controller.player.seek(
                              Duration(milliseconds: next.round()),
                            ),
                      padding: EdgeInsets.zero,
                      year2023: true,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 4),
            if (isWide)
              Tooltip(
                message: 'Playback speed',
                child: InkWell(
                  onTap: controller.cycleRate,
                  borderRadius: BorderRadius.circular(SolRadius.xs),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 6,
                    ),
                    child: Text(
                      formatPlaybackRate(playback.rate),
                      style: theme.textTheme.labelSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                        color: (playback.rate - 1.0).abs() > 0.01
                            ? primary
                            : scheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ),
                ),
              ),
            IconButton(
              tooltip: playback.muted ? 'Unmute' : 'Mute',
              onPressed: controller.toggleMute,
              visualDensity: VisualDensity.compact,
              icon: Icon(
                playback.muted ? Symbols.volume_off : Symbols.volume_up,
                size: 20,
                color: scheme.onSurfaceVariant,
              ),
            ),
            IconButton(
              tooltip: 'Close player',
              onPressed: controller.close,
              visualDensity: VisualDensity.compact,
              icon: Icon(
                Symbols.close,
                size: 20,
                color: scheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Floating picture-in-picture video shown while a manually docked video
/// keeps playing in the shared player. Draggable from its top bar and
/// resizable from its bottom/right edges.
class FloatingVideoDock extends ConsumerStatefulWidget {
  const FloatingVideoDock({super.key});

  @override
  ConsumerState<FloatingVideoDock> createState() => _FloatingVideoDockState();
}

class _FloatingVideoDockState extends ConsumerState<FloatingVideoDock>
    with SingleTickerProviderStateMixin {
  static const double _initialWidth = 336;
  static const double _initialMinHeight = 188;
  static const double _initialMaxHeight = 252;
  static const double _minWidth = 220;
  static const double _minHeight = 132;
  static const double _maxWidth = 580;
  static const double _maxHeight = 480;
  static const double _margin = 16;
  static const double _dragBarHeight = 40;
  static const double _edgeHandleSize = 12;
  static const double _cornerHandleSize = 24;
  static const Duration _hideDelay = Duration(milliseconds: 1800);
  static const Duration _appearDuration = Duration(milliseconds: 240);

  late final AnimationController _appear = AnimationController(
    vsync: this,
    duration: _appearDuration,
  )..addStatusListener(_handleAnimationStatus);

  void _handleAnimationStatus(AnimationStatus status) {
    if (status == AnimationStatus.dismissed && mounted) {
      setState(() {});
    }
  }

  /// Top-left corner of the card; lazily initialized to the bottom-right on
  /// the first layout and moved by dragging.
  Offset? _position;

  /// User-resized card size; lazily initialized from the video aspect ratio.
  Size? _cardSize;

  bool _mouseOver = false;
  bool _controlsVisible = true;
  Timer? _hideTimer;

  @override
  void dispose() {
    _hideTimer?.cancel();
    _appear.removeStatusListener(_handleAnimationStatus);
    _appear.dispose();
    super.dispose();
  }

  void _showControls() {
    _hideTimer?.cancel();
    if (!_controlsVisible) setState(() => _controlsVisible = true);
    _scheduleHide();
  }

  void _toggleControls() {
    if (_controlsVisible) {
      if (!ref.read(mediaPlaybackProvider).playing) return;
      _hideTimer?.cancel();
      setState(() => _controlsVisible = false);
    } else {
      _showControls();
    }
  }

  void _scheduleHide() {
    _hideTimer?.cancel();
    _hideTimer = Timer(_hideDelay, _hideIfIdle);
  }

  void _hideIfIdle() {
    if (!mounted || _mouseOver) return;
    if (!ref.read(mediaPlaybackProvider).playing) return;
    setState(() => _controlsVisible = false);
  }

  void _seekTo(double dx, double width) {
    final playback = ref.read(mediaPlaybackProvider);
    final durationMs = playback.duration.inMilliseconds;
    if (durationMs <= 0 || width <= 0) return;
    final fraction = (dx / width).clamp(0.0, 1.0).toDouble();
    ref
        .read(mediaPlaybackProvider.notifier)
        .player
        .seek(Duration(milliseconds: (durationMs * fraction).round()));
  }

  void _resizeCard(Offset delta) {
    setState(() {
      _cardSize =
          (_cardSize ?? const Size(_initialWidth, _initialMinHeight)) + delta;
    });
  }

  @override
  Widget build(BuildContext context) {
    final playback = ref.watch(mediaPlaybackProvider);
    final visible =
        playback.docked &&
        playback.hasMedia &&
        playback.kind == MediaPlaybackKind.video;
    if (visible) {
      if (!_appear.isCompleted) _appear.forward();
    } else {
      _hideTimer?.cancel();
      _controlsVisible = true;
      _mouseOver = false;
      if (!_appear.isDismissed) _appear.reverse();
      if (_appear.isDismissed) return const SizedBox.shrink();
    }

    final size = MediaQuery.sizeOf(context);
    final ratio = playback.aspectRatio <= 0 ? 16 / 9 : playback.aspectRatio;
    final initialHeight = (_initialWidth / ratio)
        .clamp(_initialMinHeight, _initialMaxHeight)
        .toDouble();
    final cardSize = _cardSize ??= Size(_initialWidth, initialHeight);
    final maxCardWidth = math.max(
      _minWidth,
      math.min(_maxWidth, size.width - 2 * _margin),
    );
    final maxCardHeight = math.max(
      _minHeight,
      math.min(_maxHeight, size.height - 2 * _margin),
    );
    final cardWidth = cardSize.width.clamp(_minWidth, maxCardWidth).toDouble();
    final cardHeight = cardSize.height
        .clamp(_minHeight, maxCardHeight)
        .toDouble();
    final maxX = math.max(0.0, size.width - cardWidth - 2 * _margin);
    final maxY = math.max(0.0, size.height - cardHeight - 2 * _margin);
    final position = _position ??= Offset(maxX, maxY);
    final left = position.dx.clamp(0.0, maxX).toDouble();
    final top = position.dy.clamp(0.0, maxY).toDouble();

    final controller = ref.read(mediaPlaybackProvider.notifier);
    // A video that docked out of the lightbox can be sent back; a video that
    // came from somewhere without a full viewer just keeps its mini controls.
    final canRestoreViewer = controller.canRestoreViewer;
    final primary = Theme.of(context).colorScheme.primary;

    final maxMs = playback.duration.inMilliseconds.toDouble();
    final progress = maxMs <= 0
        ? 0.0
        : (playback.position.inMilliseconds / maxMs).clamp(0.0, 1.0).toDouble();
    final buffered = maxMs <= 0
        ? 0.0
        : (playback.buffered.inMilliseconds / maxMs).clamp(0.0, 1.0).toDouble();

    final controlsVisible = _controlsVisible || !playback.playing;
    if (visible && playback.playing && _controlsVisible && !_mouseOver) {
      if (!(_hideTimer?.isActive ?? false)) _scheduleHide();
    }

    return Positioned(
      left: left,
      top: top,
      child: IgnorePointer(
        ignoring: !visible,
        child: FadeTransition(
          opacity: _appear,
          child: SlideTransition(
            position:
                Tween<Offset>(
                  begin: const Offset(0, 0.12),
                  end: Offset.zero,
                ).animate(
                  CurvedAnimation(
                    parent: _appear,
                    curve: Curves.easeOutCubic,
                    reverseCurve: Curves.easeInCubic,
                  ),
                ),
            child: MouseRegion(
              onEnter: (_) {
                _mouseOver = true;
                _showControls();
              },
              onHover: (_) => _showControls(),
              onExit: (_) {
                _mouseOver = false;
                _scheduleHide();
              },
              child: Container(
                width: cardWidth,
                height: cardHeight,
                decoration: BoxDecoration(
                  color: const Color(0xFF09090B),
                  borderRadius: BorderRadius.circular(SolRadius.lg),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x66000000),
                      blurRadius: 24,
                      offset: Offset(0, 10),
                    ),
                  ],
                ),
                clipBehavior: Clip.antiAlias,
                child: Material(
                  color: Colors.transparent,
                  child: Stack(
                    children: [
                      Positioned.fill(
                        child: GestureDetector(
                          behavior: HitTestBehavior.opaque,
                          // Tapping the picture is the PiP's primary action: go
                          // back to the lightbox the video came from. Only a
                          // dock without a viewer falls back to revealing the
                          // transport controls.
                          onTap: canRestoreViewer
                              ? controller.restoreViewer
                              : _toggleControls,
                          child: visible && playback.hasMedia
                              ? UniversalVideo(
                                  uri: playback.uri!,
                                  aspectRatio: playback.aspectRatio,
                                  externalPlayer: controller.player,
                                  persistent: false,
                                  controls: NoVideoControls,
                                )
                              : const ColoredBox(color: Color(0xFF09090B)),
                        ),
                      ),
                      // Bottom scrim + scrubber + time
                      Positioned(
                        left: 0,
                        right: 0,
                        bottom: 0,
                        child: IgnorePointer(
                          ignoring: !controlsVisible,
                          child: AnimatedOpacity(
                            opacity: controlsVisible ? 1 : 0,
                            duration: const Duration(milliseconds: 220),
                            curve: Curves.easeOut,
                            child: Container(
                              padding: const EdgeInsets.fromLTRB(
                                10,
                                18,
                                10,
                                10,
                              ),
                              decoration: BoxDecoration(
                                gradient: LinearGradient(
                                  begin: Alignment.bottomCenter,
                                  end: Alignment.topCenter,
                                  colors: [
                                    Colors.black.withValues(alpha: 0.72),
                                    Colors.transparent,
                                  ],
                                ),
                              ),
                              child: Column(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Row(
                                    children: [
                                      Text(
                                        '${playback.position.formatCompactDuration()} / ${playback.duration.formatCompactDuration()}',
                                        style: const TextStyle(
                                          color: Colors.white70,
                                          fontSize: 11,
                                          fontWeight: FontWeight.w600,
                                          fontFeatures: [
                                            FontFeature.tabularFigures(),
                                          ],
                                        ),
                                      ),
                                      const Spacer(),
                                      if ((playback.rate - 1.0).abs() > 0.01)
                                        Text(
                                          formatPlaybackRate(playback.rate),
                                          style: TextStyle(
                                            color: primary,
                                            fontSize: 11,
                                            fontWeight: FontWeight.w700,
                                          ),
                                        ),
                                    ],
                                  ),
                                  const SizedBox(height: 6),
                                  SizedBox(
                                    height: 14,
                                    child: LayoutBuilder(
                                      builder: (context, constraints) =>
                                          GestureDetector(
                                            behavior: HitTestBehavior.opaque,
                                            onTapDown: (details) => _seekTo(
                                              details.localPosition.dx,
                                              constraints.maxWidth,
                                            ),
                                            onHorizontalDragUpdate: (details) =>
                                                _seekTo(
                                                  details.localPosition.dx,
                                                  constraints.maxWidth,
                                                ),
                                            child: Center(
                                              child: ClipRRect(
                                                borderRadius:
                                                    BorderRadius.circular(999),
                                                child: Stack(
                                                  children: [
                                                    Container(
                                                      height: 3.5,
                                                      color: Colors.white24,
                                                    ),
                                                    FractionallySizedBox(
                                                      widthFactor: buffered,
                                                      child: Container(
                                                        height: 3.5,
                                                        color: Colors.white38,
                                                      ),
                                                    ),
                                                    FractionallySizedBox(
                                                      widthFactor: progress,
                                                      child: Container(
                                                        height: 3.5,
                                                        color: primary,
                                                      ),
                                                    ),
                                                  ],
                                                ),
                                              ),
                                            ),
                                          ),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                      // Center transport cluster
                      Center(
                        child: IgnorePointer(
                          ignoring: !controlsVisible,
                          child: AnimatedOpacity(
                            opacity: controlsVisible ? 1 : 0,
                            duration: const Duration(milliseconds: 220),
                            curve: Curves.easeOut,
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                IconButton(
                                  onPressed: () => controller.seekRelative(
                                    const Duration(seconds: -10),
                                  ),
                                  icon: const Icon(
                                    Symbols.replay_10,
                                    size: 22,
                                    color: Colors.white,
                                  ),
                                  style: IconButton.styleFrom(
                                    backgroundColor: Colors.black.withValues(
                                      alpha: 0.48,
                                    ),
                                  ),
                                ),
                                const SizedBox(width: 8),
                                IconButton.filled(
                                  onPressed: playback.hasMedia
                                      ? () => controller.player.playOrPause()
                                      : null,
                                  icon: Icon(
                                    playback.playing
                                        ? Symbols.pause
                                        : Symbols.play_arrow,
                                    size: 28,
                                    fill: 1,
                                    color: Colors.white,
                                  ),
                                  style: IconButton.styleFrom(
                                    backgroundColor: Colors.black.withValues(
                                      alpha: 0.6,
                                    ),
                                  ),
                                ),
                                const SizedBox(width: 8),
                                IconButton(
                                  onPressed: () => controller.seekRelative(
                                    const Duration(seconds: 10),
                                  ),
                                  icon: const Icon(
                                    Symbols.forward_10,
                                    size: 22,
                                    color: Colors.white,
                                  ),
                                  style: IconButton.styleFrom(
                                    backgroundColor: Colors.black.withValues(
                                      alpha: 0.48,
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                      // Draggable top bar (stays draggable even while faded).
                      Positioned(
                        left: 0,
                        right: 0,
                        top: 0,
                        child: AnimatedOpacity(
                          opacity: controlsVisible ? 1 : 0,
                          duration: const Duration(milliseconds: 220),
                          curve: Curves.easeOut,
                          child: MouseRegion(
                            cursor: SystemMouseCursors.move,
                            child: GestureDetector(
                              behavior: HitTestBehavior.opaque,
                              onPanUpdate: (details) {
                                setState(() {
                                  _position = position + details.delta;
                                });
                              },
                              child: Container(
                                height: _dragBarHeight,
                                padding: const EdgeInsets.only(
                                  left: 10,
                                  right: 4,
                                ),
                                decoration: BoxDecoration(
                                  gradient: LinearGradient(
                                    begin: Alignment.topCenter,
                                    end: Alignment.bottomCenter,
                                    colors: [
                                      Colors.black.withValues(alpha: 0.68),
                                      Colors.transparent,
                                    ],
                                  ),
                                ),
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
                                    IconButton(
                                      onPressed: controller.toggleMute,
                                      icon: Icon(
                                        playback.muted
                                            ? Symbols.volume_off
                                            : Symbols.volume_up,
                                        size: 16,
                                        fill: 1,
                                        color: Colors.white70,
                                      ),
                                      visualDensity: VisualDensity.compact,
                                      tooltip: playback.muted
                                          ? 'Unmute'
                                          : 'Mute',
                                    ),
                                    if (canRestoreViewer)
                                      IconButton(
                                        onPressed: controller.restoreViewer,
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
                          ),
                        ),
                      ),
                      // Resize handles: right edge, bottom edge, bottom-right
                      // corner. Always active, like the drag bar.
                      Positioned(
                        right: 0,
                        top: _dragBarHeight,
                        bottom: _cornerHandleSize,
                        width: _edgeHandleSize,
                        child: MouseRegion(
                          cursor: SystemMouseCursors.resizeLeftRight,
                          child: GestureDetector(
                            behavior: HitTestBehavior.opaque,
                            onHorizontalDragUpdate: (details) =>
                                _resizeCard(Offset(details.delta.dx, 0)),
                            child: const SizedBox.expand(),
                          ),
                        ),
                      ),
                      Positioned(
                        left: 0,
                        right: _cornerHandleSize,
                        bottom: 0,
                        height: _edgeHandleSize,
                        child: MouseRegion(
                          cursor: SystemMouseCursors.resizeUpDown,
                          child: GestureDetector(
                            behavior: HitTestBehavior.opaque,
                            onVerticalDragUpdate: (details) =>
                                _resizeCard(Offset(0, details.delta.dy)),
                            child: const SizedBox.expand(),
                          ),
                        ),
                      ),
                      Positioned(
                        right: 0,
                        bottom: 0,
                        width: _cornerHandleSize,
                        height: _cornerHandleSize,
                        child: MouseRegion(
                          cursor: SystemMouseCursors.resizeUpLeftDownRight,
                          child: GestureDetector(
                            behavior: HitTestBehavior.opaque,
                            onPanUpdate: (details) =>
                                _resizeCard(details.delta),
                            child: const SizedBox.expand(),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
