import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:multiview_desktop/multiview_desktop.dart' as mvd;

/// Desktop window frame backed by `multiview_desktop` instead of
/// `window_manager`, which cannot resolve a single view under multi-view.
class MvdWindowFrame extends HookWidget {
  final Widget child;
  final Widget? title;
  final List<Widget> overlays;
  final List<Widget> Function(
    BuildContext context,
    ValueNotifier<bool> isMaximized,
  )?
  additionalTitleBarActions;
  final VoidCallback? onClose;
  final bool isDesktopPlatform;

  const MvdWindowFrame({
    super.key,
    required this.child,
    this.title,
    this.overlays = const [],
    this.additionalTitleBarActions,
    this.onClose,
    this.isDesktopPlatform = false,
  });

  @override
  Widget build(BuildContext context) {
    final isMaximized = useState(desktopIsMainWindowMaximized());
    final keyboardFocusNode = useFocusNode();

    useEffect(() {
      keyboardFocusNode.requestFocus();
      return null;
    }, []);

    useEffect(() {
      if (!isDesktopPlatform || !multiViewDesktopEnabled) return null;
      final listener = _MaximizeListener(isMaximized);
      addDesktopWindowListener(listener);
      return () => removeDesktopWindowListener(listener);
    }, [isDesktopPlatform]);

    final framedChild = isDesktopPlatform
        ? Material(
            color: Theme.of(context).colorScheme.surfaceContainer,
            child: Stack(
              fit: StackFit.expand,
              children: [
                Column(
                  children: [
                    SafeArea(
                      bottom: false,
                      child: _dragArea(_buildTitleBar(context, isMaximized)),
                    ),
                    Expanded(child: child),
                  ],
                ),
                ...overlays,
              ],
            ),
          )
        : Stack(fit: StackFit.expand, children: [child, ...overlays]);

    return Focus(
      focusNode: keyboardFocusNode,
      onKeyEvent: (node, event) {
        if (event is KeyDownEvent &&
            event.physicalKey == PhysicalKeyboardKey.tab &&
            HardwareKeyboard.instance.isShiftPressed) {
          return KeyEventResult.ignored;
        }
        return KeyEventResult.ignored;
      },
      child: framedChild,
    );
  }

  Widget _dragArea(Widget child) {
    if (!multiViewDesktopEnabled) return child;
    return mvd.DragToMoveArea(child: child);
  }

  Widget _buildTitleBar(BuildContext context, ValueNotifier<bool> isMaximized) {
    if (Platform.isMacOS) {
      return SizedBox(
        height: 32,
        child: Stack(alignment: Alignment.center, children: [?title]),
      );
    }

    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      mainAxisAlignment: MainAxisAlignment.start,
      children: [
        Expanded(
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
            child: Row(children: [if (title != null) Expanded(child: title!)]),
          ),
        ),
        if (additionalTitleBarActions != null)
          ...additionalTitleBarActions!(context, isMaximized),
        _WindowButton(
          icon: Symbols.minimize,
          onPressed: desktopMinimizeMainWindow,
        ),
        _WindowButton(
          icon: isMaximized.value
              ? Symbols.fullscreen_exit
              : Symbols.fullscreen,
          onPressed: desktopToggleMainWindowMaximize,
        ),
        _WindowButton(
          icon: Symbols.close,
          onPressed: onClose ?? desktopHideMainWindow,
        ),
      ],
    );
  }
}

class _WindowButton extends StatelessWidget {
  final IconData icon;
  final VoidCallback onPressed;

  const _WindowButton({required this.icon, required this.onPressed});

  @override
  Widget build(BuildContext context) {
    return IconButton(
      icon: Icon(icon),
      onPressed: onPressed,
      iconSize: 16,
      padding: const EdgeInsets.all(8),
      constraints: const BoxConstraints(),
      color: Theme.of(context).iconTheme.color,
    );
  }
}

class _MaximizeListener extends DesktopWindowListenerAdapter {
  final ValueNotifier<bool> isMaximized;

  _MaximizeListener(this.isMaximized);

  @override
  void onWindowMaximize() {
    isMaximized.value = true;
  }

  @override
  void onWindowUnmaximize() {
    isMaximized.value = false;
  }
}
