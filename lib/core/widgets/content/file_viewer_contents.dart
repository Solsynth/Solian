import 'dart:collection';
import 'dart:convert';
import 'dart:math' as math;

import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_inappwebview/flutter_inappwebview.dart';
import 'package:gap/gap.dart';
import 'package:google_fonts/google_fonts.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/widgets/content/exif_info_overlay.dart';
import 'package:island/core/widgets/content/file_info_sheet.dart';
import 'package:island/core/widgets/content/image_control_overlay.dart';
import 'package:island/core/widgets/content/image_quality_loading.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/content/audio.dart';
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:island/shared/widgets/content/video.dart';
import 'package:island/shared/widgets/content/webview_loading_overlay.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:photo_view/photo_view.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Resolves a clean uppercase file extension label (e.g. `PDF`, `JSON`, `ZIP`).
String fileExtensionLabel(String name, String mimeType) {
  final dot = name.lastIndexOf('.');
  if (dot != -1 && dot < name.length - 1) {
    final ext = name.substring(dot + 1).trim();
    if (ext.isNotEmpty && ext.length <= 8) {
      return ext.toUpperCase();
    }
  }
  final subtype = mimeType.split('/').lastOrNull?.split('+').firstOrNull;
  if (subtype != null && subtype.isNotEmpty && subtype != 'octet-stream') {
    return subtype.toUpperCase();
  }
  return 'FILE';
}

/// Visual metadata (icon + category label) for non-image/video file cards.
({IconData icon, String category}) describeFileCategory(
  String name,
  String mimeType,
) {
  final ext = name.contains('.') ? name.split('.').last.toLowerCase() : '';
  final major = mimeType.split('/').firstOrNull ?? '';

  if (mimeType == 'application/pdf' || ext == 'pdf') {
    return (icon: Symbols.picture_as_pdf, category: 'PDF Document');
  }
  if (mimeType.contains('zip') ||
      mimeType.contains('rar') ||
      mimeType.contains('tar') ||
      mimeType.contains('gzip') ||
      const {'zip', 'rar', '7z', 'tar', 'gz', 'bz2', 'xz'}.contains(ext)) {
    return (icon: Symbols.folder_zip, category: 'Archive');
  }
  if (mimeType.contains('spreadsheet') ||
      mimeType.contains('excel') ||
      const {'xls', 'xlsx', 'csv', 'ods'}.contains(ext)) {
    return (icon: Symbols.table_chart, category: 'Spreadsheet');
  }
  if (mimeType.contains('presentation') ||
      mimeType.contains('powerpoint') ||
      const {'ppt', 'pptx', 'key', 'odp'}.contains(ext)) {
    return (icon: Symbols.slideshow, category: 'Presentation');
  }
  if (mimeType.contains('word') ||
      mimeType.contains('document') ||
      const {'doc', 'docx', 'rtf', 'odt'}.contains(ext)) {
    return (icon: Symbols.description, category: 'Document');
  }
  if (const {
    'dart',
    'js',
    'ts',
    'tsx',
    'jsx',
    'py',
    'go',
    'rs',
    'java',
    'kt',
    'swift',
    'c',
    'cpp',
    'h',
    'cs',
    'sh',
    'rb',
    'php',
    'html',
    'css',
    'sql',
  }.contains(ext)) {
    return (icon: Symbols.code, category: 'Source Code');
  }
  if (const {'json', 'yaml', 'yml', 'toml', 'xml', 'ini', 'env'}.contains(ext) ||
      mimeType.contains('json') ||
      mimeType.contains('xml')) {
    return (icon: Symbols.data_object, category: 'Structured Data');
  }
  if (major == 'text' || const {'txt', 'md', 'markdown', 'log'}.contains(ext)) {
    return (icon: Symbols.article, category: 'Text');
  }
  if (major == 'audio') {
    return (icon: Symbols.music_note, category: 'Audio');
  }
  if (major == 'video') {
    return (icon: Symbols.movie, category: 'Video');
  }
  return (icon: Symbols.insert_drive_file, category: 'File');
}

class TextFileContent extends HookConsumerWidget {
  final String uri;
  final String? filename;
  final int? fileSize;
  final bool isInline;

  const TextFileContent({
    required this.uri,
    this.filename,
    this.fileSize,
    this.isInline = false,
    super.key,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final wrapLines = useState(true);
    final showLineNumbers = useState(!isInline);

    final textFuture = useMemoized(
      () => ref
          .read(apiClientProvider)
          .get(uri)
          .then((response) => response.data?.toString() ?? ''),
      [uri],
    );

    return FutureBuilder<String>(
      future: textFuture,
      builder: (context, snapshot) {
        if (snapshot.connectionState == ConnectionState.waiting) {
          return const Center(child: CircularProgressIndicator());
        }
        if (snapshot.hasError) {
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    Symbols.error_outline,
                    size: 32,
                    color: scheme.onSurfaceVariant,
                  ),
                  const Gap(10),
                  Text(
                    'Unable to load text preview',
                    style: theme.textTheme.titleSmall,
                  ),
                  const Gap(4),
                  Text(
                    '${snapshot.error}',
                    textAlign: TextAlign.center,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          );
        }

        final content = snapshot.data ?? '';
        if (content.isEmpty) {
          return Center(
            child: Text(
              'Empty file',
              style: theme.textTheme.bodyMedium?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          );
        }

        final lines = content.split('\n');
        final ext = filename != null ? fileExtensionLabel(filename!, 'text/plain') : 'TXT';

        if (isInline) {
          final previewText = lines.length > 18
              ? '${lines.take(18).join('\n')}\n…'
              : content;
          return SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
            child: SelectableText(
              previewText,
              style: GoogleFonts.robotoMono(
                fontSize: 12.5,
                height: 1.55,
                color: scheme.onSurface,
              ),
            ),
          );
        }

        final codeBody = wrapLines.value
            ? _TextLinesView(
                lines: lines,
                showLineNumbers: showLineNumbers.value,
                wrap: true,
              )
            : SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: _TextLinesView(
                  lines: lines,
                  showLineNumbers: showLineNumbers.value,
                  wrap: false,
                ),
              );

        return Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 920),
            child: Container(
              margin: const EdgeInsets.fromLTRB(16, 8, 16, 16),
              decoration: BoxDecoration(
                color: scheme.surfaceContainerLow,
                borderRadius: SolRadius.cardRadius,
                border: Border.all(
                  color: scheme.outlineVariant.withValues(alpha: 0.35),
                ),
              ),
              clipBehavior: Clip.antiAlias,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  // Utility toolbar
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 8,
                    ),
                    decoration: BoxDecoration(
                      color: scheme.surfaceContainer,
                      border: Border(
                        bottom: BorderSide(
                          color: scheme.outlineVariant.withValues(alpha: 0.3),
                        ),
                      ),
                    ),
                    child: Row(
                      children: [
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 3,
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
                        const Gap(10),
                        Text(
                          '${lines.length} ${lines.length == 1 ? 'line' : 'lines'}',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                        if (fileSize != null && fileSize! > 0) ...[
                          Text(
                            ' · ${formatFileSize(fileSize!)}',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ],
                        const Spacer(),
                        IconButton(
                          tooltip: showLineNumbers.value
                              ? 'Hide line numbers'
                              : 'Show line numbers',
                          visualDensity: VisualDensity.compact,
                          onPressed: () =>
                              showLineNumbers.value = !showLineNumbers.value,
                          icon: Icon(
                            Symbols.format_list_numbered,
                            size: 18,
                            color: showLineNumbers.value
                                ? scheme.primary
                                : scheme.onSurfaceVariant,
                          ),
                        ),
                        IconButton(
                          tooltip: wrapLines.value
                              ? 'Disable word wrap'
                              : 'Enable word wrap',
                          visualDensity: VisualDensity.compact,
                          onPressed: () => wrapLines.value = !wrapLines.value,
                          icon: Icon(
                            Symbols.wrap_text,
                            size: 18,
                            color: wrapLines.value
                                ? scheme.primary
                                : scheme.onSurfaceVariant,
                          ),
                        ),
                        IconButton(
                          tooltip: 'Copy all',
                          visualDensity: VisualDensity.compact,
                          onPressed: () {
                            Clipboard.setData(ClipboardData(text: content));
                            showSnackBar('Copied to clipboard');
                          },
                          icon: Icon(
                            Symbols.content_copy,
                            size: 18,
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                  Expanded(
                    child: SingleChildScrollView(
                      padding: const EdgeInsets.all(16),
                      child: codeBody,
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }
}

class _TextLinesView extends StatelessWidget {
  final List<String> lines;
  final bool showLineNumbers;
  final bool wrap;

  const _TextLinesView({
    required this.lines,
    required this.showLineNumbers,
    required this.wrap,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final textStyle = GoogleFonts.robotoMono(
      fontSize: 13,
      height: 1.55,
      color: scheme.onSurface,
    );

    if (!showLineNumbers) {
      return SelectableText(
        lines.join('\n'),
        style: textStyle,
      );
    }

    final digits = lines.length.toString().length;
    final gutterWidth = math.max(28.0, digits * 9.0 + 12.0);
    final lineNumberStyle = textStyle.copyWith(
      color: scheme.onSurfaceVariant.withValues(alpha: 0.55),
      fontFeatures: const [FontFeature.tabularFigures()],
    );

    return SelectionArea(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (var i = 0; i < lines.length; i++)
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: wrap ? MainAxisSize.max : MainAxisSize.min,
              children: [
                SelectionContainer.disabled(
                  child: SizedBox(
                    width: gutterWidth,
                    child: Padding(
                      padding: const EdgeInsets.only(right: 12),
                      child: Text(
                        '${i + 1}',
                        textAlign: TextAlign.right,
                        style: lineNumberStyle,
                      ),
                    ),
                  ),
                ),
                if (wrap)
                  Expanded(
                    child: Text(
                      lines[i].isEmpty ? ' ' : lines[i],
                      style: textStyle,
                    ),
                  )
                else
                  Text(
                    lines[i].isEmpty ? ' ' : lines[i],
                    style: textStyle,
                  ),
              ],
            ),
        ],
      ),
    );
  }
}

class ImageFileContent extends HookConsumerWidget {
  final SnCloudFile item;
  final String uri;
  final double bottomInset;
  final bool showChrome;
  final VoidCallback? onTapImage;
  final PhotoViewController? externalController;

  const ImageFileContent({
    required this.item,
    required this.uri,
    this.bottomInset = 0,
    this.showChrome = true,
    this.onTapImage,
    this.externalController,
    super.key,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final ownController = useMemoized(() => PhotoViewController(), []);
    useEffect(() => ownController.dispose, [ownController]);
    final photoViewController = externalController ?? ownController;
    final rotation = useState(0);

    final hasExifData = ExifInfoOverlay.precheck(item);
    final showOriginal = useState(false);
    final showExif = useState(hasExifData);
    final safeBottom = MediaQuery.of(context).padding.bottom;
    final serverUrl = ref.watch(serverUrlProvider);
    final effectiveOriginal = showOriginal.value && item.hasCompression;
    final imageProvider = CloudImageWidget.provider(
      file: item,
      serverUrl: serverUrl,
      original: effectiveOriginal,
    );
    final qualityLoad = useImageQualityLoad(
      provider: imageProvider,
      showOriginal: effectiveOriginal,
      reloadToken: item.id,
    );

    return LayoutBuilder(
      builder: (context, constraints) => Stack(
        children: [
          Positioned.fill(
            child: Listener(
              onPointerSignal: (pointerSignal) {
                try {
                  final delta =
                      (pointerSignal as dynamic).scrollDelta.dy as double?;
                  if (delta != null && delta != 0) {
                    final currentScale = photoViewController.scale ?? 1.0;
                    final newScale = delta > 0
                        ? currentScale * 0.9
                        : currentScale * 1.1;
                    photoViewController.scale = newScale.clamp(0.1, 10.0);
                  }
                } catch (_) {
                  // Ignore non-scroll events.
                }
              },
              child: PhotoView(
                backgroundDecoration: const BoxDecoration(
                  color: Colors.transparent,
                ),
                controller: photoViewController,
                imageProvider: imageProvider,
                customSize: Size(constraints.maxWidth, constraints.maxHeight),
                basePosition: Alignment.center,
                filterQuality: FilterQuality.high,
                minScale: PhotoViewComputedScale.contained * 0.9,
                maxScale: PhotoViewComputedScale.covered * 3,
                initialScale: PhotoViewComputedScale.contained,
                gaplessPlayback: true,
                onTapUp: onTapImage != null
                    ? (context, details, controller) => onTapImage!()
                    : null,
              ),
            ),
          ),
          Positioned(
            top: 0,
            left: 0,
            right: 0,
            child: ImageQualityProgressBar(
              isLoading: qualityLoad.isLoading,
              progress: qualityLoad.progress,
              loadingOriginal: effectiveOriginal,
              avoidTopSafeArea: false,
            ),
          ),
          if (showExif.value)
            Positioned(
              bottom: 0,
              left: 16,
              right: 16,
              child: IgnorePointer(
                child: AnimatedPadding(
                  duration: const Duration(milliseconds: 180),
                  curve: Curves.easeOutCubic,
                  padding: EdgeInsets.only(
                    bottom:
                        safeBottom + (showChrome ? 68 : 16) + bottomInset,
                  ),
                  child: ExifInfoOverlay(item: item),
                ),
              ),
            ),
          Positioned.fill(
            child: IgnorePointer(
              ignoring: !showChrome,
              child: AnimatedOpacity(
                opacity: showChrome ? 1.0 : 0.0,
                duration: const Duration(milliseconds: 180),
                child: Stack(
                  children: [
                    ImageControlOverlay(
                      photoViewController: photoViewController,
                      rotation: rotation,
                      showOriginal: effectiveOriginal,
                      hasCompression: item.hasCompression,
                      isQualityLoading: qualityLoad.isLoading,
                      onToggleQuality: () {
                        qualityLoad.beginLoad();
                        showOriginal.value = !showOriginal.value;
                      },
                      showExifInfo: showExif.value,
                      onToggleExif: () {
                        showExif.value = !showExif.value;
                      },
                      hasExifData: hasExifData,
                      bottomOffset: bottomInset,
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class VideoFileContent extends HookConsumerWidget {
  final SnCloudFile item;
  final String uri;
  final double bottomInset;

  const VideoFileContent({
    required this.item,
    required this.uri,
    this.bottomInset = 0,
    super.key,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    var ratio = item.ratio;
    if (ratio == 0 || ratio == null) ratio = 16 / 9;

    return LayoutBuilder(
      builder: (context, constraints) {
        final availableHeight = math.max(
          160.0,
          constraints.maxHeight - bottomInset - 16,
        );
        final availableWidth = constraints.maxWidth - 24;
        final widthByHeight = availableHeight * ratio!;
        final heightByWidth = availableWidth / ratio;
        final useWidthBound = heightByWidth <= availableHeight;
        final videoWidth = useWidthBound ? availableWidth : widthByHeight;
        final videoHeight = useWidthBound ? heightByWidth : availableHeight;

        return Padding(
          padding: EdgeInsets.only(bottom: bottomInset > 0 ? 8 : 0),
          child: Center(
            child: SizedBox(
              width: videoWidth.clamp(120.0, availableWidth),
              height: videoHeight.clamp(120.0, availableHeight),
              child: ClipRRect(
                borderRadius: BorderRadius.circular(SolRadius.md),
                child: UniversalVideo(
                  uri: uri,
                  title: item.name,
                  autoplay: true,
                  aspectRatio: ratio,
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

class AudioFileContent extends HookConsumerWidget {
  final SnCloudFile item;
  final String uri;

  const AudioFileContent({required this.item, required this.uri, super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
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
      expanded: true,
    );
  }
}

/// App-themed Markdown renderer hook for [SolarRemoteFilePreview].
Widget solianFilePreviewMarkdownBuilder(
  BuildContext context,
  String source, {
  bool compact = false,
}) {
  final theme = Theme.of(context);
  return MarkdownTextContent(
    content: source,
    isSelectable: false,
    linesMargin: compact ? const EdgeInsets.symmetric(vertical: 4) : null,
    textStyle: theme.textTheme.bodyMedium?.copyWith(
      fontSize: compact ? 13 : null,
      height: compact ? 1.55 : 1.65,
      color: theme.colorScheme.onSurface,
    ),
  );
}

/// App-themed monospace code style for [SolarRemoteFilePreview].
TextStyle solianFilePreviewCodeStyle(BuildContext context) {
  return GoogleFonts.robotoMono(color: Theme.of(context).colorScheme.onSurface);
}

class DocumentFileContent extends ConsumerWidget {
  final SnCloudFile item;
  final String uri;
  final bool compact;
  final bool showFrame;
  final bool allowWebFallback;

  const DocumentFileContent({
    required this.item,
    required this.uri,
    this.compact = false,
    this.showFrame = false,
    this.allowWebFallback = true,
    super.key,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final dio = ref.watch(apiClientProvider);
    return SolarRemoteFilePreview(
      dio: dio,
      uri: uri,
      filename: item.name,
      mimeType: item.mimeType,
      fileSize: item.size > 0 ? item.size : null,
      compact: compact,
      showFrame: showFrame,
      markdownBuilder: (ctx, source) =>
          solianFilePreviewMarkdownBuilder(ctx, source, compact: compact),
      codeTextStyle: solianFilePreviewCodeStyle(context),
      onCopied: () => showSnackBar('copiedToClipboard'.tr()),
      fallbackBuilder: (_) => allowWebFallback
          ? WebPreviewFileContent(item: item)
          : GenericFileContent(item: item),
    );
  }
}

/// Discovers the server's bare `/preview/:id` URL via
/// `GET /drive/files/:id/preview` and renders it in an authenticated
/// [InAppWebView], injecting `Authorization` only on same-origin API calls so
/// signed storage URLs stay credential-free. Falls back to [fallbackBuilder]
/// (defaulting to [GenericFileContent]) when the file is not web-previewable
/// or loading fails.
class WebPreviewFileContent extends HookConsumerWidget {
  final SnCloudFile item;
  final WidgetBuilder? fallbackBuilder;

  const WebPreviewFileContent({
    required this.item,
    this.fallbackBuilder,
    super.key,
  });

  static String _buildAuthFetchShim(
    String bearerToken, {
    required List<String> allowedOrigins,
    required bool isDark,
  }) {
    final encodedHeader = jsonEncode('Bearer $bearerToken');
    final encodedOrigins = jsonEncode(allowedOrigins);
    final themeValue = isDark ? 'dark' : 'light';
    return '''
(function() {
  try { localStorage.setItem('snfs.theme', '$themeValue'); } catch (_) {}
  var auth = $encodedHeader;
  var allowedOrigins = $encodedOrigins;
  function shouldAuthorize(input) {
    try {
      var raw = typeof input === 'string' ? input : (input && input.url ? input.url : '');
      var u = new URL(raw, window.location.origin);
      if (u.origin === window.location.origin) return true;
      for (var i = 0; i < allowedOrigins.length; i++) {
        if (u.origin === allowedOrigins[i]) return true;
      }
      return false;
    } catch (_) {
      return false;
    }
  }
  if (window.fetch) {
    var origFetch = window.fetch;
    window.fetch = function(input, init) {
      if (shouldAuthorize(input)) {
        var nextInit = Object.assign({}, init);
        var h = new Headers(
          nextInit.headers ||
            (typeof input !== 'string' && input && input.headers ? input.headers : undefined)
        );
        if (!h.has('Authorization')) h.set('Authorization', auth);
        nextInit.headers = h;
        if (typeof Request !== 'undefined' && input instanceof Request) {
          return origFetch.call(this, new Request(input, { headers: h }));
        }
        return origFetch.call(this, input, nextInit);
      }
      return origFetch.call(this, input, init);
    };
  }
  if (window.XMLHttpRequest) {
    var origOpen = XMLHttpRequest.prototype.open;
    var origSetHeader = XMLHttpRequest.prototype.setRequestHeader;
    var origSend = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.open = function(method, url) {
      this.__solianAuth = shouldAuthorize(url);
      this.__solianHasAuth = false;
      return origOpen.apply(this, arguments);
    };
    XMLHttpRequest.prototype.setRequestHeader = function(name, value) {
      if (typeof name === 'string' && name.toLowerCase() === 'authorization') {
        this.__solianHasAuth = true;
      }
      return origSetHeader.apply(this, arguments);
    };
    XMLHttpRequest.prototype.send = function() {
      if (this.__solianAuth && !this.__solianHasAuth) {
        try { origSetHeader.call(this, 'Authorization', auth); } catch (_) {}
      }
      return origSend.apply(this, arguments);
    };
  }
})();
''';
  }

  /// Resolves the Drive web frontend preview URL when the API gateway host
  /// (`api.solian.app`) was reflected into `url` by the backend.
  static String _normalizePreviewUrl(String rawUrl) {
    final parsed = Uri.tryParse(rawUrl);
    if (parsed == null) return rawUrl;
    if (parsed.host == 'api.solian.app' &&
        parsed.path.startsWith('/preview')) {
      return parsed.replace(host: 'fs.solian.app').toString();
    }
    return rawUrl;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    Widget buildFallback(BuildContext ctx) =>
        fallbackBuilder?.call(ctx) ?? GenericFileContent(item: item);

    if (kIsWeb) return buildFallback(context);

    final dio = ref.watch(apiClientProvider);
    final serverUrl = ref.watch(serverUrlProvider);
    final webFailed = useState(false);
    final isLoading = useState(true);
    final progress = useState(0.0);
    final fileInfo = describeFileCategory(item.name, item.mimeType);

    final discoveryFuture = useMemoized(
      () async {
        try {
          final resp = await dio.get('/drive/files/${item.id}/preview');
          final data = resp.data;
          if (data is Map) {
            final previewable = data['previewable'] == true;
            final rawUrl = data['url']?.toString().trim() ?? '';
            if (previewable && rawUrl.isNotEmpty) {
              final url = _normalizePreviewUrl(rawUrl);
              // Read token after dio.get so any refresh interceptor has run.
              final freshToken = ref.read(tokenProvider)?.token;
              return (url: url, token: freshToken);
            }
          }
        } catch (_) {
          // Fall back when discovery fails.
        }
        return null;
      },
      [item.id],
    );

    if (webFailed.value) {
      return buildFallback(context);
    }

    return FutureBuilder<({String url, String? token})?>(
      future: discoveryFuture,
      builder: (context, snapshot) {
        if (snapshot.connectionState == ConnectionState.waiting) {
          return WebViewLoadingOverlay(
            visible: true,
            icon: fileInfo.icon,
            title: item.name,
            statusLabel: 'filePreviewPreparing'.tr(),
          );
        }
        final resolved = snapshot.data;
        if (resolved == null || resolved.url.isEmpty) {
          return buildFallback(context);
        }

        final previewUrl = resolved.url;
        final token = resolved.token ?? ref.read(tokenProvider)?.token;
        final hasToken = token != null && token.isNotEmpty;
        final headers = <String, String>{
          if (hasToken) 'Authorization': 'Bearer $token',
        };
        final previewOrigin = Uri.tryParse(previewUrl)?.origin;
        final apiOrigin = Uri.tryParse(serverUrl)?.origin;
        final allowedOrigins = <String>[
          if (previewOrigin != null && previewOrigin.isNotEmpty) previewOrigin,
          if (apiOrigin != null && apiOrigin.isNotEmpty) apiOrigin,
        ];
        final isDark = Theme.of(context).brightness == Brightness.dark;
        final userScripts = hasToken
            ? UnmodifiableListView<UserScript>([
                UserScript(
                  source: _buildAuthFetchShim(
                    token,
                    allowedOrigins: allowedOrigins,
                    isDark: isDark,
                  ),
                  injectionTime: UserScriptInjectionTime.AT_DOCUMENT_START,
                  forMainFrameOnly: false,
                ),
              ])
            : null;

        return Stack(
          children: [
            Positioned.fill(
              child: InAppWebView(
                initialUrlRequest: URLRequest(
                  url: WebUri(previewUrl),
                  headers: headers,
                ),
                initialUserScripts: userScripts,
                initialSettings: InAppWebViewSettings(
                  transparentBackground: true,
                  mediaPlaybackRequiresUserGesture: false,
                ),
                onLoadStart: (_, _) {
                  isLoading.value = true;
                },
                onProgressChanged: (_, p) {
                  progress.value = p / 100.0;
                },
                onLoadStop: (_, _) {
                  isLoading.value = false;
                },
                onReceivedError: (_, request, error) {
                  if (request.isForMainFrame ?? true) {
                    isLoading.value = false;
                    webFailed.value = true;
                  }
                },
                onReceivedHttpError: (_, request, errorResponse) {
                  if ((request.isForMainFrame ?? true) &&
                      (errorResponse.statusCode ?? 0) >= 400) {
                    isLoading.value = false;
                    webFailed.value = true;
                  }
                },
              ),
            ),
            Positioned.fill(
              child: WebViewLoadingOverlay(
                visible: isLoading.value,
                progress: progress.value,
                icon: fileInfo.icon,
                title: item.name,
                statusLabel: 'filePreviewPreparing'.tr(),
              ),
            ),
          ],
        );
      },
    );
  }
}

class GenericFileContent extends HookConsumerWidget {
  final SnCloudFile item;

  const GenericFileContent({required this.item, super.key});

  void _openWebPreview(BuildContext context) {
    final url = buildFileShareUrl(item.id);
    InAppWebViewController? webController;
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => DraggableScrollableSheet(
        initialChildSize: 0.9,
        minChildSize: 0.5,
        maxChildSize: 0.95,
        expand: false,
        builder: (context, scrollController) => Column(
          children: [
            AppBar(
              title: Text(item.name),
              leading: IconButton(
                icon: const Icon(Icons.close),
                onPressed: () => Navigator.of(context).pop(),
              ),
              actions: [
                IconButton(
                  tooltip: 'Reload',
                  icon: const Icon(Symbols.refresh),
                  onPressed: () => webController?.reload(),
                ),
              ],
            ),
            Expanded(
              child: InAppWebView(
                initialUrlRequest: URLRequest(url: WebUri(url)),
                onWebViewCreated: (controller) => webController = controller,
                initialSettings: InAppWebViewSettings(
                  useShouldOverrideUrlLoading: true,
                  mediaPlaybackRequiresUserGesture: false,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final info = describeFileCategory(item.name, item.mimeType);
    final ext = fileExtensionLabel(item.name, item.mimeType);

    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 32),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 400),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 76,
                height: 76,
                decoration: BoxDecoration(
                  color: scheme.primaryContainer,
                  borderRadius: BorderRadius.circular(SolRadius.lg),
                ),
                child: Icon(
                  info.icon,
                  size: 38,
                  fill: 1,
                  color: scheme.onPrimaryContainer,
                ),
              ),
              const Gap(20),
              Text(
                item.name.isEmpty ? 'untitled'.tr() : item.name,
                textAlign: TextAlign.center,
                maxLines: 3,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.titleLarge?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
              ),
              const Gap(10),
              Wrap(
                alignment: WrapAlignment.center,
                spacing: 8,
                runSpacing: 6,
                children: [
                  _FileMetaPill(label: ext, emphasized: true),
                  _FileMetaPill(label: info.category),
                  if (item.size > 0)
                    _FileMetaPill(label: formatFileSize(item.size)),
                ],
              ),
              const Gap(24),
              SizedBox(
                width: double.infinity,
                child: FilledButton.icon(
                  onPressed: () => ref
                      .read(driveFileDownloaderProvider)
                      .downloadFile(
                        item,
                        useDownloadsFolder:
                            HardwareKeyboard.instance.isShiftPressed,
                      ),
                  icon: const Icon(Symbols.download),
                  label: Text('download').tr(),
                ),
              ),
              const Gap(10),
              Row(
                children: [
                  Expanded(
                    child: FilledButton.tonalIcon(
                      onPressed: () => _openWebPreview(context),
                      icon: const Icon(Symbols.open_in_browser, size: 18),
                      label: Text(
                        'previewInWeb'.tr(),
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ),
                  const Gap(10),
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: () {
                        showModalBottomSheet(
                          useRootNavigator: true,
                          context: context,
                          isScrollControlled: true,
                          builder: (context) => FileInfoSheet(item: item),
                        );
                      },
                      icon: const Icon(Symbols.info, size: 18),
                      label: Text('info').tr(),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _FileMetaPill extends StatelessWidget {
  final String label;
  final bool emphasized;

  const _FileMetaPill({required this.label, this.emphasized = false});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: emphasized
            ? scheme.primaryContainer
            : scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(SolRadius.xs),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: emphasized
              ? scheme.onPrimaryContainer
              : scheme.onSurfaceVariant,
          fontWeight: emphasized ? FontWeight.w700 : FontWeight.w500,
          fontFeatures: const [FontFeature.tabularFigures()],
        ),
      ),
    );
  }
}
