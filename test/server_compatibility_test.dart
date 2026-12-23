import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/network.dart';
import 'package:island/core/server_compatibility.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _CapabilityAdapter implements HttpClientAdapter {
  _CapabilityAdapter({required this.modulesAvailable});

  final bool modulesAvailable;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.path == '/meta') {
      return _json(200, {
        'capabilities': {
          'auth': {'enabled': true, 'revision': 1},
          'legacy': {'enabled': false, 'revision': 1},
        },
      });
    }
    if (options.path == '/stargate/modules' && modulesAvailable) {
      return _json(200, {
        'modules': <dynamic>[],
        'capabilities': ['affiliations'],
      });
    }
    return _json(404, {'code': 'NOT_FOUND'});
  }

  ResponseBody _json(int status, Object body) => ResponseBody.fromString(
    jsonEncode(body),
    status,
    headers: {
      Headers.contentTypeHeader: ['application/json'],
    },
  );

  @override
  void close({bool force = false}) {}
}

Future<Map<String, ServerCapability>> _capabilities({
  bool modulesAvailable = true,
}) async {
  final dio = Dio(
    BaseOptions(baseUrl: 'https://api.test'),
  )..httpClientAdapter = _CapabilityAdapter(modulesAvailable: modulesAvailable);
  final container = ProviderContainer(
    overrides: [
      solarNetworkClientProvider.overrideWithValue(
        SolarNetworkClient.fromDio(dio),
      ),
    ],
  );
  addTearDown(container.dispose);
  return container.read(serverCapabilitiesProvider.future);
}

Map<String, dynamic> metadata({
  bool incomplete = false,
  Set<String> disabledCapabilities = const {},
}) => {
  'incomplete': incomplete,
  'capabilities': {
    for (final capability in kRequiredServerCapabilities)
      capability: {
        'enabled': !disabledCapabilities.contains(capability),
        'revision': 1,
      },
  },
};

void main() {
  test('accepts a server exposing the core capabilities', () {
    expect(ServerCompatibility.fromMetadata(metadata()).isCompatible, isTrue);
  });

  test('rejects an incomplete metadata response', () {
    final result = ServerCompatibility.fromMetadata(metadata(incomplete: true));
    expect(result.issue, ServerCompatibilityIssue.incomplete);
  });

  test('rejects a missing core capability', () {
    final result = ServerCompatibility.fromMetadata(
      metadata(disabledCapabilities: {'chat'}),
    );
    expect(result.issue, ServerCompatibilityIssue.missingCapability);
    expect(result.capability, 'chat');
  });

  test('merges module capabilities omitted from /meta', () async {
    final capabilities = await _capabilities();
    expect(capabilities['affiliations']?.enabled, isTrue);
    expect(capabilities['auth']?.enabled, isTrue);
    expect(capabilities['legacy']?.enabled, isFalse);
  });

  test(
    'keeps /meta capabilities when the modules route is unavailable',
    () async {
      final capabilities = await _capabilities(modulesAvailable: false);
      expect(capabilities['auth']?.enabled, isTrue);
      expect(capabilities['legacy']?.enabled, isFalse);
    },
  );
}
