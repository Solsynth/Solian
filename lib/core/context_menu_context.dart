import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:super_native_extensions/raw_menu.dart' as raw;

/// Whether `super_native_extensions` builds its menu context natively.
///
/// Android and Windows register a pure-Flutter context; web has its own
/// implementation. The other platforms register a context with the native
/// `MenuManager`, keyed by isolate.
bool get _usesNativeMenuContext =>
    !kIsWeb &&
    defaultTargetPlatform != TargetPlatform.android &&
    defaultTargetPlatform != TargetPlatform.windows;

/// Finishes native menu-context registration before the first context-menu
/// widget mounts.
///
/// The macOS runner supplies the inner `FlutterView` to plugin registrars
/// under `multiview_desktop`; irondash still fills its engine-handle registry
/// from a `dispatch_async` on the main queue, while `super_native_extensions`
/// caches `MenuContext._instance` *before* its `initialize()`/native
/// `newContext` call completes. If a widget mounts during that window,
/// initialization throws `invalid engine handle` and leaves the cached
/// instance without a native context; every later right-click then throws
/// `platformContextNotFound`. Calling [raw.MenuContext.instance] again does
/// not help because the cached instance is returned without re-running
/// `initialize()`.
///
/// This runs once from `main` before `runApp`/`runMultiApp`: one attempt is
/// normally enough, and when the registry was still pending, later attempts
/// re-run `initialize()` on the cached instance. Native `newContext` is
/// idempotent once the context exists.
Future<void> ensureNativeContextMenuReady({
  int maxAttempts = 10,
  Duration retryDelay = const Duration(milliseconds: 16),
}) async {
  if (!_usesNativeMenuContext) return;

  Object? lastError;
  for (var attempt = 0; attempt < maxAttempts; attempt++) {
    if (attempt > 0) {
      await Future<void>.delayed(retryDelay);
    }
    try {
      if (attempt == 0) {
        // Creates the instance and runs initialize(). If this throws, the
        // instance is already cached in an uninitialized state.
        await raw.MenuContext.instance();
        return;
      }
      final menuContext = await raw.MenuContext.instance();
      await menuContext.initialize();
      return;
    } catch (error) {
      lastError = error;
    }
  }

  debugPrint('[Solian] Native context menu unavailable: $lastError');
}
