import 'package:web/web.dart' as web;

const String kRiskCaptchaCookieName = 'CaptchaToken';

void storeRiskCaptchaCookie(
  String token, {
  required String serverUrl,
  required int maxAgeSeconds,
}) {
  _writeCookie(token, serverUrl: serverUrl, maxAgeSeconds: maxAgeSeconds);
}

void clearRiskCaptchaCookie({required String serverUrl}) {
  _writeCookie('', serverUrl: serverUrl, maxAgeSeconds: 0);
}

void _writeCookie(
  String value, {
  required String serverUrl,
  required int maxAgeSeconds,
}) {
  final server = Uri.tryParse(serverUrl);
  final host = server?.host ?? '';
  final domain = _cookieDomain(host);
  final scheme =
      server?.scheme.isNotEmpty == true
          ? server!.scheme
          : web.window.location.protocol.replaceAll(':', '');
  final parts = <String>[
    '$kRiskCaptchaCookieName=${Uri.encodeComponent(value)}',
    'Path=/',
    'Max-Age=${maxAgeSeconds < 0 ? 0 : maxAgeSeconds}',
    'SameSite=Lax',
    if (scheme == 'https') 'Secure',
    if (domain != null) 'Domain=$domain',
  ];
  web.document.cookie = parts.join('; ');
}

/// Shares the cookie across the registrable domain (`api.solian.app` ->
/// `.solian.app`) so the browser attaches it to API requests from the app
/// origin. Localhost and IP hosts get a host-only cookie.
String? _cookieDomain(String host) {
  if (host.isEmpty || host == 'localhost' || host.contains(':')) return null;
  if (RegExp(r'^\d{1,3}(\.\d{1,3}){3}$').hasMatch(host)) return null;
  final labels = host.split('.').where((label) => label.isNotEmpty).toList();
  if (labels.length < 2) return null;
  return '.${labels.sublist(labels.length - 2).join('.')}';
}
