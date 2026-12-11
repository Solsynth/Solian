import 'package:gap/gap.dart';
import 'package:island/core/theme.dart';
import 'package:material_ui/material_ui.dart';

/// Theme-matched opaque loading placeholder for embedded `InAppWebView`s.
///
/// Covers the WebView surface with `colorScheme.surface` while the document is
/// loading so dark-mode users never get a white "flashbang" before first paint,
/// then fades out smoothly once [visible] becomes `false`.
class WebViewLoadingOverlay extends StatelessWidget {
  final bool visible;
  final double? progress;
  final IconData icon;
  final String? title;
  final String statusLabel;

  const WebViewLoadingOverlay({
    super.key,
    required this.visible,
    required this.icon,
    required this.statusLabel,
    this.progress,
    this.title,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final clamped = progress != null && progress! > 0
        ? progress!.clamp(0.0, 1.0)
        : null;
    final pct = clamped != null ? (clamped * 100).round() : null;

    return IgnorePointer(
      ignoring: !visible,
      child: AnimatedOpacity(
        opacity: visible ? 1.0 : 0.0,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOut,
        child: ColoredBox(
          color: scheme.surface,
          child: Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 280),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: 52,
                      height: 52,
                      decoration: BoxDecoration(
                        color: scheme.primaryContainer.withValues(alpha: 0.7),
                        borderRadius: BorderRadius.circular(SolRadius.md),
                      ),
                      child: Icon(
                        icon,
                        size: 26,
                        fill: 1,
                        color: scheme.onPrimaryContainer,
                      ),
                    ),
                    if (title != null && title!.trim().isNotEmpty) ...[
                      const Gap(14),
                      Text(
                        title!.trim(),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        textAlign: TextAlign.center,
                        style: theme.textTheme.titleSmall?.copyWith(
                          fontWeight: FontWeight.w600,
                          color: scheme.onSurface,
                        ),
                      ),
                    ],
                    const Gap(14),
                    SizedBox(
                      width: 220,
                      child: LinearProgressIndicator(
                        value: clamped,
                        minHeight: 4,
                        borderRadius: BorderRadius.circular(4),
                      ),
                    ),
                    const Gap(10),
                    Text(
                      pct != null ? '$statusLabel · $pct%' : statusLabel,
                      textAlign: TextAlign.center,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
