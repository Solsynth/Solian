/// Aggregated analytics for one resource, matching Sphere's
/// `GET /api/posts/:id/analytics` payload.
class AnalyticsSummary {
  final String kind;
  final String resourceId;
  final int windowDays;
  final List<AnalyticsEventSummary> events;
  final List<AnalyticsDailyPoint> daily;

  const AnalyticsSummary({
    required this.kind,
    required this.resourceId,
    required this.windowDays,
    required this.events,
    required this.daily,
  });

  AnalyticsEventSummary? eventNamed(String name) {
    for (final event in events) {
      if (event.event == name) return event;
    }
    return null;
  }

  factory AnalyticsSummary.fromJson(Map<String, dynamic> json) {
    final rawEvents = json['events'];
    final rawDaily = json['daily'];
    return AnalyticsSummary(
      kind: json['kind']?.toString() ?? '',
      resourceId: json['resource_id']?.toString() ?? '',
      windowDays: _asInt(json['window_days']),
      events: rawEvents is List
          ? rawEvents
                .whereType<Map>()
                .map(
                  (e) => AnalyticsEventSummary.fromJson(
                    Map<String, dynamic>.from(e),
                  ),
                )
                .toList()
          : const [],
      daily: rawDaily is List
          ? rawDaily
                .whereType<Map>()
                .map(
                  (e) => AnalyticsDailyPoint.fromJson(
                    Map<String, dynamic>.from(e),
                  ),
                )
                .toList()
          : const [],
    );
  }
}

class AnalyticsEventSummary {
  final String event;
  final int total;
  final int humans;
  final int bots;
  final int uniqueVisitors;

  const AnalyticsEventSummary({
    required this.event,
    required this.total,
    required this.humans,
    required this.bots,
    required this.uniqueVisitors,
  });

  factory AnalyticsEventSummary.fromJson(Map<String, dynamic> json) {
    return AnalyticsEventSummary(
      event: json['event']?.toString() ?? '',
      total: _asInt(json['total']),
      humans: _asInt(json['humans']),
      bots: _asInt(json['bots']),
      uniqueVisitors: _asInt(json['unique_visitors']),
    );
  }
}

class AnalyticsDailyPoint {
  final String date;
  final String event;
  final int total;
  final int humans;
  final int bots;

  const AnalyticsDailyPoint({
    required this.date,
    required this.event,
    required this.total,
    required this.humans,
    required this.bots,
  });

  factory AnalyticsDailyPoint.fromJson(Map<String, dynamic> json) {
    return AnalyticsDailyPoint(
      date: json['date']?.toString() ?? '',
      event: json['event']?.toString() ?? '',
      total: _asInt(json['total']),
      humans: _asInt(json['humans']),
      bots: _asInt(json['bots']),
    );
  }
}

int _asInt(Object? value) {
  if (value is num) return value.toInt();
  return int.tryParse(value?.toString() ?? '') ?? 0;
}
