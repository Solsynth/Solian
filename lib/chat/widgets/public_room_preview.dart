import "package:easy_localization/easy_localization.dart";
import "package:material_ui/material_ui.dart";
import "package:flutter_hooks/flutter_hooks.dart";
import "package:hooks_riverpod/hooks_riverpod.dart";
import "package:island/chat/widgets/message_item.dart";
import "package:island/chat/messages_notifier.dart";
import "package:island/chat/widgets/chat_room_join_bar.dart";
import "package:island/data/message.dart";
import "package:island/shared/widgets/confuse_spinner.dart";
import "package:island/shared/widgets/measure_height.dart";
import "package:island/shared/widgets/response.dart";
import "package:logging/logging.dart";
import "package:super_sliver_list/super_sliver_list.dart";
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Read-only timeline preview for a public room the user has not joined yet.
///
/// Rendered inside [ChatRoomScreen]'s shared pill-header scaffold so the
/// titlebar matches the joined room, while the floating glass [ChatRoomJoinBar]
/// sits in the same bottom slot as [ChatInput].
class PublicRoomPreview extends HookConsumerWidget {
  final String id;
  final SnChatRoom room;
  final double topInset;

  const PublicRoomPreview({
    super.key,
    required this.id,
    required this.room,
    this.topInset = 0,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final messages = ref.watch(messagesProvider(id));
    final messagesNotifier = ref.read(messagesProvider(id).notifier);
    final scrollController = useScrollController();
    final listController = useMemoized(() => ListController(), []);
    final bottomChromeHeight = useState(0.0);

    var isLoading = false;

    // Add scroll listener for pagination
    useEffect(() {
      void onScroll() {
        if (scrollController.position.pixels >=
            scrollController.position.maxScrollExtent - 200) {
          Logger.root.info(
            'Public preview reached pagination threshold '
            '(roomId=$id, pixels=${scrollController.position.pixels}, '
            'max=${scrollController.position.maxScrollExtent}, isLoading=$isLoading)',
          );
          if (isLoading) return;
          isLoading = true;
          Logger.root.info('Public preview triggering loadMore (roomId=$id)');
          messagesNotifier.loadMore().then((_) => isLoading = false);
        }
      }

      scrollController.addListener(onScroll);
      return () => scrollController.removeListener(onScroll);
    }, [scrollController]);

    Widget chatMessageListWidget(List<LocalChatMessage> messageList) =>
        SuperListView.builder(
          listController: listController,
          padding: EdgeInsets.only(
            top: topInset + 16,
            bottom: bottomChromeHeight.value + 8,
          ),
          controller: scrollController,
          reverse: true, // Show newest messages at the bottom
          itemCount: messageList.length,
          findChildIndexCallback: (key) {
            final valueKey = key as ValueKey;
            final messageId = valueKey.value as String;
            return messageList.indexWhere((m) => m.id == messageId);
          },
          extentEstimation: (_, _) => 40,
          itemBuilder: (context, index) {
            final message = messageList[index];
            final nextMessage = index < messageList.length - 1
                ? messageList[index + 1]
                : null;
            final previousMessage = index > 0 ? messageList[index - 1] : null;
            bool sameSenderGroup(LocalChatMessage? other) {
              return other != null &&
                  other.senderId == message.senderId &&
                  other.createdAt
                          .difference(message.createdAt)
                          .inMinutes
                          .abs() <=
                      3;
            }

            final isLastInGroup = !sameSenderGroup(nextMessage);
            final isFirstInGroup = !sameSenderGroup(previousMessage);

            return MessageItem(
              message: message,
              isCurrentUser: false, // User is not a member, so not current user
              onAction: null, // No actions allowed in preview mode
              onJump: (_) {}, // No jump functionality in preview
              progress: null,
              showAvatar: isLastInGroup,
              isFirstInGroup: isFirstInGroup,
              isLastInGroup: isLastInGroup,
            );
          },
        );

    return Stack(
      children: [
        Positioned.fill(
          child: messages.when(
            data: (messageList) => messageList.isEmpty
                ? Center(child: Text('No messages yet'.tr()))
                : chatMessageListWidget(messageList),
            loading: () => Center(
              child: ConfuseSpinner(
                size: 40,
                speed: 6,
                color: Theme.of(
                  context,
                ).colorScheme.onSurfaceVariant.withValues(alpha: 0.65),
              ),
            ),
            error: (error, _) => Padding(
              padding: EdgeInsets.only(
                top: topInset,
                bottom: bottomChromeHeight.value,
              ),
              child: ResponseErrorWidget(
                error: error,
                onRetry: () => messagesNotifier.loadInitial(),
              ),
            ),
          ),
        ),
        Positioned(
          left: 0,
          right: 0,
          bottom: 0,
          child: MeasureHeight(
            onHeight: (height) => bottomChromeHeight.value = height,
            child: ChatRoomJoinBar(room: room),
          ),
        ),
      ],
    );
  }
}
