/// Browser cookie delivery for the unified risk-control captcha token.
///
/// The browser sends the cookie to the shared API host automatically with
/// credentialed requests; native builds have no cookie jar and keep the token
/// in memory, sending it as `X-Captcha-Token`.
library;

export 'captcha_cookie_stub.dart'
    if (dart.library.html) 'captcha_cookie_web.dart';
