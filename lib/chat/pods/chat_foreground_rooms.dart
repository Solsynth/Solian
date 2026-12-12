import 'package:hooks_riverpod/hooks_riverpod.dart';

final foregroundChatRoomIdsProvider =
    NotifierProvider<ForegroundChatRoomIdsNotifier, Set<String>>(
      ForegroundChatRoomIdsNotifier.new,
    );

/// Rooms whose chat screen belongs to a currently focused native window.
///
/// The main window's chats are inferred from [foregroundChatRoomIdsProvider]
/// plus the main-window focus flag; external chat windows register here so
/// message sound effects stay quiet for the room the user is reading.
final focusedChatRoomIdsProvider =
    NotifierProvider<FocusedChatRoomIdsNotifier, Set<String>>(
      FocusedChatRoomIdsNotifier.new,
    );

class ForegroundChatRoomIdsNotifier extends Notifier<Set<String>> {
  @override
  Set<String> build() => <String>{};

  void add(String roomId) {
    state = {...state, roomId};
  }

  void remove(String roomId) {
    if (!state.contains(roomId)) return;
    state = {...state}..remove(roomId);
  }
}

class FocusedChatRoomIdsNotifier extends Notifier<Set<String>> {
  @override
  Set<String> build() => <String>{};

  void add(String roomId) {
    state = {...state, roomId};
  }

  void remove(String roomId) {
    if (!state.contains(roomId)) return;
    state = {...state}..remove(roomId);
  }
}
