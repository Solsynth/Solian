import 'package:dio/dio.dart';
import 'package:island/core/config.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

part 'captcha.config.g.dart';

@riverpod
Future<String> captchaUrl(Ref ref) async {
  final serverUrl = ref.watch(serverUrlProvider);
  final dio = Dio(
    BaseOptions(
      baseUrl: serverUrl,
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 10),
      headers: const {'Accept': 'application/json'},
    ),
  );
  try {
    final response = await dio.get<dynamic>('/config/site');
    final data = response.data;
    final baseUrl = data is String && data.trim().isNotEmpty
        ? data.trim()
        : serverUrl;
    return '$baseUrl/auth/captcha';
  } finally {
    dio.close();
  }
}
