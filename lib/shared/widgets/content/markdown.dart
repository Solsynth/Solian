import 'package:auto_route/auto_route.dart';
import 'package:collection/collection.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/material.dart' as flutter;
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:google_fonts/google_fonts.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/screens/profile.dart';
import 'package:island/core/database.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/deeplink_service.dart';
import 'package:island/core/widgets/content/lightbox_launcher.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/posts/screens/post_detail.dart';
import 'package:island/posts/screens/publisher_profile.dart';
import 'package:island/posts/widgets/post_link_embed.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/content/markdown_latex.dart';
import 'package:island/shared/widgets/content/markdown_remote_image.dart';
import 'package:island/shared/widgets/content/sticker_sheet.dart';
import 'package:island/shared/widgets/scroll_edge_fade.dart';
import 'package:island/stickers/models/sticker.dart';
import 'package:markdown/markdown.dart' as markdown;
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:styled_widget/styled_widget.dart';

const int _kMaxStickerLookupCache = 256;
final _stickerLookupCache = <String, SnSticker>{};

void _cacheStickerLookup(String key, SnSticker sticker) {
  _stickerLookupCache.remove(key);
  _stickerLookupCache[key] = sticker;
  while (_stickerLookupCache.length > _kMaxStickerLookupCache) {
    _stickerLookupCache.remove(_stickerLookupCache.keys.first);
  }
}

final stickerLookupProvider = FutureProvider.family<SnSticker?, String>((
  ref,
  identifier,
) async {
  final key = identifier.trim();
  if (key.isEmpty) return null;

  final cached = _stickerLookupCache[key];
  if (cached != null) return cached;

  final db = ref.read(databaseProvider);
  try {
    final dbSticker = await db.getStickerLookup(key);
    if (dbSticker != null) {
      _cacheStickerLookup(key, dbSticker);
      _cacheStickerLookup(dbSticker.id, dbSticker);
      return dbSticker;
    }
  } catch (_) {}

  try {
    final client = ref.watch(apiClientProvider);
    final response = await client.get(
      '/sphere/stickers/lookup/${Uri.encodeComponent(key)}',
    );
    final sticker = SnSticker.fromJson(
      Map<String, dynamic>.from(response.data as Map),
    );
    _cacheStickerLookup(key, sticker);
    _cacheStickerLookup(sticker.id, sticker);
    try {
      await db.setStickerLookup(key, sticker);
      await db.setStickerLookup(sticker.id, sticker);
    } catch (_) {}
    return sticker;
  } catch (_) {
    return null;
  }
});

const int _kMaxStickerParagraphCache = 512;
final _stickerParagraphCache = <String, bool>{};

void _cacheStickerParagraph(String key, bool standalone) {
  _stickerParagraphCache.remove(key);
  _stickerParagraphCache[key] = standalone;
  while (_stickerParagraphCache.length > _kMaxStickerParagraphCache) {
    _stickerParagraphCache.remove(_stickerParagraphCache.keys.first);
  }
}

bool _isStandaloneStickerInContent(String content, String placeholder) {
  final cacheKey = '$content::$placeholder';
  final cached = _stickerParagraphCache[cacheKey];
  if (cached != null) return cached;

  final paragraphMatches = RegExp(
    r'(?:^|\n\s*\n)(.*?)(?=\n\s*\n|$)',
    dotAll: true,
  ).allMatches(content);
  for (final match in paragraphMatches) {
    final paragraph = match.group(1)?.trim() ?? '';
    if (paragraph.isEmpty) continue;

    final stickers = RegExp(
      MarkdownTextContent.stickerRegex,
    ).allMatches(paragraph).map((m) => m.group(1)!).toList();
    if (stickers.contains(placeholder)) {
      final nonSticker = paragraph
          .replaceAll(RegExp(MarkdownTextContent.stickerRegex), '')
          .trim();
      final standalone = stickers.length == 1 && nonSticker.isEmpty;
      _cacheStickerParagraph(cacheKey, standalone);
      return standalone;
    }
  }

  _cacheStickerParagraph(cacheKey, false);
  return false;
}

/// One heading captured from rendered markdown. [key] lets a caller scroll the
/// heading into view; [text] and [level] describe it for a table of contents.
class MarkdownHeadingAnchor {
  final GlobalKey key;
  final String text;
  final int level;

  const MarkdownHeadingAnchor({
    required this.key,
    required this.text,
    required this.level,
  });
}

/// Mutable capture buffer for [MarkdownTextContent.headingAnchors].
///
/// The markdown body marks the entries stale on every rebuild, but they are
/// only dropped when the next heading actually renders. flutter_markdown_plus
/// caches its built children when the data and style sheet are unchanged, so a
/// rebuild does not re-run the heading builders; wiping the entries eagerly
/// would lose every scroll target the moment anything else rebuilds the body.
/// Keys are reused by heading text/level/occurrence so scroll targets survive
/// rebuilds, while repeated identical headings still get distinct keys.
class MarkdownHeadingRegistry {
  final List<MarkdownHeadingAnchor> items = [];
  final Map<String, GlobalKey> _keysByHeading = {};
  final Map<String, int> _occurrences = {};
  bool _resetPending = true;

  /// Marks the captured headings stale after a markdown rebuild. The entries
  /// stay in place until the next heading renders, so a rebuild that does not
  /// re-render headings leaves the scroll targets intact.
  void markDirty() {
    _resetPending = true;
  }

  MarkdownHeadingAnchor add(String text, int level) {
    if (_resetPending) {
      items.clear();
      _occurrences.clear();
      _resetPending = false;
    }
    final base = '$level\u0000$text';
    final occurrence = _occurrences.update(
      base,
      (count) => count + 1,
      ifAbsent: () => 0,
    );
    final key = _keysByHeading.putIfAbsent(
      '$base\u0000$occurrence',
      GlobalKey.new,
    );
    final anchor = MarkdownHeadingAnchor(key: key, text: text, level: level);
    items.add(anchor);
    return anchor;
  }
}

/// Builds a heading block wrapped in a registered [GlobalKey], replacing the
/// default heading widget while preserving its text style and inline emphasis.
class _HeadingAnchorBuilder extends MarkdownElementBuilder {
  final MarkdownHeadingRegistry registry;
  final int level;

  _HeadingAnchorBuilder(this.registry, this.level);

  @override
  bool isBlockElement() => true;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    markdown.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    final text = element.textContent.trim();
    if (text.isEmpty) return null;
    final anchor = registry.add(text, level);
    final style = parentStyle?.merge(preferredStyle) ?? preferredStyle;
    return KeyedSubtree(
      key: anchor.key,
      child: Text.rich(
        TextSpan(style: style, children: _inlineSpans(element)),
        textAlign: TextAlign.start,
      ),
    );
  }

  List<InlineSpan> _inlineSpans(markdown.Element element) {
    return [
      for (final node in element.children ?? const <markdown.Node>[])
        if (node is markdown.Text)
          TextSpan(text: node.text)
        else if (node is markdown.Element)
          TextSpan(style: _inlineStyle(node.tag), children: _inlineSpans(node))
        else
          const TextSpan(),
    ];
  }

  TextStyle? _inlineStyle(String tag) => switch (tag) {
    'em' => const TextStyle(fontStyle: FontStyle.italic),
    'strong' => const TextStyle(fontWeight: FontWeight.bold),
    'code' => const TextStyle(fontFamily: 'monospace'),
    _ => null,
  };
}

class MarkdownTextContent extends HookConsumerWidget {
  static const String stickerRegex = r':([-\w]*\+[-\w]*):';

  final String content;
  final bool isAutoWarp;
  final TextStyle? textStyle;
  final TextStyle? linkStyle;
  final EdgeInsets? linesMargin;

  /// Whether the body responds to text selection.
  ///
  /// Selection is one region over the whole body, not one per block:
  /// `MarkdownBody`'s own `selectable` mode builds a separate
  /// `SelectableText` per paragraph/heading/list item, and a drag stops at the
  /// edge of each of those. The body is therefore always rendered
  /// non-selectable and wrapped in a single [SelectionArea], so a drag that
  /// starts in one paragraph runs through the next. When an ancestor already
  /// selects (a quoted post inside a card that is itself selectable), the body
  /// joins that region instead of nesting a second one.
  final bool isSelectable;
  final List<IDisplayableCloudFile>? attachments;
  final List<markdown.InlineSyntax> extraInlineSyntaxList;
  final List<markdown.BlockSyntax> extraBlockSyntaxList;
  final Map<String, MarkdownElementBuilder> extraBuilders;
  final bool noMentionChip;
  final MarkdownHeadingRegistry? headingAnchors;

  /// Whether a paragraph that is nothing but a Solian post link
  /// (`https://solian.app/posts/<id>`, `solian://posts/<id>`) renders as an
  /// inline [PostLinkEmbed] preview.
  ///
  /// Off by default: surfaces that already draw a post card — a quoted reply, a
  /// compact row, the preview pane inside a composer — would otherwise nest one
  /// card inside another, and each of them can opt in where a preview fits.
  final bool embedPostLinks;

  const MarkdownTextContent({
    super.key,
    required this.content,
    this.isAutoWarp = false,
    this.textStyle,
    this.linkStyle,
    this.isSelectable = false,
    this.linesMargin,
    this.attachments,
    this.extraInlineSyntaxList = const [],
    this.extraBlockSyntaxList = const [],
    this.extraBuilders = const {},
    this.noMentionChip = false,
    this.headingAnchors,
    this.embedPostLinks = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = flutter.Theme.of(context);
    final scheme = theme.colorScheme;
    final isDark = theme.brightness == Brightness.dark;
    final baseStyle = MarkdownStyleSheet.fromTheme(theme);
    final bodyStyle = textStyle ?? baseStyle.p;
    final codeStyle = GoogleFonts.robotoMono(
      fontSize: ((bodyStyle?.fontSize ?? 14) - 1).clamp(12, 16).toDouble(),
      color: scheme.primary,
      backgroundColor: scheme.surfaceContainerHighest.withValues(
        alpha: isDark ? 0.9 : 0.75,
      ),
    );
    final blockSpacing = linesMargin?.vertical ?? 12;

    final onMentionTap = useCallback((String type, String id) {
      if (type == 'accounts') {
        context.router.push(AccountProfileRoute(name: id));
        return;
      }
      if (type == 'publishers') {
        context.router.push(PublisherProfileRoute(name: id));
        return;
      }
      context.router.navigatePath('/$type/$id');
    }, [context]);

    final spoilerRevealed = useState(false);
    final builders = <String, MarkdownElementBuilder>{
      'markdown-line-break': _MarkdownLineBreakBuilder(),
      'pre': _SolarCodeBlockMarkdownBuilder(
        baseCodeStyle: GoogleFonts.robotoMono(
          fontSize: 13.5,
          height: 1.55,
          color: scheme.onSurface,
        ),
      ),
      if (!noMentionChip)
        'mention-chip': MentionChipGenerator(
          backgroundColor: scheme.secondary,
          foregroundColor: scheme.onSecondary,
          onTap: onMentionTap,
        ),
      'highlight': SolarHighlightGenerator(
        highlightColor: scheme.primaryContainer,
      ),
      'spoiler': SolarSpoilerGenerator(
        revealed: spoilerRevealed.value,
        onToggle: () => spoilerRevealed.value = !spoilerRevealed.value,
      ),
      'sticker': StickerGenerator(
        backgroundColor: scheme.primary,
        foregroundColor: scheme.onPrimary,
        content: content,
      ),
      if (embedPostLinks) postLinkEmbedTag: PostLinkEmbedBuilder(),
      latexTag: LatexBuilder(isDark: isDark),
      ...extraBuilders,
    };

    final anchors = headingAnchors;
    if (anchors != null) {
      anchors.markDirty();
      for (var level = 1; level <= 6; level++) {
        builders['h$level'] = _HeadingAnchorBuilder(anchors, level);
      }
    }

    final body = MarkdownBody(
      data: content,
      // Per-block `SelectableText`s cannot be dragged across; the wrapping
      // [SelectionArea] below supplies one region for the whole body.
      selectable: false,
      softLineBreak: true,
      styleSheet: baseStyle.copyWith(
        a: linkStyle ?? baseStyle.a?.copyWith(color: scheme.primary),
        p: bodyStyle,
        pPadding: EdgeInsets.zero,
        h1Padding: const EdgeInsets.only(top: 8),
        h2Padding: const EdgeInsets.only(top: 6),
        h3Padding: const EdgeInsets.only(top: 4),
        h4Padding: const EdgeInsets.only(top: 2),
        h5Padding: EdgeInsets.zero,
        h6Padding: EdgeInsets.zero,
        blockSpacing: blockSpacing,
        code: codeStyle,
        codeblockDecoration: BoxDecoration(
          color: isDark
              ? scheme.surfaceContainerHigh
              : scheme.surfaceContainerHighest.withValues(alpha: 0.65),
          borderRadius: const BorderRadius.all(Radius.circular(10)),
          border: Border.all(
            color: scheme.outlineVariant.withValues(alpha: 0.45),
          ),
        ),
        codeblockPadding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
        blockquote: bodyStyle?.copyWith(color: scheme.onSurfaceVariant),
        blockquotePadding: const EdgeInsets.fromLTRB(12, 4, 8, 4),
        blockquoteDecoration: BoxDecoration(
          border: Border(
            left: BorderSide(
              color: scheme.primary.withValues(alpha: 0.55),
              width: 3,
            ),
          ),
        ),
        horizontalRuleDecoration: BoxDecoration(
          border: Border(
            bottom: BorderSide(
              color: scheme.outlineVariant,
              width: 1 / MediaQuery.devicePixelRatioOf(context),
            ),
          ),
        ),
      ),
      inlineSyntaxes: [
        _MarkdownLineBreakSyntax(),
        SolarMentionInlineSyntax(),
        SolarHighlightInlineSyntax(),
        SolarSpoilerInlineSyntax(),
        _StickerInlineSyntax(),
        LatexSyntax(),
        ...extraInlineSyntaxList,
      ],
      blockSyntaxes: [
        if (embedPostLinks) const PostLinkEmbedSyntax(),
        ...extraBlockSyntaxList,
      ],
      builders: builders,
      onTapLink: (text, href, title) async {
        if (href == null) {
          _showBrokenLinkSnackBar(context, text);
          return;
        }
        final url = Uri.tryParse(href);
        if (url == null) {
          _showBrokenLinkSnackBar(context, href);
          return;
        }
        if (openPostDetailAttentionModalForUri(url)) return;

        final routePath = solianLinkToRoutePath(url);
        if (routePath != null &&
            tryNavigateToRoutePath(ref.read(routerProvider), routePath)) {
          return;
        }
        await openExternalLink(url, ref);
      },
      imageBuilder: (uri, title, alt) {
        if (uri.scheme == 'solian' &&
            uri.host == 'files' &&
            uri.pathSegments.isNotEmpty) {
          final file = attachments?.firstWhereOrNull(
            (file) => file.id == uri.pathSegments.first,
          );
          if (file == null) return const SizedBox.shrink();

          return InkWell(
            onTap: () {
              showCloudFileLightbox(
                context,
                items: [file],
                initialIndex: 0,
                heroTag: 'cloud-file-markdown-${file.id}',
              );
            },
            borderRadius: const BorderRadius.all(Radius.circular(8)),
            child: ClipRRect(
              borderRadius: const BorderRadius.all(Radius.circular(8)),
              child: Container(
                decoration: BoxDecoration(
                  color: scheme.surfaceContainer,
                  borderRadius: const BorderRadius.all(Radius.circular(8)),
                ),
                child: CloudFileWidget(
                  item: file,
                  heroTag: 'cloud-file-markdown-${file.id}',
                  fit: BoxFit.cover,
                ).clipRRect(all: 8),
              ),
            ),
          );
        }
        return MarkdownRemoteImage(uri: uri);
      },
    );

    if (!isSelectable || SelectionContainer.maybeOf(context) != null) {
      return body;
    }
    return SelectionArea(child: body);
  }

  void _showBrokenLinkSnackBar(BuildContext context, String href) {
    showSnackBar(
      'brokenLink'.tr(args: [href]),
      action: SnackBarAction(
        label: 'copyToClipboard'.tr(),
        onPressed: () {
          Clipboard.setData(ClipboardData(text: href));
        },
      ),
    );
  }
}

class _MarkdownLineBreakSyntax extends markdown.InlineSyntax {
  _MarkdownLineBreakSyntax() : super(r'\n');

  @override
  bool onMatch(markdown.InlineParser parser, Match match) {
    parser.addNode(markdown.Element('markdown-line-break', const []));
    return true;
  }
}

class _MarkdownLineBreakBuilder extends MarkdownElementBuilder {
  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    markdown.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    return const SizedBox(width: double.infinity, height: 0);
  }
}

class _StickerInlineSyntax extends markdown.InlineSyntax {
  _StickerInlineSyntax() : super(MarkdownTextContent.stickerRegex);

  @override
  bool onMatch(markdown.InlineParser parser, Match match) {
    parser.addNode(markdown.Element('sticker', [markdown.Text(match[1]!)]));
    return true;
  }
}

class MentionChipGenerator extends MarkdownElementBuilder {
  MentionChipGenerator({
    required this.backgroundColor,
    required this.foregroundColor,
    required this.onTap,
  });

  final Color backgroundColor;
  final Color foregroundColor;
  final void Function(String type, String id) onTap;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    markdown.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    final attributes = element.attributes;
    final type = attributes['type'] ?? '';
    final id = attributes['id'] ?? '';
    return _MentionChipContent(
      mentionType: type,
      id: id,
      alias: attributes['alias'] ?? '',
      backgroundColor: backgroundColor,
      foregroundColor: foregroundColor,
      onTap: () => onTap(type, id),
    );
  }
}

class _MentionChipContent extends HookConsumerWidget {
  final String mentionType;
  final String id;
  final String alias;
  final Color backgroundColor;
  final Color foregroundColor;
  final VoidCallback onTap;

  const _MentionChipContent({
    required this.mentionType,
    required this.id,
    required this.alias,
    required this.backgroundColor,
    required this.foregroundColor,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isHovered = useState(false);

    if (mentionType == 'accounts' || mentionType == 'publishers') {
      final data = mentionType == 'accounts'
          ? ref.watch(accountProvider(id))
          : ref.watch(publisherProvider(id));

      return data.when(
        data: (profile) {
          final picture = mentionType == 'accounts'
              ? (profile as SnAccount).profile.picture
              : (profile as SnPublisher).picture;
          final icon = mentionType == 'accounts'
              ? Symbols.person_rounded
              : Symbols.design_services_rounded;
          return _buildChip(
            ProfilePictureWidget(file: picture, fallbackIcon: icon, radius: 9),
            id,
            isHovered,
          );
        },
        error: (_, _) => _buildFallback(),
        loading: _buildFallback,
      );
    }

    final icon = switch (mentionType) {
      'chat' => Symbols.forum_rounded,
      'realms' => Symbols.group_rounded,
      _ => Symbols.person_rounded,
    };
    return _buildChip(
      Icon(icon, size: 14, color: foregroundColor, fill: 1).padding(all: 2),
      id,
      isHovered,
    );
  }

  Widget _buildFallback() {
    return Text(
      alias,
      style: TextStyle(
        color: backgroundColor,
        fontSize: 14,
        fontWeight: FontWeight.w500,
      ),
    );
  }

  Widget _buildChip(
    Widget avatar,
    String displayName,
    ValueNotifier<bool> isHovered,
  ) {
    return InkWell(
      onTap: onTap,
      onHover: (value) => isHovered.value = value,
      borderRadius: BorderRadius.circular(32),
      child: Container(
        padding: const EdgeInsets.only(
          left: 5,
          right: 7,
          top: 2.5,
          bottom: 2.5,
        ),
        margin: const EdgeInsets.symmetric(horizontal: 2),
        decoration: BoxDecoration(
          color: backgroundColor.withOpacity(0.1),
          borderRadius: BorderRadius.circular(32),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 6,
          children: [
            Container(
              decoration: BoxDecoration(
                color: backgroundColor.withOpacity(0.5),
                borderRadius: const BorderRadius.all(Radius.circular(32)),
              ),
              child: avatar,
            ),
            Text(
              displayName,
              style: TextStyle(
                color: backgroundColor,
                fontSize: 14,
                fontWeight: FontWeight.w500,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class StickerGenerator extends MarkdownElementBuilder {
  StickerGenerator({
    required this.backgroundColor,
    required this.foregroundColor,
    required this.content,
  });

  final Color backgroundColor;
  final Color foregroundColor;
  final String content;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    markdown.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    return StickerSpanNode(
      placeholder: element.textContent,
      backgroundColor: backgroundColor,
      foregroundColor: foregroundColor,
      isStandalone: _isStandaloneStickerInContent(content, element.textContent),
    );
  }
}

enum _StickerRenderSize { small, medium, large }

double _stickerRenderDimension(_StickerRenderSize size) => switch (size) {
  _StickerRenderSize.small => 24,
  _StickerRenderSize.medium => 48,
  _StickerRenderSize.large => 96,
};

_StickerRenderSize _resolveStickerRenderSize(
  SnSticker sticker,
  bool isStandalone,
) {
  if (sticker.size != 0) {
    return switch (sticker.size) {
      1 => _StickerRenderSize.small,
      2 => _StickerRenderSize.medium,
      3 => _StickerRenderSize.large,
      _ => _StickerRenderSize.medium,
    };
  }

  if (sticker.mode == 1) {
    return isStandalone ? _StickerRenderSize.medium : _StickerRenderSize.small;
  }

  return isStandalone ? _StickerRenderSize.large : _StickerRenderSize.medium;
}

class StickerSpanNode extends StatelessWidget {
  final String placeholder;
  final Color backgroundColor;
  final Color foregroundColor;
  final bool isStandalone;

  const StickerSpanNode({
    super.key,
    required this.placeholder,
    required this.backgroundColor,
    required this.foregroundColor,
    required this.isStandalone,
  });

  @override
  Widget build(BuildContext context) {
    return _StickerInlineContent(
      placeholder: placeholder,
      backgroundColor: backgroundColor,
      foregroundColor: foregroundColor,
      isStandalone: isStandalone,
    );
  }
}

class _StickerInlineContent extends ConsumerWidget {
  final String placeholder;
  final Color backgroundColor;
  final Color foregroundColor;
  final bool isStandalone;

  const _StickerInlineContent({
    required this.placeholder,
    required this.backgroundColor,
    required this.foregroundColor,
    required this.isStandalone,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final stickerAsync = ref.watch(stickerLookupProvider(placeholder));

    return stickerAsync
        .when(
          data: (sticker) {
            final parts = placeholder.split('+');
            final packPrefix =
                sticker?.pack?.prefix ?? (parts.isNotEmpty ? parts[0] : '');
            final stickerCode = ':$placeholder:';
            final renderSize = sticker == null
                ? _StickerRenderSize.medium
                : _resolveStickerRenderSize(sticker, isStandalone);
            final dimension = _stickerRenderDimension(renderSize);
            final label = sticker?.name?.trim().isNotEmpty == true
                ? sticker!.name!
                : sticker?.slug ?? placeholder;

            return Padding(
              padding: EdgeInsets.symmetric(horizontal: isStandalone ? 0 : 3),
              child: Tooltip(
                message: label,
                child: GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: () =>
                      showStickerPackSheet(context, packPrefix, stickerCode),
                  onSecondaryTap: () {
                    Clipboard.setData(ClipboardData(text: stickerCode));
                  },
                  child: SizedBox(
                    width: dimension,
                    height: dimension,
                    child: sticker == null
                        ? Icon(
                            Symbols.emoji_symbols,
                            size: dimension * 0.45,
                            color: foregroundColor,
                          )
                        : CloudImageWidget(
                            file: sticker.image,
                            fit: BoxFit.contain,
                            noBlurhash: true,
                          ),
                  ),
                ),
              ),
            );
          },
          loading: () => _StickerLoadingPlaceholder(
            backgroundColor: backgroundColor,
            foregroundColor: foregroundColor,
            dimension: 48,
          ),
          error: (_, _) => _StickerLoadingPlaceholder(
            backgroundColor: backgroundColor,
            foregroundColor: foregroundColor,
            dimension: 48,
          ),
        )
        .clipRRect(all: 8);
  }
}

class _StickerLoadingPlaceholder extends StatelessWidget {
  final Color backgroundColor;
  final Color foregroundColor;
  final double dimension;

  const _StickerLoadingPlaceholder({
    required this.backgroundColor,
    required this.foregroundColor,
    required this.dimension,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      width: dimension,
      height: dimension,
      decoration: BoxDecoration(
        color: flutter.Colors.white.withOpacity(0.1),
        borderRadius: const BorderRadius.all(Radius.circular(8)),
      ),
      child: Icon(
        Symbols.emoji_symbols,
        size: dimension * 0.45,
        color: foregroundColor,
      ),
    );
  }
}

class _SolarCodeBlockMarkdownBuilder extends MarkdownElementBuilder {
  final TextStyle baseCodeStyle;

  _SolarCodeBlockMarkdownBuilder({required this.baseCodeStyle});

  @override
  bool isBlockElement() => true;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    markdown.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    final children = element.children;
    if (children == null || children.isEmpty) return null;
    final first = children.first;
    if (first is! markdown.Element || first.tag != 'code') return null;

    var language = '';
    final className = first.attributes['class'] ?? '';
    if (className.startsWith('language-')) {
      language = className.substring('language-'.length).trim();
    }
    var code = first.textContent;
    if (code.endsWith('\n')) {
      code = code.substring(0, code.length - 1);
    }

    return _MarkdownCodeBlockView(
      code: code,
      language: language,
      baseCodeStyle: baseCodeStyle,
    );
  }
}

class _MarkdownCodeBlockView extends StatefulWidget {
  final String code;
  final String language;
  final TextStyle baseCodeStyle;

  const _MarkdownCodeBlockView({
    required this.code,
    required this.language,
    required this.baseCodeStyle,
  });

  @override
  State<_MarkdownCodeBlockView> createState() => _MarkdownCodeBlockViewState();
}

class _MarkdownCodeBlockViewState extends State<_MarkdownCodeBlockView> {
  bool _copied = false;

  Future<void> _copy() async {
    await Clipboard.setData(ClipboardData(text: widget.code));
    if (!mounted) return;
    setState(() => _copied = true);
    Future.delayed(const Duration(milliseconds: 1400), () {
      if (mounted) setState(() => _copied = false);
    });
  }

  @override
  Widget build(BuildContext context) {
    final theme = flutter.Theme.of(context);
    final scheme = theme.colorScheme;
    final isDark = theme.brightness == Brightness.dark;
    final label = solarCodeLanguageLabel(widget.language);

    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: isDark
            ? scheme.surfaceContainerHigh
            : scheme.surfaceContainerHighest.withValues(alpha: 0.65),
        borderRadius: const BorderRadius.all(Radius.circular(10)),
        border: Border.all(
          color: scheme.outlineVariant.withValues(alpha: 0.45),
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHighest.withValues(
                alpha: isDark ? 0.5 : 0.7,
              ),
              border: Border(
                bottom: BorderSide(
                  color: scheme.outlineVariant.withValues(alpha: 0.35),
                ),
              ),
            ),
            child: Row(
              children: [
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 4,
                    vertical: 2,
                  ),
                  child: Text(
                    label,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ),
                const Spacer(),
                InkWell(
                  borderRadius: BorderRadius.circular(6),
                  onTap: _copy,
                  child: Padding(
                    padding: const EdgeInsets.all(4),
                    child: Icon(
                      _copied ? Symbols.check : Symbols.content_copy,
                      size: 14,
                      color: _copied ? scheme.primary : scheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),
          ScrollEdgeFade(
            axis: Axis.horizontal,
            builder: (context, scrollController) => SingleChildScrollView(
              controller: scrollController,
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
              child: Text.rich(
                highlightSolarCode(
                  widget.code,
                  language: widget.language,
                  baseStyle: widget.baseCodeStyle,
                  brightness: theme.brightness,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
