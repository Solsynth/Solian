import 'dart:math' as math;
import 'dart:ui';

import 'package:auto_route/auto_route.dart';
import 'package:dismissible_page/dismissible_page.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_blurhash/flutter_blurhash.dart';
import 'package:island/core/theme.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:html2md/html2md.dart' as html2md;
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/accounts/widgets/account/handle_chip.dart';
import 'package:island/accounts/widgets/activitypub/actor_profile.dart';
import 'package:island/core/network.dart';
import 'package:island/core/config.dart';
import 'package:island/core/services/time.dart';
import 'package:island/posts/screens/publisher_profile.dart';
import 'package:island/posts/widgets/compose/post_attachment_thumbnails.dart';
import 'package:island/posts/widgets/compose/post_interactions.dart';
import 'package:island/posts/widgets/compose/post_replies_sheet.dart';
import 'package:island/shared/widgets/layouts/sidebar_panel_host.dart';
import 'package:island/realms/widgets/realm_label.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/core/widgets/content/cloud_file_collection.dart';
import 'package:island/core/widgets/content/cloud_file_lightbox.dart';
import 'package:island/shared/widgets/content/image.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/core/widgets/embeds/embed_list.dart';
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

part 'post_shared.g.dart';

const kMessageEnableEmbedTypes = ['text', 'messages.new'];
const kPostThreadingLineWidth = 2.0;
const kPostThreadingAvatarGap = 4.0;
const kChainedRowGap = 8.0;

/// Color for vertical threading/chain connector rails between post avatars.
Color postThreadingLineColor(BuildContext context) =>
    Theme.of(context).colorScheme.outlineVariant.withValues(alpha: 0.75);

/// The surface one post row floats on.
///
/// Posts own their card: the page ground is `surface`, and a row is a sheet a
/// step lighter — `surfaceContainerLow` — so the feed reads as a stack of
/// sheets separated by tone and one gap, never by rules or outlines. A host
/// only wraps the row (see [PostRowSurface]); the row widget itself paints
/// nothing.
Color postRowSurfaceColor(BuildContext context) =>
    Theme.of(context).colorScheme.surfaceContainerLow;

/// The surface color for a post card hosted on a sheet surface (such as
/// [PostRepliesSheet]), where the sheet ground is already `surfaceContainerLow`.
Color postRowSheetSurfaceColor(BuildContext context) {
  final theme = Theme.of(context);
  return theme.brightness == Brightness.light
      ? theme.colorScheme.surfaceContainerLowest
      : theme.colorScheme.surfaceContainerHigh;
}

/// The default subtle border side for a post card hosted on a sheet surface.
BorderSide postRowSheetBorderSide(BuildContext context) {
  return BorderSide(
    color: Theme.of(context).colorScheme.outlineVariant.withValues(alpha: 0.4),
  );
}

/// The card chrome of one post row (or of a compact post list).
///
/// Fixed geometry: [SolRadius.card] corners, no elevation and no shadow, and a
/// uniform outer margin so consecutive rows step down by one gap. Separation is
/// purely tonal, which is why this exists instead of the global `CardTheme`
/// (whose `surfaceContainer` tone belongs to content cards, not post rows).
class PostRowSurface extends StatelessWidget {
  final Widget child;
  final Color? color;
  final EdgeInsetsGeometry margin;
  final double radius;
  final BorderSide? side;

  const PostRowSurface({
    super.key,
    required this.child,
    this.color,
    this.margin = EdgeInsets.zero,
    this.radius = SolRadius.card,
    this.side,
  });

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: margin,
      elevation: 0,
      shadowColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      color: color ?? postRowSurfaceColor(context),
      clipBehavior: Clip.antiAlias,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(radius),
        side: side ?? BorderSide.none,
      ),
      child: child,
    );
  }
}

/// Space between two images in a post's contained attachment carousel.
const kAttachmentCarouselGap = 8.0;

/// Extra horizontal inset for the post metadata rows (tags, categories,
/// awards, view counts), so they sit slightly inboard of the body text.
const kPostMetadataInsetNudge = 2.0;

class SponsoredBadge extends StatelessWidget {
  final bool compact;

  const SponsoredBadge({super.key, this.compact = false});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    return Container(
      padding: EdgeInsets.symmetric(
        horizontal: compact ? 6 : 8,
        vertical: compact ? 2 : 3,
      ),
      decoration: BoxDecoration(
        color: theme.colorScheme.secondaryContainer,
        borderRadius: BorderRadius.circular(999),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Symbols.campaign,
            size: compact ? 10 : 12,
            color: theme.colorScheme.onSecondaryContainer,
          ),
          Gap(compact ? 3 : 4),
          Text(
            'postSponsored'.tr(),
            style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.onSecondaryContainer,
              fontWeight: FontWeight.w600,
              fontSize: compact ? 9 : null,
            ),
          ),
        ],
      ),
    );
  }
}

/// Converts HTML content to markdown if contentType indicates HTML (contentType == 1).
/// Also the single source of truth for "what text does the body render", so the
/// article table of contents scans exactly what the reader sees.
String resolvePostMarkdown(SnPost post) {
  if (post.contentType == 1 && post.content != null) {
    return html2md.convert(post.content!);
  }
  return post.content ?? '';
}

/// A heading found in a post's markdown.
class SnPostSection {
  final int level;
  final String title;

  const SnPostSection({required this.level, required this.title});
}

/// Scans post markdown for headings, in document order.
///
/// Handles both ATX (`## Title`) and setext (`Title` underlined by `===` or
/// `---`) headings — the HTML-to-markdown pass emits setext for `<h1>`/`<h2>`,
/// so HTML-backed articles depend on it. Fenced code blocks are skipped, and
/// inline markdown is stripped so entries read as plain text.
List<SnPostSection> scanPostSections(String markdown) {
  final lines = markdown.split('\n');
  final sections = <SnPostSection>[];
  String? fence;
  for (var i = 0; i < lines.length; i++) {
    final line = lines[i].trimRight();
    final fenceMatch = RegExp(r'^\s{0,3}(`{3,}|~{3,})').firstMatch(line);
    if (fenceMatch != null) {
      final marker = fenceMatch.group(1)![0];
      if (fence == null) {
        fence = marker;
      } else if (fence == marker) {
        fence = null;
      }
      continue;
    }
    if (fence != null) continue;

    final heading = RegExp(
      r'^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$',
    ).firstMatch(line);
    if (heading != null) {
      final title = _plainHeadingText(heading.group(2)!);
      if (title.isNotEmpty) {
        sections.add(
          SnPostSection(level: heading.group(1)!.length, title: title),
        );
      }
      continue;
    }

    if (i + 1 >= lines.length || !_canUnderlineHeading(line)) continue;
    final underline = RegExp(
      r'^\s{0,3}(=+|-+)\s*$',
    ).firstMatch(lines[i + 1].trimRight());
    if (underline == null) continue;

    final title = _plainHeadingText(line.trim());
    if (title.isNotEmpty) {
      sections.add(
        SnPostSection(
          level: underline.group(1)!.startsWith('=') ? 1 : 2,
          title: title,
        ),
      );
    }
    i++; // the underline itself is consumed with its heading
  }
  return sections;
}

/// Whether [line] may act as the text of a setext heading, i.e. it reads as a
/// paragraph rather than as some other block that could own the next line.
bool _canUnderlineHeading(String line) {
  if (line.trim().isEmpty) return false;
  const otherBlocks = [
    r'^\s{0,3}(#{1,6})\s', // ATX heading
    r'^\s{0,3}([-*+]|\d+[.)])\s', // list item
    r'^\s{0,3}>', // blockquote
    r'^\s{0,3}\|', // table row
    r'^(\s{4,}|\t)', // indented code
    r'^\s{0,3}(`{3,}|~{3,})', // fence
  ];
  return !otherBlocks.any((pattern) => RegExp(pattern).hasMatch(line));
}

/// Index of the section currently being read: the last one whose heading has
/// passed the leading edge of the viewport.
///
/// [sectionOffsets] holds each section's scroll offset in document order; a
/// null entry means that section has no rendered heading yet and is skipped
/// rather than resetting the selection.
int activeSectionIndex(
  List<double?> sectionOffsets,
  double scrollOffset, {
  double slack = 12,
}) {
  var active = 0;
  for (var i = 0; i < sectionOffsets.length; i++) {
    final offset = sectionOffsets[i];
    if (offset == null) continue;
    if (offset <= scrollOffset + slack) active = i;
  }
  return active;
}

String _plainHeadingText(String text) {
  var plain = text.replaceAllMapped(
    RegExp(r'!?\[([^\]]*)\]\([^)]*\)'),
    (match) => match.group(1) ?? '',
  );
  plain = plain.replaceAll(RegExp(r'[*_`~]'), '');
  plain = plain.replaceAll(RegExp(r'\\(.)'), r'$1');
  return plain.trim();
}

/// Resolves a post's cover image from `meta['thumbnail']`.
///
/// The API returns this field either as an attachment id or as an embedded
/// file reference, so both shapes are accepted; the reference is only used
/// when the id is not among the post's attachments.
IDisplayableCloudFile? resolvePostThumbnail(SnPost post) {
  final thumbnail = post.meta?['thumbnail'];
  final String? thumbnailId = switch (thumbnail) {
    final String id when id.isNotEmpty => id,
    final Map map when map['id'] is String => map['id'] as String,
    _ => null,
  };
  if (thumbnailId == null || thumbnailId.isEmpty) return null;

  for (final attachment in post.attachments) {
    if (attachment.id == thumbnailId) return attachment;
  }

  if (thumbnail is Map) {
    try {
      return SnCloudFileReference.fromJson(
        Map<String, dynamic>.from(thumbnail),
      );
    } catch (_) {
      return null;
    }
  }
  return null;
}

List<dynamic> _getPostEmbeds(SnPost post) {
  final embeds = post.meta?['embeds'];
  return embeds is List ? embeds : const <dynamic>[];
}

bool _urlsMatch(String? left, String? right) {
  if (left == null || right == null) return false;
  final leftUri = Uri.tryParse(left.trim());
  final rightUri = Uri.tryParse(right.trim());
  if (leftUri == null || rightUri == null) return left.trim() == right.trim();

  String normalizePath(Uri uri) {
    final path = uri.path.endsWith('/') && uri.path.length > 1
        ? uri.path.substring(0, uri.path.length - 1)
        : uri.path;
    return path.isEmpty ? '/' : path;
  }

  return leftUri.scheme == rightUri.scheme &&
      leftUri.host == rightUri.host &&
      leftUri.port == rightUri.port &&
      normalizePath(leftUri) == normalizePath(rightUri) &&
      leftUri.query == rightUri.query;
}

SnScrappedLink? _getBlogLinkPreview(SnPost post) {
  if (post.type != 2) return null;

  for (final embed in _getPostEmbeds(post)) {
    if (embed is! Map || embed['type'] != 'link') continue;
    final url = embed['url']?.toString();
    if (_urlsMatch(url, post.content)) {
      try {
        return SnScrappedLink.fromJson(Map<String, dynamic>.from(embed));
      } catch (_) {
        return null;
      }
    }
  }

  return null;
}

List<dynamic> _getVisibleEmbeds(SnPost post) {
  final embeds = _getPostEmbeds(post);
  if (post.type != 2 || (post.content?.isEmpty ?? true)) return embeds;

  return embeds.where((embed) {
    if (embed is! Map || embed['type'] != 'link') return true;
    return !_urlsMatch(embed['url']?.toString(), post.content);
  }).toList();
}

bool _shouldClampRegularPostBody(String content) {
  final normalized = content.trim();
  if (normalized.length > 420) return true;

  final lines = '\n'.allMatches(normalized).length + 1;
  return lines > 8;
}

String _truncateRegularPostBody(String content) {
  final normalized = content.trim();
  const maxChars = 420;
  const maxLines = 8;

  var end = normalized.length;
  if (normalized.length > maxChars) {
    end = maxChars;
  }

  var lineCount = 0;
  for (var i = 0; i < math.min(end, normalized.length); i++) {
    if (normalized[i] == '\n') {
      lineCount++;
      if (lineCount >= maxLines) {
        end = i;
        break;
      }
    }
  }

  final truncated = normalized.substring(0, end).trimRight();
  if (truncated.length == normalized.length) return normalized;

  return '$truncated...';
}

/// Resolves [post]'s markdown and clamps its body to the standard preview
/// budget (420 characters or 8 lines), returning the preview text and whether
/// truncation occurred (either server-side or client-side).
({String content, bool isTruncated}) buildTruncatedPostPreview(SnPost post) {
  final resolved = resolvePostMarkdown(post);
  final shouldClamp =
      (post.content?.isNotEmpty ?? false) &&
      _shouldClampRegularPostBody(resolved);
  final preview = shouldClamp
      ? _truncateRegularPostBody(resolved)
      : (post.isTruncated ? '$resolved...' : resolved);
  return (content: preview, isTruncated: post.isTruncated || shouldClamp);
}

/// Whether [post] reads better in an attention modal than on the full detail
/// page: a short regular post that carries nothing the wide page is needed for
/// — no media, chain, embed or collection, and a body short enough that the
/// feed does not clamp it.
bool postFitsAttentionModal(SnPost post) {
  if (post.type != 0 || post.isTruncated) return false;
  if (post.attachments.isNotEmpty ||
      post.chainedPosts.isNotEmpty ||
      post.chainedCount > 0 ||
      post.embedView != null ||
      post.publisherCollections.isNotEmpty) {
    return false;
  }
  final content = post.content;
  if (content == null || content.trim().isEmpty) return false;
  return !_shouldClampRegularPostBody(resolvePostMarkdown(post));
}

Widget buildPostArticlePreviewCard(
  BuildContext context,
  SnPost post, {
  EdgeInsetsGeometry padding = const EdgeInsets.only(top: 4),
}) {
  final thumbnail = resolvePostThumbnail(post);

  return Container(
    padding: padding,
    decoration: BoxDecoration(
      color: Theme.of(context).colorScheme.surfaceContainerHigh,
      borderRadius: SolRadius.cardRadius,
    ),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (thumbnail != null)
          ClipRRect(
            borderRadius: const BorderRadius.vertical(
              top: Radius.circular(SolRadius.card),
            ),
            child: CloudFileWidget(item: thumbnail),
          ),
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Align(
              alignment: Alignment.centerLeft,
              child: Badge(
                label: const Text('postArticle').tr(),
                backgroundColor: Theme.of(context).colorScheme.primary,
                textColor: Theme.of(context).colorScheme.onPrimary,
              ),
            ),
            const Gap(4),
            if (post.title?.isNotEmpty ?? false)
              Text(
                post.title!,
                style: Theme.of(
                  context,
                ).textTheme.titleMedium!.copyWith(fontWeight: FontWeight.bold),
              ),
            if (post.description?.isNotEmpty ?? false)
              Text(
                post.description!,
                style: Theme.of(context).textTheme.bodyMedium,
              ),
          ],
        ).padding(horizontal: 16, vertical: 12),
      ],
    ),
  );
}

Widget buildPostBlogPreviewCard(
  BuildContext context,
  SnPost post, {
  EdgeInsetsGeometry padding = const EdgeInsets.only(top: 4),
}) {
  final preview = _getBlogLinkPreview(post);
  final uri = Uri.tryParse(preview?.url ?? post.content ?? '');
  final host = uri?.host ?? '';
  final imageUrl = preview?.imageUrl;
  final hasPreviewImage =
      imageUrl != null &&
      imageUrl.isNotEmpty &&
      imageUrl != preview?.faviconUrl;
  final title = post.title?.isNotEmpty ?? false ? post.title! : preview?.title;
  final description = post.description?.isNotEmpty ?? false
      ? post.description!
      : preview?.description;
  final faviconUrl = preview?.faviconUrl;
  final theme = Theme.of(context);

  return Padding(
    padding: padding,
    child: Container(
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: SolRadius.cardRadius,
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // Accent strip
          Container(
            height: 3,
            color: theme.colorScheme.tertiary.withOpacity(0.6),
          ),
          if (hasPreviewImage)
            SizedBox(
              height: 160,
              child: UniversalImage(
                uri: imageUrl,
                fit: BoxFit.cover,
                useFallbackImage: false,
              ),
            ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Text(
                      'postBlog'.tr().toUpperCase(),
                      style: theme.textTheme.labelSmall?.copyWith(
                        letterSpacing: 0.8,
                        color: theme.colorScheme.onSurfaceVariant,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const Spacer(),
                    Icon(
                      Symbols.open_in_new,
                      size: 14,
                      color: theme.colorScheme.onSurfaceVariant.withOpacity(
                        0.6,
                      ),
                    ),
                  ],
                ),
                if (title?.isNotEmpty ?? false) ...[
                  const Gap(8),
                  Text(
                    title!,
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w600,
                      height: 1.3,
                    ),
                  ),
                ],
                if (description?.isNotEmpty ?? false) ...[
                  const Gap(4),
                  Text(
                    description!,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
                if (host.isNotEmpty) ...[
                  const Gap(8),
                  Row(
                    children: [
                      if (faviconUrl?.isNotEmpty ?? false) ...[
                        ClipRRect(
                          borderRadius: BorderRadius.circular(2),
                          child: UniversalImage(
                            uri: faviconUrl!,
                            width: 12,
                            height: 12,
                            fit: BoxFit.cover,
                            useFallbackImage: false,
                          ),
                        ),
                        const Gap(6),
                      ],
                      Expanded(
                        child: Text(
                          host,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant
                                .withOpacity(0.7),
                            fontSize: 11,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    ),
  );
}

class RepliesState {
  final List<ThreadedReplyNode> flatNodes;
  final Map<String, List<ThreadedReplyNode>> childrenByParentId;
  final int totalCount;
  final bool loading;

  RepliesState({
    required this.flatNodes,
    required this.childrenByParentId,
    required this.totalCount,
    required this.loading,
  });

  RepliesState copyWith({
    List<ThreadedReplyNode>? flatNodes,
    Map<String, List<ThreadedReplyNode>>? childrenByParentId,
    int? totalCount,
    bool? loading,
  }) {
    return RepliesState(
      flatNodes: flatNodes ?? this.flatNodes,
      childrenByParentId: childrenByParentId ?? this.childrenByParentId,
      totalCount: totalCount ?? this.totalCount,
      loading: loading ?? this.loading,
    );
  }

  List<ThreadedReplyNode> getChildrenOf(String? parentId) {
    return childrenByParentId[parentId] ?? [];
  }

  bool get hasMore => flatNodes.length < totalCount;
}

class ThreadedReplyNode {
  final SnPost post;
  final int depth;
  final String? parentId;

  const ThreadedReplyNode({
    required this.post,
    required this.depth,
    this.parentId,
  });

  factory ThreadedReplyNode.fromJson(Map<String, dynamic> json) {
    return ThreadedReplyNode(
      post: SnPost.fromJson(json['post'] as Map<String, dynamic>),
      depth: json['depth'] as int? ?? 0,
      parentId: json['parent_id'] as String?,
    );
  }
}

class PostThreadData {
  final List<ThreadedReplyNode> ancestors;
  final ThreadedReplyNode current;
  final List<ThreadedReplyNode> descendants;
  final bool hasMore;

  const PostThreadData({
    required this.ancestors,
    required this.current,
    required this.descendants,
    this.hasMore = false,
  });

  factory PostThreadData.fromJson(Map<String, dynamic> json) {
    return PostThreadData(
      ancestors:
          (json['ancestors'] as List<dynamic>?)
              ?.map(
                (e) => ThreadedReplyNode.fromJson(e as Map<String, dynamic>),
              )
              .toList() ??
          [],
      current: ThreadedReplyNode.fromJson(
        json['current'] as Map<String, dynamic>,
      ),
      descendants:
          (json['descendants'] as List<dynamic>?)
              ?.map(
                (e) => ThreadedReplyNode.fromJson(e as Map<String, dynamic>),
              )
              .toList() ??
          [],
      hasMore: json['has_more'] as bool? ?? false,
    );
  }

  List<ThreadedReplyNode> get allNodes => [
    ...ancestors,
    current,
    ...descendants,
  ];
}

Map<String?, List<ThreadedReplyNode>> buildThreadChildrenMap(
  Iterable<ThreadedReplyNode> nodes, {
  String? hiddenParentId,
  String? hiddenNodeId,
  String? hiddenNodeParentId,
}) {
  final childrenByParentId = <String?, List<ThreadedReplyNode>>{};
  for (final node in nodes) {
    if (node.post.id == hiddenNodeId) continue;
    final parentId = node.parentId == hiddenParentId
        ? hiddenNodeParentId
        : (node.parentId == hiddenNodeId ? hiddenNodeParentId : node.parentId);
    childrenByParentId.putIfAbsent(parentId, () => []).add(node);
  }
  return childrenByParentId;
}

@riverpod
class RepliesNotifier extends _$RepliesNotifier {
  @override
  RepliesState build(String parentId) {
    return RepliesState(
      flatNodes: const [],
      childrenByParentId: const {},
      totalCount: 0,
      loading: false,
    );
  }

  Future<void> fetchMore(int pageSize) async {
    state = state.copyWith(loading: true);

    final client = ref.read(solarNetworkClientProvider);

    final response = await client.dio.get(
      '/sphere/posts/$parentId/replies/threaded',
      queryParameters: {'offset': state.flatNodes.length, 'take': pageSize},
    );

    if (!ref.mounted) return;

    final newNodes = (response.data as List<dynamic>)
        .map((e) => ThreadedReplyNode.fromJson(e as Map<String, dynamic>))
        .toList();

    final newChildrenByParentId = Map<String, List<ThreadedReplyNode>>.from(
      state.childrenByParentId,
    );
    for (final node in newNodes) {
      final parentId = node.parentId;
      if (parentId != null) {
        newChildrenByParentId.putIfAbsent(parentId, () => []);
        newChildrenByParentId[parentId]!.add(node);
      }
    }

    final totalCount =
        int.tryParse(response.headers.value('X-Total') ?? '0') ??
        state.totalCount;

    state = state.copyWith(
      flatNodes: [...state.flatNodes, ...newNodes],
      childrenByParentId: newChildrenByParentId,
      totalCount: totalCount,
      loading: false,
    );
  }
}

@riverpod
Future<SnPost?> postFeaturedReply(Ref ref, String id) async {
  final client = ref.watch(solarNetworkClientProvider);
  try {
    final result = await client.sphere.getPostReplies(
      postId: id,
      take: 1,
      order: 'popularity',
    );
    if (result.items.isEmpty) return null;
    return result.items.first;
  } catch (_) {
    return null;
  }
}

final postRepliesPreviewProvider = FutureProvider.autoDispose
    .family<List<SnPost>, String>((ref, id) async {
      final client = ref.watch(solarNetworkClientProvider);
      final result = await client.sphere.getPostReplies(
        postId: id,
        take: 3,
        order: 'popularity',
      );
      return result.items;
    });

class PostVisibilityHelpers {
  static IconData getVisibilityIcon(int visibility) {
    switch (visibility) {
      case 1:
        return Symbols.group;
      case 2:
        return Symbols.link_off;
      case 3:
        return Symbols.lock;
      case 4:
        return Symbols.favorite;
      case 5:
        return Symbols.public;
      default:
        return Symbols.public;
    }
  }

  static String getVisibilityText(int visibility) {
    switch (visibility) {
      case 1:
        return 'postVisibilityFriends';
      case 2:
        return 'postVisibilityUnlisted';
      case 3:
        return 'postVisibilityPrivate';
      case 4:
        return 'postVisibilityCloseFriends';
      case 5:
        return 'postVisibilityQuitePublic';
      default:
        return 'postVisibilityPublic';
    }
  }
}

class PostReplyPreview extends HookConsumerWidget {
  final SnPost parent;
  final bool isOpenable;
  final bool isCompact;
  final bool isAutoload;
  final double? itemMaxWidth;
  final VoidCallback? onOpen;
  final void Function(String)? onPostTap;
  const PostReplyPreview({
    super.key,
    required this.parent,
    this.isOpenable = false,
    this.isCompact = false,
    this.isAutoload = true,
    this.itemMaxWidth,
    this.onOpen,
    this.onPostTap,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final repliesState = ref.watch(repliesProvider(parent.id));

    useEffect(() {
      if (isAutoload) {
        Future(() async {
          try {
            if (context.mounted) {
              await ref.read(repliesProvider(parent.id).notifier).fetchMore(3);
            }
          } catch (err) {
            showErrorAlert(err);
          }
        });
      }
      return null;
    }, [parent]);

    final previewReplies = isOpenable
        ? null
        : ref.watch(postRepliesPreviewProvider(parent.id));

    Widget buildReplyNode(
      ThreadedReplyNode node,
      double maxWidth, {
      double indent = 24,
    }) {
      final post = node.post;
      final children = repliesState.getChildrenOf(post.id);

      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ConstrainedBox(
            constraints: BoxConstraints(maxWidth: maxWidth),
            child: CompactPostRow(
              post: post,
              onOpen: onOpen,
              onPostTap: onPostTap,
              showRepliesCount: post.repliesCount > children.length,
            ),
          ),
          for (final child in children)
            buildReplyNode(
              child,
              math.max(maxWidth - indent, 200),
              indent: indent,
            ).padding(left: indent),
        ],
      );
    }

    Widget itemBuilder(double maxWidth) {
      final topLevelNodes = repliesState.flatNodes
          .where((n) => n.depth == 0)
          .toList();
      return isOpenable
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final node in topLevelNodes)
                  buildReplyNode(node, maxWidth),
                if (repliesState.loading)
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    spacing: 8,
                    children: [
                      SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(),
                      ),
                      Text('loading').tr(),
                    ],
                  )
                else if (repliesState.hasMore)
                  GestureDetector(
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      spacing: 8,
                      children: [
                        const Icon(Symbols.keyboard_arrow_down, size: 20),
                        Text('repliesLoadMore').tr(),
                      ],
                    ),
                    onTap: () async {
                      try {
                        await ref
                            .read(repliesProvider(parent.id).notifier)
                            .fetchMore(3);
                      } catch (err) {
                        showErrorAlert(err);
                      }
                    },
                  ),
              ],
            )
          : (previewReplies!).map(
              data: (data) => ConstrainedBox(
                constraints: BoxConstraints(maxWidth: maxWidth),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 4,
                  children: [
                    for (final post in data.value)
                      CompactPostRow(
                        post: post,
                        onOpen: onOpen,
                        onPostTap: onPostTap,
                      ),
                    if (parent.repliesCount > data.value.length)
                      Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Text(
                          'repliesCount'.plural(parent.repliesCount),
                          style: Theme.of(context).textTheme.bodySmall,
                        ).opacity(0.8),
                      ),
                  ],
                ),
              ),
              error: (e) => Row(
                spacing: 8,
                children: [
                  const Icon(Symbols.close, size: 18),
                  Text(e.error.toString()),
                ],
              ),
              loading: (_) => Row(
                spacing: 8,
                children: [
                  SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(),
                  ),
                  Text('loading').tr(),
                ],
              ),
            );
    }

    final contentWidget = isCompact
        ? itemBuilder(itemMaxWidth ?? MediaQuery.of(context).size.width)
        : Container(
            constraints: const BoxConstraints(minWidth: .infinity),
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.lg,
              vertical: SolSpace.md,
            ),
            decoration: BoxDecoration(
              color: Theme.of(context).brightness == Brightness.light
                  ? Theme.of(context).colorScheme.surfaceContainer
                  : Theme.of(context).colorScheme.surfaceContainerLowest,
              borderRadius: SolRadius.cardRadius,
              border: Border.all(
                color: Theme.of(context)
                    .colorScheme
                    .outlineVariant
                    .withValues(alpha: 0.35),
              ),
            ),
            child: LayoutBuilder(
              builder: (context, constraints) {
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 4,
                  children: [
                    Text('repliesCount')
                        .plural(parent.repliesCount)
                        .fontSize(15)
                        .bold()
                        .padding(horizontal: 5),
                    SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: itemBuilder(constraints.maxWidth),
                    ),
                  ],
                );
              },
            ),
          );

    return GestureDetector(
      onTap: () {
        final host = SidebarPanelHost.maybeOf(context);
        if (host != null) {
          host.show(
            PostRepliesSheet(
              key: ValueKey('replies-${parent.id}'),
              post: parent,
              onClose: host.clear,
            ),
          );
        } else {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useRootNavigator: true,
            builder: (context) => PostRepliesSheet(post: parent),
          );
        }
      },
      child: contentWidget,
    );
  }
}

/// A single compact inline post row in the reply-preview style: avatar,
/// content (or attachment thumbnails), reaction chips and a reply count.
/// Shared by [PostReplyPreview] and [PostChainedSection] so both surfaces
/// render identical rows.
class CompactPostRow extends ConsumerWidget {
  final SnPost post;
  final VoidCallback? onOpen;
  final void Function(String)? onPostTap;
  final bool showRepliesCount;

  const CompactPostRow({
    super.key,
    required this.post,
    this.onOpen,
    this.onPostTap,
    this.showRepliesCount = true,
  });

  Widget _buildProfilePicture(
    BuildContext context,
    SnPost post, {
    double radius = 16,
  }) {
    // Handle publisher case
    if (post.publisher != null) {
      return ProfilePictureWidget(
        file:
            post.publisher!.picture ?? post.publisher!.account?.profile.picture,
        fallbackName: post.publisher!.nick,
        radius: radius,
      );
    }
    // Fallback
    return ProfilePictureWidget(file: null, radius: radius);
  }

  /// Builds a compact reaction preview for inline display
  Widget _buildCompactReactions(
    BuildContext context,
    WidgetRef ref,
    Map<String, int> reactions,
  ) {
    const maxVisible = 3;
    final sortedReactions = reactions.entries.where((e) => e.value > 0).toList()
      ..sort((a, b) => b.value.compareTo(a.value));
    final visibleReactions = sortedReactions.take(maxVisible).toList();
    final remainingCount = sortedReactions.length - maxVisible;

    if (visibleReactions.isEmpty) return const SizedBox.shrink();

    return Wrap(
      spacing: 4,
      runSpacing: 4,
      children: [
        for (final entry in visibleReactions)
          _buildCompactReactionChip(context, ref, entry.key, entry.value),
        if (remainingCount > 0)
          _buildRemainingReactionsBadge(context, remainingCount),
      ],
    );
  }

  /// Builds a single compact reaction chip
  Widget _buildCompactReactionChip(
    BuildContext context,
    WidgetRef ref,
    String symbol,
    int count,
  ) {
    final theme = Theme.of(context);
    final isCustom = symbol.contains('+');
    final stickerAsync = isCustom
        ? ref.watch(stickerLookupProvider(symbol))
        : null;
    final sticker = stickerAsync?.maybeWhen(
      data: (value) => value,
      orElse: () => null,
    );
    final customName = isCustom
        ? sticker?.name?.trim().isNotEmpty == true
              ? sticker!.name!
              : sticker?.slug ?? symbol
        : null;
    final icon = buildReactionIcon(symbol, 16, iconSize: 12);

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: SolRadius.pillRadius,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 4,
        children: [
          icon,
          if (isCustom)
            Text(
              customName!,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontSize: 11,
                color: theme.colorScheme.onSurfaceVariant,
                height: 1,
              ),
            ),
          Text(
            count.toString(),
            style: TextStyle(
              fontSize: 11,
              fontWeight: FontWeight.w600,
              color: theme.colorScheme.onSurfaceVariant,
              height: 1,
            ),
          ),
        ],
      ),
    );
  }

  /// Builds a badge showing remaining reaction count
  Widget _buildRemainingReactionsBadge(BuildContext context, int count) {
    final theme = Theme.of(context);

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: SolRadius.pillRadius,
      ),
      child: Text(
        '+$count',
        style: TextStyle(
          fontSize: 11,
          fontWeight: FontWeight.w600,
          color: theme.colorScheme.onSurfaceVariant,
          height: 1,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return InkWell(
      onTap: () {
        onOpen?.call();
        if (onPostTap != null) {
          onPostTap!(post.id);
        } else {
          context.router.push(PostDetailRoute(id: post.id));
        }
      },
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 4,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 8,
            children: [
              _buildProfilePicture(context, post, radius: 12).padding(top: 4),
              if (post.content?.isNotEmpty ?? false)
                Expanded(
                  child: MarkdownTextContent(
                    content: resolvePostMarkdown(post),
                    attachments: post.attachments,
                    noMentionChip: post.fediverseUri != null,
                  ).padding(top: 2),
                )
              else if (post.attachments.isNotEmpty)
                Expanded(
                  child: PostAttachmentThumbnails(
                    attachments: post.attachments,
                  ).padding(top: 2),
                )
              else
                Expanded(
                  child: Text(
                    'postHasAttachments',
                    style: const TextStyle(height: 2),
                  ).plural(post.attachments.length).padding(top: 2),
                ),
            ],
          ),
          if (post.reactionsCount.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(left: 32),
              child: _buildCompactReactions(context, ref, post.reactionsCount),
            ),
          if (showRepliesCount && post.repliesCount > 0)
            Padding(
              padding: const EdgeInsets.only(left: 32),
              child: Text(
                'repliesCount',
              ).plural(post.repliesCount).fontSize(12).opacity(0.7),
            ),
        ],
      ),
    );
  }
}

class PostTruncateHint extends StatelessWidget {
  final EdgeInsets? margin;
  final bool withArrow;
  final Color? backgroundColor;

  const PostTruncateHint({
    super.key,
    this.margin,
    this.withArrow = false,
    this.backgroundColor,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: margin ?? EdgeInsets.only(top: 8),
      padding: EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color:
            backgroundColor ??
            Theme.of(context).colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(SolRadius.pill),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.max,
        children: [
          Icon(
            Symbols.more_horiz,
            size: 16,
            color: Theme.of(context).colorScheme.secondary,
          ),
          const Gap(4),
          Expanded(
            child: Text(
              'postTruncated'.tr(),
              style: TextStyle(
                fontSize: 11,
                color: Theme.of(context).colorScheme.secondary,
                fontStyle: FontStyle.italic,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          if (withArrow) ...[
            Icon(
              Symbols.arrow_forward,
              size: 14,
              color: Theme.of(context).colorScheme.secondary,
            ),
          ],
        ],
      ),
    );
  }
}

class ReferencedPostWidget extends HookConsumerWidget {
  final SnPost item;
  final bool isInteractive;
  final EdgeInsets renderingPadding;
  final bool isCollapsible;
  final bool hideOverlay;
  final void Function(String)? onPostTap;
  final ValueChanged<bool>? onCollapsedChanged;

  const ReferencedPostWidget({
    super.key,
    required this.item,
    this.isInteractive = true,
    this.renderingPadding = EdgeInsets.zero,
    this.isCollapsible = true,
    this.hideOverlay = false,
    this.onPostTap,
    this.onCollapsedChanged,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final referencePost = item.repliedPost ?? item.forwardedPost;
    final isGone = item.repliedGone || item.forwardedGone;

    if (referencePost == null) {
      if (!isGone) return const SizedBox.shrink();
      // When the post is gone (deleted), we still show a placeholder
      // but we can't show the PostHeader since referencePost is null
    }

    final isReply = item.repliedPost != null || item.repliedGone;

    // Collapsible state - default to expanded (not collapsed)
    final isCollapsed = useState(false);

    Widget buildContent() {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header row with icon, label and collapse button
          InkWell(
            borderRadius: BorderRadius.circular(SolRadius.xs),
            onTap: isCollapsible
                ? () {
                    final next = !isCollapsed.value;
                    isCollapsed.value = next;
                    onCollapsedChanged?.call(next);
                  }
                : null,
            child: Row(
              children: [
                Icon(
                  isReply ? Symbols.reply : Symbols.forward,
                  size: 16,
                  color: Theme.of(context).colorScheme.secondary,
                ),
                const SizedBox(width: 6),
                Text(
                  isReply ? 'repliedTo'.tr() : 'forwarded'.tr(),
                  style: TextStyle(
                    color: Theme.of(context).colorScheme.secondary,
                    fontWeight: FontWeight.w500,
                    fontSize: 12,
                  ),
                ),
                const Spacer(),
                if (isCollapsible)
                  Icon(
                    isCollapsed.value
                        ? Symbols.keyboard_arrow_down
                        : Symbols.keyboard_arrow_up,
                    size: 20,
                    color: Theme.of(context).colorScheme.secondary,
                  ),
              ],
            ),
          ),
          if (!isCollapsed.value) ...[
            const Gap(8),
            // Only show PostHeader if referencePost is not null
            if (referencePost != null)
              PostHeader(
                item: referencePost,
                isFullPost: false,
                isCompact: true,
                showLowerLine: true,
                renderingPadding: EdgeInsets.zero,
                isInteractive: isInteractive,
                hideOverlay: hideOverlay,
              ),
            if (isGone)
              IntrinsicHeight(
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    SizedBox(
                      width: 32,
                      child: Column(
                        children: [
                          Container(
                            width: 24,
                            height: 24,
                            decoration: BoxDecoration(
                              color: Theme.of(
                                context,
                              ).colorScheme.surfaceContainerHigh,
                              shape: BoxShape.circle,
                            ),
                            alignment: Alignment.center,
                            child: Icon(
                              Symbols.visibility_off,
                              size: 13,
                              color: Theme.of(
                                context,
                              ).colorScheme.onSurfaceVariant,
                            ),
                          ),
                          const Gap(kPostThreadingAvatarGap),
                          Expanded(
                            child: Center(
                              child: Container(
                                width: kPostThreadingLineWidth,
                                constraints: const BoxConstraints(minHeight: 8),
                                decoration: BoxDecoration(
                                  color: postThreadingLineColor(context),
                                  borderRadius: const BorderRadius.vertical(
                                    top: Radius.circular(999),
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    const Gap(12),
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.only(top: 2, bottom: 8),
                        child: Text(
                          'postReferenceUnavailable'.tr(),
                          style: TextStyle(
                            color: Theme.of(
                              context,
                            ).colorScheme.onSurfaceVariant,
                            fontSize: 13,
                            fontStyle: FontStyle.italic,
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              )
            else if (referencePost != null)
              // Use PostHeader for the referenced post with threading line
              IntrinsicHeight(
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    // Threading line column - connects down to current PostHeader
                    SizedBox(
                      width: 32,
                      child: Column(
                        children: [
                          // Line extending down from referenced post's avatar area
                          Expanded(
                            child: SizedBox(
                              width: kPostThreadingLineWidth,
                              child: DecoratedBox(
                                decoration: BoxDecoration(
                                  color: postThreadingLineColor(context),
                                ),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    const Gap(12),
                    // Referenced post content using PostHeader
                    Expanded(
                      child: referencePost.type == 1
                          ? buildPostArticlePreviewCard(context, referencePost)
                          : referencePost.type == 2
                          ? buildPostBlogPreviewCard(context, referencePost)
                          : Builder(
                              builder: (context) {
                                final preview = buildTruncatedPostPreview(
                                  referencePost,
                                );

                                return Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    if (referencePost.title?.isNotEmpty ??
                                        false)
                                      Text(
                                        referencePost.title!,
                                        style: TextStyle(
                                          fontWeight: FontWeight.bold,
                                          fontSize: 13,
                                          color: Theme.of(
                                            context,
                                          ).colorScheme.onSurface,
                                        ),
                                      ).padding(top: 8, bottom: 4),
                                    if (referencePost.description?.isNotEmpty ??
                                        false)
                                      Text(
                                        referencePost.description!,
                                        style: TextStyle(
                                          fontSize: 12,
                                          color: Theme.of(
                                            context,
                                          ).colorScheme.onSurfaceVariant,
                                        ),
                                        maxLines: 2,
                                        overflow: TextOverflow.ellipsis,
                                      ).padding(bottom: 4),
                                    if (referencePost.content?.isNotEmpty ??
                                        false)
                                      MarkdownTextContent(
                                        content: preview.content,
                                        textStyle: const TextStyle(
                                          fontSize: 14,
                                        ),
                                        isSelectable: false,
                                        linesMargin: referencePost.type == 0
                                            ? const EdgeInsets.only(bottom: 4)
                                            : null,
                                        attachments: referencePost.attachments,
                                        noMentionChip:
                                            referencePost.fediverseUri != null,
                                      ).padding(top: 4),
                                    if (preview.isTruncated)
                                      const PostTruncateHint(
                                        margin: EdgeInsets.only(
                                          top: 8,
                                          bottom: 4,
                                        ),
                                      ),
                                    if (referencePost.attachments.isNotEmpty)
                                      CloudFileList(
                                        files: referencePost.attachments,
                                        padding: const EdgeInsets.only(top: 8),
                                        maxHeight: 240,
                                        disableZoomIn: true,
                                      ),
                                  ],
                                );
                              },
                            ),
                    ),
                  ],
                ),
              ),
          ],
        ],
      );
    }

    final content = Padding(
      padding: EdgeInsets.only(
        left: renderingPadding.left,
        right: renderingPadding.right,
        top: 8,
      ),
      child: buildContent(),
    );

    if (!isInteractive || isGone || referencePost == null) {
      return content;
    }

    return GestureDetector(
      onTap: () {
        if (onPostTap != null) {
          onPostTap!(referencePost.id);
        } else {
          context.router.push(PostDetailRoute(id: referencePost.id));
        }
      },
      child: content,
    );
  }
}

/// The post's avatar with the standard tap-to-profile behaviour, shared by
/// [PostHeader] and the chain rail in [PostChainedSection].
class PostAvatar extends StatelessWidget {
  final SnPost item;
  final bool isInteractive;

  const PostAvatar({super.key, required this.item, this.isInteractive = true});

  @override
  Widget build(BuildContext context) {
    final post = item;
    Widget picture;
    if (post.publisher != null) {
      picture = ProfilePictureWidget(
        file:
            post.publisher!.picture ?? post.publisher!.account?.profile.picture,
        fallbackName: post.publisher!.nick,
        radius: 16,
      );
    } else {
      picture = ProfilePictureWidget(file: null, radius: 16);
    }
    final publisher = post.publisher;
    return GestureDetector(
      onTap: isInteractive && publisher != null
          ? () => openPublisherProfile(context, publisher)
          : null,
      child: picture,
    );
  }
}

class PostHeader extends HookConsumerWidget {
  final SnPost item;
  final bool hideAvatar;
  final bool isFullPost;
  final Widget? trailing;
  final bool isInteractive;
  final EdgeInsets renderingPadding;
  final bool isRelativeTime;
  final bool hideOverlay;
  final bool showUpperLine;
  final bool showLowerLine;
  final bool isCompact;

  const PostHeader({
    super.key,
    this.hideAvatar = false,
    required this.item,
    this.isFullPost = false,
    this.trailing,
    this.isInteractive = true,
    this.renderingPadding = EdgeInsets.zero,
    this.isRelativeTime = true,
    this.isCompact = false,
    this.hideOverlay = false,
    this.showUpperLine = false,
    this.showLowerLine = false,
  });

  String _getDisplayName(SnPost post) {
    // Handle publisher case
    if (post.publisher != null) {
      final publisher = post.publisher!;
      if (publisher.realmNick?.trim().isNotEmpty == true) {
        return publisher.realmNick!.trim();
      }
      return publisher.effectiveName;
    }
    return 'unknown'.tr();
  }

  int _getPublisherType(SnPost post) {
    // Handle publisher case
    if (post.publisher != null) {
      return post.publisher!.type;
    }
    return 0; // Default to user type
  }

  bool _hasAccount(SnPost post) {
    return post.publisher?.account != null;
  }

  SnAccount? _getAccount(SnPost post) {
    return post.publisher?.account;
  }

  SnVerificationMark? _getVerification(SnPost post) {
    return post.publisher?.verification;
  }

  SnRealmLabel? _getRealmLabel(SnPost post) {
    return post.publisher?.realmLabel;
  }

  Widget _buildHandleChip(BuildContext context, SnPost post) {
    final theme = Theme.of(context);

    final publisher = post.publisher;
    if (publisher == null) return const SizedBox.shrink();

    return HandleChip(
      handle: publisher.activitypub?.username ?? publisher.name,
      domain: publisher.isFediverse ? publisher.domain : null,
      isRemote: publisher.isFediverse,
      allowCopy: false,
      maxLines: 1,
      textStyle: theme.textTheme.bodySmall?.copyWith(fontSize: 11),
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
      borderRadius: 8,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Column(
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: hideAvatar ? 0 : 12,
          children: [
            // Avatar column with optional line extension
            Column(
              children: [
                if (showUpperLine) ...[
                  SizedBox(
                    width: 32,
                    child: Center(
                      child: Container(
                        width: kPostThreadingLineWidth,
                        height: 12 - kPostThreadingAvatarGap,
                        decoration: BoxDecoration(
                          color: postThreadingLineColor(context),
                          borderRadius: const BorderRadius.vertical(
                            bottom: Radius.circular(999),
                          ),
                        ),
                      ),
                    ),
                  ),
                  const Gap(kPostThreadingAvatarGap),
                ],
                if (!hideAvatar)
                  PostAvatar(item: item, isInteractive: isInteractive),
                if (showLowerLine) ...[
                  const Gap(kPostThreadingAvatarGap),
                  SizedBox(
                    width: 32,
                    child: Center(
                      child: Container(
                        width: kPostThreadingLineWidth,
                        height: 6,
                        decoration: BoxDecoration(
                          color: postThreadingLineColor(context),
                          borderRadius: const BorderRadius.vertical(
                            top: Radius.circular(999),
                          ),
                        ),
                      ),
                    ),
                  ),
                ],
              ],
            ),
            Expanded(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (item.boostedBy != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 4),
                      child: Row(
                        children: [
                          const Icon(Symbols.repeat, size: 14),
                          const Gap(4),
                          ActorPictureWidget(actor: item.boostedBy!, radius: 8),
                          const Gap(4),
                          Text(
                            'boostedBy'.tr(
                              args: ['@${item.boostedBy!.handle}'],
                            ),
                            style: Theme.of(context).textTheme.labelSmall
                                ?.copyWith(
                                  color: Theme.of(
                                    context,
                                  ).colorScheme.onSurfaceVariant,
                                ),
                          ),
                        ],
                      ),
                    ),
                  if (showUpperLine) const Gap(12),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.center,
                    spacing: 4,
                    children: [
                      Flexible(
                        child:
                            (_hasAccount(item) && _getPublisherType(item) == 0)
                            ? AccountName(
                                hideOverlay: hideOverlay,
                                account: _getAccount(item)!,
                                textOverride: _getDisplayName(item),
                                style: TextStyle(fontWeight: FontWeight.bold),
                                hideVerificationMark: true,
                                suffixWidgets: [
                                  if (item.publisher?.isModerateSubscription ??
                                      false)
                                    Tooltip(
                                      message: 'publisherGatekeptHintShort'
                                          .tr(),
                                      child: Icon(
                                        Symbols.lock,
                                        size: 14,
                                        fill: 1,
                                        color: Theme.of(
                                          context,
                                        ).colorScheme.error,
                                      ),
                                    ),
                                ],
                              )
                            : Text(
                                _getDisplayName(item),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ).bold(),
                      ),
                      if (_getRealmLabel(item) != null)
                        RealmLabelWidget(
                          label: _getRealmLabel(item)!,
                          fontSize: 9,
                        ),
                      if (_getVerification(item) != null)
                        VerificationMark(
                          mark: _getVerification(item)!,
                          hideOverlay: hideOverlay,
                        ),
                      if (item.realm == null)
                        Flexible(
                          child: isCompact
                              ? const SizedBox.shrink()
                              : _buildHandleChip(context, item),
                        )
                      else
                        ...([
                          const Icon(Symbols.arrow_right, size: 14),
                          Flexible(
                            child: InkWell(
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                spacing: 5,
                                children: [
                                  Flexible(
                                    child: Text(
                                      item.realm!.name,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                  ),
                                  ProfilePictureWidget(
                                    file: item.realm!.picture,
                                    fallbackIcon: Symbols.group,
                                    radius: 9,
                                  ),
                                ],
                              ),
                              onTap: () {
                                context.router.push(
                                  RealmDetailRoute(slug: item.realm!.slug),
                                );
                              },
                            ),
                          ),
                        ]),
                    ],
                  ),
                  Text(
                    !isFullPost && isRelativeTime
                        ? (item.publishedAt ?? item.createdAt)?.formatRelative(
                                context,
                              ) ??
                              ''
                        : (item.publishedAt ?? item.createdAt)
                                  ?.formatSystem() ??
                              '',
                  ).fontSize(10),
                ],
              ),
            ),
            ?trailing,
          ],
        ),
      ],
    ).padding(
      left: renderingPadding.left,
      right: renderingPadding.right,
      bottom: showLowerLine ? 0 : 4,
    );
  }
}

class FullBleedSingleAttachment extends ConsumerWidget {
  final IDisplayableCloudFile file;
  final SnPost? sourcePost;
  final EdgeInsets padding;
  final VoidCallback? onTap;
  final double? bottomRadius;
  final double? borderRadius;

  const FullBleedSingleAttachment({
    super.key,
    required this.file,
    this.sourcePost,
    this.padding = EdgeInsets.zero,
    this.onTap,
    this.bottomRadius,
    this.borderRadius,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);

    final isImage = file.mimeType.startsWith('image');
    final isVideo = file.mimeType.startsWith('video');
    final isVisualMedia = isImage || isVideo;

    // Non-visual files (audio, text, PDF, archives, folders) should render at
    // their natural card height instead of being trapped in a square black box.
    if (!isVisualMedia) {
      Widget card = InkWell(
        borderRadius: borderRadius != null
            ? BorderRadius.circular(borderRadius!)
            : null,
        onTap: onTap,
        child: CloudFileWidget(
          item: file,
          useInternalGate: false,
          sourcePost: sourcePost,
        ),
      );
      if (borderRadius != null) {
        card = ClipRRect(
          borderRadius: BorderRadius.circular(borderRadius!),
          child: card,
        );
      } else if (bottomRadius != null) {
        card = ClipRRect(
          borderRadius: BorderRadius.vertical(
            bottom: Radius.circular(bottomRadius!),
          ),
          child: card,
        );
      }
      return Padding(padding: padding, child: card);
    }

    // Same source CloudFileWidget relies on: server-side width/height analysis
    // stored in file meta. Falls back to 1.0 (square) when not analyzed.
    final ratio = (file.ratio ?? 1.0).clamp(0.1, 10.0);
    final maxHeight = ratio > 1.0 ? 300.0 : 380.0;

    Widget backdrop;
    if (isImage && file.blurhash?.isNotEmpty == true) {
      backdrop = BlurHash(hash: file.blurhash!);
    } else if (isImage) {
      backdrop = Stack(
        fit: StackFit.expand,
        children: [
          CloudFileWidget(
            item: file,
            fit: BoxFit.cover,
            noBlurhash: true,
            useInternalGate: false,
          ),
          BackdropFilter(
            filter: ImageFilter.blur(sigmaX: 50, sigmaY: 50),
            child: Container(color: Colors.black38),
          ),
        ],
      );
    } else {
      final thumbnailUri = cloudFileUrl(
        serverUrl: serverUrl,
        id: file.id,
        storageUrl: file.storageUrl,
        thumbnail: true,
      );
      backdrop = Stack(
        fit: StackFit.expand,
        children: [
          UniversalImage(uri: thumbnailUri, fit: BoxFit.cover),
          BackdropFilter(
            filter: ImageFilter.blur(sigmaX: 50, sigmaY: 50),
            child: Container(color: Colors.black38),
          ),
        ],
      );
    }

    final foreground = AspectRatio(
      aspectRatio: ratio,
      child: CloudFileWidget(
        item: file,
        fit: BoxFit.contain,
        noBlurhash: isImage,
        useInternalGate: false,
        handleVideoTap: false,
        sourcePost: sourcePost,
        heroTag: 'post-attachment-${file.id}',
      ),
    );

    Widget result = ConstrainedBox(
      constraints: BoxConstraints(maxHeight: maxHeight),
      child: ClipRect(
        child: SizedBox(
          width: double.infinity,
          child: InkWell(
            onTap: onTap,
            child: Stack(
              fit: StackFit.passthrough,
              clipBehavior: Clip.hardEdge,
              children: [
                Positioned.fill(child: backdrop),
                foreground,
              ],
            ),
          ),
        ),
      ),
    );
    if (borderRadius != null) {
      result = ClipRRect(
        borderRadius: BorderRadius.circular(borderRadius!),
        child: result,
      );
    } else if (bottomRadius != null) {
      result = ClipRRect(
        borderRadius: BorderRadius.vertical(
          bottom: Radius.circular(bottomRadius!),
        ),
        child: result,
      );
    }
    return Padding(padding: padding, child: result);
  }
}

class PostBody extends ConsumerWidget {
  final SnPost item;
  final bool isFullPost;
  final bool isTextSelectable;
  final Widget? translationSection;
  final bool isInteractive;
  final EdgeInsets renderingPadding;
  final bool isRelativeTime;
  final bool hideOverlay;
  final bool hideAttachments;
  final double? textScale;
  final Widget? forwardedCard;
  final bool useContainedAttachments;
  final bool hideTitle;
  final bool hideDescription;
  final MarkdownHeadingRegistry? headingAnchors;
  const PostBody({
    super.key,
    required this.item,
    this.isFullPost = false,
    this.isTextSelectable = true,
    this.translationSection,
    this.isInteractive = true,
    this.renderingPadding = EdgeInsets.zero,
    this.isRelativeTime = true,
    this.hideOverlay = false,
    this.hideAttachments = false,
    this.textScale,
    this.forwardedCard,
    this.useContainedAttachments = true,
    this.hideTitle = false,
    this.hideDescription = false,
    this.headingAnchors,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final metadataChildren = <Widget>[];
    final visibleEmbeds = _getVisibleEmbeds(item);
    final useCompactArticlePreview =
        item.type == 1 && (!isFullPost || item.forwardedPostId != null);
    final useCompactBlogPreview =
        item.type == 2 && (!isFullPost || item.forwardedPostId != null);
    final resolvedContent = resolvePostMarkdown(item);
    final shouldClampRegularBody =
        !isFullPost &&
        item.type == 0 &&
        (item.content?.isNotEmpty ?? false) &&
        _shouldClampRegularPostBody(resolvedContent);
    final previewContent = shouldClampRegularBody
        ? _truncateRegularPostBody(resolvedContent)
        : (item.isTruncated ? '$resolvedContent...' : resolvedContent);
    final baseTextStyle = TextStyle(
      fontSize:
          Theme.of(context).textTheme.bodyMedium!.fontSize! * (textScale ?? 1),
    );
    // The attachment carousel splits its gutter: `CarouselView` wraps every
    // card, so half of [CloudFileList.itemGap] goes to the view and the rest of
    // the body gutter is inset outside the viewport. Handing over the full
    // gutter therefore lines the leading image up with the body text while two
    // images sit [CloudFileList.itemGap] apart.

    if (item.debugRank != null && kDebugMode) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.rule, size: 16),
            Text('Rank: ${item.debugRank}').fontSize(13),
          ],
        ),
      );
    }
    if (item.pinMode != null) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.push_pin, size: 16),
            Text('pinnedPost'.tr()).fontSize(13),
          ],
        ),
      );
    }
    if (item.tags.isNotEmpty) {
      metadataChildren.add(
        Wrap(
          runAlignment: WrapAlignment.center,
          spacing: 8,
          children: [
            const Icon(Symbols.label, size: 16).padding(top: 2),
            for (final tag in isFullPost ? item.tags : item.tags.take(3))
              InkWell(
                onTap: isInteractive
                    ? () {
                        context.router.push(
                          PostCategoryDetailRoute(
                            slug: tag.slug,
                            isCategory: false,
                          ),
                        );
                      }
                    : null,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    if (tag.isProtected) ...[
                      const Icon(Symbols.lock, size: 14),
                      const Gap(2),
                    ],
                    Text('#${tag.name ?? tag.slug}'),
                  ],
                ),
              ),
            if (!isFullPost && item.tags.length > 3)
              Text('+${item.tags.length - 3}').opacity(0.6),
          ],
        ),
      );
    }
    if (item.categories.isNotEmpty) {
      metadataChildren.add(
        Wrap(
          runAlignment: WrapAlignment.center,
          spacing: 8,
          children: [
            const Icon(Symbols.category, size: 16).padding(top: 2),
            for (final category
                in isFullPost ? item.categories : item.categories.take(2))
              InkWell(
                onTap: isInteractive
                    ? () {
                        context.router.push(
                          PostCategoryDetailRoute(
                            slug: category.slug,
                            isCategory: true,
                          ),
                        );
                      }
                    : null,
                child: Text(category.categoryTranslationKey.tr()),
              ),
            if (!isFullPost && item.categories.length > 2)
              Text('+${item.categories.length - 2}').opacity(0.6),
          ],
        ),
      );
    }
    if (item.editedAt != null) {
      final text = Text(
        'editedAt'.tr(
          args: [
            !isFullPost && isRelativeTime
                ? item.editedAt!.formatRelative(context)
                : item.editedAt!.formatSystem(),
          ],
        ),
      ).fontSize(13);

      metadataChildren.add(
        Row(
          spacing: 8,
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [const Icon(Symbols.edit, size: 16), text],
        ),
      );
    }
    if (item.visibility != 0) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.visibility_lock, size: 16),
            Text(
              PostVisibilityHelpers.getVisibilityText(item.visibility).tr(),
            ).fontSize(13),
          ],
        ),
      );
    }
    if (item.awardedScore != 0) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.emoji_events, size: 16),
            Text(
              'awardPoints'.tr(args: [item.awardedScore.toString()]),
            ).fontSize(13),
          ],
        ),
      );
    }
    if (item.viewsTotal != 0 && isFullPost) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.visibility, size: 16),
            Text(
              'postViewsCount'.tr(args: [item.viewsTotal.toString()]),
            ).fontSize(13),
          ],
        ),
      );
    }
    if (item.featuredRecords.isNotEmpty) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.highlight, size: 16),
            Text(
              'postFeaturedOn'.tr(
                args: [
                  item.featuredRecords
                      .map((e) => e.featuredAt ?? e.createdAt)
                      .map((e) => e.formatCustom("yyyy/MM/dd"))
                      .join(','),
                ],
              ),
            ).fontSize(13),
          ],
        ),
      );
    }
    if (item.fediverseUri != null) {
      metadataChildren.add(
        Row(
          spacing: 8,
          children: [
            const Icon(Symbols.globe, size: 16),
            Text('fediversePostDescribe'.tr()).fontSize(13),
            if (!item.isCached) Text('Uncached'),
          ],
        ),
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (useCompactArticlePreview)
          Padding(
            padding: EdgeInsets.only(
              top: 4,
              left: renderingPadding.left,
              right: renderingPadding.right,
            ),
            child: buildPostArticlePreviewCard(
              context,
              item,
              padding: EdgeInsets.zero,
            ),
          )
        else if (useCompactBlogPreview)
          Padding(
            padding: EdgeInsets.only(
              top: 4,
              left: renderingPadding.left,
              right: renderingPadding.right,
            ),
            child: buildPostBlogPreviewCard(
              context,
              item,
              padding: EdgeInsets.zero,
            ),
          )
        else if ((item.content?.isNotEmpty ?? false) ||
            (item.title?.isNotEmpty ?? false) ||
            (item.description?.isNotEmpty ?? false))
          Padding(
            padding: EdgeInsets.only(
              left: renderingPadding.left,
              right: renderingPadding.right,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if ((!hideTitle || !hideDescription) &&
                    ((item.title?.isNotEmpty ?? false) ||
                        (item.description?.isNotEmpty ?? false)))
                  Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (!hideTitle && (item.title?.isNotEmpty ?? false))
                        Text(
                          item.title!,
                          style: Theme.of(context).textTheme.titleMedium!
                              .copyWith(
                                fontWeight: item.type == 2 && isFullPost
                                    ? FontWeight.w600
                                    : FontWeight.bold,
                                height: 1.3,
                              ),
                        ),
                      if (!hideDescription &&
                          (item.description?.isNotEmpty ?? false))
                        Text(
                          item.description!,
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(
                                color: item.type == 2 && isFullPost
                                    ? Theme.of(
                                        context,
                                      ).colorScheme.onSurfaceVariant
                                    : null,
                              ),
                        ),
                    ],
                  ).padding(bottom: item.type == 2 && isFullPost ? 12 : 4),
                MarkdownTextContent(
                  linesMargin: item.type == 1 && !useCompactArticlePreview
                      ? const EdgeInsets.symmetric(vertical: 8)
                      : item.type == 2 && isFullPost
                      ? const EdgeInsets.symmetric(vertical: 6)
                      : const EdgeInsets.symmetric(vertical: 4),
                  textStyle: baseTextStyle,
                  content: previewContent,
                  isSelectable: isTextSelectable,
                  attachments: item.attachments,
                  noMentionChip: item.fediverseUri != null,
                  headingAnchors: headingAnchors,
                  // The post body is where a shared post link lands, so a link
                  // standing on its own line becomes the post it points at.
                  embedPostLinks: true,
                ),
                ?translationSection,
              ],
            ),
          ),
        if ((item.isTruncated && item.type != 1 && item.type != 2) ||
            shouldClampRegularBody)
          PostTruncateHint(
            withArrow: isInteractive,
            margin: EdgeInsets.only(
              top: 8,
              bottom: 4,
              left: renderingPadding.left,
              right: renderingPadding.right,
            ),
          ),
        if (item.attachments.isNotEmpty &&
            item.type != 1 &&
            item.type != 2 &&
            !hideAttachments)
          item.attachments.length == 1
              ? FullBleedSingleAttachment(
                  file: item.attachments.first,
                  sourcePost: item,
                  padding: useContainedAttachments
                      ? EdgeInsets.fromLTRB(
                          renderingPadding.left,
                          8,
                          renderingPadding.right,
                          8,
                        )
                      : const EdgeInsets.symmetric(vertical: 8),
                  borderRadius: useContainedAttachments ? 16 : null,
                  onTap: () {
                    final file = item.attachments.first;
                    final isImage = file.mimeType.startsWith('image');
                    final isVideo = file.mimeType.startsWith('video');
                    final opensInLightbox = isImage || isVideo;
                    if (opensInLightbox) {
                      context.pushTransparentRoute(
                        CloudFileLightbox(
                          items: [file],
                          initialIndex: 0,
                          heroTag: 'post-attachment-${file.id}',
                          sourcePost: item,
                        ),
                        rootNavigator: true,
                      );
                    } else {
                      context.router.push(
                        FileDetailRoute(id: file.id, sourcePost: item),
                      );
                    }
                  },
                )
              : CloudFileList(
                  files: item.attachments,
                  sourcePost: item,
                  isColumn: !isInteractive,
                  isFullBleed: !useContainedAttachments,
                  padding: EdgeInsets.fromLTRB(
                    useContainedAttachments ? renderingPadding.left : 0,
                    8,
                    useContainedAttachments ? renderingPadding.right : 0,
                    8,
                  ),
                  itemGap: useContainedAttachments
                      ? kAttachmentCarouselGap
                      : null,
                  borderRadius: useContainedAttachments ? 16 : 8,
                ),
        if (forwardedCard != null)
          forwardedCard!.padding(
            left: renderingPadding.left,
            right: renderingPadding.right,
          ),
        if (metadataChildren.isNotEmpty)
          Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 2,
            children: metadataChildren,
          ).padding(
            left: renderingPadding.left + kPostMetadataInsetNudge,
            right: renderingPadding.right + kPostMetadataInsetNudge,
            top: 4,
          ),
        if (visibleEmbeds.isNotEmpty)
          EmbedListWidget(
            embeds: visibleEmbeds,
            isInteractive: isInteractive,
            isFullPost: isFullPost,
            renderingPadding: renderingPadding,
          ),
      ],
    );
  }
}
