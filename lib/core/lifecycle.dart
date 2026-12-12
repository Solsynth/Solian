import "dart:async";
import "package:material_ui/material_ui.dart";
import "package:hooks_riverpod/hooks_riverpod.dart";
import "package:island/core/desktop_multiview.dart";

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

/// Binding that routes lifecycle reports through
/// [normalizeAppLifecycleState].
class SolianWidgetsFlutterBinding extends WidgetsFlutterBinding {
  @override
  void handleAppLifecycleStateChanged(AppLifecycleState state) {
    super.handleAppLifecycleStateChanged(normalizeAppLifecycleState(state));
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
