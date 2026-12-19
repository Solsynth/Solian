import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/ai_authorization_policy.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  Future<int> versionFor({
    required bool dismissed,
    required Map<String, Object?> status,
    bool expectStatusCall = false,
  }) async {
    SharedPreferences.setMockInitialValues({
      if (dismissed) kAIAuthorizationPromptDismissedKey: true,
    });
    final prefs = await SharedPreferences.getInstance();
    var calls = 0;
    final dio = Dio(BaseOptions(baseUrl: 'https://api.solian.app'));
    dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (options, handler) {
          calls++;
          expect(options.path, '/persona/auth/oauth/status');
          handler.resolve(
            Response(requestOptions: options, statusCode: 200, data: status),
          );
        },
      ),
    );
    final version = await resolveCheckInVersion(
      preferences: prefs,
      api: dio,
    );
    expect(calls, expectStatusCall ? 1 : 0);
    return version;
  }

  test('not dismissed keeps the AI check-in version', () async {
    expect(
      await versionFor(dismissed: false, status: const {}),
      kCheckInVersionWithAI,
    );
  });

  test('dismissed and unauthorized uses the no-AI version', () async {
    expect(
      await versionFor(
        dismissed: true,
        status: const {
          'connected': false,
          'terms_accepted': false,
          'needs_reauth': false,
        },
        expectStatusCall: true,
      ),
      kCheckInVersionWithoutAI,
    );
  });

  test('dismissed but authorized later returns to the AI version', () async {
    expect(
      await versionFor(
        dismissed: true,
        status: const {
          'connected': true,
          'terms_accepted': true,
          'needs_reauth': false,
          'scopes': ['*'],
        },
        expectStatusCall: true,
      ),
      kCheckInVersionWithAI,
    );
  });

  test('dismissed with missing terms or scope stays on the no-AI version', () async {
    expect(
      await versionFor(
        dismissed: true,
        status: const {
          'connected': true,
          'terms_accepted': false,
          'needs_reauth': false,
          'scopes': ['*'],
        },
        expectStatusCall: true,
      ),
      kCheckInVersionWithoutAI,
    );
    expect(
      await versionFor(
        dismissed: true,
        status: const {
          'connected': true,
          'terms_accepted': true,
          'needs_reauth': false,
          'scopes': ['profile'],
        },
        expectStatusCall: true,
      ),
      kCheckInVersionWithoutAI,
    );
  });
}
