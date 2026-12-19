/// Publisher writing statistics, matching Sphere's
/// `GET /api/publishers/:name/content-stats` payload.
class PublisherContentStats {
  final int postsCount;
  final int wordsCount;
  final int attachmentsCount;
  final int daysPostedCount;
  final int longestStreakDays;
  final DateTime? firstPostedAt;
  final DateTime? lastPostedAt;

  const PublisherContentStats({
    required this.postsCount,
    required this.wordsCount,
    required this.attachmentsCount,
    required this.daysPostedCount,
    required this.longestStreakDays,
    this.firstPostedAt,
    this.lastPostedAt,
  });

  factory PublisherContentStats.fromJson(Map<String, dynamic> json) {
    return PublisherContentStats(
      postsCount: _asInt(json['posts_count']),
      wordsCount: _asInt(json['words_count']),
      attachmentsCount: _asInt(json['attachments_count']),
      daysPostedCount: _asInt(json['days_posted_count']),
      longestStreakDays: _asInt(json['longest_streak_days']),
      firstPostedAt: _asDateTime(json['first_posted_at']),
      lastPostedAt: _asDateTime(json['last_posted_at']),
    );
  }
}

int _asInt(Object? value) {
  if (value is num) return value.toInt();
  return int.tryParse(value?.toString() ?? '') ?? 0;
}

DateTime? _asDateTime(Object? value) {
  if (value is! String || value.isEmpty) return null;
  return DateTime.tryParse(value);
}
