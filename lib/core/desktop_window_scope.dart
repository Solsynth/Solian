import 'package:flutter/widgets.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/multiview/multiview.dart' as mvd;

/// Marks a widget subtree as living inside its own native window.
///
/// Secondary windows behave differently from the main window: they host a
/// narrow slice of the app, so a viewer opened from them should never replace
/// their content. Wrapping every window root lets shared widgets detect that
/// context without reaching into the multi-view library.
class SecondaryWindowScope extends InheritedWidget {
  final int? viewId;

  const SecondaryWindowScope({super.key, this.viewId, required super.child});

  static SecondaryWindowScope? maybeOf(BuildContext context) {
    return context.dependOnInheritedWidgetOfExactType<SecondaryWindowScope>();
  }

  /// Whether [context] sits inside a window other than the main app window.
  static bool isSecondary(BuildContext context) => maybeOf(context) != null;

  @override
  bool updateShouldNotify(SecondaryWindowScope oldWidget) =>
      viewId != oldWidget.viewId;
}

/// Closes the native window [context] belongs to.
///
/// Called by window-level chrome that would otherwise navigate the window's
/// own content. A no-op outside a secondary window, or when native multi-view
/// is unavailable (web, widget tests).
Future<void> closeSecondaryWindow(BuildContext context) async {
  if (!multiViewDesktopEnabled) return;
  try {
    await mvd.MultiViewDesktop.of(context).closeWindow();
  } catch (_) {
    // The window may already be closing.
  }
}
