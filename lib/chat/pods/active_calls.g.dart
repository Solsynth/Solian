// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'active_calls.dart';

// **************************************************************************
// RiverpodGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint, type=warning
/// Tracks active voice/video call participants across all joined chat rooms so
/// the chat room list can reflect live call status without per-room polling.

@ProviderFor(ActiveCalls)
final activeCallsProvider = ActiveCallsProvider._();

/// Tracks active voice/video call participants across all joined chat rooms so
/// the chat room list can reflect live call status without per-room polling.
final class ActiveCallsProvider
    extends
        $AsyncNotifierProvider<ActiveCalls, Map<String, RoomActiveCallStatus>> {
  /// Tracks active voice/video call participants across all joined chat rooms so
  /// the chat room list can reflect live call status without per-room polling.
  ActiveCallsProvider._()
    : super(
        from: null,
        argument: null,
        retry: null,
        name: r'activeCallsProvider',
        isAutoDispose: false,
        dependencies: null,
        $allTransitiveDependencies: null,
      );

  @override
  String debugGetCreateSourceHash() => _$activeCallsHash();

  @$internal
  @override
  ActiveCalls create() => ActiveCalls();
}

String _$activeCallsHash() => r'eae2c655cc74db50530fba540973ebb5dd85f408';

/// Tracks active voice/video call participants across all joined chat rooms so
/// the chat room list can reflect live call status without per-room polling.

abstract class _$ActiveCalls
    extends $AsyncNotifier<Map<String, RoomActiveCallStatus>> {
  FutureOr<Map<String, RoomActiveCallStatus>> build();
  @$mustCallSuper
  @override
  WhenComplete runBuild() {
    final ref =
        this.ref
            as $Ref<
              AsyncValue<Map<String, RoomActiveCallStatus>>,
              Map<String, RoomActiveCallStatus>
            >;
    final element =
        ref.element
            as $ClassProviderElement<
              AnyNotifier<
                AsyncValue<Map<String, RoomActiveCallStatus>>,
                Map<String, RoomActiveCallStatus>
              >,
              AsyncValue<Map<String, RoomActiveCallStatus>>,
              Object?,
              Object?
            >;
    return element.handleCreate(ref, build);
  }
}
