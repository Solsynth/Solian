import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:island/core/multiview/multiview.dart' as mvd;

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
  final VoidCallback? onToggleMaximize;
  final bool isDesktopPlatform;

  const MvdWindowFrame({
    super.key,
    required this.child,
    this.title,
    this.overlays = const [],
    this.additionalTitleBarActions,
    this.onClose,
    this.onToggleMaximize,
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
                      child: _buildTitleBar(context, isMaximized),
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

  VoidCallback get _toggleMaximize =>
      onToggleMaximize ?? desktopToggleMainWindowMaximize;

  Widget _dragArea(Widget child) {
    return _TitleBarDragArea(onDoubleTap: _toggleMaximize, child: child);
  }

  Widget _buildTitleBar(BuildContext context, ValueNotifier<bool> isMaximized) {
    if (Platform.isMacOS) {
      return _dragArea(
        SizedBox(
          height: 32,
          child: Stack(alignment: Alignment.center, children: [?title]),
        ),
      );
    }

    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      mainAxisAlignment: MainAxisAlignment.start,
      children: [
        Expanded(
          // Only the title strip drags. Keeping the buttons outside the
          // DragToMoveArea lets their taps win the gesture arena on desktop
          // pointers, where pan slop is a single pixel.
          child: _dragArea(
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
              child: Row(
                children: [if (title != null) Expanded(child: title!)],
              ),
            ),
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
          onPressed: _toggleMaximize,
        ),
        _WindowButton(
          icon: Symbols.close,
          onPressed: onClose ?? desktopHideMainWindow,
        ),
      ],
    );
  }
}

/// Title bar band for secondary windows that hide the native frame.
///
/// Mirrors the main window's custom frame: macOS keeps the traffic lights in a
/// 32px band with the title centred, while Windows and Linux get minimise,
/// maximise and close buttons that the hidden native frame no longer provides.
/// Wrap the window body in a [Column] with this bar on top so content never
/// runs under the window controls.
class SecondaryWindowTitleBar extends StatelessWidget {
  final Widget? title;
  final VoidCallback? onToggleMaximize;

  const SecondaryWindowTitleBar({super.key, this.title, this.onToggleMaximize});

  void _toggleMaximize(BuildContext context) {
    if (onToggleMaximize != null) {
      onToggleMaximize!();
      return;
    }
    if (!multiViewDesktopEnabled) return;
    final window = mvd.MultiViewDesktop.of(context);
    if (window.isMaximized()) {
      window.unmaximize();
    } else {
      window.maximize();
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    Widget dragArea(Widget child) => _TitleBarDragArea(
      onDoubleTap: () => _toggleMaximize(context),
      child: child,
    );
    final bar = Material(
      color: theme.colorScheme.surfaceContainer,
      child: SizedBox(
        height: 32,
        width: double.infinity,
        child: Platform.isMacOS
            ? dragArea(Stack(alignment: Alignment.center, children: [?title]))
            : Row(
                children: [
                  Expanded(
                    child: dragArea(
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 12),
                        child: Align(
                          alignment: Alignment.centerLeft,
                          child: title ?? const SizedBox.shrink(),
                        ),
                      ),
                    ),
                  ),
                  _WindowButton(
                    icon: Symbols.minimize,
                    onPressed: () {
                      if (!multiViewDesktopEnabled) return;
                      mvd.MultiViewDesktop.of(context).minimize();
                    },
                  ),
                  _WindowButton(
                    icon: Symbols.fullscreen,
                    onPressed: () => _toggleMaximize(context),
                  ),
                  _WindowButton(
                    icon: Symbols.close,
                    onPressed: () {
                      if (!multiViewDesktopEnabled) return;
                      mvd.MultiViewDesktop.of(context).closeWindow();
                    },
                  ),
                ],
              ),
      ),
    );
    return bar;
  }
}

/// Draggable title bar strip that also supports double-click to maximize.
///
/// `multiview_desktop`'s built-in `DragToMoveArea` binds an empty `onDoubleTap`
/// callback that absorbs double-clicks, so custom title bars use this widget
/// instead.
class _TitleBarDragArea extends StatelessWidget {
  final Widget child;
  final VoidCallback onDoubleTap;

  const _TitleBarDragArea({required this.child, required this.onDoubleTap});

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.translucent,
      onPanStart: multiViewDesktopEnabled
          ? (_) => mvd.MultiViewDesktop.of(context).startDragging()
          : null,
      onDoubleTap: onDoubleTap,
      child: child,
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
