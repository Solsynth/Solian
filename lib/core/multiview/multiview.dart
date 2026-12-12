/// Platform-conditional facade over `multiview_desktop`.
///
/// `multiview_desktop` is a desktop-only plugin: it links `dart:ffi` and
/// `dart:io`, so it cannot be compiled for the web. Shared widgets still
/// reference its API for secondary native windows, therefore every importer
/// goes through this file and web resolves the inert stub instead.
///
/// Native code should keep checking `multiViewDesktopEnabled` /
/// `isMultiViewDesktopSupported` before touching window state.
library;

export 'multiview_native.dart'
    if (dart.library.js_interop) 'multiview_web.dart';
