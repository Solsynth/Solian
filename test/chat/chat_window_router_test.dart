import 'package:flutter_test/flutter_test.dart';
import 'package:island/chat/widgets/chat_window.dart';

void main() {
  test('chat window routes are absolute', () {
    final router = ChatWindowRouter(roomId: 'room-1');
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
    final router = ChatWindowRouter(roomId: 'room-1');
    expect(router.initialRouteInformation.uri.toString(), '/rooms/room-1');
  });
}
