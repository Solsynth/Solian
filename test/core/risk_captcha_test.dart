import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/risk_captcha.dart';

DioException _error({
  required int status,
  Map<String, List<String>> headers = const {},
  dynamic data,
}) {
  final options = RequestOptions(path: '/sphere/feed');
  return DioException(
    requestOptions: options,
    type: DioExceptionType.badResponse,
    response: Response<dynamic>(
      requestOptions: options,
      statusCode: status,
      headers: Headers.fromMap(headers),
      data: data,
    ),
  );
}

void main() {
  test('recognizes Blade risk challenge from the response header', () {
    final error = _error(
      status: 423,
      headers: {kRiskCaptchaRequiredHeader: ['1']},
    );
    expect(isRiskCaptchaChallenge(error), isTrue);
  });

  test('recognizes Blade risk challenge from the error code fallback', () {
    final error = _error(
      status: 423,
      data: {'code': kRiskCaptchaRequiredCode, 'status': 423},
    );
    expect(isRiskCaptchaChallenge(error), isTrue);
  });

  test('does not hijack other 423 errors such as check-in captcha gates', () {
    final error = _error(
      status: 423,
      data: {'code': 'PASSPORT_CAPTCHA_REQUIRED', 'status': 423},
    );
    expect(isRiskCaptchaChallenge(error), isFalse);
    expect(isRiskCaptchaChallenge(_error(status: 403)), isFalse);
  });
}
