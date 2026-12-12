import 'package:flutter_test/flutter_test.dart';
import 'package:island/plugins/models/marketplace_plugin_install.dart';
import 'package:island_plugin_foundation/island_plugin_foundation.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

MarketplacePlugin _plugin({
  String pluginId = '',
  String version = '1.2.0',
  String? packageFileName = 'com.example.plugin-1.2.0.zip',
}) => MarketplacePlugin(
  id: 'p1',
  slug: 'example',
  pluginId: pluginId,
  name: 'Example',
  version: version,
  packageFileName: packageFileName,
);

PluginInstance _installed(String id, {String version = '1.0.0'}) =>
    PluginInstance(
      manifest: PluginManifest(id: id, name: 'Example', version: version),
      directoryPath: '/tmp/$id',
    );

void main() {
  group('MarketplacePlugin installed matching', () {
    test('uses the package name when the feed omits plugin_id', () {
      final installed = _installed('com.example.plugin');
      expect(_plugin().installedCopy([installed]), same(installed));
    });

    test('prefers a declared plugin id', () {
      final installed = _installed('dev.example.declared');
      expect(
        _plugin(pluginId: 'dev.example.declared').installedCopy([installed]),
        same(installed),
      );
    });

    test('tries the package name when the declared id is stale', () {
      final installed = _installed('com.example.plugin');
      expect(
        _plugin(pluginId: 'dev.example.old').installedCopy([installed]),
        same(installed),
      );
    });

    test('returns null when nothing installed matches', () {
      expect(_plugin().installedCopy(const []), isNull);
      expect(
        _plugin().installedCopy([_installed('dev.example.other')]),
        isNull,
      );
    });
  });
}
