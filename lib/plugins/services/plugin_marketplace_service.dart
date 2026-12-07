import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:archive/archive.dart';
import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:island/plugins/models/marketplace_plugin.dart';
import 'package:island_plugin_foundation/island_plugin_foundation.dart';
import 'package:logging/logging.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';
import 'package:solsynth_express/solsynth_express.dart'
    show kDefaultDistributionApiBaseUrl;

/// Base URL of the DistributionCenter API, the same host the in-app update
/// checks use (see `UpdateService`). Overridable with the
/// `DISTRIBUTION_API_BASE_URL` dart-define.
const String kPluginMarketplaceBaseUrl = String.fromEnvironment(
  'DISTRIBUTION_API_BASE_URL',
  defaultValue: kDefaultDistributionApiBaseUrl,
);

/// Client for the plugin marketplace on the DistributionCenter service.
///
/// Endpoints:
/// - `GET /api/marketplace/apps?kind=plugin&parent=…&limit=&offset=&search=`
/// - `GET /api/products/{productId}`
/// - `GET /api/products/{productId}/package` (via the artifact download URL)
///
/// The marketplace routes are public, so requests are made with a plain
/// client rather than the authenticated Solar Network client: the distribution
/// host is a different origin and must not receive the session bearer token.
class PluginMarketplaceService {
  PluginMarketplaceService({Dio? dio, String? baseUrl})
    : _dio =
          dio ??
          Dio(
            BaseOptions(
              headers: {
                'Accept': 'application/json',
                'User-Agent': 'solian-plugin-marketplace',
              },
              connectTimeout: const Duration(seconds: 10),
              receiveTimeout: const Duration(seconds: 30),
            ),
          ),
      baseUrl = (baseUrl ?? kPluginMarketplaceBaseUrl).replaceFirst(
        RegExp(r'/+$'),
        '',
      );

  final Dio _dio;
  final String baseUrl;
  final _log = Logger('PluginMarketplaceService');

  /// Marketplace parent product slug that plugin listings are scoped to.
  static const String parentSlug = 'solian';
  static const int pageSize = 20;

  /// Discover plugins. Returns listings and the total count from the body.
  Future<(List<MarketplacePlugin> items, int total)> listPlugins({
    int take = pageSize,
    int offset = 0,
    String? search,
  }) async {
    final response = await _dio.get<dynamic>(
      '$baseUrl/marketplace/apps',
      queryParameters: {
        'kind': 'plugin',
        'parent': parentSlug,
        'limit': take,
        'offset': offset,
        if (search != null && search.trim().isNotEmpty) 'search': search.trim(),
      },
    );

    final data = _asStringKeyMap(response.data);
    final total = (data?['total'] as num?)?.toInt() ?? 0;

    final items = <MarketplacePlugin>[];
    final rawItems = data?['data'];
    if (rawItems is List) {
      for (final entry in rawItems) {
        final item = _asStringKeyMap(entry);
        if (item == null) continue;
        items.add(MarketplacePlugin.fromMarketplaceItem(item));
      }
    }
    return (items, total);
  }

  /// Fetch a single marketplace product by its id.
  Future<MarketplacePlugin> getProduct(String productId) async {
    final response = await _dio.get<dynamic>(
      '$baseUrl/products/${Uri.encodeComponent(productId)}',
    );
    final data = _asStringKeyMap(response.data);
    if (data != null && data.isNotEmpty) {
      return MarketplacePlugin.fromMarketplaceItem(data);
    }
    throw StateError('Unexpected marketplace response for "$productId"');
  }

  /// Download the plugin ZIP, verify checksum, extract, and install via
  /// [PluginController.installFromFolder].
  ///
  /// Returns `true` when the plugin was installed successfully.
  Future<bool> installPlugin(
    MarketplacePlugin plugin,
    PluginController controller,
  ) async {
    if (!plugin.hasInstallablePackage) {
      _log.warning('Plugin ${plugin.slug} has no package_url');
      return false;
    }

    Directory? workDir;
    try {
      final bytes = await _downloadPackage(plugin.packageUrl!);
      _verifyChecksum(bytes, plugin.packageSha256);

      final tempRoot = await getTemporaryDirectory();
      workDir = Directory(
        p.join(
          tempRoot.path,
          'plugin-market-${plugin.slug}-${DateTime.now().millisecondsSinceEpoch}',
        ),
      );
      await workDir.create(recursive: true);

      final zipPath = p.join(workDir.path, 'package.zip');
      await File(zipPath).writeAsBytes(bytes, flush: true);

      final extractDir = Directory(p.join(workDir.path, 'extracted'));
      await extractDir.create(recursive: true);
      await _extractZip(bytes, extractDir.path);

      final pluginRoot = await _findPluginRoot(extractDir);
      if (pluginRoot == null) {
        _log.warning('No manifest.json found in package for ${plugin.slug}');
        return false;
      }

      final installed = await controller.installFromFolder(pluginRoot);
      if (!installed) return false;

      // Prefer the package's manifest id; fall back to marketplace plugin_id.
      final id = plugin.pluginId.isNotEmpty
          ? plugin.pluginId
          : (await _readManifestId(pluginRoot) ?? plugin.pluginId);

      if (id.isNotEmpty && controller.plugins.containsKey(id)) {
        await controller.enablePlugin(id);
        await controller.loadPlugin(id);
      }

      return true;
    } catch (e, st) {
      _log.severe('Failed to install marketplace plugin ${plugin.slug}', e, st);
      return false;
    } finally {
      if (workDir != null) {
        try {
          if (await workDir.exists()) {
            await workDir.delete(recursive: true);
          }
        } catch (_) {}
      }
    }
  }

  Future<Uint8List> _downloadPackage(String url) async {
    final response = await _dio.get<List<int>>(
      _resolveUrl(url),
      options: Options(
        responseType: ResponseType.bytes,
        // Package may be on a CDN, not the API host.
        followRedirects: true,
        validateStatus: (s) => s != null && s >= 200 && s < 400,
      ),
    );
    final data = response.data;
    if (data == null || data.isEmpty) {
      throw StateError('Empty package download from $url');
    }
    return Uint8List.fromList(data);
  }

  /// Artifact download URLs may be absolute or relative to the API base.
  String _resolveUrl(String url) {
    final trimmed = url.trim();
    final uri = Uri.tryParse(trimmed);
    if (uri != null && uri.hasScheme) return trimmed;
    if (trimmed.startsWith('/')) return '$baseUrl$trimmed';
    return '$baseUrl/$trimmed';
  }

  void _verifyChecksum(Uint8List bytes, String? expectedSha256) {
    if (expectedSha256 == null || expectedSha256.trim().isEmpty) {
      _log.info('No package sha256 provided; skipping checksum verification');
      return;
    }
    final digest = sha256.convert(bytes).toString().toLowerCase();
    final expected = expectedSha256.trim().toLowerCase();
    if (digest != expected) {
      throw StateError(
        'Package checksum mismatch (expected $expected, got $digest)',
      );
    }
  }

  Future<void> _extractZip(Uint8List bytes, String extractDir) async {
    final archive = ZipDecoder().decodeBytes(bytes);
    for (final file in archive) {
      // Reject absolute / traversal paths (mirrors backend safety rules).
      final name = file.name.replaceAll('\\', '/');
      if (name.startsWith('/') || name.contains('..') || p.isAbsolute(name)) {
        _log.warning('Skipping unsafe archive path: ${file.name}');
        continue;
      }
      final outPath = p.join(extractDir, name);
      if (file.isFile) {
        final out = File(outPath);
        await out.parent.create(recursive: true);
        await out.writeAsBytes(file.content);
      } else {
        await Directory(outPath).create(recursive: true);
      }
    }
  }

  /// Locate the directory that contains `manifest.json` (handles a single
  /// nesting level like `my-plugin/manifest.json`).
  Future<String?> _findPluginRoot(Directory extractDir) async {
    final direct = File(p.join(extractDir.path, 'manifest.json'));
    if (await direct.exists()) return extractDir.path;

    await for (final entity in extractDir.list(recursive: true)) {
      if (entity is File && p.basename(entity.path) == 'manifest.json') {
        return entity.parent.path;
      }
    }
    return null;
  }

  Future<String?> _readManifestId(String pluginRoot) async {
    try {
      final file = File(p.join(pluginRoot, 'manifest.json'));
      if (!await file.exists()) return null;
      final json = jsonDecode(await file.readAsString());
      if (json is Map && json['id'] != null) return json['id'].toString();
    } catch (_) {}
    return null;
  }

  static Map<String, dynamic>? _asStringKeyMap(dynamic raw) {
    if (raw is Map<String, dynamic>) return raw;
    if (raw is Map) return Map<String, dynamic>.from(raw);
    return null;
  }
}
