import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/accounts/screens/progress.dart';
import 'package:island/core/notification.dart';
import 'package:island/core/websocket.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final progressionWebSocketProvider =
    NotifierProvider<ProgressionWebSocketNotifier, void>(
      ProgressionWebSocketNotifier.new,
    );

/// Listens for `progression.completed` websocket packets and drops each
/// completion into the shared top notification lane, the same lane that
/// carries system notifications and friend-status toasts. The bottom lane
/// stays reserved for running tasks.
class ProgressionWebSocketNotifier extends Notifier<void> {
  StreamSubscription? _subscription;

  @override
  void build() {
    ref.onDispose(() {
      _subscription?.cancel();
    });
    _setupListener();
  }

  void _setupListener() {
    final service = ref.read(websocketProvider);
    _subscription = service.dataStream.listen((packet) {
      if (packet.type == 'progression.completed') {
        _handleProgressionCompleted(packet);
      }
    });
  }

  void _handleProgressionCompleted(WebSocketPacket packet) {
    if (packet.data == null) return;

    try {
      final completedPacket = SnProgressionCompletedPacket.fromJson(
        packet.data!,
      );
      showCompletion(completedPacket);
      if (completedPacket.kind == 'quest') {
        ref.invalidate(questsProvider);
      } else {
        ref.invalidate(achievementsProvider);
        ref.invalidate(achievementStatsProvider);
      }
    } catch (_) {
      // Handle parse error silently.
    }
  }

  void showCompletion(SnProgressionCompletedPacket packet) {
    // A completion is a small celebration; the medium impact marks the beat
    // the old snackbar's light buzz carried, with slightly more weight.
    if (IslandUIFoundation.hapticEnabled) HapticFeedback.mediumImpact();
    final notifier = ref.read(notificationStateProvider.notifier);
    notifier.addProgression(
      ProgressionCompletionEvent(
        kind: packet.kind,
        identifier: packet.identifier,
        title: packet.title,
        periodKey: packet.periodKey,
        reward: packet.reward,
      ),
    );
  }

  void testShowCompletion({
    required String kind,
    required String title,
    String? identifier,
    SnProgressRewardDefinition? reward,
  }) {
    showCompletion(
      SnProgressionCompletedPacket(
        kind: kind,
        title: title,
        identifier:
            identifier ?? 'test_${DateTime.now().millisecondsSinceEpoch}',
        reward: reward,
      ),
    );
  }
}
