import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/creators/models/analytics_summary.dart';
import 'package:island/creators/models/publisher_content_stats.dart';

typedef PostAnalyticsQuery = ({String postId, int days});

final postAnalyticsProvider = FutureProvider.autoDispose
    .family<AnalyticsSummary, PostAnalyticsQuery>((ref, query) async {
      final apiClient = ref.watch(apiClientProvider);
      final response = await apiClient.get(
        '/sphere/posts/${query.postId}/analytics',
        queryParameters: {'days': query.days},
      );
      return AnalyticsSummary.fromJson(
        Map<String, dynamic>.from(response.data as Map),
      );
    });

final publisherContentStatsProvider = FutureProvider.autoDispose
    .family<PublisherContentStats?, String?>((ref, uname) async {
      if (uname == null) return null;
      final apiClient = ref.watch(apiClientProvider);
      final response = await apiClient.get(
        '/sphere/publishers/$uname/content-stats',
      );
      return PublisherContentStats.fromJson(
        Map<String, dynamic>.from(response.data as Map),
      );
    });
