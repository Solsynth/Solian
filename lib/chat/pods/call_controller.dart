import 'dart:async';
import 'dart:io';
import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_webrtc/flutter_webrtc.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:livekit_client/livekit_client.dart' as lk;
import 'package:logging/logging.dart';
import 'package:permission_handler/permission_handler.dart';
import 'package:wakelock_plus/wakelock_plus.dart';

import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:island/chat/pods/call.dart';

/// Standalone call controller that does not depend on Riverpod.
/// Accepts a [Dio] client via constructor so sub-windows can use it directly.
class CallController {
  final Dio _apiClient;
  final bool Function() _preferSoftwareVoiceProcessing;

  CallController({
    required Dio apiClient,
    bool Function()? preferSoftwareVoiceProcessing,
  }) : _apiClient = apiClient,
       _preferSoftwareVoiceProcessing =
           preferSoftwareVoiceProcessing ??
           _defaultPreferSoftwareVoiceProcessing;

  static bool _defaultPreferSoftwareVoiceProcessing() => true;

  // --- LiveKit state ---
  lk.Room? _room;
  lk.LocalParticipant? _localParticipant;
  List<CallParticipantLive> _participants = const [];
  List<CallParticipantLive> _participantsView = const [];
  List<_ParticipantSnapshot> _participantSnapshots = const [];
  final Map<String, CallParticipant> _participantInfoByIdentity = {};
  lk.EventsListener? _roomListener;
  bool _isAdmin = false;
  bool _wakelockActive = false;
  Future<void>? _pendingTeardown;
  bool _isJoining = false;

  List<CallParticipantLive> get participants => _participantsView;
  lk.LocalParticipant? get localParticipant => _localParticipant;
  lk.Room? get room => _room;
  bool get isAdmin => _isAdmin;

  Map<String, double> participantsVolumes = {};
  final Map<String, int> _participantVideoQuarterTurns = {};

  // --- Observable state ---
  final ValueNotifier<CallState> stateNotifier = ValueNotifier(
    const CallState(
      isConnected: false,
      isReconnecting: false,
      isMicrophoneEnabled: true,
      isCameraEnabled: false,
      isScreenSharing: false,
      isSpeakerphone: true,
      viewMode: ViewMode.grid,
      participantSyncVersion: 0,
    ),
  );

  CallState get state => stateNotifier.value;
  set _state(CallState s) {
    if (_disposed) return;
    if (stateNotifier.value != s) {
      stateNotifier.value = s;
    }
  }

  // --- Timers ---
  static const _participantSyncInterval = Duration(milliseconds: 100);
  Timer? _reconnectTimer;
  Timer? _connectionHealthTimer;
  Timer? _reconnectGraceTimer;
  Timer? _participantSyncTimer;

  // --- Reconnection ---
  int _reconnectAttempts = 0;
  static const int _maxReconnectAttempts = 10;
  static const Duration _baseReconnectDelay = Duration(seconds: 1);
  static const Duration _maxReconnectDelay = Duration(seconds: 30);
  bool _isReconnecting = false;
  bool _shouldAutoReconnect = true;
  bool _isManualDisconnect = false;
  bool _isTerminalDisconnect = false;

  static int get maxReconnectAttempts => _maxReconnectAttempts;

  String? _roomId;
  String? get roomId => _roomId;

  SnChatRoom? _chatRoom;
  SnChatRoom? get chatRoom => _chatRoom;

  SnChatRoom? _currentRoom;

  // Cached credentials for reconnection (avoid token exchange on every retry)
  String? _cachedEndpoint;
  String? _cachedToken;

  void _setWakelock(bool enabled) {
    if (_wakelockActive == enabled) return;
    _wakelockActive = enabled;
    unawaited(
      (enabled ? WakelockPlus.enable() : WakelockPlus.disable()).catchError(
        (_) {},
      ),
    );
  }

  void _bumpParticipantSync() {
    _state = state.copyWith(
      participantSyncVersion: state.participantSyncVersion + 1,
    );
  }

  void _initRoomListeners() {
    if (_room == null) return;
    _roomListener?.dispose();
    _roomListener = _room!.createListener();
    _room!.addListener(_onRoomChange);
    _roomListener!
      ..on<lk.ParticipantConnectedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.ParticipantDisconnectedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.TrackPublishedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.TrackUnpublishedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.TrackSubscribedEvent>((e) {
        final track = e.track;
        if (track is lk.AudioTrack) {
          final savedVolume = participantsVolumes[e.participant.sid];
          if (savedVolume != null) {
            Helper.setVolume(savedVolume, track.mediaStreamTrack);
          }
        }
        _scheduleParticipantSync();
      })
      ..on<lk.TrackUnsubscribedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.TrackMutedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.TrackUnmutedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.LocalTrackPublishedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.LocalTrackUnpublishedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.ActiveSpeakersChangedEvent>((e) {
        _scheduleParticipantSync();
      })
      ..on<lk.RoomDisconnectedEvent>((e) {
        if (_isManualDisconnect) {
          _participantSyncTimer?.cancel();
          _participantSyncTimer = null;
          _participants = const [];
          _participantsView = const [];
          _participantSnapshots = const [];
          _bumpParticipantSync();
          return;
        }
        Logger.root.warning('[Call] Room disconnected event: ${e.reason}');
        if (!_shouldReconnectAfterDisconnectReason(e.reason)) {
          _handleTerminalDisconnect(e.reason);
          return;
        }
        _scheduleReconnect(force: true);
      });
  }

  bool _shouldReconnectAfterDisconnectReason(Object? reason) {
    if (reason == null) return true;
    final normalized = reason.toString().toLowerCase();
    const terminalMarkers = <String>[
      'kick',
      'kicked',
      'removed',
      'participantremoved',
      'roomdeleted',
      'room_deleted',
      'duplicate',
      'statemismatch',
      'state_mismatch',
    ];
    return !terminalMarkers.any(normalized.contains);
  }

  void _handleTerminalDisconnect(Object? reason) {
    _isTerminalDisconnect = true;
    _shouldAutoReconnect = false;
    _reconnectGraceTimer?.cancel();
    _reconnectTimer?.cancel();
    _connectionHealthTimer?.cancel();
    _isReconnecting = false;
    _setWakelock(false);
    final normalized = reason?.toString().toLowerCase() ?? '';
    final message =
        normalized.contains('kick') || normalized.contains('removed')
        ? 'You were removed from the call.'
        : 'The call ended.';
    _state = state.copyWith(
      isConnected: false,
      isReconnecting: false,
      reconnectAttempt: 0,
      error: message,
    );
  }

  void _onRoomChange() {
    _scheduleParticipantSync();
  }

  void _scheduleParticipantSync() {
    if (_disposed || _participantSyncTimer?.isActive == true) return;
    _participantSyncTimer = Timer(_participantSyncInterval, () {
      _participantSyncTimer = null;
      if (!_disposed) _syncLiveParticipants();
    });
  }

  _ParticipantSnapshot _snapshotParticipant(CallParticipantLive live) {
    final remote = live.remoteParticipant;
    final activeVideo = live.activeVideoTrack;
    return _ParticipantSnapshot(
      participant: live.participant,
      sid: remote.sid,
      isSpeaking: remote.isSpeaking,
      isMuted: remote.isMuted,
      isMicrophoneEnabled: remote.isMicrophoneEnabled(),
      isCameraEnabled: remote.isCameraEnabled(),
      isScreenShareEnabled: remote.isScreenShareEnabled(),
      isScreenShareAudioEnabled: remote.isScreenShareAudioEnabled(),
      hasVideo: remote.hasVideo,
      hasAudio: remote.hasAudio,
      activeVideoTrackId: activeVideo?.sid ?? activeVideo?.mediaStreamTrack.id,
      lastSpokeAt: remote.lastSpokeAt,
      audioLevelBucket: (remote.audioLevel * 10).round(),
      localVolume: participantsVolumes[remote.sid] ?? 1.0,
      videoQuarterTurns: _participantVideoQuarterTurns[remote.sid] ?? 0,
    );
  }

  bool _snapshotsChanged(List<_ParticipantSnapshot> next) {
    if (_participantSnapshots.length != next.length) return true;
    for (var i = 0; i < next.length; i++) {
      if (_participantSnapshots[i] != next[i]) return true;
    }
    return false;
  }

  CallParticipant _buildParticipant({List<CallParticipant>? participants}) {
    if (_localParticipant == null) {
      throw StateError('No local participant available');
    }
    if (participants != null) {
      final idx = participants.indexWhere(
        (p) => p.identity == _localParticipant!.identity,
      );
      if (idx != -1) return participants[idx];
    }
    return _participantInfoByIdentity[_localParticipant!.identity] ??
        CallParticipant(
          identity: _localParticipant!.identity,
          name: _localParticipant!.identity,
          joinedAt: DateTime.now(),
        );
  }

  void _syncLiveParticipants({List<CallParticipant>? participants}) {
    if (participants != null) {
      for (final p in participants) {
        _participantInfoByIdentity[p.identity] = p;
      }
    }
    if (_room == null) {
      if (_participants.isEmpty) return;
      _participants = const [];
      _participantsView = const [];
      _participantSnapshots = const [];
      _bumpParticipantSync();
      return;
    }

    final remotes = _room!.remoteParticipants.values.toList();
    final next = <CallParticipantLive>[];
    if (_localParticipant != null) {
      final localInfo = _buildParticipant(participants: participants);
      next.add(
        CallParticipantLive(
          participant: localInfo,
          remoteParticipant: _localParticipant!,
        ),
      );
    }

    for (final remote in remotes) {
      final match =
          _participantInfoByIdentity[remote.identity] ??
          CallParticipant(
            identity: remote.identity,
            name: remote.identity,
            joinedAt: DateTime.now(),
          );
      next.add(
        CallParticipantLive(participant: match, remoteParticipant: remote),
      );
    }

    final nextSnapshots = next
        .map(_snapshotParticipant)
        .toList(growable: false);
    if (!_snapshotsChanged(nextSnapshots)) return;
    _participants = next;
    _participantsView = List.unmodifiable(next);
    _participantSnapshots = nextSnapshots;
    _bumpParticipantSync();
  }

  Future<void> joinRoom(
    SnChatRoom room, {
    bool cameraEnabled = false,
    bool microphoneEnabled = true,
  }) async {
    final roomId = room.id;
    if (_roomId == roomId &&
        (_isJoining ||
            (_room != null &&
                _room?.connectionState == lk.ConnectionState.connected))) {
      Logger.root.info('[Call] Call skipped. Already connected or joining');
      return;
    } else if (_room != null) {
      if (!_room!.isDisposed &&
          _room!.connectionState != lk.ConnectionState.disconnected) {
        throw Exception('Call already connected');
      }
    }

    _isJoining = true;
    _roomId = roomId;
    _chatRoom = room;
    _currentRoom = room;
    _shouldAutoReconnect = true;
    _isTerminalDisconnect = false;
    _reconnectAttempts = 0;
    _isReconnecting = false;
    _isManualDisconnect = false;
    _reconnectGraceTimer?.cancel();
    _state = state.copyWith(error: null);

    try {
      // Wait for any previous background teardown so WebRTC/audio units
      // (especially WASAPI on Windows and AVAudioSession on iOS) are released
      // before opening a new room.
      final teardown = _pendingTeardown;
      if (teardown != null) {
        await teardown;
      }
      await _disposeCurrentRoom();
      if (_disposed || _isManualDisconnect) return;

      await _performConnection(
        room,
        cameraEnabled: cameraEnabled,
        microphoneEnabled: microphoneEnabled,
      );
    } catch (e) {
      Logger.root.severe('[Call] Failed to join room $roomId: $e');
      _state = state.copyWith(
        isConnected: false,
        isReconnecting: false,
        error: e.toString(),
      );
    } finally {
      _isJoining = false;
    }
  }

  Future<ChatRealtimeJoinResponse> _fetchJoinCredentials(String roomId) async {
    final response = await _apiClient.get(
      '/messager/chat/realtime/$roomId/join',
    );
    if (response.statusCode != 200 || response.data == null) {
      throw Exception('Failed to join room');
    }
    final joinResponse = ChatRealtimeJoinResponse.fromJson(response.data);
    _isAdmin = joinResponse.isAdmin;
    _cachedEndpoint = joinResponse.endpoint;
    _cachedToken = joinResponse.token;
    return joinResponse;
  }

  Future<void> _performConnection(
    SnChatRoom room, {
    bool cameraEnabled = false,
    bool microphoneEnabled = true,
  }) async {
    await _requestMobilePermissions(
      cameraEnabled: cameraEnabled,
      microphoneEnabled: microphoneEnabled,
    );

    final joinResponse = await _fetchJoinCredentials(room.id);
    if (_disposed || _isManualDisconnect) return;

    await _connectLiveKitRoom(
      endpoint: joinResponse.endpoint,
      token: joinResponse.token,
      participants: joinResponse.participants,
      cameraEnabled: cameraEnabled,
      microphoneEnabled: microphoneEnabled,
    );
  }

  Future<void> _requestMobilePermissions({
    required bool cameraEnabled,
    required bool microphoneEnabled,
  }) async {
    if (kIsWeb || !Platform.isIOS) return;
    if (microphoneEnabled) {
      final micStatus = await Permission.microphone.request();
      if (!micStatus.isGranted) {
        throw Exception('Microphone permission is required for calls');
      }
    }
    if (cameraEnabled) {
      final cameraStatus = await Permission.camera.request();
      if (!cameraStatus.isGranted) {
        throw Exception('Camera permission is required for calls');
      }
    }
  }

  Future<void> _configureMacosVoiceProcessing() async {
    if (kIsWeb || !Platform.isMacOS) return;
    final useSoftwareVoiceProcessing = _preferSoftwareVoiceProcessing();
    try {
      await lk.LiveKitClient.initialize(
        enableWARP: false,
        zeroPlayoutDelay: false,
      );
      // ignore: experimental_member_use
      await lk.AudioManager.instance.setPlatformVoiceProcessingAllowed(
        !useSoftwareVoiceProcessing,
      );
    } catch (e) {
      Logger.root.warning(
        '[Call] Failed to configure macOS voice processing '
        '(software=$useSoftwareVoiceProcessing): $e',
      );
    }
  }

  Future<void> _connectLiveKitRoom({
    required String endpoint,
    required String token,
    List<CallParticipant>? participants,
    required bool cameraEnabled,
    required bool microphoneEnabled,
  }) async {
    await _configureMacosVoiceProcessing();
    final lkRoom = lk.Room();

    try {
      // Connect signaling & media transport first without blocking on local
      // capture hardware (fastConnectOptions). On Windows, a missing or blocked
      // microphone/camera can otherwise abort the entire Room.connect().
      await lkRoom.connect(
        endpoint,
        token,
        connectOptions: const lk.ConnectOptions(autoSubscribe: true),
        roomOptions: const lk.RoomOptions(adaptiveStream: true, dynacast: true),
      );
    } catch (e) {
      unawaited(lkRoom.dispose().catchError((_) => false));
      rethrow;
    }

    if (_disposed || _isManualDisconnect) {
      unawaited(
        lkRoom
            .disconnect()
            .catchError((_) {})
            .whenComplete(() => lkRoom.dispose().catchError((_) => false)),
      );
      return;
    }

    _room = lkRoom;
    _localParticipant = lkRoom.localParticipant;

    _initRoomListeners();
    _syncLiveParticipants(participants: participants);
    _startConnectionHealthMonitor();
    _reconnectGraceTimer?.cancel();

    _enableSpeakerphoneDelayed();

    lkRoom.addListener(_onConnectionStateChange);

    final joinedAt = state.hasJoined && state.joinedAt != null
        ? state.joinedAt
        : DateTime.now();

    _state = state.copyWith(
      isConnected: true,
      isReconnecting: false,
      isMicrophoneEnabled: microphoneEnabled,
      isCameraEnabled: cameraEnabled,
      joinedAt: joinedAt,
      duration: Duration.zero,
      reconnectAttempt: 0,
      hasJoined: true,
      error: null,
    );
    _setWakelock(true);

    // Enable requested local tracks asynchronously after connection so join
    // feels instant and a broken/missing Windows capture device cannot prevent
    // joining the call.
    unawaited(
      _applyInitialLocalTracks(
        lkRoom,
        microphoneEnabled: microphoneEnabled,
        cameraEnabled: cameraEnabled,
      ),
    );
  }

  Future<void> _applyInitialLocalTracks(
    lk.Room expectedRoom, {
    required bool microphoneEnabled,
    required bool cameraEnabled,
  }) async {
    final participant = expectedRoom.localParticipant;
    if (participant == null || _room != expectedRoom || _disposed) return;

    if (microphoneEnabled) {
      try {
        await participant.setMicrophoneEnabled(true);
      } catch (e) {
        Logger.root.warning('[Call] Failed to enable microphone on join: $e');
        if (_room == expectedRoom && !_disposed) {
          _state = state.copyWith(isMicrophoneEnabled: false);
        }
      }
    }

    if (cameraEnabled && _room == expectedRoom && !_disposed) {
      try {
        await participant.setCameraEnabled(true);
      } catch (e) {
        Logger.root.warning('[Call] Failed to enable camera on join: $e');
        if (_room == expectedRoom && !_disposed) {
          _state = state.copyWith(isCameraEnabled: false);
        }
      }
    }
  }

  void _onConnectionStateChange() {
    final room = _room;
    if (room == null || room.isDisposed || _disposed) return;

    final connectionState = room.connectionState;
    final isNowConnected = connectionState == lk.ConnectionState.connected;
    final isNowReconnecting =
        connectionState == lk.ConnectionState.reconnecting ||
        connectionState == lk.ConnectionState.connecting;

    if (isNowConnected) {
      _setWakelock(true);
      _reconnectAttempts = 0;
      _isReconnecting = false;
      _reconnectGraceTimer?.cancel();
      _state = state.copyWith(
        isConnected: true,
        isReconnecting: false,
        reconnectAttempt: 0,
        isMicrophoneEnabled: _localParticipant?.isMicrophoneEnabled() ?? false,
        isCameraEnabled: _localParticipant?.isCameraEnabled() ?? false,
        isScreenSharing: _localParticipant?.isScreenShareEnabled() ?? false,
      );
      return;
    }

    _state = state.copyWith(
      isConnected: false,
      isReconnecting: isNowReconnecting || _isReconnecting,
      isMicrophoneEnabled: _localParticipant?.isMicrophoneEnabled() ?? false,
      isCameraEnabled: _localParticipant?.isCameraEnabled() ?? false,
      isScreenSharing: _localParticipant?.isScreenShareEnabled() ?? false,
    );

    if (isNowReconnecting) {
      _scheduleReconnect();
      return;
    }

    if (connectionState == lk.ConnectionState.disconnected &&
        !_isManualDisconnect &&
        !_isTerminalDisconnect) {
      _scheduleReconnect(force: true);
    }
  }

  void _startConnectionHealthMonitor() {
    _connectionHealthTimer?.cancel();
    _connectionHealthTimer = Timer.periodic(
      const Duration(seconds: 30),
      (_) => _checkConnectionHealth(),
    );
  }

  void _checkConnectionHealth() {
    if (_room == null || _room!.isDisposed) return;

    final connectionState = _room!.connectionState;
    if (connectionState == lk.ConnectionState.connected ||
        connectionState == lk.ConnectionState.reconnecting ||
        connectionState == lk.ConnectionState.connecting) {
      return;
    }

    if (!_isManualDisconnect && !_isTerminalDisconnect) {
      Logger.root.warning(
        '[Call] Connection health check failed: $connectionState',
      );
      _scheduleReconnect(force: true);
    }
  }

  void _scheduleReconnect({bool force = false}) {
    if (_disposed ||
        _isManualDisconnect ||
        !_shouldAutoReconnect ||
        _currentRoom == null) {
      return;
    }

    _state = state.copyWith(
      isConnected: false,
      isReconnecting: true,
      reconnectAttempt: _reconnectAttempts,
      error: null,
    );

    if (!force) {
      if (_reconnectGraceTimer?.isActive ?? false) return;
      _reconnectGraceTimer = Timer(const Duration(seconds: 8), () {
        _attemptReconnect();
      });
      return;
    }

    _reconnectGraceTimer?.cancel();
    _attemptReconnect();
  }

  Future<void> _attemptReconnect() async {
    if (_disposed ||
        _isReconnecting ||
        !_shouldAutoReconnect ||
        _currentRoom == null) {
      return;
    }
    if (_reconnectAttempts >= _maxReconnectAttempts) {
      Logger.root.severe('[Call] Max reconnection attempts reached');
      _setWakelock(false);
      _state = state.copyWith(
        isReconnecting: false,
        reconnectAttempt: _reconnectAttempts,
        error: 'Connection lost. Please rejoin the call.',
      );
      return;
    }

    _isReconnecting = true;
    _reconnectAttempts++;
    _state = state.copyWith(
      isConnected: false,
      isReconnecting: true,
      reconnectAttempt: _reconnectAttempts,
      error: null,
    );

    final delay = Duration(
      milliseconds:
          (_baseReconnectDelay.inMilliseconds * (1 << (_reconnectAttempts - 1)))
              .clamp(
                _baseReconnectDelay.inMilliseconds,
                _maxReconnectDelay.inMilliseconds,
              ) +
          (DateTime.now().millisecond % 1000),
    );

    Logger.root.info(
      '[Call] Attempting reconnect $_reconnectAttempts/$_maxReconnectAttempts in ${delay.inSeconds}s',
    );

    _reconnectTimer?.cancel();
    _reconnectTimer = Timer(delay, () async {
      if (_disposed ||
          _isManualDisconnect ||
          !_shouldAutoReconnect ||
          _currentRoom == null) {
        _isReconnecting = false;
        return;
      }
      try {
        await _disposeCurrentRoom();
        if (_disposed || !_shouldAutoReconnect || _currentRoom == null) {
          _isReconnecting = false;
          return;
        }

        // Reuse cached credentials on first retry; fetch fresh ones if cleared.
        List<CallParticipant>? participants;
        if (_cachedEndpoint == null || _cachedToken == null) {
          final joinResponse = await _fetchJoinCredentials(_currentRoom!.id);
          participants = joinResponse.participants;
        }

        await _requestMobilePermissions(
          cameraEnabled: state.isCameraEnabled,
          microphoneEnabled: state.isMicrophoneEnabled,
        );
        await _connectLiveKitRoom(
          endpoint: _cachedEndpoint!,
          token: _cachedToken!,
          participants: participants,
          cameraEnabled: state.isCameraEnabled,
          microphoneEnabled: state.isMicrophoneEnabled,
        );
        Logger.root.info('[Call] Reconnection successful');
        _reconnectAttempts = 0;
        _isReconnecting = false;
      } catch (e) {
        Logger.root.severe('[Call] Reconnection failed: $e');
        // Clear cached credentials so next attempt fetches fresh ones
        _cachedEndpoint = null;
        _cachedToken = null;
        _isReconnecting = false;
        _state = state.copyWith(
          isConnected: false,
          isReconnecting: true,
          reconnectAttempt: _reconnectAttempts,
          error: null,
        );
        _scheduleReconnect(force: true);
      }
    });
  }

  Future<void> ensureMicrophoneEnabled() async {
    final participant = _localParticipant;
    if (participant == null) return;

    final publication = participant.audioTrackPublications.firstOrNull;
    if (publication != null && participant.isMicrophoneEnabled()) {
      Logger.root.info('[Call] Restarting microphone capture');
      await publication.mute(stopOnMute: true);
      await Future<void>.delayed(const Duration(milliseconds: 200));
      if (_localParticipant != participant) return;
      await publication.unmute(stopOnMute: true);
    } else {
      await participant.setMicrophoneEnabled(true);
    }
    _state = state.copyWith(isMicrophoneEnabled: true);
  }

  Future<void> toggleMicrophone() async {
    final participant = _localParticipant;
    if (participant == null) return;

    const autostop = true;
    final target = !participant.isMicrophoneEnabled();
    _state = state.copyWith(isMicrophoneEnabled: target);
    final publication = participant.audioTrackPublications.firstOrNull;
    try {
      if (publication == null) {
        await participant.setMicrophoneEnabled(target);
      } else if (target) {
        await publication.unmute(stopOnMute: autostop);
      } else {
        await publication.mute(stopOnMute: autostop);
      }
    } catch (e) {
      Logger.root.warning('[Call] Failed to toggle microphone: $e');
      _state = state.copyWith(
        isMicrophoneEnabled: participant.isMicrophoneEnabled(),
      );
    }
  }

  Future<void> toggleCamera() async {
    final participant = _localParticipant;
    if (participant == null) return;

    final target = !participant.isCameraEnabled();
    _state = state.copyWith(isCameraEnabled: target);
    try {
      await participant.setCameraEnabled(target);
    } catch (e) {
      Logger.root.warning('[Call] Failed to toggle camera: $e');
      _state = state.copyWith(isCameraEnabled: participant.isCameraEnabled());
    }
  }

  Future<void> toggleScreenShare(BuildContext context) async {
    final participant = _localParticipant;
    if (participant == null) return;

    final target = !participant.isScreenShareEnabled();
    _state = state.copyWith(isScreenSharing: target);

    if (target && lk.lkPlatformIsDesktop()) {
      try {
        final source = await showDialog<DesktopCapturerSource>(
          context: context,
          builder: (context) => lk.ScreenSelectDialog(),
        );
        if (source == null) {
          _state = state.copyWith(isScreenSharing: false);
          return;
        }
        final track = await lk.LocalVideoTrack.createScreenShareTrack(
          lk.ScreenShareCaptureOptions(
            sourceId: source.id,
            maxFrameRate: 30.0,
            captureScreenAudio: true,
            useiOSBroadcastExtension: true,
          ),
        );
        await participant.publishVideoTrack(track);
      } catch (err) {
        _state = state.copyWith(
          isScreenSharing: participant.isScreenShareEnabled(),
        );
        showErrorAlert(err);
      }
      return;
    }

    try {
      await participant.setScreenShareEnabled(target);
    } catch (err) {
      _state = state.copyWith(
        isScreenSharing: participant.isScreenShareEnabled(),
      );
      showErrorAlert(err);
    }
  }

  Future<void> toggleSpeakerphone() async {
    final next = !state.isSpeakerphone;
    _state = state.copyWith(isSpeakerphone: next);
    if (kIsWeb || !(Platform.isIOS || Platform.isAndroid)) return;
    await lk.Hardware.instance.setSpeakerphoneOn(next);
  }

  /// Enable the speakerphone only after the system audio session settles.
  /// On iOS, CallKit owns the AVAudioSession around connect time; forcing
  /// speakerphone immediately gets reverted by the in-flight activation.
  void _enableSpeakerphoneDelayed() {
    if (kIsWeb || !(Platform.isIOS || Platform.isAndroid)) return;
    unawaited(
      Future<void>.delayed(const Duration(seconds: 1), () async {
        if (_disposed || _isManualDisconnect || _isTerminalDisconnect) return;
        if (_room == null || _room!.isDisposed) return;
        // Respect a routing choice the user made during the delay window.
        if (!state.isSpeakerphone) return;
        Logger.root.info('[Call] Enabling speakerphone after audio settle');
        await lk.Hardware.instance.setSpeakerphoneOn(true);
      }),
    );
  }

  /// Optimistically leaves the call so the UI can dismiss immediately, while
  /// tearing down LiveKit/WebRTC and notifying the server in parallel.
  Future<void> leave({bool notifyServer = true}) {
    final roomIdToLeave = _roomId;
    final roomToDispose = _detachCurrentRoom();

    _shouldAutoReconnect = false;
    _isTerminalDisconnect = false;
    _reconnectGraceTimer?.cancel();
    _reconnectTimer?.cancel();
    _connectionHealthTimer?.cancel();
    _cachedEndpoint = null;
    _cachedToken = null;
    _roomId = null;
    _chatRoom = null;
    _currentRoom = null;
    _isAdmin = false;
    _isReconnecting = false;
    _isJoining = false;
    _setWakelock(false);

    _state = const CallState(
      isConnected: false,
      isReconnecting: false,
      isMicrophoneEnabled: false,
      isCameraEnabled: false,
      isScreenSharing: false,
      isSpeakerphone: true,
      viewMode: ViewMode.grid,
      participantSyncVersion: 0,
      reconnectAttempt: 0,
      hasJoined: false,
      joinedAt: null,
      duration: Duration.zero,
      error: null,
    );

    final cleanupFutures = <Future<void>>[];
    if (roomToDispose != null) {
      cleanupFutures.add(_teardownRoom(roomToDispose));
    }
    if (notifyServer && roomIdToLeave != null && roomIdToLeave.isNotEmpty) {
      cleanupFutures.add(
        _apiClient
            .delete('/messager/chat/realtime/$roomIdToLeave')
            .then((_) {})
            .catchError((Object err) {
              Logger.root.warning(
                '[Call] Failed to notify server of leave ($roomIdToLeave): $err',
              );
            }),
      );
    }

    if (cleanupFutures.isEmpty) return Future<void>.value();
    final combined = Future.wait(cleanupFutures).then((_) {});
    _pendingTeardown = combined;
    combined.whenComplete(() {
      if (identical(_pendingTeardown, combined)) {
        _pendingTeardown = null;
      }
    });
    return combined;
  }

  Future<void> disconnect() async {
    _shouldAutoReconnect = false;
    _isTerminalDisconnect = false;
    _reconnectGraceTimer?.cancel();
    _reconnectTimer?.cancel();
    _connectionHealthTimer?.cancel();
    _cachedEndpoint = null;
    _cachedToken = null;
    if (_room != null) {
      await _disposeCurrentRoom();
      _state = state.copyWith(
        isConnected: false,
        isReconnecting: false,
        isMicrophoneEnabled: false,
        isCameraEnabled: false,
        isScreenSharing: false,
        reconnectAttempt: 0,
      );
      _setWakelock(false);
    }
  }

  lk.Room? _detachCurrentRoom() {
    final room = _room;
    _participantSyncTimer?.cancel();
    _participantSyncTimer = null;
    _connectionHealthTimer?.cancel();
    _roomListener?.dispose();
    _roomListener = null;
    if (room != null) {
      room.removeListener(_onConnectionStateChange);
      room.removeListener(_onRoomChange);
    }
    _room = null;
    _localParticipant = null;
    _participants = const [];
    _participantsView = const [];
    _participantSnapshots = const [];
    _participantInfoByIdentity.clear();
    participantsVolumes = {};
    _participantVideoQuarterTurns.clear();
    return room;
  }

  Future<void> _teardownRoom(lk.Room room) async {
    try {
      if (!room.isDisposed) {
        await room.disconnect().catchError((_) {});
        await room.dispose().catchError((_) => false);
      }
    } catch (e) {
      Logger.root.warning('[Call] Error tearing down LiveKit room: $e');
    }
  }

  Future<void> _disposeCurrentRoom() async {
    final room = _detachCurrentRoom();
    if (room == null) return;

    _isManualDisconnect = true;
    try {
      await _teardownRoom(room);
    } finally {
      _isManualDisconnect = false;
    }
  }

  Future<void> muteParticipantByAccountId(String targetAccountId) async {
    if (_roomId == null || _roomId!.isEmpty) {
      throw StateError('No active room');
    }
    if (!_isAdmin) {
      throw StateError('Only room admins can mute participants');
    }
    await _apiClient.post(
      '/messager/chat/realtime/$_roomId/mute/$targetAccountId',
    );
  }

  Future<void> unmuteParticipantByAccountId(String targetAccountId) async {
    if (_roomId == null || _roomId!.isEmpty) {
      throw StateError('No active room');
    }
    if (!_isAdmin) {
      throw StateError('Only room admins can unmute participants');
    }
    await _apiClient.post(
      '/messager/chat/realtime/$_roomId/unmute/$targetAccountId',
    );
  }

  Future<void> kickParticipantByAccountId(String targetAccountId) async {
    if (_roomId == null || _roomId!.isEmpty) {
      throw StateError('No active room');
    }
    if (!_isAdmin) {
      throw StateError('Only room admins can kick participants');
    }
    await _apiClient.post(
      '/messager/chat/realtime/$_roomId/kick/$targetAccountId',
    );
  }

  void setParticipantVolume(CallParticipantLive live, double volume) {
    final clamped = volume.clamp(0.0, 2.0).toDouble();
    participantsVolumes[live.remoteParticipant.sid] = clamped;
    for (final pub in live.remoteParticipant.audioTrackPublications) {
      final track = pub.track;
      if (track != null) {
        Helper.setVolume(clamped, track.mediaStreamTrack);
      }
    }
    _syncLiveParticipants();
    _bumpParticipantSync();
  }

  double getParticipantVolume(CallParticipantLive live) {
    return participantsVolumes[live.remoteParticipant.sid] ?? 1;
  }

  bool isParticipantLocallyMuted(CallParticipantLive live) {
    return getParticipantVolume(live) <= 0.001;
  }

  int getParticipantVideoQuarterTurns(CallParticipantLive live) {
    return (_participantVideoQuarterTurns[live.remoteParticipant.sid] ?? 0) % 4;
  }

  void rotateParticipantVideo(CallParticipantLive live, {int delta = 1}) {
    final sid = live.remoteParticipant.sid;
    final current = _participantVideoQuarterTurns[sid] ?? 0;
    _participantVideoQuarterTurns[sid] = (current + delta) % 4;
    _syncLiveParticipants();
    _bumpParticipantSync();
  }

  void resetParticipantVideoRotation(CallParticipantLive live) {
    final sid = live.remoteParticipant.sid;
    if ((_participantVideoQuarterTurns[sid] ?? 0) == 0) return;
    _participantVideoQuarterTurns.remove(sid);
    _syncLiveParticipants();
    _bumpParticipantSync();
  }

  void toggleViewMode() {
    _state = state.copyWith(
      viewMode: state.viewMode == ViewMode.grid
          ? ViewMode.stage
          : ViewMode.grid,
    );
  }

  bool _disposed = false;
  bool get isDisposed => _disposed;

  void dispose() {
    if (_disposed) return;
    _disposed = true;
    _shouldAutoReconnect = false;
    _reconnectTimer?.cancel();
    _connectionHealthTimer?.cancel();
    _reconnectGraceTimer?.cancel();
    _participantSyncTimer?.cancel();
    _participantSyncTimer = null;
    _isReconnecting = false;
    _isManualDisconnect = true;
    _isTerminalDisconnect = false;

    final roomToDispose = _detachCurrentRoom();
    if (roomToDispose != null) {
      unawaited(_teardownRoom(roomToDispose));
    }

    _roomId = null;
    _chatRoom = null;
    _currentRoom = null;
    _cachedEndpoint = null;
    _cachedToken = null;
    _isAdmin = false;
    _setWakelock(false);
    stateNotifier.dispose();
  }
}

class _ParticipantSnapshot {
  final CallParticipant participant;
  final String sid;
  final bool isSpeaking;
  final bool isMuted;
  final bool isMicrophoneEnabled;
  final bool isCameraEnabled;
  final bool isScreenShareEnabled;
  final bool isScreenShareAudioEnabled;
  final bool hasVideo;
  final bool hasAudio;
  final String? activeVideoTrackId;
  final DateTime? lastSpokeAt;
  final int audioLevelBucket;
  final double localVolume;
  final int videoQuarterTurns;

  const _ParticipantSnapshot({
    required this.participant,
    required this.sid,
    required this.isSpeaking,
    required this.isMuted,
    required this.isMicrophoneEnabled,
    required this.isCameraEnabled,
    required this.isScreenShareEnabled,
    required this.isScreenShareAudioEnabled,
    required this.hasVideo,
    required this.hasAudio,
    required this.activeVideoTrackId,
    required this.lastSpokeAt,
    required this.audioLevelBucket,
    required this.localVolume,
    required this.videoQuarterTurns,
  });

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is _ParticipantSnapshot &&
        other.participant == participant &&
        other.sid == sid &&
        other.isSpeaking == isSpeaking &&
        other.isMuted == isMuted &&
        other.isMicrophoneEnabled == isMicrophoneEnabled &&
        other.isCameraEnabled == isCameraEnabled &&
        other.isScreenShareEnabled == isScreenShareEnabled &&
        other.isScreenShareAudioEnabled == isScreenShareAudioEnabled &&
        other.hasVideo == hasVideo &&
        other.hasAudio == hasAudio &&
        other.activeVideoTrackId == activeVideoTrackId &&
        other.lastSpokeAt == lastSpokeAt &&
        other.audioLevelBucket == audioLevelBucket &&
        other.localVolume == localVolume &&
        other.videoQuarterTurns == videoQuarterTurns;
  }

  @override
  int get hashCode => Object.hash(
    participant,
    sid,
    isSpeaking,
    isMuted,
    isMicrophoneEnabled,
    isCameraEnabled,
    isScreenShareEnabled,
    isScreenShareAudioEnabled,
    hasVideo,
    hasAudio,
    activeVideoTrackId,
    lastSpokeAt,
    audioLevelBucket,
    localVolume,
    videoQuarterTurns,
  );
}
