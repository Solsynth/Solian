import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:island/core/theme.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/widgets/content/file_action_button.dart';
import 'package:island/core/widgets/content/file_viewer_contents.dart';
import 'package:island/core/config.dart';
import 'package:island/core/services/time.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/content/audio.dart';
import 'package:island/shared/widgets/content/image.dart';
import 'package:island/core/widgets/content/profile_decoration.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:styled_widget/styled_widget.dart';
import 'dart:math' as math;
import 'dart:ui' as ui;
import 'package:island/core/data_saving_gate.dart';
import 'package:island/core/network.dart';
import 'package:island/core/utils/file_icon_utils.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:flutter_staggered_grid_view/flutter_staggered_grid_view.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

/// How a collection of cloud files lays its items out.
enum FileListViewMode { list, columns, waterfall }

final folderChildrenProvider = FutureProvider.family<List<SnCloudFile>, String>(
  (ref, parentId) async {
    final driveApi = ref.read(solarNetworkClientProvider).drive;
    final result = await driveApi.listFolderChildren(parentId);
    return result.items;
  },
);

Widget _buildCloudImageLoadingIndicator(BuildContext _, double? progress) =>
    _CloudImageLoadingIndicator(progress: progress);

Widget _buildCloudAvatarLoadingIndicator(BuildContext _, double? progress) =>
    _CloudAvatarLoadingIndicator(progress: progress);

class CloudFileWidget extends HookConsumerWidget {
  final IDisplayableCloudFile item;
  final BoxFit fit;
  final String? heroTag;
  final bool noBlurhash;
  final bool useInternalGate;
  final bool handleVideoTap;
  final SnPost? sourcePost;
  final String? workspaceId;

  /// When true, renders flush inside a chat message bubble without its own
  /// outer card border or conflicting corner radius.
  final bool embeddedInBubble;

  /// When true, skips inline text/markdown document previews and renders the
  /// compact file tile instead (useful in small thumbnails or tight spaces).
  final bool disableInlinePreview;

  const CloudFileWidget({
    super.key,
    required this.item,
    this.fit = BoxFit.cover,
    this.heroTag,
    this.noBlurhash = false,
    this.useInternalGate = true,
    this.handleVideoTap = true,
    this.sourcePost,
    this.workspaceId,
    this.embeddedInBubble = false,
    this.disableInlinePreview = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final dataSaving = ref.watch(
      appSettingsProvider.select((s) => s.dataSavingMode),
    );
    final serverUrl = ref.watch(serverUrlProvider);
    final uri = cloudFileUrl(
      serverUrl: serverUrl,
      id: item.id,
      storageUrl: item.storageUrl,
      workspaceId: workspaceId,
    );

    final unlocked = useState(false);

    final blurHash = noBlurhash ? null : item.blurhash;
    var ratio = item.ratio ?? 1.0;
    if (ratio == 0) ratio = 1.0;

    Widget cloudImage() => UniversalImage(
      uri: uri,
      blurHash: blurHash,
      fit: fit,
      loadingIndicatorBuilder: _buildCloudImageLoadingIndicator,
    );
    Widget cloudVideo() => CloudVideoWidget(
      item: item,
      sourcePost: sourcePost,
      workspaceId: workspaceId,
      handleTap: handleVideoTap,
    );

    Widget cloudAudio() {
      final ext = fileExtensionLabel(item.name, item.mimeType);
      final metaParts = <String>[
        ext,
        if (item.size > 0) formatFileSize(item.size),
      ];
      return UniversalAudio(
        uri: uri,
        filename: item.name,
        subtitle: metaParts.join(' · '),
        fileId: item.id,
      );
    }

    Widget dataPlaceHolder(IconData icon) => _DataSavingPlaceholder(
      icon: icon,
      onTap: () {
        unlocked.value = true;
      },
    );

    // Folders have no inherent dimensions, so they render as a compact
    // fixed-height tile instead of falling into the generic file card below.
    if (item.isFolder) {
      final colorScheme = Theme.of(context).colorScheme;
      // Stacked sheets behind the icon: contents peeking out of a folder.
      // The badge encodes "contains things", not just "is a folder".
      final count = item.childrenCount;
      final badge = Container(
        width: 40,
        height: 40,
        decoration: BoxDecoration(
          color: colorScheme.primaryContainer,
          borderRadius: BorderRadius.circular(SolRadius.sm),
        ),
        child: Icon(
          Symbols.folder,
          fill: 1,
          size: 26,
          color: colorScheme.primary,
        ),
      );
      return Container(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        decoration: BoxDecoration(
          color: colorScheme.primaryContainer.withOpacity(0.28),
          borderRadius: BorderRadius.circular(12),
        ),
        child: Row(
          children: [
            badge,
            const Gap(14),
            Expanded(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.name.isEmpty ? 'untitled'.tr() : item.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                  Text(
                    count > 0 ? 'folderItem'.plural(count) : 'folder'.tr(),
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      );
    }

    final previewKind = detectFilePreviewKind(
      filename: item.name,
      mimeType: item.mimeType,
    );
    final isInlineTextPreview =
        !disableInlinePreview &&
        (item.mimeType.startsWith('text/') ||
            previewKind == FilePreviewKind.markdown);

    if (isInlineTextPreview) {
      final theme = Theme.of(context);
      final scheme = theme.colorScheme;
      final ext = fileExtensionLabel(item.name, item.mimeType);
      final bodySurface = scheme.surfaceContainerLow;
      return Container(
        height: 260,
        decoration: embeddedInBubble
            ? BoxDecoration(color: bodySurface)
            : BoxDecoration(
                color: bodySurface,
                border: Border.all(
                  color: scheme.outlineVariant.withValues(alpha: 0.35),
                ),
                borderRadius: SolRadius.cardRadius,
              ),
        clipBehavior: Clip.antiAlias,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: BoxDecoration(
                color: scheme.surfaceContainer,
                border: Border(
                  bottom: BorderSide(
                    color: scheme.outlineVariant.withValues(alpha: 0.28),
                  ),
                ),
              ),
              child: Row(
                children: [
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 7,
                      vertical: 2,
                    ),
                    decoration: BoxDecoration(
                      color: scheme.primaryContainer,
                      borderRadius: BorderRadius.circular(SolRadius.xs),
                    ),
                    child: Text(
                      ext,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onPrimaryContainer,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  const Gap(8),
                  Expanded(
                    child: Text(
                      item.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelMedium?.copyWith(
                        fontWeight: FontWeight.w600,
                        color: scheme.onSurface,
                      ),
                    ),
                  ),
                  if (item.size > 0) ...[
                    const Gap(8),
                    Text(
                      formatFileSize(item.size),
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                  const Gap(4),
                  IconButton(
                    tooltip: 'filePreviewOpenFile'.tr(),
                    icon: Icon(
                      Symbols.open_in_full,
                      color: scheme.onSurfaceVariant,
                      size: 16,
                    ),
                    onPressed: () {
                      context.router.push(
                        FileDetailRoute(id: item.id, sourcePost: sourcePost),
                      );
                    },
                    padding: const EdgeInsets.all(4),
                    constraints: const BoxConstraints(),
                    visualDensity: VisualDensity.compact,
                  ),
                ],
              ),
            ),
            Expanded(
              child: Stack(
                children: [
                  Positioned.fill(
                    child: SolarRemoteFilePreview(
                      dio: ref.watch(apiClientProvider),
                      uri: uri,
                      filename: item.name,
                      mimeType: item.mimeType,
                      fileSize: item.size > 0 ? item.size : null,
                      compact: true,
                      markdownBuilder: (ctx, source) =>
                          solianFilePreviewMarkdownBuilder(
                            ctx,
                            source,
                            compact: true,
                          ),
                      codeTextStyle: solianFilePreviewCodeStyle(context),
                    ),
                  ),
                  Positioned(
                    left: 0,
                    right: 0,
                    bottom: 0,
                    height: 28,
                    child: IgnorePointer(
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.topCenter,
                            end: Alignment.bottomCenter,
                            colors: [
                              bodySurface.withValues(alpha: 0),
                              bodySurface,
                            ],
                          ),
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      );
    }

    final isFolderItem = item.isFolder;

    var content = switch (item.mimeType.split('/').firstOrNull) {
      'image' => AspectRatio(
        aspectRatio: ratio,
        child: (useInternalGate && dataSaving && !unlocked.value)
            ? dataPlaceHolder(Symbols.image)
            : cloudImage(),
      ),
      'video' => AspectRatio(
        aspectRatio: ratio,
        child: (useInternalGate && dataSaving && !unlocked.value)
            ? dataPlaceHolder(Symbols.play_arrow)
            : cloudVideo(),
      ),
      'audio' => () {
        if (useInternalGate && dataSaving && !unlocked.value) {
          return dataPlaceHolder(Symbols.audio_file);
        }
        return cloudAudio();
      }(),
      _ => () {
        if (useInternalGate && dataSaving && !unlocked.value) {
          return dataPlaceHolder(
            isFolderItem ? Symbols.folder : Symbols.insert_drive_file,
          );
        }

        final theme = Theme.of(context);
        final scheme = theme.colorScheme;
        final info = describeFileCategory(item.name, item.mimeType);
        final ext = fileExtensionLabel(item.name, item.mimeType);
        final icon = isFolderItem ? Symbols.folder : info.icon;
        final metaLabel = isFolderItem
            ? 'folder'.tr()
            : <String>[
                ext,
                if (item.size > 0) formatFileSize(item.size),
              ].join(' · ');

        return Container(
          decoration: embeddedInBubble
              ? null
              : BoxDecoration(
                  color: scheme.surfaceContainerLow,
                  borderRadius: SolRadius.cardRadius,
                  border: Border.all(
                    color: scheme.outlineVariant.withValues(alpha: 0.32),
                  ),
                ),
          padding: EdgeInsets.symmetric(
            horizontal: embeddedInBubble ? 12 : 14,
            vertical: embeddedInBubble ? 10 : 12,
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 42,
                height: 42,
                decoration: BoxDecoration(
                  color: isFolderItem
                      ? scheme.tertiaryContainer
                      : scheme.primaryContainer,
                  borderRadius: BorderRadius.circular(SolRadius.sm),
                ),
                child: Icon(
                  icon,
                  size: 22,
                  fill: 1,
                  color: isFolderItem
                      ? scheme.onTertiaryContainer
                      : scheme.onPrimaryContainer,
                ),
              ),
              const Gap(12),
              Flexible(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.name.isEmpty ? 'untitled'.tr() : item.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const Gap(2),
                    Text(
                      metaLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
              ),
              const Gap(8),
              Icon(
                Symbols.chevron_right,
                size: 20,
                color: scheme.onSurfaceVariant,
              ),
            ],
          ),
        );
      }(),
    };

    if (heroTag != null) {
      content = Hero(tag: heroTag!, child: content);
    }

    return content;
  }
}

class _DataSavingPlaceholder extends StatelessWidget {
  final IconData icon;
  final VoidCallback onTap;
  const _DataSavingPlaceholder({required this.icon, required this.onTap});

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        color: Colors.black26,
        alignment: Alignment.center,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              icon,
              size: 36,
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
            const Gap(8),
            Text(
              'dataSavingHint'.tr(),
              style: Theme.of(context).textTheme.bodySmall,
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }
}

class _CloudImageLoadingIndicator extends StatelessWidget {
  final double? progress;

  const _CloudImageLoadingIndicator({this.progress});

  @override
  Widget build(BuildContext context) {
    final target = (progress ?? 0).clamp(0.0, 1.0).toDouble();

    return SizedBox.expand(
      child: Stack(
        fit: StackFit.expand,
        children: [
          ColoredBox(color: Colors.black.withOpacity(0.35)),
          TweenAnimationBuilder<double>(
            tween: Tween<double>(begin: 0, end: target),
            duration: const Duration(milliseconds: 80),
            curve: Curves.linear,
            builder: (context, value, child) => Align(
              alignment: Alignment.bottomCenter,
              child: FractionallySizedBox(
                widthFactor: 1,
                heightFactor: value,
                child: child,
              ),
            ),
            child: ColoredBox(color: Colors.white.withOpacity(0.24)),
          ),
        ],
      ),
    );
  }
}

class _CloudAvatarLoadingIndicator extends StatelessWidget {
  final double? progress;

  const _CloudAvatarLoadingIndicator({this.progress});

  @override
  Widget build(BuildContext context) {
    final target = (progress ?? 0).clamp(0.0, 1.0).toDouble();

    return SizedBox.expand(
      child: Stack(
        fit: StackFit.expand,
        children: [
          ColoredBox(color: Colors.black.withOpacity(0.35)),
          TweenAnimationBuilder<double>(
            tween: Tween<double>(begin: 0, end: target),
            duration: const Duration(milliseconds: 80),
            curve: Curves.linear,
            builder: (context, value, child) => Align(
              alignment: Alignment.center,
              child: FractionallySizedBox(
                widthFactor: value,
                heightFactor: value,
                child: child,
              ),
            ),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: Colors.white.withOpacity(0.78),
                shape: BoxShape.circle,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// Layout density for [CloudVideoWidget] overlays based on available space.
enum _VideoOverlayDensity {
  /// Thumbnail / multi-attachment cell: play only.
  compact,

  /// Small card: play + duration chip.
  medium,

  /// Full preview: meta + filename.
  full,
}

class CloudVideoWidget extends HookConsumerWidget {
  final IDisplayableCloudFile item;
  final SnPost? sourcePost;
  final String? workspaceId;
  final bool handleTap;
  const CloudVideoWidget({
    super.key,
    required this.item,
    this.sourcePost,
    this.workspaceId,
    this.handleTap = true,
  });

  /// Below this min side: hide all text overlays (play icon only).
  static const double _compactMaxSide = 120;

  /// Below this height: hide filename & secondary meta; keep duration.
  static const double _mediumMaxHeight = 180;

  /// Below this width: drop resolution even in full density.
  static const double _narrowMaxWidth = 220;

  Duration? _parseDuration(Map<String, dynamic> formatMeta) {
    final rawDuration = formatMeta['duration'];
    final seconds = rawDuration is num
        ? rawDuration.toDouble()
        : double.tryParse(rawDuration?.toString() ?? '');
    if (seconds == null || seconds <= 0) return null;
    return Duration(milliseconds: (seconds * 1000).round());
  }

  String? _formatResolutionTag(Map<String, dynamic> rootMeta) {
    final width = rootMeta['width'];
    final height = rootMeta['height'];
    final w = width is num ? width.toInt() : int.tryParse(width?.toString() ?? '');
    final h = height is num ? height.toInt() : int.tryParse(height?.toString() ?? '');
    if (w == null || h == null || w <= 0 || h <= 0) return null;
    final shortSide = math.min(w, h);
    if (shortSide >= 2160) return '4K';
    if (shortSide >= 1440) return '1440p';
    if (shortSide >= 1080) return '1080p';
    if (shortSide >= 720) return '720p';
    return '${shortSide}p';
  }

  _VideoOverlayDensity _densityFor(BoxConstraints constraints) {
    final maxW = constraints.maxWidth;
    final maxH = constraints.maxHeight;
    final minSide = math.min(
      maxW.isFinite ? maxW : double.infinity,
      maxH.isFinite ? maxH : double.infinity,
    );

    if (!minSide.isFinite || minSide <= _compactMaxSide) {
      return _VideoOverlayDensity.compact;
    }
    if (!maxH.isFinite || maxH <= _mediumMaxHeight) {
      return _VideoOverlayDensity.medium;
    }
    return _VideoOverlayDensity.full;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final uri = cloudFileUrl(
      serverUrl: serverUrl,
      id: item.id,
      storageUrl: item.storageUrl,
      workspaceId: workspaceId,
    );
    final rootMeta = Map<String, dynamic>.from(item.fileMeta as Map? ?? {});
    final mediaMeta = rootMeta['media'] is Map
        ? Map<String, dynamic>.from(rootMeta['media'] as Map)
        : <String, dynamic>{};
    final formatMeta = mediaMeta['format'] is Map
        ? Map<String, dynamic>.from(mediaMeta['format'] as Map)
        : <String, dynamic>{};
    final duration = _parseDuration(formatMeta);
    final resolutionTag = _formatResolutionTag(rootMeta);

    final body = LayoutBuilder(
      builder: (context, constraints) {
        final density = _densityFor(constraints);
        final isNarrow =
            !constraints.maxWidth.isFinite ||
            constraints.maxWidth <= _narrowMaxWidth;
        final playButtonSize = switch (density) {
          _VideoOverlayDensity.compact => 36.0,
          _VideoOverlayDensity.medium => 44.0,
          _VideoOverlayDensity.full => 54.0,
        };
        final playIconSize = switch (density) {
          _VideoOverlayDensity.compact => 20.0,
          _VideoOverlayDensity.medium => 26.0,
          _VideoOverlayDensity.full => 32.0,
        };
        final showGradient = density != _VideoOverlayDensity.compact;
        final showDuration =
            duration != null && density != _VideoOverlayDensity.compact;
        final showResolution =
            resolutionTag != null &&
            density == _VideoOverlayDensity.full &&
            !isNarrow;
        final showFilename =
            density == _VideoOverlayDensity.full && item.name.isNotEmpty;
        final pad = density == _VideoOverlayDensity.full ? 12.0 : 8.0;

        return Stack(
          fit: StackFit.expand,
          children: [
            UniversalImage(
              uri: '$uri?thumbnail=true',
              fit: BoxFit.cover,
              loadingIndicatorBuilder: _buildCloudImageLoadingIndicator,
            ),
            if (showGradient)
              Positioned(
                bottom: 0,
                left: 0,
                right: 0,
                height: density == _VideoOverlayDensity.full ? 84 : 48,
                child: const MediaScrimGradient(fromTop: false, opacity: 0.72),
              ),
            // Centered tonal play badge
            Center(
              child: Container(
                width: playButtonSize,
                height: playButtonSize,
                decoration: const BoxDecoration(
                  color: MediaChromeTokens.surfaceFill,
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  Symbols.play_arrow,
                  fill: 1,
                  size: playIconSize,
                  color: Colors.white,
                ),
              ),
            ),
            // Bottom overlay bar: filename left, badges right
            if (showDuration || showResolution || showFilename)
              Positioned(
                bottom: pad,
                left: pad,
                right: pad,
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    if (showFilename)
                      Expanded(
                        child: Text(
                          item.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            color: Colors.white,
                            fontWeight: FontWeight.w600,
                            fontSize: 13,
                            shadows: [
                              Shadow(
                                color: Colors.black54,
                                blurRadius: 6,
                                offset: Offset(0, 1),
                              ),
                            ],
                          ),
                        ),
                      )
                    else
                      const Spacer(),
                    if (showResolution) ...[
                      const Gap(6),
                      _VideoBadgePill(label: resolutionTag),
                    ],
                    if (showDuration) ...[
                      const Gap(6),
                      _VideoBadgePill(label: duration.formatCompactDuration()),
                    ],
                  ],
                ),
              ),
          ],
        );
      },
    );

    if (!handleTap) return body;

    return GestureDetector(
      onTap: () {
        context.router.push(
          FileDetailRoute(id: item.id, sourcePost: sourcePost),
        );
      },
      child: body,
    );
  }
}

class _VideoBadgePill extends StatelessWidget {
  final String label;

  const _VideoBadgePill({required this.label});

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: MediaChromeTokens.surfaceFill,
        borderRadius: SolRadius.pillRadius,
      ),
      child: Text(
        label,
        style: const TextStyle(
          color: Colors.white,
          fontSize: 11,
          fontWeight: FontWeight.w700,
          fontFeatures: [FontFeature.tabularFigures()],
        ),
      ),
    );
  }
}

class CloudImageWidget extends ConsumerWidget {
  final String? fileId;
  final IDisplayableCloudFile? file;
  final BoxFit fit;
  final double aspectRatio;
  final String? blurHash;
  final bool noBlurhash;
  final String? workspaceId;

  /// Always render as an image via [UniversalImage], even when a [file] is
  /// provided. Prevents non-image files (video, audio, text, ...) from being
  /// rendered as their own widget instead of a picture.
  final bool imageOnly;

  /// Optional callback invoked once [UniversalImage] decodes the image's
  /// natural aspect ratio (`width / height`).
  final ValueChanged<double>? onAspectRatioResolved;

  const CloudImageWidget({
    super.key,
    this.fileId,
    this.file,
    this.aspectRatio = 1,
    this.fit = BoxFit.cover,
    this.blurHash,
    this.noBlurhash = false,
    this.workspaceId,
    this.imageOnly = false,
    this.onAspectRatioResolved,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final uri = cloudFileUrl(
      serverUrl: serverUrl,
      id: file?.id ?? fileId ?? '',
      storageUrl: file?.storageUrl,
      workspaceId: workspaceId,
    );

    return AspectRatio(
      aspectRatio: aspectRatio,
      child: file != null && !imageOnly
          ? CloudFileWidget(
              item: file!,
              fit: fit,
              noBlurhash: noBlurhash,
              workspaceId: workspaceId,
            )
          : UniversalImage(
              uri: uri,
              blurHash: noBlurhash ? null : (file?.blurhash ?? blurHash),
              fit: fit,
              loadingIndicatorBuilder: _buildCloudImageLoadingIndicator,
              onAspectRatioResolved: onAspectRatioResolved,
            ),
    );
  }

  static ImageProvider provider({
    required IDisplayableCloudFile file,
    required String serverUrl,
    bool original = false,
    String? workspaceId,
  }) {
    return cloudFileImageProvider(
      serverUrl: serverUrl,
      id: file.id,
      storageUrl: file.storageUrl,
      original: original,
      workspaceId: workspaceId,
    );
  }
}

/// Matches a single-letter CJK (Han/Hiragana/Katakana/Hangul) or emoji/
/// pictograph grapheme. Used to decide how many characters a fallback avatar
/// should show.
// The analyzer's `valid_regexps` cannot parse `\p{}` property escapes, but
// the VM regex engine supports them (verified at runtime). Suppress the
// false positive.
final RegExp _cjkOrEmoji = RegExp(
  // ignore: valid_regexps
  r'[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Emoji}\p{Extended_Pictographic}]',
  unicode: true,
);

/// Builds the text shown inside a fallback avatar.
///
/// - One CJK grapheme for CJK names (e.g. "太阳" -> "太").
/// - One whole emoji grapheme (never clipped mid-cluster, e.g. the family
///   emoji stays intact).
/// - First letter of up to two words for multi-word Latin names
///   (e.g. "Alice Zhang" -> "AZ").
/// - Up to two letters for a single Latin word (e.g. "Alice" -> "AL").
String? avatarFallbackText(String? name) {
  final normalizedName = name?.trim();
  if (normalizedName == null || normalizedName.isEmpty) return null;

  final graphemes = normalizedName.characters;
  if (graphemes.isEmpty) return null;

  // One whole CJK/emoji grapheme.
  if (_cjkOrEmoji.hasMatch(graphemes.first)) {
    return graphemes.take(1).toString().toUpperCase();
  }

  // Latin: first letter of each of up to two words -> "John Doe" -> "JD".
  final words = normalizedName
      .split(RegExp(r'\s+'))
      .where((word) => word.isNotEmpty)
      .toList();
  if (words.length >= 2) {
    return words
        .take(2)
        .map((word) => word.characters.first.toUpperCase())
        .join();
  }

  // Single Latin word: up to two letters -> "Alice" -> "AL".
  return graphemes.take(2).toString().toUpperCase();
}

class ProfilePictureWidget extends ConsumerWidget {
  final String? fileId;
  final IDisplayableCloudFile? file;
  final double radius;
  final double? borderRadius;
  final IconData? fallbackIcon;
  final String? fallbackName;
  final Color? fallbackColor;
  final ProfileDecoration? decoration;
  const ProfilePictureWidget({
    super.key,
    this.fileId,
    this.file,
    this.radius = 20,
    this.borderRadius,
    this.fallbackIcon,
    this.fallbackName,
    this.fallbackColor,
    this.decoration,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final uri = cloudFileReferenceUrl(
      serverUrl: serverUrl,
      id: file?.id ?? fileId,
      storageUrl: file?.storageUrl,
    );

    final blurHash = file?.blurhash;

    final fallbackText = avatarFallbackText(fallbackName);
    final fallback = fallbackText != null
        ? Text(
            fallbackText,
            style: TextStyle(
              color:
                  fallbackColor ??
                  Theme.of(context).colorScheme.onPrimaryContainer,
              fontSize: radius * 0.72,
              fontWeight: FontWeight.bold,
              height: 1,
            ),
          ).center()
        : Icon(
            fallbackIcon ?? Symbols.account_circle,
            size: radius,
            color:
                fallbackColor ??
                Theme.of(context).colorScheme.onPrimaryContainer,
          ).center();

    final image = uri == null
        ? fallback
        : DataSavingGate(
            bypass: true,
            placeholder: fallback,
            content: () => UniversalImage(
              uri: uri,
              blurHash: blurHash,
              fit: BoxFit.cover,
              width: radius * 2,
              height: radius * 2,
              loadingIndicatorBuilder: _buildCloudAvatarLoadingIndicator,
            ),
          );

    Widget content = Container(
      width: radius * 2,
      height: radius * 2,
      color: Theme.of(context).colorScheme.primaryContainer,
      child: decoration != null
          ? Stack(
              fit: StackFit.expand,
              children: [
                image,
                CustomPaint(
                  painter: _ProfileDecorationPainter(
                    text: decoration!.text,
                    color: decoration!.color,
                    textColor: decoration!.textColor ?? Colors.white,
                  ),
                ),
              ],
            )
          : image,
    );

    return ClipRRect(
      borderRadius: borderRadius == null
          ? BorderRadius.all(Radius.circular(radius))
          : BorderRadius.all(Radius.circular(borderRadius!)),
      child: content,
    );
  }
}

class SplitAvatarWidget extends ConsumerWidget {
  final List<IDisplayableCloudFile?> files;
  final double radius;
  final IconData fallbackIcon;
  final Color? fallbackColor;

  const SplitAvatarWidget({
    super.key,
    required this.files,
    this.radius = 20,
    this.fallbackIcon = Symbols.account_circle,
    this.fallbackColor,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (files.isEmpty) {
      return ProfilePictureWidget(
        file: null,
        radius: radius,
        fallbackIcon: fallbackIcon,
        fallbackColor: fallbackColor,
      );
    }
    if (files.length == 1) {
      return ProfilePictureWidget(
        file: files[0],
        radius: radius,
        fallbackIcon: fallbackIcon,
        fallbackColor: fallbackColor,
      );
    }

    return ClipRRect(
      borderRadius: BorderRadius.all(Radius.circular(radius)),
      child: Container(
        width: radius * 2,
        height: radius * 2,
        color: Theme.of(context).colorScheme.primaryContainer,
        child: Stack(
          children: [
            if (files.length == 2)
              Row(
                children: [
                  Expanded(
                    child: _buildQuadrant(context, files[0], ref, radius),
                  ),
                  Expanded(
                    child: _buildQuadrant(context, files[1], ref, radius),
                  ),
                ],
              )
            else if (files.length == 3)
              Row(
                children: [
                  Column(
                    children: [
                      Expanded(
                        child: _buildQuadrant(context, files[0], ref, radius),
                      ),
                      Expanded(
                        child: _buildQuadrant(context, files[1], ref, radius),
                      ),
                    ],
                  ),
                  Expanded(
                    child: _buildQuadrant(context, files[2], ref, radius),
                  ),
                ],
              )
            else
              Column(
                children: [
                  Expanded(
                    child: Row(
                      children: [
                        Expanded(
                          child: _buildQuadrant(context, files[0], ref, radius),
                        ),
                        Expanded(
                          child: _buildQuadrant(context, files[1], ref, radius),
                        ),
                      ],
                    ),
                  ),
                  Expanded(
                    child: Row(
                      children: [
                        Expanded(
                          child: _buildQuadrant(context, files[2], ref, radius),
                        ),
                        Expanded(
                          child: files.length > 4
                              ? Container(
                                  color: Theme.of(
                                    context,
                                  ).colorScheme.primaryContainer,
                                  child: Center(
                                    child: Text(
                                      '+${files.length - 3}',
                                      style: TextStyle(
                                        fontSize: radius * 0.4,
                                        color: Theme.of(
                                          context,
                                        ).colorScheme.onPrimaryContainer,
                                      ),
                                    ),
                                  ),
                                )
                              : _buildQuadrant(context, files[3], ref, radius),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
          ],
        ),
      ),
    );
  }

  Widget _buildQuadrant(
    BuildContext context,
    IDisplayableCloudFile? file,
    WidgetRef ref,
    double radius,
  ) {
    if (file == null) {
      return Container(
        width: radius,
        color: Theme.of(context).colorScheme.primaryContainer,
        child: Icon(
          fallbackIcon,
          size: radius * 0.6,
          color:
              fallbackColor ?? Theme.of(context).colorScheme.onPrimaryContainer,
        ).center(),
      );
    }

    final serverUrl = ref.watch(serverUrlProvider);
    final uri = '$serverUrl/drive/files/${file.id}';

    return SizedBox(
      width: radius,
      child: UniversalImage(
        uri: uri,
        fit: BoxFit.cover,
        width: radius,
        height: radius,
        loadingIndicatorBuilder: _buildCloudAvatarLoadingIndicator,
      ),
    );
  }
}

class CloudFileTile extends ConsumerWidget {
  final SnCloudFile file;
  final VoidCallback onTap;
  final bool isWaterfall;

  const CloudFileTile({
    super.key,
    required this.file,
    required this.onTap,
    this.isWaterfall = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (isWaterfall) {
      return _buildWaterfall(context, ref);
    }
    return _buildList(context);
  }

  Widget _buildList(BuildContext context) {
    final theme = Theme.of(context);
    if (file.isFolder) {
      return InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: ListTile(
          dense: true,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(12),
          ),
          contentPadding: const EdgeInsets.symmetric(
            horizontal: 16,
            vertical: 2,
          ),
          leading: SizedBox(
            width: 40,
            height: 40,
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: theme.colorScheme.primaryContainer.withOpacity(0.5),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Icon(
                Symbols.folder,
                fill: 1,
                color: theme.colorScheme.primary,
              ),
            ),
          ),
          title: Text(
            file.name.isEmpty ? 'untitled'.tr() : file.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              fontWeight: FontWeight.w600,
              color: theme.colorScheme.onSurface,
            ),
          ),
          subtitle: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 6,
            children: [
              const Icon(Symbols.folder, size: 12),
              Text(
                file.childrenCount > 0
                    ? file.childrenCount.toString()
                    : 'folder'.tr(),
                style: theme.textTheme.bodySmall?.copyWith(height: 1),
              ),
            ],
          ).opacity(0.85).padding(top: 2, bottom: 4),
        ),
      );
    }

    return InkWell(
      borderRadius: BorderRadius.circular(12),
      onTap: onTap,
      child: ListTile(
        dense: true,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 2),
        leading: SizedBox(
          width: 40,
          height: 40,
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: theme.colorScheme.surfaceContainerHighest,
              borderRadius: BorderRadius.circular(10),
            ),
            child: getFileIcon(file, size: 22).clipRRect(all: SolRadius.sm),
          ),
        ),
        title: Text(
          file.name.isEmpty ? 'untitled'.tr() : file.name,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            fontWeight: FontWeight.w600,
            color: theme.colorScheme.onSurface,
          ),
        ),
        subtitle: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 6,
          children: [
            const Icon(Symbols.insert_drive_file, size: 12),
            Text(
              formatFileSize(file.size),
              style: theme.textTheme.bodySmall?.copyWith(height: 1),
            ),
          ],
        ).opacity(0.85).padding(top: 2, bottom: 4),
      ),
    );
  }

  Widget _buildWaterfall(BuildContext context, WidgetRef ref) {
    if (file.isFolder) {
      return InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: Container(
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(8),
            border: Border.all(
              color: Theme.of(context).colorScheme.outline.withOpacity(0.3),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              Icon(
                Symbols.folder,
                fill: 1,
                size: 24,
                color: Theme.of(context).colorScheme.primaryFixedDim,
              ),
              const Gap(16),
              Text(
                file.name.isEmpty ? 'untitled'.tr() : file.name,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: Theme.of(
                  context,
                ).textTheme.bodySmall?.copyWith(fontWeight: FontWeight.w500),
              ),
            ],
          ),
        ),
      );
    }

    final ratio = file.ratio ?? 1.0;
    final itemType = file.mimeType.split('/').first;

    Widget previewWidget;
    switch (itemType) {
      case 'image':
        previewWidget = CloudImageWidget(
          file: file,
          aspectRatio: ratio,
          fit: BoxFit.cover,
        );
        break;
      case 'video':
        previewWidget = CloudVideoWidget(item: file);
        break;
      default:
        previewWidget = Container(
          color: Theme.of(context).colorScheme.surfaceContainer,
          alignment: Alignment.center,
          child: getFileIcon(file, size: 48, tinyPreview: false),
        );
        break;
    }

    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: onTap,
      child: Container(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: Theme.of(context).colorScheme.outline.withOpacity(0.3),
          ),
        ),
        child: Column(
          children: [
            ClipRRect(
              borderRadius: const BorderRadius.only(
                topLeft: Radius.circular(8),
                topRight: Radius.circular(8),
              ),
              child: AspectRatio(
                aspectRatio: ratio,
                child: Container(
                  color: Theme.of(context).colorScheme.surfaceContainer,
                  child: previewWidget,
                ),
              ),
            ),
            Row(
              children: [
                Container(
                  width: 28,
                  height: 28,
                  decoration: BoxDecoration(
                    color: Theme.of(
                      context,
                    ).colorScheme.surfaceContainerHighest,
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: getFileIcon(file, size: 18, tinyPreview: false),
                ),
                const Gap(10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      file.name.isEmpty
                          ? Text('untitled').tr().italic()
                          : Text(
                              file.name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                      Text(
                        formatFileSize(file.size),
                        maxLines: 1,
                        style: Theme.of(
                          context,
                        ).textTheme.bodySmall!.copyWith(fontSize: 11),
                      ),
                    ],
                  ),
                ),
              ],
            ).padding(horizontal: 10, vertical: 6),
          ],
        ),
      ),
    );
  }
}

class FolderContentsSheet extends HookConsumerWidget {
  final String folderId;
  final String folderName;

  const FolderContentsSheet({
    super.key,
    required this.folderId,
    required this.folderName,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final folderPath = useState<List<({String name, String id})>>([
      (name: folderName, id: folderId),
    ]);
    final currentFolderId = folderPath.value.last.id;
    final children = ref.watch(folderChildrenProvider(currentFolderId));
    final viewMode = useState<FileListViewMode>(FileListViewMode.list);

    return SheetScaffold(
      titleText: folderPath.value.last.name,
      actions: [
        SegmentedButton<FileListViewMode>(
          segments: [
            ButtonSegment<FileListViewMode>(
              value: FileListViewMode.list,
              icon: const Icon(Symbols.list),
              tooltip: 'listView'.tr(),
            ),
            ButtonSegment<FileListViewMode>(
              value: FileListViewMode.waterfall,
              icon: const Icon(Symbols.view_module),
              tooltip: 'waterfallView'.tr(),
            ),
          ],
          selected: {viewMode.value},
          onSelectionChanged: (Set<FileListViewMode> newSelection) {
            viewMode.value = newSelection.first;
          },
          style: ButtonStyle(
            visualDensity: VisualDensity.compact,
            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
          ),
        ),
      ],
      child: Column(
        children: [
          if (folderPath.value.length > 1)
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 8, 12, 0),
              child: SizedBox(
                height: 36,
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  itemCount: folderPath.value.length,
                  separatorBuilder: (_, _) =>
                      const Icon(Symbols.chevron_right, size: 18),
                  itemBuilder: (context, index) {
                    final entry = folderPath.value[index];
                    final isLast = index == folderPath.value.length - 1;
                    return TextButton(
                      onPressed: isLast
                          ? null
                          : () {
                              folderPath.value = folderPath.value.sublist(
                                0,
                                index + 1,
                              );
                            },
                      style: TextButton.styleFrom(
                        visualDensity: VisualDensity.compact,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 10,
                          vertical: 6,
                        ),
                        minimumSize: Size.zero,
                        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                      ),
                      child: Text(entry.name),
                    );
                  },
                ),
              ),
            ),
          Expanded(
            child: children.when(
              data: (items) => items.isEmpty
                  ? Center(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Symbols.folder_open,
                            size: 48,
                            color: Theme.of(
                              context,
                            ).colorScheme.onSurfaceVariant,
                          ),
                          const Gap(12),
                          Text(
                            'folder'.tr(),
                            style: Theme.of(context).textTheme.bodyLarge,
                          ),
                        ],
                      ),
                    )
                  : viewMode.value == FileListViewMode.list
                  ? ListView.builder(
                      itemCount: items.length,
                      padding: EdgeInsets.zero,
                      itemBuilder: (context, index) {
                        final file = items[index];
                        return CloudFileTile(
                          file: file,
                          onTap: file.isFolder
                              ? () {
                                  folderPath.value = [
                                    ...folderPath.value,
                                    (name: file.name, id: file.id),
                                  ];
                                }
                              : () => context.router.push(
                                  FileDetailRoute(id: file.id),
                                ),
                        );
                      },
                    )
                  : Padding(
                      padding: const EdgeInsets.all(12),
                      child: MasonryGridView.count(
                        crossAxisCount: 2,
                        mainAxisSpacing: 8,
                        crossAxisSpacing: 8,
                        itemCount: items.length,
                        itemBuilder: (context, index) {
                          final file = items[index];
                          return CloudFileTile(
                            file: file,
                            isWaterfall: true,
                            onTap: file.isFolder
                                ? () {
                                    folderPath.value = [
                                      ...folderPath.value,
                                      (name: file.name, id: file.id),
                                    ];
                                  }
                                : () => context.router.push(
                                    FileDetailRoute(id: file.id),
                                  ),
                          );
                        },
                      ),
                    ),
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (err, _) => Center(
                child: Padding(
                  padding: const EdgeInsets.all(24),
                  child: Text('Error: $err'),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ProfileDecorationPainter extends CustomPainter {
  final String text;
  final Color color;
  final Color textColor;

  _ProfileDecorationPainter({
    required this.text,
    required this.color,
    required this.textColor,
  });

  @override
  void paint(Canvas canvas, Size size) {
    if (text.isEmpty) return;

    final radius = size.width / 2;
    final center = Offset(size.width / 2, size.height / 2);

    final strokeWidth = radius * 0.4; // Increased thickness
    final centerAngle = 3 * math.pi / 4;
    final sweepAngle = math.pi / 1;
    final startAngle = centerAngle - (sweepAngle / 2);

    final arcRadius = radius - (strokeWidth / 2);
    final rect = Rect.fromCircle(center: center, radius: arcRadius);

    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = strokeWidth
      ..shader = SweepGradient(
        startAngle: startAngle,
        endAngle: startAngle + sweepAngle,
        colors: [color.withOpacity(0), color, color, color.withOpacity(0)],
        stops: const [0.0, 0.25, 0.75, 1.0],
      ).createShader(rect);

    canvas.drawArc(rect, startAngle, sweepAngle, false, paint);

    _drawTextOnArc(canvas, center, arcRadius, text, centerAngle);
  }

  void _drawTextOnArc(
    Canvas canvas,
    Offset center,
    double radius,
    String text,
    double centerAngle,
  ) {
    final textStyle = TextStyle(
      color: textColor,
      fontSize: radius * 0.28,
      fontWeight: FontWeight.bold,
    );

    double totalAngle = 0;
    List<double> charAngles = [];

    // Calculate total angle occupied by text
    for (int i = 0; i < text.length; i++) {
      final char = text[i];
      final span = TextSpan(text: char, style: textStyle);
      final tp = TextPainter(text: span, textDirection: ui.TextDirection.ltr);
      tp.layout();
      final charWidth = tp.width;
      final angle = charWidth / radius;
      charAngles.add(angle);
      totalAngle += angle;
    }

    // Start from "Left" of the center (High angle)
    // We want to traverse from centerAngle + total/2 to centerAngle - total/2
    double currentAngle = centerAngle + (totalAngle / 2);

    for (int i = 0; i < text.length; i++) {
      final char = text[i];
      final span = TextSpan(text: char, style: textStyle);
      final tp = TextPainter(text: span, textDirection: ui.TextDirection.ltr);
      tp.layout();

      final charAngle = charAngles[i];
      final midCharAngle = currentAngle - charAngle / 2;

      final x = center.dx + radius * math.cos(midCharAngle);
      final y = center.dy + radius * math.sin(midCharAngle);

      canvas.save();
      canvas.translate(x, y);
      canvas.rotate(midCharAngle - math.pi / 2);

      tp.paint(canvas, Offset(-tp.width / 2, -tp.height / 2));

      canvas.restore();

      currentAngle -= charAngle;
    }
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) {
    return true;
  }
}
