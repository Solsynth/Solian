import 'dart:async';
import 'dart:math' as math;

import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/content/media_playback.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

class UniversalAudio extends ConsumerStatefulWidget {
  final String uri;
  final String filename;
  final String? subtitle;
  final String? fileId;
  final bool autoplay;
  final bool expanded;

  const UniversalAudio({
    super.key,
    required this.uri,
    required this.filename,
    this.subtitle,
    this.fileId,
    this.autoplay = false,
    this.expanded = false,
  });

  @override
  ConsumerState<UniversalAudio> createState() => _UniversalAudioState();
}

class _UniversalAudioState extends ConsumerState<UniversalAudio> {
  bool _sliderWorking = false;
  Duration _sliderPosition = Duration.zero;
  MediaPlaybackController? _playbackController;

  Future<void> _initPlayer({bool? autoplay}) async {
    // NOTE: No Authorization header is sent to media_kit on purpose. The
    // media endpoint 307-redirects to a pre-signed storage URL, and mpv's
    // HTTP stack forwards custom headers on redirects, which makes the
    // signed URL reject the request (400/403) and playback fails.
    final controller =
        _playbackController ??= ref.read(mediaPlaybackProvider.notifier);
    await controller!.open(
      uri: widget.uri,
      title: widget.filename,
      kind: MediaPlaybackKind.audio,
      autoplay: autoplay ?? widget.autoplay,
      fileId: widget.fileId,
    );
  }

  @override
  void initState() {
    super.initState();
    _playbackController ??= ref.read(mediaPlaybackProvider.notifier);
    scheduleMicrotask(() {
      if (mounted) _playbackController?.restoreInline(widget.uri);
    });
    if (widget.autoplay) _initPlayer();
  }

  @override
  void didUpdateWidget(UniversalAudio oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.uri != widget.uri && widget.autoplay) {
      _initPlayer();
    }
  }

  @override
  void dispose() {
    scheduleMicrotask(() {
      _playbackController?.dockWhenReleased(widget.uri);
    });
    super.dispose();
  }

  Future<void> _togglePlay(bool isActive, MediaPlaybackController controller) async {
    if (!isActive) {
      await _initPlayer(autoplay: true);
    } else {
      final st = ref.read(mediaPlaybackProvider);
      if (st.completed) {
        await controller.player.seek(Duration.zero);
        await controller.player.play();
      } else {
        await controller.player.playOrPause();
      }
    }
    if (mounted) setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final playback = ref.watch(mediaPlaybackProvider);
    final controller = ref.read(mediaPlaybackProvider.notifier);
    final isActive = playback.uri == widget.uri;
    final isPlaying = isActive && playback.playing;
    final isBuffering = isActive && playback.buffering;
    final position = isActive ? playback.position : Duration.zero;
    final duration = isActive ? playback.duration : Duration.zero;
    final buffered = isActive ? playback.buffered : Duration.zero;
    final rate = isActive ? playback.rate : 1.0;
    final muted = isActive && playback.muted;
    final looping = isActive && playback.looping;

    if (!_sliderWorking) _sliderPosition = position;
    final maximum = duration.inMilliseconds.toDouble();
    final sliderValue = _sliderPosition.inMilliseconds
        .toDouble()
        .clamp(0.0, maximum <= 0 ? 1.0 : maximum)
        .toDouble();
    final bufferedValue = buffered.inMilliseconds
        .toDouble()
        .clamp(0.0, maximum <= 0 ? 1.0 : maximum)
        .toDouble();

    if (widget.expanded) {
      return _buildExpandedStage(
        context: context,
        controller: controller,
        isActive: isActive,
        isPlaying: isPlaying,
        isBuffering: isBuffering,
        position: _sliderWorking ? _sliderPosition : position,
        duration: duration,
        sliderValue: sliderValue,
        bufferedValue: bufferedValue,
        maximum: maximum,
        rate: rate,
        muted: muted,
        looping: looping,
      );
    }

    return _buildInlineCard(
      context: context,
      controller: controller,
      isActive: isActive,
      isPlaying: isPlaying,
      isBuffering: isBuffering,
      position: _sliderWorking ? _sliderPosition : position,
      duration: duration,
      sliderValue: sliderValue,
      bufferedValue: bufferedValue,
      maximum: maximum,
      rate: rate,
    );
  }

  Widget _buildInlineCard({
    required BuildContext context,
    required MediaPlaybackController controller,
    required bool isActive,
    required bool isPlaying,
    required bool isBuffering,
    required Duration position,
    required Duration duration,
    required double sliderValue,
    required double bufferedValue,
    required double maximum,
    required double rate,
  }) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final primary = scheme.primary;
    final title = widget.filename.isEmpty ? 'Audio' : widget.filename;

    return LayoutBuilder(
      builder: (context, constraints) {
        final showExtraControls =
            !constraints.maxWidth.isFinite || constraints.maxWidth >= 320;

        return Container(
          decoration: BoxDecoration(
            color: scheme.surfaceContainerLow,
            borderRadius: SolRadius.cardRadius,
            border: Border.all(
              color: isActive
                  ? primary.withValues(alpha: 0.35)
                  : scheme.outlineVariant.withValues(alpha: 0.32),
            ),
          ),
          padding: const EdgeInsets.fromLTRB(14, 12, 14, 10),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Container(
                    width: 40,
                    height: 40,
                    decoration: BoxDecoration(
                      color: isActive
                          ? scheme.primaryContainer
                          : scheme.surfaceContainerHighest,
                      borderRadius: BorderRadius.circular(SolRadius.sm),
                    ),
                    child: Center(
                      child: isPlaying
                          ? _AnimatedEqualizer(
                              color: scheme.onPrimaryContainer,
                              size: 18,
                            )
                          : Icon(
                              Symbols.music_note,
                              fill: 1,
                              size: 20,
                              color: isActive
                                  ? scheme.onPrimaryContainer
                                  : scheme.onSurfaceVariant,
                            ),
                    ),
                  ),
                  const Gap(12),
                  Expanded(
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const Gap(2),
                        Row(
                          children: [
                            if (widget.subtitle?.isNotEmpty ?? false) ...[
                              Flexible(
                                child: Text(
                                  widget.subtitle!,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: scheme.onSurfaceVariant,
                                  ),
                                ),
                              ),
                              if (isActive || duration > Duration.zero)
                                Text(
                                  ' · ',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: scheme.onSurfaceVariant,
                                  ),
                                ),
                            ],
                            Text(
                              duration > Duration.zero
                                  ? '${position.formatCompactDuration()} / ${duration.formatCompactDuration()}'
                                  : (isActive ? 'Loading…' : 'Ready to play'),
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: isActive
                                    ? primary
                                    : scheme.onSurfaceVariant,
                                fontWeight: isActive
                                    ? FontWeight.w600
                                    : FontWeight.w400,
                                fontFeatures: const [
                                  FontFeature.tabularFigures(),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  if (showExtraControls && isActive) ...[
                    const Gap(4),
                    Tooltip(
                      message: 'Playback speed',
                      child: InkWell(
                        onTap: controller.cycleRate,
                        borderRadius: BorderRadius.circular(SolRadius.xs),
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 4,
                          ),
                          decoration: BoxDecoration(
                            color: (rate - 1.0).abs() > 0.01
                                ? scheme.primaryContainer
                                : scheme.surfaceContainerHigh,
                            borderRadius: BorderRadius.circular(SolRadius.xs),
                          ),
                          child: Text(
                            formatPlaybackRate(rate),
                            style: theme.textTheme.labelSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                              color: (rate - 1.0).abs() > 0.01
                                  ? scheme.onPrimaryContainer
                                  : scheme.onSurfaceVariant,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ],
              ),
              const Gap(8),
              Row(
                children: [
                  SizedBox(
                    width: 36,
                    height: 36,
                    child: FilledButton(
                      onPressed: () => _togglePlay(isActive, controller),
                      style: FilledButton.styleFrom(
                        padding: EdgeInsets.zero,
                        shape: const CircleBorder(),
                      ),
                      child: isBuffering
                          ? SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                color: scheme.onPrimary,
                              ),
                            )
                          : Icon(
                              isPlaying ? Symbols.pause : Symbols.play_arrow,
                              fill: 1,
                              size: 20,
                            ),
                    ),
                  ),
                  const Gap(8),
                  Expanded(
                    child: SliderTheme(
                      data: SliderTheme.of(context).copyWith(
                        trackHeight: 4,
                        activeTrackColor: primary,
                        inactiveTrackColor: primary.withValues(alpha: 0.16),
                        secondaryActiveTrackColor: primary.withValues(
                          alpha: 0.34,
                        ),
                        thumbColor: primary,
                        thumbShape: const RoundSliderThumbShape(
                          enabledThumbRadius: 6,
                        ),
                        overlayShape: const RoundSliderOverlayShape(
                          overlayRadius: 14,
                        ),
                      ),
                      child: Slider(
                        value: sliderValue,
                        secondaryTrackValue: bufferedValue,
                        max: maximum <= 0 ? 1.0 : maximum,
                        onChangeStart: maximum <= 0
                            ? null
                            : (_) => setState(() => _sliderWorking = true),
                        onChanged: maximum <= 0
                            ? null
                            : (value) {
                                setState(() {
                                  _sliderPosition = Duration(
                                    milliseconds: value.toInt(),
                                  );
                                });
                              },
                        onChangeEnd: maximum <= 0
                            ? null
                            : (value) {
                                final target = Duration(
                                  milliseconds: value.toInt(),
                                );
                                setState(() {
                                  _sliderPosition = target;
                                  _sliderWorking = false;
                                });
                                controller.player.seek(target);
                              },
                        year2023: true,
                        padding: EdgeInsets.zero,
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
        );
      },
    );
  }

  Widget _buildExpandedStage({
    required BuildContext context,
    required MediaPlaybackController controller,
    required bool isActive,
    required bool isPlaying,
    required bool isBuffering,
    required Duration position,
    required Duration duration,
    required double sliderValue,
    required double bufferedValue,
    required double maximum,
    required double rate,
    required bool muted,
    required bool looping,
  }) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final primary = scheme.primary;
    final title = widget.filename.isEmpty ? 'Audio' : widget.filename;

    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 20),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 440),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              // Tactile audio medallion
              AnimatedContainer(
                duration: const Duration(milliseconds: 350),
                curve: Curves.easeOutCubic,
                width: 148,
                height: 148,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  gradient: RadialGradient(
                    colors: [
                      primary.withValues(alpha: isPlaying ? 0.34 : 0.2),
                      scheme.surfaceContainerHigh,
                    ],
                  ),
                  border: Border.all(
                    color: primary.withValues(alpha: isPlaying ? 0.45 : 0.18),
                    width: 1.5,
                  ),
                  boxShadow: isPlaying
                      ? [
                          BoxShadow(
                            color: primary.withValues(alpha: 0.22),
                            blurRadius: 32,
                            spreadRadius: 2,
                          ),
                        ]
                      : null,
                ),
                child: Center(
                  child: isPlaying
                      ? _AnimatedEqualizer(color: primary, size: 42)
                      : Icon(
                          Symbols.music_note,
                          fill: 1,
                          size: 52,
                          color: primary,
                        ),
                ),
              ),
              const Gap(28),
              Text(
                title,
                textAlign: TextAlign.center,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.titleLarge?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
              ),
              if (widget.subtitle?.isNotEmpty ?? false) ...[
                const Gap(6),
                Text(
                  widget.subtitle!,
                  textAlign: TextAlign.center,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
              const Gap(28),
              // Scrubber
              SliderTheme(
                data: SliderTheme.of(context).copyWith(
                  trackHeight: 5,
                  activeTrackColor: primary,
                  inactiveTrackColor: primary.withValues(alpha: 0.16),
                  secondaryActiveTrackColor: primary.withValues(alpha: 0.34),
                  thumbColor: primary,
                  thumbShape: const RoundSliderThumbShape(
                    enabledThumbRadius: 7,
                  ),
                  overlayShape: const RoundSliderOverlayShape(
                    overlayRadius: 16,
                  ),
                ),
                child: Slider(
                  value: sliderValue,
                  secondaryTrackValue: bufferedValue,
                  max: maximum <= 0 ? 1.0 : maximum,
                  onChangeStart: maximum <= 0
                      ? null
                      : (_) => setState(() => _sliderWorking = true),
                  onChanged: maximum <= 0
                      ? null
                      : (value) {
                          setState(() {
                            _sliderPosition = Duration(
                              milliseconds: value.toInt(),
                            );
                          });
                        },
                  onChangeEnd: maximum <= 0
                      ? null
                      : (value) {
                          final target = Duration(milliseconds: value.toInt());
                          setState(() {
                            _sliderPosition = target;
                            _sliderWorking = false;
                          });
                          controller.player.seek(target);
                        },
                  year2023: true,
                  padding: EdgeInsets.zero,
                ),
              ),
              const Gap(6),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    position.formatCompactDuration(),
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                      fontWeight: FontWeight.w600,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                  Text(
                    duration.formatCompactDuration(),
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                      fontWeight: FontWeight.w600,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                ],
              ),
              const Gap(20),
              // Primary transport row
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  IconButton(
                    tooltip: looping ? 'Loop on' : 'Loop off',
                    onPressed: isActive ? controller.toggleLoop : null,
                    icon: Icon(
                      looping ? Symbols.repeat_one : Symbols.repeat,
                      color: looping ? primary : scheme.onSurfaceVariant,
                    ),
                  ),
                  const Gap(8),
                  IconButton.filledTonal(
                    tooltip: 'Back 15s',
                    onPressed: isActive
                        ? () => controller.seekRelative(
                            const Duration(seconds: -15),
                          )
                        : null,
                    icon: const Icon(Symbols.replay_10),
                  ),
                  const Gap(14),
                  SizedBox(
                    width: 64,
                    height: 64,
                    child: FilledButton(
                      onPressed: () => _togglePlay(isActive, controller),
                      style: FilledButton.styleFrom(
                        padding: EdgeInsets.zero,
                        shape: const CircleBorder(),
                      ),
                      child: isBuffering
                          ? SizedBox(
                              width: 24,
                              height: 24,
                              child: CircularProgressIndicator(
                                strokeWidth: 2.5,
                                color: scheme.onPrimary,
                              ),
                            )
                          : Icon(
                              isPlaying ? Symbols.pause : Symbols.play_arrow,
                              fill: 1,
                              size: 32,
                            ),
                    ),
                  ),
                  const Gap(14),
                  IconButton.filledTonal(
                    tooltip: 'Forward 15s',
                    onPressed: isActive
                        ? () => controller.seekRelative(
                            const Duration(seconds: 15),
                          )
                        : null,
                    icon: const Icon(Symbols.forward_10),
                  ),
                  const Gap(8),
                  IconButton(
                    tooltip: muted ? 'Unmute' : 'Mute',
                    onPressed: isActive ? controller.toggleMute : null,
                    icon: Icon(
                      muted ? Symbols.volume_off : Symbols.volume_up,
                      color: muted ? primary : scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
              const Gap(16),
              // Secondary speed pill
              ActionChip(
                avatar: Icon(
                  Symbols.speed,
                  size: 16,
                  color: (rate - 1.0).abs() > 0.01
                      ? primary
                      : scheme.onSurfaceVariant,
                ),
                label: Text(
                  'Speed ${formatPlaybackRate(rate)}',
                  style: const TextStyle(
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
                onPressed: isActive ? controller.cycleRate : null,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Subtle 3-bar animated equalizer shown only while audio is actively playing.
class _AnimatedEqualizer extends StatefulWidget {
  final Color color;
  final double size;

  const _AnimatedEqualizer({required this.color, required this.size});

  @override
  State<_AnimatedEqualizer> createState() => _AnimatedEqualizerState();
}

class _AnimatedEqualizerState extends State<_AnimatedEqualizer>
    with SingleTickerProviderStateMixin {
  late final AnimationController _ctrl = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 900),
  )..repeat();

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final barWidth = (widget.size * 0.2).clamp(2.5, 6.0);
    final gap = (widget.size * 0.14).clamp(2.0, 5.0);
    return SizedBox(
      width: widget.size,
      height: widget.size,
      child: AnimatedBuilder(
        animation: _ctrl,
        builder: (context, _) {
          final t = _ctrl.value * math.pi * 2;
          final h1 = 0.35 + 0.65 * (0.5 + 0.5 * math.sin(t));
          final h2 = 0.35 + 0.65 * (0.5 + 0.5 * math.sin(t + 2.1));
          final h3 = 0.35 + 0.65 * (0.5 + 0.5 * math.sin(t + 4.2));
          return Row(
            mainAxisAlignment: MainAxisAlignment.center,
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              _bar(barWidth, widget.size * h1),
              SizedBox(width: gap),
              _bar(barWidth, widget.size * h2),
              SizedBox(width: gap),
              _bar(barWidth, widget.size * h3),
            ],
          );
        },
      ),
    );
  }

  Widget _bar(double w, double h) => Container(
    width: w,
    height: h,
    decoration: BoxDecoration(
      color: widget.color,
      borderRadius: BorderRadius.circular(999),
    ),
  );
}
