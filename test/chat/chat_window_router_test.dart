import 'package:flutter_test/flutter_test.dart';
import 'package:island/chat/widgets/chat_window.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';

void main() {
  late AppRouter mainRouter;
  late ChatWindowRouter router;

  setUp(() {
    mainRouter = AppRouter();
    router = ChatWindowRouter(roomId: 'room-1', mainRouter: mainRouter);
  });

  test('chat window routes are absolute', () {
    for (final route in router.routes) {
      final path = route.path;
      expect(
        path.startsWith('/') || path == '*',
        isTrue,
        reason: 'Root-level route "$path" must start with "/" or be a wildcard',
      );
    }
  });

  test('chat window initial location points at the room', () {
    expect(router.initialRouteInformation.uri.toString(), '/rooms/room-1');
  });

  test('chat window only declares chat scope pages', () {
    final names = router.routes.map((route) => route.name).toSet();
    expect(names, {
      ChatListRoute.name,
      ChatRoomRoute.name,
      ChatDetailRoute.name,
      SearchMessagesRoute.name,
    });
  });

  test('chat scope guard covers chat pages only', () {
    expect(ChatWindowRouter.isChatScopedRoute(ChatListRoute()), isTrue);
    expect(
      ChatWindowRouter.isChatScopedRoute(ChatRoomRoute(id: 'room-1')),
      isTrue,
    );
    expect(
      ChatWindowRouter.isChatScopedRoute(ChatDetailRoute(id: 'room-1')),
      isTrue,
    );
    expect(
      ChatWindowRouter.isChatScopedRoute(SearchMessagesRoute(roomId: 'room-1')),
      isTrue,
    );

    expect(
      ChatWindowRouter.isChatScopedRoute(AccountProfileRoute(name: 'someone')),
      isFalse,
    );
    expect(
      ChatWindowRouter.isChatScopedRoute(FileDetailRoute(id: 'file-1')),
      isFalse,
    );
    expect(
      ChatWindowRouter.isChatScopedRoute(PostDetailRoute(id: 'post-1')),
      isFalse,
    );
    expect(
      ChatWindowRouter.isChatScopedRoute(RealmDetailRoute(slug: 'realm-1')),
      isFalse,
    );
  });
}
