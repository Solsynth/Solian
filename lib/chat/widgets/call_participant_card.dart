import 'dart:async';

import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_nameplate.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/pods/call_participants.dart';
import 'package:island/core/theme.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:livekit_client/livekit_client.dart';
import 'package:material_symbols_icons/material_symbols_icons.dart';
import 'package:material_ui/material_ui.dart';

class CallParticipantCard extends HookConsumerWidget {
  final CallParticipantLive live;
  const CallParticipantCard({super.key, required this.live});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    useListenable(live.remoteParticipant);
    ref.watch(callProvider);
    final callNotifier = ref.watch(callProvider.notifier);
    final participantAccount = ref.watch(
      callParticipantAccountProvider(live.participant.identity),
    );
    final isAdmin = callNotifier.isAdmin;
    final isLocalParticipant = live.remoteParticipant is LocalParticipant;
    final targetAccountId = participantAccount.value?.id;
    final canModerate =
        isAdmin &&
        !isLocalParticipant &&
        targetAccountId != null &&
        targetAccountId.isNotEmpty;
    final moderationLoading = useState(false);

    Future<void> handleMuteToggle() async {
      moderationLoading.value = true;
      try {
        if (live.remoteParticipant.isMuted) {
          await callNotifier.unmuteParticipantByAccountId(targetAccountId!);
          showSnackBar('Participant unmuted');
        } else {
          await callNotifier.muteParticipantByAccountId(targetAccountId!);
          showSnackBar('Participant muted');
        }
      } catch (err) {
        showErrorAlert(err);
      } finally {
        moderationLoading.value = false;
      }
    }

    Future<void> handleKickParticipant() async {
      final confirmed = await showConfirmAlert(
        'Remove this participant from the call?',
        'Kick participant',
        icon: Symbols.person_remove,
        isDanger: true,
      );
      if (!confirmed) return;

      moderationLoading.value = true;
      try {
        await callNotifier.kickParticipantByAccountId(targetAccountId!);
        showSnackBar('Participant removed');
        if (context.mounted) {
          Navigator.of(context).pop();
        }
      } catch (err) {
        showErrorAlert(err);
      } finally {
        moderationLoading.value = false;
      }
    }

    final volumeSliderValue = useState(callNotifier.getParticipantVolume(live));
    final lastNonZeroVolume = useRef(
      volumeSliderValue.value > 0.001 ? volumeSliderValue.value : 1.0,
    );
    final videoQuarterTurns = callNotifier.getParticipantVideoQuarterTurns(
      live,
    );
    final hasActiveVideo = live.hasActiveVideo;
    final colorScheme = Theme.of(context).colorScheme;
    final textTheme = Theme.of(context).textTheme;

    final displayName =
        participantAccount.value?.nick ??
        (live.participant.name.isNotEmpty
            ? live.participant.name
            : live.participant.identity);

    final qualityInfo = switch (live.remoteParticipant.connectionQuality) {
      ConnectionQuality.excellent => (
        Symbols.signal_cellular_alt,
        'Excellent',
        colorScheme.primary,
      ),
      ConnectionQuality.good => (
        Symbols.signal_cellular_alt_2_bar,
        'Good',
        colorScheme.secondary,
      ),
      ConnectionQuality.poor => (
        Symbols.signal_cellular_alt_1_bar,
        'Poor',
        colorScheme.error,
      ),
      ConnectionQuality.lost => (
        Symbols.signal_cellular_off,
        'Lost',
        colorScheme.error,
      ),
      _ => (
        Symbols.signal_cellular_null,
        'Connecting',
        colorScheme.onSurfaceVariant,
      ),
    };

    return SheetScaffold(
      titleText: displayName,
      heightFactor: 0.72,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.lg,
          SolSpace.xs,
          SolSpace.lg,
          SolSpace.xxl,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            ClipRRect(
              borderRadius: SolRadius.cardRadius,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: colorScheme.surfaceContainerLow,
                  borderRadius: SolRadius.cardRadius,
                ),
                child: AccountNameplate(
                  name: live.participant.identity,
                  isOutlined: false,
                  padding: EdgeInsets.zero,
                ),
              ),
            ),
            const Gap(SolSpace.md),
            Wrap(
              spacing: SolSpace.sm,
              runSpacing: SolSpace.xs,
              children: [
                _StatusChip(
                  icon: qualityInfo.$1,
                  label: qualityInfo.$2,
                  color: qualityInfo.$3,
                ),
                _StatusChip(
                  icon: live.isMuted ? Symbols.mic_off : Symbols.mic,
                  label: live.isMuted ? 'Mic muted' : 'Mic active',
                  color: live.isMuted
                      ? colorScheme.error
                      : colorScheme.onSurfaceVariant,
                ),
                if (live.isScreenSharing)
                  _StatusChip(
                    icon: Symbols.screen_share,
                    label: 'Sharing screen',
                    color: colorScheme.primary,
                  ),
                if (isLocalParticipant)
                  _StatusChip(
                    icon: Symbols.person,
                    label: 'You',
                    color: colorScheme.secondary,
                  ),
              ],
            ),
            if (!isLocalParticipant) ...[
              const Gap(SolSpace.lg),
              _SectionCard(
                title: 'Volume',
                child: Row(
                  children: [
                    IconButton(
                      onPressed: () {
                        final isMuted = volumeSliderValue.value <= 0.001;
                        final next = isMuted ? lastNonZeroVolume.value : 0.0;
                        if (!isMuted) {
                          lastNonZeroVolume.value = volumeSliderValue.value;
                        }
                        volumeSliderValue.value = next;
                        callNotifier.setParticipantVolume(live, next);
                      },
                      tooltip: volumeSliderValue.value <= 0.001
                          ? 'Unmute track'
                          : 'Mute track',
                      visualDensity: VisualDensity.compact,
                      icon: Icon(
                        volumeSliderValue.value <= 0.001
                            ? Symbols.volume_off
                            : Symbols.volume_up,
                        size: 20,
                        color: volumeSliderValue.value <= 0.001
                            ? colorScheme.error
                            : colorScheme.onSurfaceVariant,
                      ),
                    ),
                    Expanded(
                      child: Slider(
                        max: 2,
                        value: volumeSliderValue.value,
                        onChanged: (v) {
                          volumeSliderValue.value = v;
                          if (v > 0.001) {
                            lastNonZeroVolume.value = v;
                          }
                        },
                        onChangeEnd: (v) =>
                            callNotifier.setParticipantVolume(live, v),
                        year2023: true,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 4,
                        ),
                      ),
                    ),
                    SizedBox(
                      width: 48,
                      child: Text(
                        '${(volumeSliderValue.value * 100).toStringAsFixed(0)}%',
                        textAlign: TextAlign.end,
                        style: textTheme.labelLarge?.copyWith(
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
            if (hasActiveVideo) ...[
              const Gap(SolSpace.md),
              _SectionCard(
                title: 'Video',
                child: Row(
                  children: [
                    FilledButton.tonalIcon(
                      onPressed: () =>
                          callNotifier.rotateParticipantVideo(live),
                      icon: const Icon(Symbols.rotate_right, size: 18),
                      label: Text(
                        videoQuarterTurns == 0
                            ? 'Rotate 90°'
                            : 'Rotate (${videoQuarterTurns * 90}°)',
                      ),
                    ),
                    if (videoQuarterTurns != 0) ...[
                      const Gap(SolSpace.sm),
                      TextButton(
                        onPressed: () =>
                            callNotifier.resetParticipantVideoRotation(live),
                        child: const Text('Reset'),
                      ),
                    ],
                  ],
                ),
              ),
            ],
            if (canModerate) ...[
              const Gap(SolSpace.md),
              _SectionCard(
                title: 'Moderation',
                child: Wrap(
                  spacing: SolSpace.sm,
                  runSpacing: SolSpace.sm,
                  children: [
                    FilledButton.tonalIcon(
                      onPressed: moderationLoading.value
                          ? null
                          : handleMuteToggle,
                      icon: Icon(
                        live.remoteParticipant.isMuted
                            ? Symbols.mic
                            : Symbols.mic_off,
                        size: 18,
                      ),
                      label: Text(
                        live.remoteParticipant.isMuted ? 'Unmute' : 'Mute',
                      ),
                    ),
                    FilledButton.tonalIcon(
                      onPressed: moderationLoading.value
                          ? null
                          : handleKickParticipant,
                      icon: const Icon(Symbols.person_remove, size: 18),
                      label: const Text('Remove'),
                      style: FilledButton.styleFrom(
                        foregroundColor: colorScheme.error,
                        backgroundColor: colorScheme.errorContainer.withValues(
                          alpha: 0.55,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
            const Gap(SolSpace.md),
            _CallParticipantStatsPanel(participant: live.remoteParticipant),
          ],
        ),
      ),
    );
  }
}

class _StatusChip extends StatelessWidget {
  final IconData icon;
  final String label;
  final Color color;

  const _StatusChip({
    required this.icon,
    required this.label,
    required this.color,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final textTheme = Theme.of(context).textTheme;

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.md,
        vertical: SolSpace.xs + 2,
      ),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(SolRadius.chip),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 16, color: color),
          const Gap(6),
          Text(
            label,
            style: textTheme.labelMedium?.copyWith(color: color),
          ),
        ],
      ),
    );
  }
}

class _SectionCard extends StatelessWidget {
  final String title;
  final Widget child;

  const _SectionCard({required this.title, required this.child});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final textTheme = Theme.of(context).textTheme;

    return Container(
      padding: const EdgeInsets.all(SolSpace.md),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: textTheme.labelMedium?.copyWith(
              color: colorScheme.primary,
              fontWeight: FontWeight.w600,
            ),
          ),
          const Gap(SolSpace.sm),
          child,
        ],
      ),
    );
  }
}

class _CallParticipantStatsPanel extends StatefulWidget {
  final Participant participant;
  const _CallParticipantStatsPanel({required this.participant});

  @override
  State<_CallParticipantStatsPanel> createState() =>
      _CallParticipantStatsPanelState();
}

class _CallParticipantStatsPanelState
    extends State<_CallParticipantStatsPanel> {
  final List<EventsListener<TrackEvent>> _listeners = [];
  Map<String, String> _audioStats = {};
  Map<String, String> _videoStats = {};

  double _audioTxKbps = 0;
  double _audioRxKbps = 0;
  double _videoTxKbps = 0;
  double _videoRxKbps = 0;

  @override
  void initState() {
    super.initState();
    widget.participant.addListener(_onParticipantChanged);
    _onParticipantChanged();
  }

  @override
  void didUpdateWidget(covariant _CallParticipantStatsPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.participant == widget.participant) return;
    oldWidget.participant.removeListener(_onParticipantChanged);
    widget.participant.addListener(_onParticipantChanged);
    _onParticipantChanged();
  }

  @override
  void dispose() {
    widget.participant.removeListener(_onParticipantChanged);
    _disposeTrackListeners();
    super.dispose();
  }

  void _disposeTrackListeners() {
    for (final listener in _listeners) {
      unawaited(listener.dispose());
    }
    _listeners.clear();
  }

  String _toKbps(num value) {
    if (value.isNaN || value.isInfinite) return '0 kbps';
    return '${value.toInt()} kbps';
  }

  void _onParticipantChanged() {
    _disposeTrackListeners();
    _audioStats = {};
    _videoStats = {};

    final tracks = [
      ...widget.participant.videoTrackPublications,
      ...widget.participant.audioTrackPublications,
    ];
    for (final publication in tracks) {
      final track = publication.track;
      if (track == null) continue;
      _setUpTrackListener(track);
    }

    if (mounted) {
      setState(() {});
    }
  }

  void _setUpTrackListener(Track track) {
    final listener = track.createListener();
    _listeners.add(listener);

    if (track is LocalVideoTrack) {
      listener.on<VideoSenderStatsEvent>((event) {
        if (!mounted) return;
        _videoTxKbps = event.currentBitrate.toDouble();
        final next = <String, String>{'tx': _toKbps(event.currentBitrate)};
        final firstStats =
            event.stats['f'] ?? event.stats['h'] ?? event.stats['q'];
        if (firstStats != null) {
          if (firstStats.mimeType != null) {
            next['codec'] =
                '${firstStats.mimeType!.split('/').last}/${firstStats.clockRate ?? '-'}';
          }
          next['size/fps'] =
              '${firstStats.frameWidth ?? '-'}x${firstStats.frameHeight ?? '-'} @ ${firstStats.framesPerSecond?.toStringAsFixed(1) ?? '-'}fps';
        }
        setState(() {
          _videoStats = next;
        });
      });
      return;
    }

    if (track is RemoteVideoTrack) {
      listener.on<VideoReceiverStatsEvent>((event) {
        if (!mounted) return;
        _videoRxKbps = event.currentBitrate.toDouble();
        final next = <String, String>{'rx': _toKbps(event.currentBitrate)};
        if (event.stats.mimeType != null) {
          next['codec'] =
              '${event.stats.mimeType!.split('/').last}/${event.stats.clockRate ?? '-'}';
        }
        next['size/fps'] =
            '${event.stats.frameWidth ?? '-'}x${event.stats.frameHeight ?? '-'} @ ${event.stats.framesPerSecond?.toStringAsFixed(1) ?? '-'}fps';
        next['jitter'] = '${event.stats.jitter?.toStringAsFixed(3) ?? '-'} s';
        next['frames dropped'] = '${event.stats.framesDropped ?? 0}';
        setState(() {
          _videoStats = next;
        });
      });
      return;
    }

    if (track is LocalAudioTrack) {
      listener.on<AudioSenderStatsEvent>((event) {
        if (!mounted) return;
        _audioTxKbps = event.currentBitrate.toDouble();
        final next = <String, String>{'tx': _toKbps(event.currentBitrate)};
        if (event.stats.mimeType != null) {
          next['codec'] =
              '${event.stats.mimeType!.split('/').last}/${event.stats.clockRate ?? '-'}/${event.stats.channels ?? '-'}ch';
        }
        setState(() {
          _audioStats = next;
        });
      });
      return;
    }

    if (track is RemoteAudioTrack) {
      listener.on<AudioReceiverStatsEvent>((event) {
        if (!mounted) return;
        _audioRxKbps = event.currentBitrate.toDouble();
        final next = <String, String>{'rx': _toKbps(event.currentBitrate)};
        if (event.stats.mimeType != null) {
          next['codec'] =
              '${event.stats.mimeType!.split('/').last}/${event.stats.clockRate ?? '-'}/${event.stats.channels ?? '-'}ch';
        }
        next['jitter'] = '${event.stats.jitter?.toStringAsFixed(3) ?? '-'} s';
        next['packets lost'] = '${event.stats.packetsLost ?? 0}';
        setState(() {
          _audioStats = next;
        });
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final textTheme = Theme.of(context).textTheme;
    final labelStyle = textTheme.labelMedium?.copyWith(
      color: colorScheme.onSurfaceVariant,
    );
    final valueStyle = textTheme.bodySmall?.copyWith(
      fontFamily: 'monospace',
      fontFeatures: const [FontFeature.tabularFigures()],
    );

    final totalTx = _audioTxKbps + _videoTxKbps;
    final totalRx = _audioRxKbps + _videoRxKbps;

    return _SectionCard(
      title: 'Stats',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Symbols.upload,
                size: 16,
                color: colorScheme.onSurfaceVariant,
              ),
              const Gap(6),
              Text('Up ${_toKbps(totalTx)}', style: valueStyle),
              const Gap(SolSpace.lg),
              Icon(
                Symbols.download,
                size: 16,
                color: colorScheme.onSurfaceVariant,
              ),
              const Gap(6),
              Text('Down ${_toKbps(totalRx)}', style: valueStyle),
            ],
          ),
          if (_audioStats.isNotEmpty) ...[
            const Gap(SolSpace.md),
            Text('Audio', style: labelStyle),
            const Gap(SolSpace.xs),
            ..._audioStats.entries.map(
              (e) => _StatRow(
                label: e.key,
                value: e.value,
                valueStyle: valueStyle,
              ),
            ),
          ],
          if (_videoStats.isNotEmpty) ...[
            const Gap(SolSpace.md),
            Text('Video', style: labelStyle),
            const Gap(SolSpace.xs),
            ..._videoStats.entries.map(
              (e) => _StatRow(
                label: e.key,
                value: e.value,
                valueStyle: valueStyle,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _StatRow extends StatelessWidget {
  final String label;
  final String value;
  final TextStyle? valueStyle;

  const _StatRow({required this.label, required this.value, this.valueStyle});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final textTheme = Theme.of(context).textTheme;

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        children: [
          Text(
            label,
            style: textTheme.bodySmall?.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const Gap(SolSpace.sm),
          Expanded(
            child: Text(
              value,
              textAlign: TextAlign.end,
              style: valueStyle,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ),
    );
  }
}

class CallParticipantRegion extends ConsumerWidget {
  final CallParticipantLive participant;
  final Widget child;
  const CallParticipantRegion({
    super.key,
    required this.participant,
    required this.child,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return GestureDetector(
      onTap: () => showCallParticipantCard(context, participant),
      child: child,
    );
  }
}

Future<void> showCallParticipantCard(
  BuildContext context,
  CallParticipantLive participant, {
  Offset? offset,
}) async {
  await showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => CallParticipantCard(live: participant),
  );
}
