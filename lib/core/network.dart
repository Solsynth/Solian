import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:dio_smart_retry/dio_smart_retry.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network/api_error.dart';
import 'package:island/core/session_cookie.dart';
import 'package:island/core/network/api_certificate_pins.g.dart';
import 'package:island/core/network/media_proxy_server.dart';
import 'package:island/core/network/relay.dart';
import 'package:island/core/risk_captcha.dart';
import 'package:island/core/ai_authorization.dart';
import 'package:logging/logging.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:dio/dio.dart';
import 'package:image_picker/image_picker.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:device_info_plus/device_info_plus.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:solsynth_express/api.dart' show distributionCertificatePins;

part 'network.g.dart';

class RefreshTokenExpiredException implements Exception {
  final String message;
  RefreshTokenExpiredException([
    this.message = 'Session expired due to inactivity. Please login again.',
  ]);

  @override
  String toString() => message;
}

// Network status enum to track different states
enum NetworkStatus { online, notReady, maintenance, offline }

final connectivityProvider = Provider<Connectivity>((ref) => Connectivity());

final connectivityStatusProvider = StreamProvider<List<ConnectivityResult>>((
  ref,
) async* {
  final connectivity = ref.watch(connectivityProvider);
  yield await connectivity.checkConnectivity();
  yield* connectivity.onConnectivityChanged;
});

bool hasNetworkConnectivity(List<ConnectivityResult> results) {
  return results.any((result) => result != ConnectivityResult.none);
}

bool hasNetworkConnectivityValue(AsyncValue<List<ConnectivityResult>> value) {
  return value.maybeWhen(data: hasNetworkConnectivity, orElse: () => true);
}

// Provider for network status using Riverpod v3 annotation
@riverpod
class NetworkStatusNotifier extends _$NetworkStatusNotifier {
  @override
  NetworkStatus build() {
    return NetworkStatus.online;
  }

  void setOnline() {
    state = NetworkStatus.online;
  }

  void setMaintenance() {
    state = NetworkStatus.maintenance;
  }

  void setOffline() {
    state = NetworkStatus.offline;
  }

  void setNotReady() {
    state = NetworkStatus.notReady;
  }
}

final imagePickerProvider = Provider((ref) => ImagePicker());

final userAgentProvider = FutureProvider<String>((ref) async {
  // Helper function to sanitize strings for HTTP headers
  String sanitizeForHeader(String input) {
    // Remove or replace characters that are not allowed in HTTP headers
    // Keep only ASCII printable characters (32-126) and replace others with underscore
    return input.runes.map((rune) {
      if (rune >= 32 && rune <= 126) {
        return String.fromCharCode(rune);
      } else {
        return '_';
      }
    }).join();
  }

  final String platformInfo;
  if (kIsWeb) {
    final deviceInfo = await DeviceInfoPlugin().webBrowserInfo;
    platformInfo = 'Web; ${sanitizeForHeader(deviceInfo.vendor ?? 'Unknown')}';
  } else if (Platform.isAndroid) {
    final deviceInfo = await DeviceInfoPlugin().androidInfo;
    platformInfo =
        'Android; ${sanitizeForHeader(deviceInfo.brand)} ${sanitizeForHeader(deviceInfo.model)}; ${sanitizeForHeader(deviceInfo.id)}';
  } else if (Platform.isIOS) {
    final deviceInfo = await DeviceInfoPlugin().iosInfo;
    platformInfo =
        'iOS; ${sanitizeForHeader(deviceInfo.model)}; ${sanitizeForHeader(deviceInfo.name)}';
  } else if (Platform.isMacOS) {
    final deviceInfo = await DeviceInfoPlugin().macOsInfo;
    platformInfo =
        'MacOS; ${sanitizeForHeader(deviceInfo.model)}; ${sanitizeForHeader(deviceInfo.hostName)}';
  } else if (Platform.isWindows) {
    final deviceInfo = await DeviceInfoPlugin().windowsInfo;
    platformInfo =
        'Windows NT; ${sanitizeForHeader(deviceInfo.productName)}; ${sanitizeForHeader(deviceInfo.computerName)}';
  } else if (Platform.isLinux) {
    final deviceInfo = await DeviceInfoPlugin().linuxInfo;
    platformInfo = 'Linux; ${sanitizeForHeader(deviceInfo.prettyName)}';
  } else {
    platformInfo = 'Unknown';
  }

  final packageInfo = await PackageInfo.fromPlatform();

  return 'Solian/${packageInfo.version}+${packageInfo.buildNumber} ($platformInfo)';
});

const Duration _tokenExpirySkew = Duration(seconds: 30);
const Duration _tokenRefreshInterval = Duration(minutes: 5);

/// Token metadata returned by the social-login deep-link callback.
class AuthCallbackTokenData {
  final String? refreshToken;
  final int? expiresIn;
  final int? refreshExpiresIn;

  const AuthCallbackTokenData({
    this.refreshToken,
    this.expiresIn,
    this.refreshExpiresIn,
  });
}

AuthCallbackTokenData parseAuthCallbackTokenData(Uri uri) {
  final params = uri.queryParameters;
  return AuthCallbackTokenData(
    refreshToken: params['refreshToken'] ?? params['refresh_token'],
    expiresIn: int.tryParse(params['expiresIn'] ?? params['expires_in'] ?? ''),
    refreshExpiresIn: int.tryParse(
      params['refreshExpiresIn'] ?? params['refresh_expires_in'] ?? '',
    ),
  );
}

Future<_StoredTokenPair?>? _tokenRefreshInFlight;
Future<_StoredTokenPair?>? _forceTokenRefreshInFlight;

typedef IpOverrideConnectionFactory =
    Future<ConnectionTask<SecureSocket>> Function(
      Uri url,
      String? proxyHost,
      int? proxyPort,
    );

IpOverrideMode _readIpOverrideMode(SharedPreferences prefs) {
  final rawMode = prefs.getString(kAppIpOverrideMode);
  if (rawMode != null) {
    return IpOverrideMode.values.firstWhere(
      (mode) => mode.name == rawMode,
      orElse: () => IpOverrideMode.off,
    );
  }

  final enabled = prefs.getBool(kAppIpOverrideEnabled) ?? false;
  return enabled ? IpOverrideMode.complete : IpOverrideMode.off;
}

List<IpOverride> _readIpOverrideList(SharedPreferences prefs) {
  final rawList = prefs.getString(kAppIpOverrideList);
  if (rawList == null || rawList.isEmpty) {
    return [];
  }

  try {
    final decoded = jsonDecode(rawList) as List;
    return decoded
        .map((e) => IpOverride.fromJson(e as Map<String, dynamic>))
        .toList();
  } catch (_) {
    return [];
  }
}

List<String> _readIpOverrideDomains(SharedPreferences prefs, String serverUrl) {
  final defaults = <String>[];

  try {
    final host = Uri.parse(serverUrl).host;
    if (host.isNotEmpty) {
      defaults.add(host);
    }
  } catch (_) {}

  final rawDomains = prefs.getString(kAppIpOverrideDomains);
  if (rawDomains == null || rawDomains.isEmpty) {
    return defaults;
  }

  try {
    final decoded = jsonDecode(rawDomains);
    if (decoded is List) {
      final domains = decoded
          .map((item) => item.toString().trim())
          .where((item) => item.isNotEmpty)
          .toList();
      return domains.isNotEmpty ? domains : defaults;
    }
  } catch (_) {}

  return defaults;
}

/// Whether an IP override is configured, and therefore whether the clients this
/// app builds already accept untrusted certificates.
bool hasIpOverrideConfigured({
  required IpOverrideMode mode,
  required IpOverrideSettings settings,
}) => mode != IpOverrideMode.off && settings.overrides.isNotEmpty;

/// Builds the IP-override connection factory for the current mode, or null when
/// the feature is off or unusable.
IpOverrideConnectionFactory? _buildIpOverrideFactory({
  required IpOverrideMode mode,
  required IpOverrideSettings settings,
  required List<String> domains,
  required String serverUrl,
}) {
  if (!hasIpOverrideConfigured(mode: mode, settings: settings)) {
    return null;
  }

  final override = settings.overrides.firstOrNull;
  if (override == null) {
    return null;
  }

  if (mode == IpOverrideMode.complete) {
    final host = Uri.tryParse(serverUrl)?.host;
    if (host == null || host.isEmpty) {
      Logger.root.fine('[http.override] Disabled: server host is unavailable.');
      return null;
    }
    Logger.root.fine(
      '[http.override] Complete mode enabled for $host -> ${override.ip}${override.port != null ? ':${override.port}' : ''}',
    );
    return createIpOverrideConnectionFactory(
      domainSuffix: host,
      ip: override.ip,
      port: override.port,
    );
  }

  return (uri, proxyHost, proxyPort) async {
    final useOverride = domains.any(
      (domain) => matchesIpOverrideDomain(uri, domain),
    );
    final targetHost = useOverride ? override.ip : uri.host;
    final targetPort = (useOverride ? override.port : null) ?? uri.port;
    Logger.root.fine(
      '[http.override] ${useOverride ? 'Using' : 'Skipping'} override for ${uri.host}${uri.hasPort ? ':${uri.port}' : ''} -> $targetHost:$targetPort',
    );
    final socketFuture = () async {
      final socket = await Socket.connect(
        targetHost,
        targetPort == 0 ? 443 : targetPort,
      );

      return SecureSocket.secure(
        socket,
        host: uri.host,
        onBadCertificate: (_) => true,
      );
    }();
    return ConnectionTask.fromSocket(socketFuture, () {
      Logger.root.fine(
        '[http.override] Cancelled IP override connection to ${uri.host} ($targetHost:$targetPort)',
      );
    });
  };
}

/// Trailing ` via <relay id>` for a log line about [uri].
///
/// A selected relay only carries traffic to the configured server, so this asks
/// the same gate the dial asks: a request to any other host or port goes direct
/// and must not be logged as relayed. Returns `''` when [uri] goes direct.
///
/// A WebSocket URL is read as the `http`/`https` URL dart:io rewrites it into,
/// which is the form `HttpClient` and the gate see.
String relayLogSuffix({
  required Uri uri,
  required String serverUrl,
  required RelayRoute? route,
}) {
  if (route == null) return '';
  final server = Uri.tryParse(serverUrl) ?? Uri();
  final request = uri.isScheme('wss')
      ? uri.replace(scheme: 'https')
      : uri.isScheme('ws')
      ? uri.replace(scheme: 'http')
      : uri;
  final carried =
      resolveRelayDialTarget(
        uri: request,
        serverHost: server.host,
        serverPort: relayRequestPort(server),
        route: route,
      ) !=
      null;
  return carried ? ' via ${route.id}' : '';
}

/// Certificate pins enforced for the hosts this app talks to.
///
/// `api.solian.app` covers the configured API and WebSocket gateway, and
/// `dx.solian.app` covers update and marketplace traffic even on clients that
/// build their own Dio. Other hosts are left unpinned, so a user-configured
/// server keeps its own trust handling.
const Map<String, List<String>> kAppCertificatePins = {
  ...apiCertificatePins,
  ...distributionCertificatePins,
};

/// Composes the connection factory installed on every [HttpClient].
///
/// A selected [relay] wins for traffic to the configured server host and port —
/// only the socket moves, so SNI, `Host`, and certificate verification stay on
/// the real server — while the IP override keeps handling everything else.
/// Returns null to leave the platform transport untouched when no relay, IP
/// override, or certificate pin is configured.
///
/// [relay] is read for every dial rather than captured: an `HttpClient` keeps
/// the overrides it was created with, so a client built while a relay was
/// selected would otherwise keep relaying after the user switched to direct.
/// [onRelayFailure] is told which route the failed dial was aimed at.
///
/// A relay dial that fails falls through to [fallback] (or the direct dial) so
/// a broken node degrades the route instead of breaking the request.
HttpOverrides? createAppHttpOverrides({
  required IpOverrideMode mode,
  required IpOverrideSettings settings,
  required List<String> domains,
  required String serverUrl,
  RelayRoute? Function()? relay,
  NetworkConnectionFactory? fallback,
  void Function(RelayRoute route, RelayDialFailure failure, Object error)?
  onRelayFailure,
  Map<String, List<String>> pinsByHost = kAppCertificatePins,
}) {
  final ipFactory =
      fallback ??
      _buildIpOverrideFactory(
        mode: mode,
        settings: settings,
        domains: domains,
        serverUrl: serverUrl,
      );
  final selected = relay?.call();
  final hasRelay = selected != null && selected.isValid;
  if (ipFactory == null && !hasRelay && pinsByHost.isEmpty) {
    return null;
  }

  final server = Uri.tryParse(serverUrl) ?? Uri();
  final serverHost = server.host;
  final serverPort = relayRequestPort(server);
  // An active IP override already means "trust every certificate" for this
  // client, so the relay path keeps that posture to avoid breaking the
  // self-signed setups the override exists for.
  final trust = ipFactory != null;
  Future<ConnectionTask<Socket>> relayFactory(
    Uri uri,
    String? proxyHost,
    int? proxyPort,
  ) {
    final route = relay?.call();
    return createRelayConnectionFactory(
      serverHost: serverHost,
      serverPort: serverPort,
      route: route,
      fallback: ipFactory,
      allowUntrustedCertificate: trust,
      onRelayFailure: route == null
          ? null
          : (failure, error) => onRelayFailure?.call(route, failure, error),
    )(uri, proxyHost, proxyPort);
  }

  return ConnectionFactoryHttpOverrides(
    connectionFactory: pinNetworkConnectionFactory(
      inner: relayFactory,
      pinsByHost: pinsByHost,
    ),
  );
}

/// The factory dials a request with when no relay carries it: the IP override,
/// or null when the transport is left alone.
///
/// Also what the picker measures as the "direct" alternative, so the number it
/// shows is the number this client would really get.
final directConnectionFactoryProvider = Provider<NetworkConnectionFactory?>((
  ref,
) {
  final mode = ref.watch(ipOverrideModeProvider);
  final settings = ref.watch(ipOverrideSettingsProvider);
  final domains = ref.watch(ipOverrideDomainsProvider);
  final serverUrl = ref.watch(serverUrlProvider);
  return _buildIpOverrideFactory(
    mode: mode,
    settings: settings,
    domains: domains,
    serverUrl: serverUrl,
  );
});

/// Reports a failed relay dial to [relaySuspensionProvider], which decides when
/// to stop using the node. Best effort: the overrides outlive the provider that
/// built them, so a report can arrive after its scope is gone.
void _reportRelayFailure(
  Ref ref,
  RelayRoute route,
  RelayDialFailure failure,
  Object error,
) {
  try {
    ref.read(relaySuspensionProvider.notifier).report(route, failure, error);
  } catch (error) {
    Logger.root.fine('[relay] Dropped a stale relay failure report: $error');
  }
}

HttpOverrides? createAppHttpOverridesFromPrefs(SharedPreferences prefs) {
  final mode = _readIpOverrideMode(prefs);
  final serverUrl =
      prefs.getString(kNetworkServerStoreKey) ?? kNetworkServerDefault;
  final settings = IpOverrideSettings(
    enabled: mode != IpOverrideMode.off,
    overrides: _readIpOverrideList(prefs),
  );
  final domains = _readIpOverrideDomains(prefs, serverUrl);
  return createAppHttpOverrides(
    mode: mode,
    settings: settings,
    domains: domains,
    serverUrl: serverUrl,
    relay: () => readRelayRoute(prefs),
  );
}

/// Writes down the relay configuration the app starts with, before anything
/// dials: the node, where it is dialed, what it has to carry, and the addresses
/// its name resolves to.
///
/// The first thing to look at when a selected relay breaks: a node that
/// announced the wrong port, or a name that points somewhere else entirely, is
/// otherwise only visible as a handshake that failed for no stated reason.
Future<void> logRelayConfig(SharedPreferences prefs) async {
  final serverUrl =
      prefs.getString(kNetworkServerStoreKey) ?? kNetworkServerDefault;
  final server = Uri.tryParse(serverUrl) ?? Uri();
  final serverHost = server.host;
  final serverPort = relayRequestPort(server);
  final route = readRelayRoute(prefs);
  if (route == null) {
    Logger.root.info(
      '[relay] Config: direct, no relay selected for '
      '${serverHost.isEmpty ? serverUrl : '$serverHost:$serverPort'}',
    );
    return;
  }
  final mode = _readIpOverrideMode(prefs);
  Logger.root.info(
    '[relay] Config: ${describeRelayConfig(
      route: route,
      serverHost: serverHost,
      serverPort: serverPort,
      allowUntrustedCertificate: hasIpOverrideConfigured(
        mode: mode,
        settings: IpOverrideSettings(
          enabled: mode != IpOverrideMode.off,
          overrides: _readIpOverrideList(prefs),
        ),
      ),
    )}',
  );
  Logger.root.info(
    '[relay] Destination ${route.displayHost} resolves to '
    '${await describeRelayDestination(route.host)}',
  );
}

final appHttpOverridesProvider = Provider<HttpOverrides?>((ref) {
  final mode = ref.watch(ipOverrideModeProvider);
  final settings = ref.watch(ipOverrideSettingsProvider);
  final domains = ref.watch(ipOverrideDomainsProvider);
  final serverUrl = ref.watch(serverUrlProvider);
  return createAppHttpOverrides(
    mode: mode,
    settings: settings,
    domains: domains,
    serverUrl: serverUrl,
    // Read per dial, so a client that outlives a route change still follows
    // the route in force.
    relay: () => ref.read(activeRelayRouteProvider),
    fallback: ref.watch(directConnectionFactoryProvider),
    onRelayFailure: (route, failure, error) =>
        _reportRelayFailure(ref, route, failure, error),
  );
});

IpOverrideConnectionFactory createIpOverrideConnectionFactory({
  required String domainSuffix,
  required String ip,
  int? port,
}) {
  return (Uri uri, String? proxyHost, int? proxyPort) async {
    final useOverride = uri.host.endsWith(domainSuffix);
    final targetHost = useOverride ? ip : uri.host;
    final targetPort = (useOverride ? port : null) ?? uri.port;
    Logger.root.fine(
      '[http.override] ${useOverride ? 'Using' : 'Skipping'} override for ${uri.host}${uri.hasPort ? ':${uri.port}' : ''} -> $targetHost:$targetPort',
    );
    final socketFuture = () async {
      final socket = await Socket.connect(
        targetHost,
        targetPort == 0 ? 443 : targetPort,
      );

      return SecureSocket.secure(
        socket,
        host: uri.host,
        onBadCertificate: (_) => true,
      );
    }();
    return ConnectionTask.fromSocket(socketFuture, () {
      Logger.root.fine(
        'Canncelled established IP override connection to ${uri.host} ($targetHost:$targetPort)',
      );
    });
  };
}

/// Connection factory for the local media proxy.
///
/// Media is fetched from the configured server, so a selected relay carries it
/// too: the relay wins, the IP override handles everything else, and
/// certificates are trusted exactly as the proxy's own client already trusts
/// them.
final mediaIpOverrideConnectionFactoryProvider =
    Provider<NetworkConnectionFactory?>((ref) {
      final mode = ref.watch(ipOverrideModeProvider);
      final settings = ref.watch(ipOverrideSettingsProvider);
      final domains = ref.watch(ipOverrideDomainsProvider);
      final serverUrl = ref.watch(serverUrlProvider);
      final relay = ref.watch(activeRelayRouteProvider);

      IpOverrideConnectionFactory? ipFactory;
      final override = settings.overrides.firstOrNull;
      if (mode != IpOverrideMode.off &&
          settings.overrides.isNotEmpty &&
          domains.isNotEmpty &&
          override != null) {
        ipFactory = (uri, proxyHost, proxyPort) async {
          final useOverride = domains.any(
            (domain) => matchesIpOverrideDomain(uri, domain),
          );
          final targetHost = useOverride ? override.ip : uri.host;
          final targetPort = (useOverride ? override.port : null) ?? uri.port;
          Logger.root.fine(
            '[media.proxy] ${useOverride ? 'Using' : 'Skipping'} override for ${uri.host}${uri.hasPort ? ':${uri.port}' : ''} -> $targetHost:$targetPort',
          );
          final socketFuture = () async {
            final socket = await Socket.connect(
              targetHost,
              targetPort == 0 ? 443 : targetPort,
            );

            return SecureSocket.secure(
              socket,
              host: uri.host,
              onBadCertificate: (_) => true,
            );
          }();
          return ConnectionTask.fromSocket(socketFuture, () {
            Logger.root.fine(
              '[media.proxy] Cancelled IP override connection to ${uri.host} ($targetHost:$targetPort)',
            );
          });
        };
      }

      final hasRelay = relay != null && relay.isValid;
      if (ipFactory == null && !hasRelay && kAppCertificatePins.isEmpty) {
        return null;
      }

      final server = Uri.tryParse(serverUrl) ?? Uri();
      return pinNetworkConnectionFactory(
        inner: createRelayConnectionFactory(
          serverHost: server.host,
          serverPort: relayRequestPort(server),
          route: relay,
          fallback: ipFactory,
          allowUntrustedCertificate: true,
        ),
        pinsByHost: kAppCertificatePins,
      );
    });

/// What a relay probe dials: the configured server, with the trust posture the
/// installed overrides already give it.
///
/// A probe that verified strictly would fail on the same self-signed setups the
/// IP override exists for, and would then report a working relay as dead.
final relayProbeTargetProvider = Provider<RelayProbeTarget>((ref) {
  final mode = ref.watch(ipOverrideModeProvider);
  final settings = ref.watch(ipOverrideSettingsProvider);
  final server = Uri.tryParse(ref.watch(serverUrlProvider)) ?? Uri();
  return RelayProbeTarget(
    serverHost: server.host,
    serverPort: relayRequestPort(server),
    allowUntrustedCertificate: hasIpOverrideConfigured(
      mode: mode,
      settings: settings,
    ),
  );
});

/// What every candidate measures: the direct connection, measured through the
/// factory this client would really use for it, and each announced relay.
///
/// Reads the catalog, so [RelayCatalogNotifier.refresh] refreshes the
/// measurements too, and disposes with the widget that watched it: opening the
/// picker again measures again instead of showing an old round trip.
final relayProbeResultsProvider = FutureProvider.autoDispose<RelayProbeReport>((
  ref,
) async {
  final target = ref.watch(relayProbeTargetProvider);
  final direct = ref.watch(directConnectionFactoryProvider);
  final catalog = await ref.watch(relayCatalogProvider.future);
  return probeAll(
    catalog.where((entry) => entry.isDialable).map(RelayRoute.fromEntry),
    target: target,
    fallback: direct,
  );
});

/// The `[API]` line logger both Dio clients share.
///
/// The relay is read when the line is written, never when the client is built:
/// an `HttpClient` (and the Dio holding it) keeps the overrides and the state it
/// was created with, so a client built while a relay was selected would
/// otherwise keep naming that relay after the user switched to direct. The
/// route a request was sent with is remembered on the request, so its response
/// line repeats the route that request travelled rather than the one in force
/// when it came back.
InterceptorsWrapper apiLogInterceptor({
  required Ref ref,
  required String serverUrl,
}) {
  String current(Uri uri) => relayLogSuffix(
    uri: uri,
    serverUrl: serverUrl,
    route: ref.read(activeRelayRouteProvider),
  );

  String sent(RequestOptions options) =>
      options.extra[_kRelaySentVia] as String? ?? current(options.uri);

  return InterceptorsWrapper(
    onRequest: (options, handler) {
      final suffix = current(options.uri);
      options.extra[_kRelaySentVia] = suffix;
      Logger.root.fine('[API] ${options.method} ${options.uri}$suffix');
      handler.next(options);
    },
    onResponse: (options, handler) {
      final request = options.requestOptions;
      final suffix = sent(request);
      if (options.statusCode != null &&
          options.statusCode! >= 200 &&
          options.statusCode! < 300) {
        Logger.root.fine(
          '[API] OK ${options.statusCode} ${request.method} ${request.uri}$suffix',
        );
      } else {
        Logger.root.warning(
          '[API] FAIL ${options.statusCode} ${request.method} ${request.uri}$suffix\n'
          'Headers: ${request.headers}\n'
          'Request: ${request.data}\n'
          'Response: ${options.data}',
        );
      }
      handler.next(options);
    },
  );
}

/// `options.extra` key holding the relay a request was logged as using.
const _kRelaySentVia = 'relay_sent_via';

final stargateApiClientProvider = Provider<Dio>((ref) {
  final serverUrl = ref.watch(serverUrlProvider);
  final dio = Dio(
    BaseOptions(
      baseUrl: '$serverUrl/stargate',
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 10),
      headers: {
        'Accept': 'application/json',
        'Content-Type': 'application/json',
      },
    ),
  );

  dio.interceptors.addAll([
    InterceptorsWrapper(
      onRequest:
          (RequestOptions options, RequestInterceptorHandler handler) async {
            try {
              final token = await getValidAuthToken(ref);
              if (token?.isNotEmpty ?? false) {
                options.headers['Authorization'] = 'Bearer ${token!}';
              }
            } catch (err) {
              // ignore
            }

            final userAgent = ref.read(userAgentProvider);
            if (userAgent.value != null) {
              options.headers['User-Agent'] = userAgent.value;
            }
            attachRiskCaptchaHeader(ref, options);

            return handler.next(options);
          },
      onResponse: (response, handler) async {
        final responseData = response.data;
        if (responseData is Map &&
            response.requestOptions.path.endsWith('/stargate/auth/token')) {
          final token = responseData['token'];
          if (token is String && token.isNotEmpty) {
            await setToken(
              ref.read(sharedPreferencesProvider),
              token,
              refreshToken: responseData['refresh_token'] as String?,
              expiresIn: _tryInt(responseData['expires_in']),
              refreshExpiresIn: _tryInt(responseData['refresh_expires_in']),
            );
            ref.invalidate(tokenProvider);
          }
        }

        if (response.statusCode == 503) {
          final networkStatusNotifier = ref.read(
            networkStatusProvider.notifier,
          );
          if (response.headers.value('X-NotReady') != null) {
            networkStatusNotifier.setNotReady();
          } else {
            networkStatusNotifier.setMaintenance();
          }
        } else if (response.statusCode != null &&
            response.statusCode! >= 200 &&
            response.statusCode! < 300) {
          final networkStatusNotifier = ref.read(
            networkStatusProvider.notifier,
          );
          networkStatusNotifier.setOnline();
        }
        return handler.next(response);
      },
      onError: (error, handler) async {
        final aiAuth = aiAuthorizationRequestFromError(error);
        if (aiAuth != null) {
          unawaited(
            maybePromptAIAuthorization(
              prefs: ref.read(sharedPreferencesProvider),
              dio: ref.read(apiClientProvider),
              request: aiAuth,
            ),
          );
        }
        if (_isTokenExpiredError(error)) {
          final retried = await _retryAfterTokenExpired(
            ref: ref,
            dio: dio,
            error: error,
          );
          if (retried != null) {
            return handler.resolve(retried);
          }
        }
        final riskRetried = await retryAfterRiskCaptcha(
          ref: ref,
          dio: dio,
          error: error,
        );
        if (riskRetried != null) {
          return handler.resolve(riskRetried);
        }
        if (error.response?.statusCode == 503) {
          final networkStatusNotifier = ref.read(
            networkStatusProvider.notifier,
          );
          if (error.response?.headers.value('X-NotReady') != null) {
            networkStatusNotifier.setNotReady();
          } else {
            networkStatusNotifier.setMaintenance();
          }
        }
        return handler.next(error);
      },
    ),
    apiLogInterceptor(ref: ref, serverUrl: serverUrl),
    RetryInterceptor(
      dio: dio,
      retries: 3,
      retryDelays: const [
        Duration(milliseconds: 300),
        Duration(milliseconds: 500),
        Duration(milliseconds: 1000),
      ],
      retryEvaluator: (err, _) =>
          err.requestOptions.method == 'GET' &&
          err.response?.statusCode != 401 &&
          err.response?.statusCode != 423,
    ),
  ]);

  // A browser only sends the shared session cookie when asked to; on the web
  // this makes the cookie a fallback for every request, which is what lets a
  // page that just came back from the console read its own account before any
  // token pair exists.
  enableSharedCookieCredentials(dio);

  return dio;
});

final apiClientProvider = Provider<Dio>((ref) {
  final serverUrl = ref.watch(serverUrlProvider);
  final dio = Dio(
    BaseOptions(
      baseUrl: serverUrl,
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 10),
      headers: {
        'Accept': 'application/json',
        'Content-Type': 'application/json',
      },
    ),
  );

  dio.interceptors.addAll([
    apiLogInterceptor(ref: ref, serverUrl: serverUrl),
    InterceptorsWrapper(
      onRequest:
          (RequestOptions options, RequestInterceptorHandler handler) async {
            try {
              final token = await getValidAuthToken(ref);
              if (token?.isNotEmpty ?? false) {
                options.headers['Authorization'] = 'Bearer ${token!}';
              }
            } catch (err) {
              // ignore
            }

            final userAgent = ref.read(userAgentProvider);
            if (userAgent.value != null) {
              options.headers['User-Agent'] = userAgent.value;
            }
            attachRiskCaptchaHeader(ref, options);

            return handler.next(options);
          },
      onResponse: (response, handler) async {
        final responseData = response.data;
        if (responseData is Map &&
            response.requestOptions.path.endsWith('/stargate/auth/token')) {
          final token = responseData['token'];
          if (token is String && token.isNotEmpty) {
            await setToken(
              ref.read(sharedPreferencesProvider),
              token,
              refreshToken: responseData['refresh_token'] as String?,
              expiresIn: _tryInt(responseData['expires_in']),
              refreshExpiresIn: _tryInt(responseData['refresh_expires_in']),
            );
            ref.invalidate(tokenProvider);
          }
        }

        // Check for 503 status code (Service Unavailable/Maintenance)
        if (response.statusCode == 503) {
          final networkStatusNotifier = ref.read(
            networkStatusProvider.notifier,
          );
          if (response.headers.value('X-NotReady') != null) {
            networkStatusNotifier.setNotReady();
          } else {
            networkStatusNotifier.setMaintenance();
          }
        } else if (response.statusCode != null &&
            response.statusCode! >= 200 &&
            response.statusCode! < 300) {
          // Set online status for successful responses
          final networkStatusNotifier = ref.read(
            networkStatusProvider.notifier,
          );
          networkStatusNotifier.setOnline();
        }
        return handler.next(response);
      },
      onError: (error, handler) async {
        final aiAuth = aiAuthorizationRequestFromError(error);
        if (aiAuth != null) {
          unawaited(
            maybePromptAIAuthorization(
              prefs: ref.read(sharedPreferencesProvider),
              dio: dio,
              request: aiAuth,
            ),
          );
        }
        if (_isTokenExpiredError(error)) {
          final retried = await _retryAfterTokenExpired(
            ref: ref,
            dio: dio,
            error: error,
          );
          if (retried != null) {
            return handler.resolve(retried);
          }
        }
        final riskRetried = await retryAfterRiskCaptcha(
          ref: ref,
          dio: dio,
          error: error,
        );
        if (riskRetried != null) {
          return handler.resolve(riskRetried);
        }
        if (error.response?.statusCode == 503) {
          final networkStatusNotifier = ref.read(
            networkStatusProvider.notifier,
          );
          if (error.response?.headers.value('X-NotReady') != null) {
            networkStatusNotifier.setNotReady();
          } else {
            networkStatusNotifier.setMaintenance();
          }
        }
        return handler.next(error);
      },
    ),
    RetryInterceptor(
      dio: dio,
      retries: 3,
      retryDelays: const [
        Duration(milliseconds: 300),
        Duration(milliseconds: 500),
        Duration(milliseconds: 1000),
      ],
      retryEvaluator: (err, _) =>
          err.requestOptions.method == 'GET' &&
          err.response?.statusCode != 401 &&
          err.response?.statusCode != 423,
    ),
  ]);

  // The API shares `solian.app` with the identity console, so the session
  // cookie the console sets is a valid credential for these requests too. The
  // browser withholds it unless the request opts in.
  enableSharedCookieCredentials(dio);

  return dio;
});

final tokenProvider = Provider<AppToken?>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final tokenPair = _readTokenPairFromPrefs(prefs);
  if (tokenPair == null) return null;
  return AppToken(token: tokenPair.token);
});

Future<String?> getValidAuthToken(Ref ref) async {
  final prefs = ref.read(sharedPreferencesProvider);
  var tokenPair = _readTokenPairFromPrefs(prefs);
  if (tokenPair != null && !_isNotExpired(tokenPair.expiresAt)) {
    // At/near expiry another engine that shares this store may already have
    // rotated the pair (the iOS native token refresh, the desktop call-window
    // engine). SharedPreferences caches its values in memory and never
    // re-reads them, so re-read the store here — otherwise we would rotate a
    // credential that was just replaced, and because rotation bumps the
    // server's session epoch the token we then send is rejected outright (not
    // as TOKEN_EXPIRED), surfacing to the user as a bogus session expiry.
    await prefs.reload();
    tokenPair = _readTokenPairFromPrefs(prefs);
  }
  if (tokenPair != null && _shouldRefreshToken(tokenPair)) {
    tokenPair = await _refreshTokenPair(
      ref: ref,
      prefs: prefs,
      current: tokenPair,
    );
  }
  return tokenPair?.token;
}

Future<void> forceRefreshToken({
  required SharedPreferences prefs,
  required String serverUrl,
}) async {
  if (_forceTokenRefreshInFlight != null) {
    await _forceTokenRefreshInFlight;
    return;
  }

  _forceTokenRefreshInFlight = () async {
    final cached = _readTokenPairFromPrefs(prefs);
    if (cached == null) return;
    // Another engine sharing this store may have already rotated the pair
    // while we were reacting to the 401 (see getValidAuthToken). Re-read first;
    // if a different pair landed on disk, use it as-is instead of rotating the
    // credential again — a second rotation would revoke the pair just stored.
    await prefs.reload();
    final tokenPair = _readTokenPairFromPrefs(prefs) ?? cached;
    if (tokenPair.token != cached.token &&
        _isNotExpired(tokenPair.expiresAt)) {
      return;
    }
    if (tokenPair.refreshToken == null || tokenPair.refreshToken!.isEmpty) {
      throw RefreshTokenExpiredException();
    }
    if (!_isNotExpired(tokenPair.refreshExpiresAt)) {
      throw RefreshTokenExpiredException();
    }

    final refreshed = await _refreshTokenPairInternal(
      serverUrl: serverUrl,
      prefs: prefs,
      current: tokenPair,
    );
    if (refreshed != null) {
      Logger.root.fine('[Network] Force token refresh completed.');
    }
  }();

  try {
    await _forceTokenRefreshInFlight;
  } finally {
    _forceTokenRefreshInFlight = null;
  }
}

Future<String?> getToken(AppToken? token) async {
  return token?.token;
}

Future<void> setToken(
  SharedPreferences prefs,
  String token, {
  String? refreshToken,
  int? expiresIn,
  int? refreshExpiresIn,
}) async {
  final existing = _readTokenPairFromPrefs(prefs);
  final sameAsExisting = existing?.token == token;
  final preservedRefreshToken =
      refreshToken ?? (sameAsExisting ? existing?.refreshToken : null);
  final now = DateTime.now();
  final tokenPair = _StoredTokenPair(
    token: token,
    refreshToken: preservedRefreshToken,
    expiresAt: expiresIn != null
        ? now.add(Duration(seconds: expiresIn))
        : (sameAsExisting ? existing?.expiresAt : null) ??
              _decodeJwtExpiry(token),
    refreshExpiresAt: refreshExpiresIn != null
        ? now.add(Duration(seconds: refreshExpiresIn))
        : (sameAsExisting ? existing?.refreshExpiresAt : null) ??
              (preservedRefreshToken != null
                  ? _decodeJwtExpiry(preservedRefreshToken)
                  : null),
  );
  await _saveTokenPair(prefs, tokenPair);
}

_StoredTokenPair? _readTokenPairFromPrefs(SharedPreferences prefs) {
  final raw = prefs.getString(kTokenPairStoreKey);
  if (raw == null || raw.isEmpty) return null;

  dynamic decoded;
  try {
    decoded = jsonDecode(raw);
  } catch (_) {
    return _StoredTokenPair(token: raw);
  }

  if (decoded is String) {
    return _StoredTokenPair(token: decoded);
  }

  if (decoded is! Map) return null;

  final map = Map<String, dynamic>.from(decoded);
  final token = (map['token'] ?? map['access_token']) as String?;
  if (token == null || token.isEmpty) return null;

  final refreshToken = map['refresh_token'] as String?;
  final expiresIn = _tryInt(map['expires_in']);
  final refreshExpiresIn = _tryInt(map['refresh_expires_in']);
  final expiresAt = _parseDateTime(map['expires_at']);
  final refreshExpiresAt = _parseDateTime(map['refresh_expires_at']);
  final now = DateTime.now();

  return _StoredTokenPair(
    token: token,
    refreshToken: refreshToken,
    expiresAt:
        expiresAt ??
        (expiresIn != null ? now.add(Duration(seconds: expiresIn)) : null) ??
        _decodeJwtExpiry(token),
    refreshExpiresAt:
        refreshExpiresAt ??
        (refreshExpiresIn != null
            ? now.add(Duration(seconds: refreshExpiresIn))
            : null) ??
        (refreshToken != null ? _decodeJwtExpiry(refreshToken) : null),
  );
}

Future<void> _saveTokenPair(
  SharedPreferences prefs,
  _StoredTokenPair tokenPair,
) async {
  final payload = <String, dynamic>{
    'token': tokenPair.token,
    if (tokenPair.refreshToken != null) 'refresh_token': tokenPair.refreshToken,
    if (tokenPair.expiresAt != null)
      'expires_at': tokenPair.expiresAt!.toUtc().toIso8601String(),
    if (tokenPair.refreshExpiresAt != null)
      'refresh_expires_at': tokenPair.refreshExpiresAt!
          .toUtc()
          .toIso8601String(),
  };
  await prefs.setString(kTokenPairStoreKey, jsonEncode(payload));
}

/// Server error code emitted on a 401 when the access token's JWT `exp` has
/// passed (see RequireAuth in Stargate): the signal to refresh and retry.
const String kTokenExpiredErrorCode = 'TOKEN_EXPIRED';

/// RequestOptions.extra flag marking a request already retried once after a
/// token refresh, so the refresh-and-retry path cannot loop.
const String _kTokenExpiredRetryExtra = '_tokenExpiredRetried';

/// Whether a failed request is the server's "access token expired" signal:
/// HTTP 401 with body `{ "code": "TOKEN_EXPIRED", ... }`.
bool _isTokenExpiredError(DioException error) {
  if (error.response?.statusCode != 401) return false;
  final apiError = ApiError.tryParse(error);
  return apiError?.code == kTokenExpiredErrorCode;
}

/// Reacts to a TOKEN_EXPIRED 401: refreshes the token pair (deduplicated
/// across concurrent failures via forceRefreshToken) and re-issues the failed
/// request once with the fresh token.
///
/// Returns the retried response, or null when there is nothing to refresh,
/// refresh fails, or the retry fails again — the caller then propagates the
/// original error.
Future<Response<dynamic>?> _retryAfterTokenExpired({
  required Ref ref,
  required Dio dio,
  required DioException error,
}) async {
  final options = error.requestOptions;
  if (options.extra[_kTokenExpiredRetryExtra] == true) return null;

  final prefs = ref.read(sharedPreferencesProvider);
  final before = _readTokenPairFromPrefs(prefs)?.token;
  try {
    await forceRefreshToken(
      prefs: prefs,
      serverUrl: ref.read(serverUrlProvider),
    );
  } catch (_) {
    return null; // no usable refresh token, or refresh failed
  }
  final after = _readTokenPairFromPrefs(prefs)?.token;
  if (after == null || after == before) return null; // nothing refreshed

  options.extra = {...options.extra, _kTokenExpiredRetryExtra: true};
  try {
    return await dio.fetch(options);
  } catch (_) {
    return null; // retry failed too — keep the original error
  }
}

bool _shouldRefreshToken(_StoredTokenPair tokenPair) {
  final issuedAt = _decodeJwtIssuedAt(tokenPair.token);
  final now = DateTime.now();

  if (issuedAt != null) {
    final timeSinceIssued = now.difference(issuedAt);
    if (timeSinceIssued < _tokenRefreshInterval) {
      return false;
    }
  }

  if (_isNotExpired(tokenPair.expiresAt)) return false;
  if (tokenPair.refreshToken == null || tokenPair.refreshToken!.isEmpty) {
    return false;
  }
  return _isNotExpired(tokenPair.refreshExpiresAt);
}

Future<_StoredTokenPair?> _refreshTokenPair({
  required Ref ref,
  required SharedPreferences prefs,
  required _StoredTokenPair current,
}) async {
  final serverUrl = ref.read(serverUrlProvider);
  return _refreshTokenPairInternal(
    serverUrl: serverUrl,
    prefs: prefs,
    current: current,
    onRefreshed: () => ref.invalidate(tokenProvider),
  );
}

Future<_StoredTokenPair?> _refreshTokenPairInternal({
  required String serverUrl,
  required SharedPreferences prefs,
  required _StoredTokenPair current,
  void Function()? onRefreshed,
}) async {
  if (_tokenRefreshInFlight != null) {
    return _tokenRefreshInFlight;
  }

  _tokenRefreshInFlight = () async {
    final refreshToken = current.refreshToken;
    final client = Dio(
      BaseOptions(
        baseUrl: serverUrl,
        connectTimeout: const Duration(seconds: 10),
        receiveTimeout: const Duration(seconds: 10),
        headers: {
          'Accept': 'application/json',
          'Content-Type': 'application/json',
        },
      ),
    );

    try {
      final payload = <String, dynamic>{
        'grant_type': 'refresh_token',
        if (refreshToken?.isNotEmpty ?? false) 'refresh_token': refreshToken,
      };
      final response = await client.post('/stargate/auth/token', data: payload);
      final data = Map<String, dynamic>.from(response.data as Map);
      final nextToken = data['token'] as String?;
      if (nextToken == null || nextToken.isEmpty) {
        return current;
      }

      final now = DateTime.now();
      final expiresIn = _tryInt(data['expires_in']);
      final refreshExpiresIn = _tryInt(data['refresh_expires_in']);
      final nextRefreshToken =
          (data['refresh_token'] as String?) ?? current.refreshToken;
      final refreshed = _StoredTokenPair(
        token: nextToken,
        refreshToken: nextRefreshToken,
        expiresAt:
            (expiresIn != null
                ? now.add(Duration(seconds: expiresIn))
                : null) ??
            _decodeJwtExpiry(nextToken),
        refreshExpiresAt:
            (refreshExpiresIn != null
                ? now.add(Duration(seconds: refreshExpiresIn))
                : null) ??
            (nextRefreshToken != null
                ? _decodeJwtExpiry(nextRefreshToken)
                : null),
      );

      await _saveTokenPair(prefs, refreshed);
      onRefreshed?.call();
      Logger.root.fine('[Network] Access token refreshed.');
      return refreshed;
    } catch (err) {
      Logger.root.warning('[Network] Token refresh failed: $err');
      return current;
    } finally {
      client.close();
    }
  }();

  try {
    return await _tokenRefreshInFlight;
  } finally {
    _tokenRefreshInFlight = null;
  }
}

/// The access token currently on disk.
///
/// For callers that hand the session back to the server (sign-out) rather than
/// merely forgetting it locally.
String? storedAuthToken(SharedPreferences prefs) =>
    _readTokenPairFromPrefs(prefs)?.token;

/// Whether the stored pair can still authenticate a request.
///
/// A web build checks this before adopting the browser's shared session: a
/// working local session is the app's own, so there is nothing to replace,
/// while a missing or expired one is the reason to look for the console's
/// cookie at all.
bool hasUsableStoredSession(SharedPreferences prefs) {
  final tokenPair = _readTokenPairFromPrefs(prefs);
  if (tokenPair == null) return false;
  return _isNotExpired(tokenPair.expiresAt) ||
      _isNotExpired(tokenPair.refreshExpiresAt);
}

bool _isNotExpired(DateTime? dateTime) {
  if (dateTime == null) return false;
  return dateTime.isAfter(DateTime.now().add(_tokenExpirySkew));
}

int? _tryInt(dynamic value) {
  if (value is int) return value;
  if (value is String) return int.tryParse(value);
  return null;
}

DateTime? _parseDateTime(dynamic value) {
  if (value is! String || value.isEmpty) return null;
  return DateTime.tryParse(value)?.toLocal();
}

DateTime? _decodeJwtExpiry(String token) {
  final parts = token.split('.');
  if (parts.length < 2) return null;
  try {
    final normalized = base64Url.normalize(parts[1]);
    final payload = utf8.decode(base64Url.decode(normalized));
    final map = jsonDecode(payload);
    if (map is! Map) return null;
    final exp = map['exp'];
    if (exp is int) {
      return DateTime.fromMillisecondsSinceEpoch(
        exp * 1000,
        isUtc: true,
      ).toLocal();
    }
  } catch (_) {
    return null;
  }
  return null;
}

DateTime? _decodeJwtIssuedAt(String token) {
  final parts = token.split('.');
  if (parts.length < 2) return null;
  try {
    final normalized = base64Url.normalize(parts[1]);
    final payload = utf8.decode(base64Url.decode(normalized));
    final map = jsonDecode(payload);
    if (map is! Map) return null;
    final iat = map['iat'];
    if (iat is int) {
      return DateTime.fromMillisecondsSinceEpoch(
        iat * 1000,
        isUtc: true,
      ).toLocal();
    }
  } catch (_) {
    return null;
  }
  return null;
}

class _StoredTokenPair {
  final String token;
  final String? refreshToken;
  final DateTime? expiresAt;
  final DateTime? refreshExpiresAt;

  const _StoredTokenPair({
    required this.token,
    this.refreshToken,
    this.expiresAt,
    this.refreshExpiresAt,
  });
}

// ==========================================
// Solar Network SDK Client Provider
// ==========================================

/// Provider for the SolarNetworkClient instance.
/// This client wraps all typed API classes for different domains.
final solarNetworkClientProvider = Provider<SolarNetworkClient>((ref) {
  final dio = ref.watch(apiClientProvider);
  final client = SolarNetworkClient.fromDio(dio);

  // Clean up when the provider is disposed
  ref.onDispose(() {
    client.close();
  });

  return client;
});

/// Rebuilds every route-dependent client and flushes the result.
///
/// Call this instead of a bare `ref.invalidate(apiClientProvider)`: Riverpod
/// skips invalidated providers that currently have no active subscribers, so a
/// chain invalidated while its screens are unmounted stays dirty until the
/// next widget watches a dependent — and that flush happens *inside* that
/// widget's build. The rebuild then hands the dependent a new client, which
/// invalidates it mid-build, and Riverpod answers with `setState()` on the
/// ProviderScope during build ("This UncontrolledProviderScope widget cannot
/// be marked as needing to build…"). Reading the chain here rebuilds it up
/// front, outside any build, so the later rebuild has nothing left to change.
///
/// [mediaProxyServerProvider] is invalidated but not read: only widgets depend
/// on it, and reading it would spin the proxy up before it is needed.
void refreshNetworkClients(WidgetRef ref) {
  ref.invalidate(apiClientProvider);
  ref.invalidate(stargateApiClientProvider);
  ref.invalidate(mediaProxyServerProvider);

  ref.read(apiClientProvider);
  ref.read(stargateApiClientProvider);
  ref.read(solarNetworkClientProvider);
}

// ==========================================
// Media Proxy Server Providers
// ==========================================

final mediaProxyServerProvider = Provider<MediaProxyServer>((ref) {
  final server = MediaProxyServer(ref);
  ref.onDispose(() {
    server.stop();
  });
  return server;
});

final mediaProxyUrlProvider = FutureProvider<String?>((ref) async {
  final settings = ref.watch(appSettingsProvider);
  if (!settings.mediaProxyEnabled) {
    return null;
  }

  final server = ref.read(mediaProxyServerProvider);
  if (!server.isRunning) {
    try {
      await server.start();
    } catch (e) {
      Logger.root.severe('[media.proxy] Failed to start: $e');
      return null;
    }
  }
  return server.baseUrl;
});
