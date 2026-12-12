import 'package:flutter/widgets.dart';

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
