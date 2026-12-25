import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/auth/captcha.dart';
import 'package:island/auth/captcha_cookie.dart';
import 'package:island/core/config.dart';
import 'package:island/route.dart';

/// Request header carrying the unified captcha proof token.
const kRiskCaptchaHeader = 'X-Captcha-Token';

/// Response header Blade sets on its 423 risk-control challenge.
const kRiskCaptchaRequiredHeader = 'X-Captcha-Required';

/// Error code Blade uses for the same challenge (fallback when a browser hides
/// the response header).
const kRiskCaptchaRequiredCode = 'CAPTCHA_REQUIRED';

const _riskCaptchaVerifyPath = '/stargate/auth/captcha/verify';
const _riskCaptchaRetryExtra = 'risk_captcha_retry';
const _riskCaptchaSkipExtra = 'risk_captcha_skip';

/// Holds the last unified captcha proof token and resolves one challenge at a
/// time so concurrent 423s share a single captcha screen.
class RiskCaptchaManager {
  RiskCaptchaManager(this._ref);

  final Ref _ref;
  Future<String?>? _inFlight;
  String? _token;
  DateTime? _expiresAt;

  /// The current unified token while it is still usable.
  String? get activeToken {
    final token = _token;
    final expiresAt = _expiresAt;
    if (token == null || expiresAt == null) return null;
    if (!DateTime.now().isBefore(
      expiresAt.subtract(const Duration(seconds: 15)),
    )) {
      _token = null;
      _expiresAt = null;
      return null;
    }
    return token;
  }

  /// Drops the cached token and the browser cookie.
  void forget() {
    _token = null;
    _expiresAt = null;
    clearRiskCaptchaCookie(serverUrl: _ref.read(serverUrlProvider));
  }

  /// Drops the cached token unless a challenge is already in progress.
  void forgetIfIdle() {
    if (_inFlight == null) forget();
  }

  /// Shows the captcha screen, exchanges the solved challenge for the unified
  /// proof token, and remembers it (plus the browser cookie on web).
  Future<String?> obtain() {
    final inFlight = _inFlight;
    if (inFlight != null) return inFlight;
    final future = _obtain();
    _inFlight = future;
    future.whenComplete(() {
      if (identical(_inFlight, future)) _inFlight = null;
    });
    return future;
  }

  Future<String?> _obtain() async {
    final context = _ref.read(routerProvider).navigatorKey.currentContext;
    if (context == null) return null;
    final rawToken = await CaptchaScreen.show(context);
    if (rawToken == null || rawToken.isEmpty) return null;

    final serverUrl = _ref.read(serverUrlProvider);
    final verifier = Dio(
      BaseOptions(
        baseUrl: serverUrl,
        connectTimeout: const Duration(seconds: 10),
        receiveTimeout: const Duration(seconds: 10),
        headers: const {
          'Accept': 'application/json',
          'Content-Type': 'application/json',
        },
      ),
    );
    try {
      final response = await verifier.post<dynamic>(
        _riskCaptchaVerifyPath,
        data: {'token': rawToken, 'action': 'risk'},
      );
      final data = response.data;
      final unified = data is Map ? (data['token']?.toString() ?? '') : '';
      if (unified.isEmpty) return null;
      final rawExpires = data is Map ? data['expires_in'] : null;
      final expiresIn = rawExpires is num && rawExpires > 0
          ? rawExpires.toInt()
          : 600;
      _token = unified;
      _expiresAt = DateTime.now().add(Duration(seconds: expiresIn));
      storeRiskCaptchaCookie(
        unified,
        serverUrl: serverUrl,
        maxAgeSeconds: expiresIn,
      );
      return unified;
    } on DioException {
      return null;
    } finally {
      verifier.close();
    }
  }
}

final riskCaptchaManagerProvider = Provider<RiskCaptchaManager>(
  (ref) => RiskCaptchaManager(ref),
);

/// True when the error is Blade asking for a captcha proof.
bool isRiskCaptchaChallenge(DioException error) {
  final response = error.response;
  if (response?.statusCode != 423) return false;
  if (response?.headers.value(kRiskCaptchaRequiredHeader) != null) return true;
  final data = response?.data;
  if (data is Map && data['code'] == kRiskCaptchaRequiredCode) return true;
  return false;
}

/// Adds the cached unified token to outgoing requests while it is valid.
void attachRiskCaptchaHeader(Ref ref, RequestOptions options) {
  if (options.extra[_riskCaptchaSkipExtra] == true) return;
  final token = ref.read(riskCaptchaManagerProvider).activeToken;
  if (token == null || token.isEmpty) return;
  options.headers.putIfAbsent(kRiskCaptchaHeader, () => token);
}

/// Handles a Blade 423 by solving a captcha and replaying the request once with
/// the unified proof token. Returns null when the error is not a risk challenge
/// or the retry could not be completed, so the caller keeps the original error.
Future<Response<dynamic>?> retryAfterRiskCaptcha({
  required Ref ref,
  required Dio dio,
  required DioException error,
}) async {
  if (!isRiskCaptchaChallenge(error)) return null;
  final options = error.requestOptions;
  if (options.extra[_riskCaptchaRetryExtra] == true) return null;
  if (options.extra[_riskCaptchaSkipExtra] == true) return null;

  final manager = ref.read(riskCaptchaManagerProvider);
  manager.forgetIfIdle();
  final token = await manager.obtain();
  if (token == null || token.isEmpty) return null;

  options.extra = {...options.extra, _riskCaptchaRetryExtra: true};
  options.headers[kRiskCaptchaHeader] = token;
  try {
    return await dio.fetch(options);
  } on DioException {
    return null;
  }
}
