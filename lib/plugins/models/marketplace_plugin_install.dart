import 'package:island_plugin_foundation/island_plugin_foundation.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

/// Runtime-side matching for marketplace listings.
///
/// The marketplace model stays in `solar_network_foundation` and has no
/// dependency on the JavaScript runtime. This extension adds the one query the
/// host needs: which installed plugin a listing publishes.
extension MarketplacePluginInstall on MarketplacePlugin {
  /// The installed plugin this listing publishes, if it is on this device.
  ///
  /// A declared `plugin_id` is the strongest match, but a stale declaration
  /// must not hide a package whose own name names the installed copy, so both
  /// identities are tried.
  PluginInstance? installedCopy(Iterable<PluginInstance> installed) {
    final candidates = {pluginId.trim(), packagePluginId}
      ..removeWhere((id) => id.isEmpty);
    for (final id in candidates) {
      for (final plugin in installed) {
        if (plugin.manifest.id == id) return plugin;
      }
    }
    return null;
  }
}
