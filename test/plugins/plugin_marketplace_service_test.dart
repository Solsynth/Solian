import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/plugins/services/plugin_marketplace_service.dart';

/// Answers requests from canned bodies while recording what was asked.
class _StubDio implements HttpClientAdapter {
  _StubDio(this.respond);

  final ResponseBody Function(RequestOptions options) respond;
  final List<RequestOptions> requests = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests.add(options);
    return respond(options);
  }

  @override
  void close({bool force = false}) {}
}

ResponseBody _json(Object body) => ResponseBody.fromString(
  jsonEncode(body),
  200,
  headers: {
    Headers.contentTypeHeader: [Headers.jsonContentType],
  },
);

void main() {
  test('lists plugins under the Solian product id, not its slug', () async {
    final client = Dio()
      ..httpClientAdapter = _StubDio(
        (_) =>
            _json({'data': <Object>[], 'total': 0, 'limit': 20, 'offset': 0}),
      );
    final service = PluginMarketplaceService(
      dio: client,
      baseUrl: 'https://dx.test/api',
    );

    await service.listPlugins(take: 20, offset: 0);

    final request = (client.httpClientAdapter as _StubDio).requests.single;
    expect(request.uri.path, '/api/marketplace/apps');
    expect(request.uri.queryParameters, {
      'kind': 'plugin',
      'parent': kPluginMarketplaceParentProductId,
      'limit': '20',
      'offset': '0',
    });
  });
}
