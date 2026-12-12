import 'package:material_ui/material_ui.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/notification.dart';
import 'package:island/notifications/notification_item.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';

class SnNotificationOverlay extends HookConsumerWidget {
  const SnNotificationOverlay({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final useNativeTopOverlay =
        isMultiViewDesktopSupported &&
        multiViewDesktopEnabled &&
        ref.watch(desktopNotificationOverlayProvider);
    if (useNativeTopOverlay) {
      return const SizedBox.shrink();
    }

    final notifications = ref.watch(notificationStateProvider);

    return NotificationOverlay<NotificationItem>(
      items: notifications,
      itemBuilder: (context, item, onDismiss, isDesktop, progress) =>
          NotificationItemWidget(
            item: item,
            onDismiss: onDismiss,
            isDesktop: isDesktop,
            progress: progress,
          ),
      onDismiss: (item) {
        ref.read(notificationStateProvider.notifier).dismiss(item.id);
      },
      onRemove: (item) {
        ref.read(notificationStateProvider.notifier).remove(item.id);
      },
    );
  }
}
