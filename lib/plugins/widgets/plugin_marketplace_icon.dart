import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart'
    as shared;
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Solian adapter that supplies the server origin to the shared icon widget.
class PluginMarketplaceIcon extends ConsumerWidget {
  const PluginMarketplaceIcon({
    super.key,
    required this.file,
    required this.isSvg,
    required this.size,
    this.radiusFactor = 0.25,
  });

  final SnCloudFileReference? file;
  final bool isSvg;
  final double size;
  final double radiusFactor;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return shared.PluginMarketplaceIcon(
      serverUrl: ref.watch(serverUrlProvider),
      file: file,
      isSvg: isSvg,
      size: size,
      radiusFactor: radiusFactor,
    );
  }
}
