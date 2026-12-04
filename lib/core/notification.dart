import 'package:easy_localization/easy_localization.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:island/accounts/widgets/friend_status_toast.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart';
import 'package:uuid/uuid.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

part 'notification.g.dart';

/// Parses a `notifications.new` payload.
///
/// Ring's model keeps `title`, `content` and `subtitle` nullable — a silent or
/// image-only notice carries none of them — while the SDK model requires a
/// `String`. Reading straight through made those pushes throw inside the
/// socket listener, which surfaced as "notifications never arrive" instead of
/// a blank line of text. Everything optional is filled in here, and a payload
/// with no id at all is rejected so the caller can skip it.
SnNotification? parsePushedNotification(Map<String, dynamic> data) {
  final id = data['id'];
  final topic = data['topic'];
  if (id is! String || id.isEmpty || topic is! String) return null;

  String text(Object? value) => value is String ? value : '';
  final createdAt = DateTime.tryParse(text(data['created_at']));
  final viewedAt = DateTime.tryParse(text(data['viewed_at']));
  final meta = data['meta'];

  return SnNotification(
    createdAt: createdAt ?? DateTime.now(),
    id: id,
    appId: data['app_id'] is String ? data['app_id'] as String : null,
    topic: topic,
    title: text(data['title']),
    subtitle: text(data['subtitle']),
    body: text(data['content']),
    meta: meta is Map ? Map<String, dynamic>.from(meta) : const {},
    viewedAt: viewedAt,
    accountId: text(data['account_id']),
  );
}

const kNotificationBaseDuration = Duration(seconds: 5);

/// Completions carry a reward row and deserve a slightly longer read than a
/// plain system notice.
const kProgressionBaseDuration = Duration(seconds: 6);

enum NotificationItemType { system, friendStatus, progression }

/// A quest or achievement that just finished, as delivered by the
/// `progression.completed` websocket packet.
class ProgressionCompletionEvent {
  /// Either `'achievement'` or `'quest'`.
  final String kind;
  final String identifier;
  final String title;
  final String? periodKey;
  final SnProgressRewardDefinition? reward;

  const ProgressionCompletionEvent({
    required this.kind,
    required this.identifier,
    required this.title,
    this.periodKey,
    this.reward,
  });

  bool get isAchievement => kind == 'achievement';

  /// Server packets carry the raw title; the capsule resolves a localized one
  /// through the i18n keys (`questTitle…` / `achievementTitle…`).
  String get dedupeKey => '$kind:$identifier:${periodKey ?? ''}';

  static String _toCamelCase(String input) {
    if (input.isEmpty) return input;
    return input
        .split('-')
        .map(
          (word) => word.isNotEmpty
              ? '${word[0].toUpperCase()}${word.substring(1).toLowerCase()}'
              : '',
        )
        .join();
  }

  /// Localized title, falling back to the packet's title when no translation
  /// exists for this identifier.
  String localizedTitle() {
    final key =
        '${isAchievement ? 'achievementTitle' : 'questTitle'}'
        '${_toCamelCase(identifier)}';
    final translated = key.tr();
    return translated == key ? title : translated;
  }
}

class NotificationItem implements OverlayNotificationItem {
  @override
  final String id;
  final NotificationItemType type;
  final SnNotification? notification;
  final FriendStatusChangeEvent? friendStatusEvent;
  final ProgressionCompletionEvent? progressionEvent;
  final DateTime createdAt;
  final int index;
  @override
  final Duration duration;
  @override
  final bool dismissed;

  /// Overlay entries are Island capsules that paint their own fill and shape,
  /// so the overlay must not put a legacy card behind them.
  @override
  bool get selfSurfaced => true;

  /// Clear vertical slot for each capsule in the narrow stacked lane.
  ///
  /// Friend-status capsules are one line (34px + 8px gap = 42px); system
  /// notification capsules carry a 36px leading ring and up to two lines
  /// (48px + 8px gap = 56px). Completion capsules add a third reward line
  /// (~64px + 8px gap = 72px).
  @override
  double get stackAdvance => switch (type) {
    NotificationItemType.friendStatus => 42,
    NotificationItemType.progression => 72,
    _ => 56,
  };

  NotificationItem({
    String? id,
    required this.type,
    this.notification,
    this.friendStatusEvent,
    this.progressionEvent,
    DateTime? createdAt,
    required this.index,
    Duration? duration,
    this.dismissed = false,
  }) : id = id ?? const Uuid().v4(),
       createdAt = createdAt ?? DateTime.now(),
       duration =
           duration ??
           (type == NotificationItemType.progression
               ? kProgressionBaseDuration
               : kNotificationBaseDuration + Duration(seconds: index));

  factory NotificationItem.system({
    String? id,
    required SnNotification notification,
    required int index,
    Duration? duration,
  }) {
    return NotificationItem(
      id: id,
      type: NotificationItemType.system,
      notification: notification,
      index: index,
      duration: duration,
    );
  }

  factory NotificationItem.friendStatus({
    String? id,
    required FriendStatusChangeEvent event,
    required int index,
    Duration? duration,
  }) {
    return NotificationItem(
      id: id,
      type: NotificationItemType.friendStatus,
      friendStatusEvent: event,
      index: index,
      duration: duration,
    );
  }

  factory NotificationItem.progression({
    String? id,
    required ProgressionCompletionEvent event,
    int index = 0,
    Duration? duration,
  }) {
    return NotificationItem(
      id: id,
      type: NotificationItemType.progression,
      progressionEvent: event,
      index: index,
      duration: duration ?? kProgressionBaseDuration,
    );
  }

  NotificationItem copyWith({
    String? id,
    NotificationItemType? type,
    SnNotification? notification,
    FriendStatusChangeEvent? friendStatusEvent,
    ProgressionCompletionEvent? progressionEvent,
    DateTime? createdAt,
    int? index,
    Duration? duration,
    bool? dismissed,
  }) {
    return NotificationItem(
      id: id ?? this.id,
      type: type ?? this.type,
      notification: notification ?? this.notification,
      friendStatusEvent: friendStatusEvent ?? this.friendStatusEvent,
      progressionEvent: progressionEvent ?? this.progressionEvent,
      createdAt: createdAt ?? this.createdAt,
      index: index ?? this.index,
      duration: duration ?? this.duration,
      dismissed: dismissed ?? this.dismissed,
    );
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is NotificationItem && other.id == id;
  }

  @override
  int get hashCode => id.hashCode;
}

@riverpod
class NotificationState extends _$NotificationState {
  @override
  List<NotificationItem> build() {
    return [];
  }

  void add(SnNotification notification, {Duration? duration}) {
    final newItem = NotificationItem.system(
      notification: notification,
      index: state.length,
      duration: duration,
    );
    state = [...state, newItem];
  }

  void addFriendStatus(FriendStatusChangeEvent event, {Duration? duration}) {
    // Keep at most one live toast per account: refresh the existing toast with
    // the newest event instead of stacking a new one. A fresh duration makes
    // the overlay restart the auto-dismiss timer for the updated content.
    final existingIndex = state.indexWhere(
      (item) =>
          item.type == NotificationItemType.friendStatus &&
          !item.dismissed &&
          item.friendStatusEvent?.account.id == event.account.id,
    );

    if (existingIndex != -1) {
      final updated = state[existingIndex].copyWith(
        friendStatusEvent: event,
        createdAt: DateTime.now(),
        duration: duration ?? kNotificationBaseDuration,
      );
      state = List.from(state)..[existingIndex] = updated;
      return;
    }

    final newItem = NotificationItem.friendStatus(
      event: event,
      index: state.length,
      duration: duration,
    );
    state = [...state, newItem];
  }

  void addProgression(ProgressionCompletionEvent event) {
    // One capsule per completion, keyed by the packet's identifier + period so
    // a burst of completions (series milestones) stacks instead of replacing.
    final existingIndex = state.indexWhere(
      (item) =>
          item.type == NotificationItemType.progression &&
          !item.dismissed &&
          item.progressionEvent?.dedupeKey == event.dedupeKey,
    );

    if (existingIndex != -1) {
      final updated = state[existingIndex].copyWith(
        progressionEvent: event,
        createdAt: DateTime.now(),
        duration: kProgressionBaseDuration,
      );
      state = List.from(state)..[existingIndex] = updated;
      return;
    }

    state = [
      ...state,
      NotificationItem.progression(event: event, index: state.length),
    ];
  }

  void dismiss(String id) {
    final index = state.indexWhere((item) => item.id == id);
    if (index != -1) {
      state = List.from(state)
        ..[index] = state[index].copyWith(dismissed: true);
    }
  }

  void remove(String id) {
    state = state.where((item) => item.id != id).toList();
  }

  void clear() {
    state = [];
  }
}
