import 'dart:io';

import 'package:flutter/foundation.dart';

/// Whether the app was started through `runMultiApp` and native multi-view
/// windows are available.
///
/// Widget tests build secondary-window widgets directly (without the desktop
/// runner), so window APIs must be guarded by this flag.
bool multiViewDesktopEnabled = false;

/// True on desktop platforms where secondary OS windows are available.
bool get isMultiViewDesktopSupported =>
    !kIsWeb && (Platform.isMacOS || Platform.isLinux || Platform.isWindows);
