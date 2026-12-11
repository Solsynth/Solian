import 'package:material_ui/material_ui.dart';

enum FileActionType { save, info, more, close, custom }

/// Unified studio-dark surface tokens shared across fullscreen image, video,
/// and lightbox overlays.
abstract final class MediaChromeTokens {
  static const Color stageBackground = Color(0xFF09090B);
  static const Color surfaceFill = Color(0xBD141418);
  static const Color surfaceFillSelected = Color(0x36FFFFFF);
  static const Color surfaceBorder = Color(0x1EFFFFFF);
  static const Color foreground = Color(0xFFF8F8FA);
  static const Color foregroundMuted = Color(0xB8F8F8FA);
  static const Color foregroundDisabled = Color(0x61FFFFFF);
  static const double controlSize = 42.0;
}

class FileActionButton extends StatelessWidget {
  final FileActionType type;
  final IconData? icon;
  final VoidCallback onPressed;
  final Color? color;
  final List<Shadow>? shadows;
  final String? tooltip;

  const FileActionButton({
    super.key,
    required this.type,
    required this.onPressed,
    this.icon,
    this.color,
    this.shadows,
    this.tooltip,
  });

  factory FileActionButton.save({
    Key? key,
    required VoidCallback onPressed,
    Color? color,
    List<Shadow>? shadows,
  }) {
    return FileActionButton(
      key: key,
      type: FileActionType.save,
      icon: Icons.save_alt,
      onPressed: onPressed,
      color: color ?? Colors.white,
      shadows: shadows,
    );
  }

  factory FileActionButton.info({
    Key? key,
    required VoidCallback onPressed,
    Color? color,
    List<Shadow>? shadows,
  }) {
    return FileActionButton(
      key: key,
      type: FileActionType.info,
      icon: Icons.info_outline,
      onPressed: onPressed,
      color: color ?? Colors.white,
      shadows: shadows,
    );
  }

  factory FileActionButton.more({
    Key? key,
    required VoidCallback onPressed,
    Color? color,
    List<Shadow>? shadows,
  }) {
    return FileActionButton(
      key: key,
      type: FileActionType.more,
      icon: Icons.more_horiz,
      onPressed: onPressed,
      color: color ?? Colors.white,
      shadows: shadows,
    );
  }

  factory FileActionButton.close({
    Key? key,
    required VoidCallback onPressed,
    Color? color,
    List<Shadow>? shadows,
  }) {
    return FileActionButton(
      key: key,
      type: FileActionType.close,
      icon: Icons.close,
      onPressed: onPressed,
      color: color ?? Colors.white,
      shadows: shadows,
    );
  }

  @override
  Widget build(BuildContext context) {
    final buttonIcon = icon ?? Icons.circle;

    final button = IconButton(
      icon: Icon(buttonIcon, color: color, shadows: shadows),
      onPressed: onPressed,
    );

    if (tooltip != null) {
      return Tooltip(message: tooltip!, child: button);
    }

    return button;
  }
}

class WhiteShadows {
  static List<Shadow> get standard => const [
    Shadow(color: Colors.black54, blurRadius: 5.0, offset: Offset(1.0, 1.0)),
  ];
}

/// Compact dark studio surface used for media viewer chrome (controls, pills,
/// badges) across [CloudFileLightbox], [FileDetailScreen], and video controls.
class MediaChromeSurface extends StatelessWidget {
  final Widget child;
  final EdgeInsetsGeometry padding;
  final BorderRadius? borderRadius;
  final Color? color;
  final bool showBorder;
  final double? height;

  const MediaChromeSurface({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
    this.borderRadius,
    this.color,
    this.showBorder = true,
    this.height,
  });

  /// Fully rounded control pill with subtle 1px hairline border.
  factory MediaChromeSurface.pill({
    Key? key,
    required Widget child,
    EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 6),
    Color? color,
    double? height = MediaChromeTokens.controlSize,
    bool showBorder = true,
  }) {
    return MediaChromeSurface(
      key: key,
      padding: padding,
      borderRadius: BorderRadius.circular(999),
      color: color ?? MediaChromeTokens.surfaceFill,
      showBorder: showBorder,
      height: height,
      child: child,
    );
  }

  @override
  Widget build(BuildContext context) {
    Widget content = Padding(padding: padding, child: child);
    if (height != null) {
      content = SizedBox(height: height, child: content);
    }
    return DecoratedBox(
      decoration: BoxDecoration(
        color: color ?? MediaChromeTokens.surfaceFill,
        borderRadius: borderRadius ?? BorderRadius.circular(999),
        border: showBorder
            ? Border.all(color: MediaChromeTokens.surfaceBorder, width: 1)
            : null,
      ),
      child: content,
    );
  }
}

/// Circular media action button with a crisp dark studio surface and hairline.
class MediaIconButton extends StatelessWidget {
  final IconData icon;
  final VoidCallback? onPressed;
  final String? tooltip;
  final double size;
  final double iconSize;
  final bool selected;
  final Widget? iconWidget;

  const MediaIconButton({
    super.key,
    required this.icon,
    this.onPressed,
    this.tooltip,
    this.size = MediaChromeTokens.controlSize,
    this.iconSize = 21,
    this.selected = false,
    this.iconWidget,
  });

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    final foreground = enabled
        ? MediaChromeTokens.foreground
        : MediaChromeTokens.foregroundDisabled;

    final button = DecoratedBox(
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        border: Border.all(color: MediaChromeTokens.surfaceBorder, width: 1),
      ),
      child: Material(
        color: selected
            ? MediaChromeTokens.surfaceFillSelected
            : MediaChromeTokens.surfaceFill,
        shape: const CircleBorder(),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          customBorder: const CircleBorder(),
          onTap: onPressed,
          child: SizedBox(
            width: size,
            height: size,
            child: Center(
              child:
                  iconWidget ?? Icon(icon, color: foreground, size: iconSize),
            ),
          ),
        ),
      ),
    );

    if (tooltip != null) {
      return Tooltip(message: tooltip!, child: button);
    }
    return button;
  }
}

/// Compact icon button meant to sit inside a [MediaChromeSurface.pill].
class MediaPillIconButton extends StatelessWidget {
  final IconData icon;
  final VoidCallback? onPressed;
  final String? tooltip;
  final bool selected;
  final double size;
  final double iconSize;
  final Widget? iconWidget;

  const MediaPillIconButton({
    super.key,
    required this.icon,
    this.onPressed,
    this.tooltip,
    this.selected = false,
    this.size = 38,
    this.iconSize = 20,
    this.iconWidget,
  });

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    final color = selected
        ? Theme.of(context).colorScheme.primary
        : (enabled
              ? MediaChromeTokens.foreground
              : MediaChromeTokens.foregroundDisabled);

    final button = Material(
      color: selected
          ? Colors.white.withValues(alpha: 0.14)
          : Colors.transparent,
      shape: const CircleBorder(),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        customBorder: const CircleBorder(),
        onTap: onPressed,
        child: SizedBox(
          width: size,
          height: size,
          child: Center(
            child: iconWidget ?? Icon(icon, color: color, size: iconSize),
          ),
        ),
      ),
    );

    if (tooltip != null) {
      return Tooltip(message: tooltip!, child: button);
    }
    return button;
  }
}

/// Directional edge scrim used behind top/bottom media overlay bars.
class MediaScrimGradient extends StatelessWidget {
  final bool fromTop;
  final double opacity;

  const MediaScrimGradient({
    super.key,
    required this.fromTop,
    this.opacity = 0.72,
  });

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      child: DecoratedBox(
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: fromTop ? Alignment.topCenter : Alignment.bottomCenter,
            end: fromTop ? Alignment.bottomCenter : Alignment.topCenter,
            colors: [
              Colors.black.withValues(alpha: opacity),
              Colors.black.withValues(alpha: opacity * 0.42),
              Colors.transparent,
            ],
            stops: const [0.0, 0.55, 1.0],
          ),
        ),
      ),
    );
  }
}
