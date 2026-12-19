import 'dart:async';
import 'dart:io';
import 'package:flutter/foundation.dart';
import 'package:island/core/desktop_window.dart';
import 'package:tray_manager/legacy.dart';

export 'package:tray_manager/legacy.dart'
    show MenuItem, TrayListener, trayManager;

class TrayService {
  TrayService._();

  static final TrayService _instance = TrayService._();

  static TrayService get instance => _instance;

  TrayListener? _listener;
  VoidCallback? _onExit;
  bool _initialized = false;

  bool _checkPlatformAvalability() {
    if (kIsWeb) return false;
    if (Platform.isAndroid || Platform.isIOS) return false;
    return true;
  }

  Future<void> initialize(TrayListener listener) async {
    if (!_checkPlatformAvalability()) return;
  Future<void> initialize(TrayListener listener, {VoidCallback? onExit}) async {

    _listener = listener;
    _onExit = onExit;
    await trayManager.setIcon(
      Platform.isWindows
          ? 'assets/icons/icon.ico'
          : 'assets/icons/icon-tray.webp',
      isTemplate: Platform.isMacOS,
    );

    final menu = Menu(
      items: [
        MenuItem(key: 'show_window', label: 'Show Window'),
        MenuItem.separator(),
        MenuItem(key: 'exit_app', label: 'Exit App'),
      ],
    );
    await trayManager.setContextMenu(menu);

    trayManager.addListener(listener);
    _initialized = true;
  }

  Future<void> dispose() async {
    if (!_checkPlatformAvalability() || !_initialized) return;

    _initialized = false;
    final listener = _listener;
    _listener = null;
    _onExit = null;
    if (listener != null) {
      trayManager.removeListener(listener);
    }
    await trayManager.destroy();
  }

  void handleAction(MenuItem item) {
    switch (item.key) {
      case 'show_window':
        desktopShowMainWindow();
        break;
      case 'exit_app':
        final onExit = _onExit;
        if (onExit == null) return;
        // Leave the native tray menu callback before tearing down the tray
        // icon and windows; doing that re-entrantly corrupts Windows shutdown.
        Timer.run(onExit);
    }
  }
}
