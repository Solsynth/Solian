import 'dart:async';

import 'package:flutter/foundation.dart' show listEquals;
import 'package:material_ui/material_ui.dart' show AppLifecycleState;
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:island/chat/widgets/call_button.dart'
    show activeCallParticipantCountProvider, activeCallParticipantsProvider;
import 'package:island/core/lifecycle.dart';
import 'package:island/core/network.dart';
import 'package:island/core/websocket.dart';

part 'active_calls.g.dart';

/// Lightweight participant entry carried in active-call snapshots for the chat
/// room list.
class ActiveCallParticipant {
  final String identity;
  final String name;
  final String? accountId;

  const ActiveCallParticipant({
    required this.identity,
    required this.name,
    this.accountId,
  });

  factory ActiveCallParticipant.fromJson(Map<String, dynamic> json) {
    return ActiveCallParticipant(
      identity: json['identity']?.toString() ?? '',
      name: json['name']?.toString() ?? '',
      accountId: json['account_id']?.toString(),
    );
  }

  String get displayName => name.trim().isNotEmpty ? name.trim() : identity;

  @override
  bool operator ==(Object other) =>
      other is ActiveCallParticipant &&
      other.identity == identity &&
      other.name == name &&
      other.accountId == accountId;

  @override
  int get hashCode => Object.hash(identity, name, accountId);
}

/// Active call status for a single chat room.
class RoomActiveCallStatus {
  final String roomId;
  final String? callId;
  final int participantCount;
  final List<ActiveCallParticipant> participants;

  const RoomActiveCallStatus({
    required this.roomId,
    this.callId,
    required this.participantCount,
    this.participants = const [],
  });

  factory RoomActiveCallStatus.fromJson(
    Map<String, dynamic> json, {
    String? fallbackRoomId,
  }) {
    final rawParticipants = json['participants'];
    final participants = rawParticipants is List
        ? rawParticipants
              .whereType<Map>()
              .map(
                (entry) => ActiveCallParticipant.fromJson(
                  Map<String, dynamic>.from(entry),
                ),
              )
              .toList(growable: false)
        : const <ActiveCallParticipant>[];

    final rawCount = json['participant_count'];
    final parsedCount = rawCount is num
        ? rawCount.toInt()
        : participants.length;

    return RoomActiveCallStatus(
      roomId: json['room_id']?.toString() ?? fallbackRoomId ?? '',
      callId: json['call_id']?.toString(),
      participantCount: parsedCount,
      participants: participants,
    );
  }

  bool get isActive => participantCount > 0;

  @override
  bool operator ==(Object other) =>
      other is RoomActiveCallStatus &&
      other.roomId == roomId &&
      other.callId == callId &&
      other.participantCount == participantCount &&
      listEquals(other.participants, participants);

  @override
  int get hashCode => Object.hash(
    roomId,
    callId,
    participantCount,
    Object.hashAll(participants),
  );
}

/// Tracks active voice/video call participants across all joined chat rooms so
/// the chat room list can reflect live call status without per-room polling.
@Riverpod(keepAlive: true)
class ActiveCalls extends _$ActiveCalls {
  StreamSubscription<WebSocketPacket>? _wsSubscription;
  Timer? _refreshDebounce;

  @override
  Future<Map<String, RoomActiveCallStatus>> build() async {
    final ws = ref.watch(websocketProvider);
    _wsSubscription = ws.dataStream.listen(_handlePacket);

    ref.listen(appLifecycleStateProvider, (previous, next) {
      if (next.value == AppLifecycleState.resumed &&
          previous?.value != AppLifecycleState.resumed) {
        unawaited(refresh());
      }
    });

    ref.onDispose(() {
      _wsSubscription?.cancel();
      _refreshDebounce?.cancel();
    });

    return _fetchActiveCalls();
  }

  Future<Map<String, RoomActiveCallStatus>> _fetchActiveCalls() async {
    try {
      final client = ref.read(apiClientProvider);
      final resp = await client.get('/messager/chat/realtime/active');
      final data = resp.data;
      if (data is! Map) return const {};

      final result = <String, RoomActiveCallStatus>{};
      for (final entry in data.entries) {
        final roomId = entry.key.toString();
        final value = entry.value;
        if (roomId.isEmpty || value is! Map) continue;
        final status = RoomActiveCallStatus.fromJson(
          Map<String, dynamic>.from(value),
          fallbackRoomId: roomId,
        );
        if (status.isActive) {
          result[status.roomId] = status;
        }
      }
      return Map.unmodifiable(result);
    } catch (_) {
      // Older servers without /active or transient network errors should not
      // break the chat list screen.
      return const {};
    }
  }

  void _handlePacket(WebSocketPacket packet) {
    final data = packet.data;
    if (data == null) return;

    if (packet.type == 'call.participants.updated') {
      final status = RoomActiveCallStatus.fromJson(data);
      if (status.roomId.isEmpty) return;
      applyRoomUpdate(status);
      ref.invalidate(activeCallParticipantCountProvider(status.roomId));
      ref.invalidate(activeCallParticipantsProvider(status.roomId));
      return;
    }

    if (packet.type == 'messages.new') {
      final type = data['type']?.toString();
      if (type == 'system.call.member.joined' ||
          type == 'system.call.member.left') {
        _scheduleRefresh();
      }
    }
  }

  void _scheduleRefresh() {
    _refreshDebounce?.cancel();
    _refreshDebounce = Timer(const Duration(milliseconds: 400), () {
      if (ref.mounted) {
        unawaited(refresh());
      }
    });
  }

  void applyRoomUpdate(RoomActiveCallStatus status) {
    if (status.roomId.isEmpty) return;
    final current = state.maybeWhen(
      data: (value) => value,
      orElse: () => const <String, RoomActiveCallStatus>{},
    );
    final next = Map<String, RoomActiveCallStatus>.from(current);
    if (status.isActive) {
      next[status.roomId] = status;
    } else {
      next.remove(status.roomId);
    }
    state = AsyncData(Map.unmodifiable(next));
  }

  Future<void> refresh() async {
    final fetched = await _fetchActiveCalls();
    if (!ref.mounted) return;
    state = AsyncData(fetched);
  }
}
