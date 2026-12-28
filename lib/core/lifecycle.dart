import "dart:async";
import "dart:io";
import "package:flutter/foundation.dart";
import "package:material_ui/material_ui.dart";
import "package:hooks_riverpod/hooks_riverpod.dart";
import "package:island/core/desktop_multiview.dart";

/// Whether the app is running on a mobile platform (Android or iOS).
bool get isMobilePlatform => !kIsWeb && (Platform.isAndroid || Platform.isIOS);

/// Lifecycle state observers should receive for a raw engine [state].
///
/// On multi-window desktops the engine reports [AppLifecycleState.hidden] for
/// the whole app when the anchor window hides, even though other native
/// windows are still visible. Observers left in `hidden` make the next
/// `resumed` an illegal `hidden -> resumed` transition, which trips Flutter's
/// `AppLifecycleListener` assertion (every text field owns one). Reporting
/// `inactive` instead keeps frames running and the observer chain valid.
AppLifecycleState normalizeAppLifecycleState(AppLifecycleState state) {
  if (state == AppLifecycleState.hidden && isMultiViewDesktopSupported) {
    return AppLifecycleState.inactive;
  }
  return state;
}

/// Mobile-only background power-saving state.
///
/// On mobile (Android & iOS), entering `hidden`/`paused` disconnects the
/// WebSocket (when not in an active call) and freezes Flutter ticking so the
/// engine stays quiescent in the background. Desktop and Web are unaffected.
@immutable
class MobileBackgroundState {
  final bool isInBackground;
  final bool isTickingFrozen;

  const MobileBackgroundState({
    this.isInBackground = false,
    this.isTickingFrozen = false,
  });

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is MobileBackgroundState &&
          other.isInBackground == isInBackground &&
          other.isTickingFrozen == isTickingFrozen;

  @override
  int get hashCode => Object.hash(isInBackground, isTickingFrozen);
}

/// Computes the next [MobileBackgroundState] for an [AppLifecycleState] event.
///
/// - Non-mobile platforms always stay active (`false, false`).
/// - `paused` / `hidden` on mobile marks the app in background and freezes
///   Flutter ticking.
/// - `inactive` while returning from a frozen state unfreezes ticking early so
///   the iOS/Android app-switcher transition renders smoothly, while keeping
///   `isInBackground` true until `resumed`.
/// - `resumed` clears both flags.
MobileBackgroundState computeMobileBackgroundTransition({
  required bool isMobile,
  required MobileBackgroundState current,
  required AppLifecycleState next,
}) {
  if (!isMobile) {
    return const MobileBackgroundState();
  }
  switch (next) {
    case AppLifecycleState.paused:
    case AppLifecycleState.hidden:
    case AppLifecycleState.detached:
      return const MobileBackgroundState(
        isInBackground: true,
        isTickingFrozen: true,
      );
    case AppLifecycleState.inactive:
      if (current.isTickingFrozen) {
        return const MobileBackgroundState(
          isInBackground: true,
          isTickingFrozen: false,
        );
      }
      return current;
    case AppLifecycleState.resumed:
      return const MobileBackgroundState(
        isInBackground: false,
        isTickingFrozen: false,
      );
  }
}

class MobileBackgroundStateNotifier extends Notifier<MobileBackgroundState> {
  @override
  MobileBackgroundState build() => const MobileBackgroundState();

  void onLifecycleChanged(AppLifecycleState lifecycleState) {
    final next = computeMobileBackgroundTransition(
      isMobile: isMobilePlatform,
      current: state,
      next: lifecycleState,
    );
    if (next != state) {
      state = next;
    }
  }
}

final mobileBackgroundStateProvider =
    NotifierProvider<MobileBackgroundStateNotifier, MobileBackgroundState>(
      MobileBackgroundStateNotifier.new,
    );

/// Binding that routes lifecycle reports through [normalizeAppLifecycleState]
/// and suppresses engine frame scheduling while mobile ticking is frozen in
/// the background (Android & iOS only).
class SolianWidgetsFlutterBinding extends WidgetsFlutterBinding {
  bool _mobileTickingFrozen = false;
  bool _deferredFrameWhileFrozen = false;

  bool get isMobileTickingFrozen => _mobileTickingFrozen;

  @override
  void handleAppLifecycleStateChanged(AppLifecycleState state) {
    final normalized = normalizeAppLifecycleState(state);
    if (isMobilePlatform) {
      final shouldFreeze =
          normalized == AppLifecycleState.paused ||
          normalized == AppLifecycleState.hidden ||
          normalized == AppLifecycleState.detached;
      if (shouldFreeze != _mobileTickingFrozen) {
        _mobileTickingFrozen = shouldFreeze;
        if (!shouldFreeze && _deferredFrameWhileFrozen) {
          _deferredFrameWhileFrozen = false;
          super.scheduleFrame();
        }
      }
    }
    super.handleAppLifecycleStateChanged(normalized);
  }

  @override
  void scheduleFrame() {
    if (_mobileTickingFrozen) {
      _deferredFrameWhileFrozen = true;
      return;
    }
    super.scheduleFrame();
  }
}

final desktopWindowFocusedProvider =
    NotifierProvider<DesktopWindowFocusedNotifier, bool>(
      DesktopWindowFocusedNotifier.new,
    );

class DesktopWindowFocusedNotifier extends Notifier<bool> {
  @override
  bool build() => true;

  void set(bool value) => state = value;
}

final appLifecycleStateProvider = StreamProvider<AppLifecycleState>((ref) {
  final controller = StreamController<AppLifecycleState>();

  final observer = _AppLifecycleObserver((state) {
    if (controller.isClosed) return;
    controller.add(state);
  });
  WidgetsBinding.instance.addObserver(observer);

  ref.onDispose(() {
    WidgetsBinding.instance.removeObserver(observer);
    controller.close();
  });

  return controller.stream;
});

class _AppLifecycleObserver extends WidgetsBindingObserver {
  final ValueChanged<AppLifecycleState> onChange;
  _AppLifecycleObserver(this.onChange);

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    onChange(state);
  }
}
