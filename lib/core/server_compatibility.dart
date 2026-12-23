import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:island/core/network.dart';

/// The capabilities required before the app can safely start its core flows.
/// Optional product capabilities are deliberately not listed here.
const kRequiredServerCapabilities = <String>{
  'auth',
  'accounts',
  'chat',
  'posts',
};

/// A single entry from the server's `/meta` `capabilities` map
/// (an `ApiFeature` on the server, e.g. `affiliations`).
class ServerCapability {
  final bool enabled;
  final int? revision;

  const ServerCapability({required this.enabled, this.revision});

  factory ServerCapability.fromJson(Map<String, dynamic> json) =>
      ServerCapability(
        enabled: json['enabled'] == true,
        revision: json['revision'] as int?,
      );
}

/// Capabilities advertised by the server, keyed by feature name.
///
/// Blade's `/meta` aggregates each service's gRPC capability registry, which
/// only lists the legacy `ApiFeature` names. Stargate's module-declared
/// capabilities (e.g. `affiliations`) are reported by `/api/modules`
/// (through the gateway: `/stargate/modules`), so both documents are merged.
/// Either request may be unavailable on older servers; the other still
/// contributes its entries.
final serverCapabilitiesProvider =
    FutureProvider<Map<String, ServerCapability>>((ref) async {
      final dio = ref.watch(solarNetworkClientProvider).dio;
      final results = await Future.wait<Object?>([
        _fetchMetaCapabilities(dio),
        _fetchModuleCapabilities(dio),
      ]);
      final meta = results[0] as Map<String, ServerCapability>?;
      final modules = results[1] as List<String>?;
      if (meta == null && modules == null) {
        throw StateError('Unable to read server capabilities');
      }
      final capabilities = <String, ServerCapability>{...?meta};
      for (final name in modules ?? const <String>[]) {
        capabilities.putIfAbsent(
          name,
          () => const ServerCapability(enabled: true),
        );
      }
      return capabilities;
    });

Future<Map<String, ServerCapability>?> _fetchMetaCapabilities(Dio dio) async {
  try {
    final response = await dio.get<Map<String, dynamic>>(
      '/meta',
      options: Options(validateStatus: (_) => true),
    );
    final data = response.data;
    if (response.statusCode != 200 || data == null) return null;
    final raw = data['capabilities'];
    if (raw is! Map) return null;
    return {
      for (final entry in raw.entries)
        if (entry.key is String && entry.value is Map)
          entry.key as String: ServerCapability.fromJson(
            Map<String, dynamic>.from(entry.value as Map),
          ),
    };
  } catch (_) {
    return null;
  }
}

Future<List<String>?> _fetchModuleCapabilities(Dio dio) async {
  try {
    final response = await dio.get<Map<String, dynamic>>(
      '/stargate/modules',
      options: Options(validateStatus: (_) => true),
    );
    final data = response.data;
    if (response.statusCode != 200 || data == null) return null;
    final raw = data['capabilities'];
    if (raw is! List) return null;
    return [
      for (final item in raw)
        if (item is String && item.isNotEmpty) item,
    ];
  } catch (_) {
    return null;
  }
}

/// Whether [feature] is enabled according to the server capabilities.
///
/// While capabilities are still loading (null) the feature is assumed
/// available so gated sections don't flicker during startup.
bool serverFeatureEnabled(
  Map<String, ServerCapability>? capabilities,
  String feature,
) => capabilities == null || capabilities[feature]?.enabled == true;

enum ServerCompatibilityIssue { invalidMetadata, incomplete, missingCapability }

class ServerCompatibility {
  final ServerCompatibilityIssue? issue;
  final String? capability;

  const ServerCompatibility._({this.issue, this.capability});

  const ServerCompatibility.compatible() : this._();

  bool get isCompatible => issue == null;

  static ServerCompatibility fromMetadata(Map<String, dynamic> metadata) {
    if (metadata['incomplete'] == true) {
      return const ServerCompatibility._(
        issue: ServerCompatibilityIssue.incomplete,
      );
    }

    final capabilities = metadata['capabilities'];
    if (capabilities is! Map) {
      return const ServerCompatibility._(
        issue: ServerCompatibilityIssue.invalidMetadata,
      );
    }
    for (final capability in kRequiredServerCapabilities) {
      final value = capabilities[capability];
      final enabled = value is Map && value['enabled'] == true;
      final revision = value is Map ? _readInt(value['revision']) : null;
      if (!enabled || revision == null || revision < 1) {
        return ServerCompatibility._(
          issue: ServerCompatibilityIssue.missingCapability,
          capability: capability,
        );
      }
    }

    return const ServerCompatibility.compatible();
  }
}

int? _readInt(Object? value) => switch (value) {
  int value => value,
  num value => value.toInt(),
  _ => null,
};
