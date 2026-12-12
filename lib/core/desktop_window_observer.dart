import 'package:island/chat/widgets/call_overlay_window.dart';
import 'package:island/chat/widgets/call_window.dart';
import 'package:island/chat/widgets/chat_window.dart';
import 'package:island/notifications/notification_overlay_window.dart';
import 'package:island/shared/widgets/content/mini_player_window.dart';
import 'package:island/shared/widgets/task_overlay_window.dart';
import 'package:multiview_desktop/multiview_desktop.dart';

/// Routes native window lifecycle events back to the features that own
/// secondary windows.
class SolianWindowObserver extends WindowObserver {
  @override
  void onWindowClosed(int viewId) {
    handleCallWindowClosed(viewId);
    CallOverlayWindowController.instance.handleWindowClosed(viewId);
    handleChatWindowClosed(viewId);
    MiniPlayerWindowController.instance.handleWindowClosed(viewId);
    TaskOverlayWindowController.instance.handleWindowClosed(viewId);
    NotificationOverlayWindowController.instance.handleWindowClosed(viewId);
  }
}

final List<WindowObserver> appWindowObservers = [SolianWindowObserver()];
