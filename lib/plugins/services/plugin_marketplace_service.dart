import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:archive/archive.dart';
import 'package:dio/dio.dart';
import 'package:island_plugin_foundation/island_plugin_foundation.dart';
import 'package:logging/logging.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:solsynth_express/solsynth_express.dart'
    show kDefaultDistributionApiBaseUrl;

/// Base URL of the DistributionCenter API, the same host the in-app update
/// checks use (see `UpdateService`). Overridable with the
/// `DISTRIBUTION_API_BASE_URL` dart-define.
const String kPluginMarketplaceBaseUrl = String.fromEnvironment(
  'DISTRIBUTION_API_BASE_URL',
  defaultValue: kDefaultDistributionApiBaseUrl,
);

/// Marketplace parent product id that plugin listings are scoped to.
///
/// DistributionCenter resolves `parent` by product id; its slug answers 404.
/// `--dart-define=MARKETPLACE_PARENT_PRODUCT_ID` points a build at a staging
/// product's children instead.
const String kPluginMarketplaceParentProductId = String.fromEnvironment(
  'MARKETPLACE_PARENT_PRODUCT_ID',
  defaultValue: '5260a14a-97f3-431c-9c2a-b174a4de7d97',
);

/// Host-side installer for the shared DistributionCenter marketplace client.
///
/// The API client and listing model live in `solar_network_foundation` so
/// every Solar Network client can read the same feed. Only the JavaScript
/// install step stays here, because it needs [PluginController].
class PluginMarketplaceService {
  PluginMarketplaceService({Dio? dio, String? baseUrl})
    : _client = PluginMarketplaceClient(
        parentProductId: kPluginMarketplaceParentProductId,
        baseUrl: baseUrl ?? kPluginMarketplaceBaseUrl,
        dio: dio,
      );

  final PluginMarketplaceClient _client;
  final _log = Logger('PluginMarketplaceService');

  static const int pageSize = PluginMarketplaceClient.pageSize;

  /// Discover plugins. Returns listings and the total count from the body.
  Future<(List<MarketplacePlugin> items, int total)> listPlugins({
    int take = pageSize,
    int offset = 0,
    String? search,
  }) => _client.listPlugins(take: take, offset: offset, search: search);

  /// Fetch a single marketplace product by its id.
  Future<MarketplacePlugin> getProduct(String productId) =>
      _client.getProduct(productId);

  /// Download the plugin ZIP, extract it, and install via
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
      final bytes = await _client.downloadPluginPackage(plugin);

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

      // The package's own manifest is authoritative: a feed's optional
      // plugin_id can be stale or point at a renamed manifest. Fall back to
      // the feed, then to a full registry reload when neither names the copy.
      final manifestId = await _readManifestId(pluginRoot);
      final id = (manifestId != null && manifestId.trim().isNotEmpty)
          ? manifestId.trim()
          : plugin.effectivePluginId;

      if (id.isNotEmpty && controller.plugins.containsKey(id)) {
        await controller.enablePlugin(id);
        await controller.loadPlugin(id);
      } else {
        // The install landed on disk but no id identified it; re-discover so
        // the new plugin is loaded without asking the user to press Reload.
        await controller.reload();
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
}
