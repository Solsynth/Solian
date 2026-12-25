const String kRiskCaptchaCookieName = 'CaptchaToken';

void storeRiskCaptchaCookie(
  String token, {
  required String serverUrl,
  required int maxAgeSeconds,
}) {}

void clearRiskCaptchaCookie({required String serverUrl}) {}
