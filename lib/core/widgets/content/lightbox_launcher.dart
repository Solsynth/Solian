import 'package:dismissible_page/dismissible_page.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/widgets/content/cloud_file_lightbox.dart';
import 'package:island/core/widgets/content/cloud_file_lightbox_window.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Whether a media viewer launch should spawn a native window.
///
/// [isSecondaryWindow] forces the windowed viewer: a window that already hosts
/// content must not be replaced by the gallery it launches.
bool shouldOpenLightboxInWindow({
  required String mode,
  required bool isSecondaryWindow,
}) => isSecondaryWindow || mode == kLightboxOpenModeWindow;

/// Opens the media viewer the way the user configured it.
///
/// The gallery opens in place by default; desktop users can switch to a native
/// window in Settings. A secondary window always spawns a new viewer window,
/// because replacing the window it was launched from would hide that content.
/// The window mode falls back to the in-app gallery when native windows are
/// unavailable.
Future<void> showCloudFileLightbox(
  BuildContext context, {
  required List<IDisplayableCloudFile> items,
  int initialIndex = 0,
  String? heroTag,
  SnPost? sourcePost,
}) async {
  if (items.isEmpty) return;

  if (multiViewDesktopEnabled && isMultiViewDesktopSupported) {
    final mode = ProviderScope.containerOf(
      context,
      listen: false,
    ).read(lightboxOpenModeProvider);
    if (shouldOpenLightboxInWindow(
      mode: mode,
      isSecondaryWindow: SecondaryWindowScope.isSecondary(context),
    )) {
      await openCloudFileLightboxWindow(
        items: items,
        initialIndex: initialIndex,
        heroTag: heroTag,
        sourcePost: sourcePost,
      );
      return;
    }
  }

  context.pushTransparentRoute(
    CloudFileLightbox(
      items: items,
      initialIndex: initialIndex,
      heroTag: heroTag,
      sourcePost: sourcePost,
    ),
    rootNavigator: true,
  );
}
