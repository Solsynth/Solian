import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart';
import 'package:gap/gap.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

import 'post_item.dart';
import 'post_shared.dart';

/// Renders a chain head's children as one continuous Twitter-style thread.
/// The parent [PostItem] owns the rail leaving its avatar; this section
/// continues it through every child avatar and ends at the last one.
///
/// Every child row carries its own trailing [kChainedRowGap]; the rail is
/// drawn across the full row (content plus gap) so it never breaks between
/// children.
///
/// Chains longer than [collapseThreshold] children are collapsed to the first
/// three, followed by a "show more" row that expands the rest on tap. The
/// expand row carries the terminal rail stub, so the thread reads as one
/// connected column in both states.
///
/// Children are hydrated by the server ordered by `PublishedAt` ascending;
/// chained posts never render as standalone list items.
class PostChainedSection extends StatefulWidget {
  final SnPost head;
  final void Function(String)? onPostTap;

  /// Members rendered under [head]. Defaults to [head.chainedPosts]; the detail
  /// screen passes the members that follow a chained post it opened on its own,
  /// so the same rail continues below it.
  final List<SnPost>? children;

  /// Chained children rendered before the rest collapse behind the
  /// "show more" row.
  static const int collapseThreshold = 3;

  const PostChainedSection({
    super.key,
    required this.head,
    this.children,
    this.onPostTap,
  });

  List<SnPost> get members => children ?? head.chainedPosts;

  @override
  State<PostChainedSection> createState() => _PostChainedSectionState();
}

class _PostChainedSectionState extends State<PostChainedSection> {
  bool _expanded = false;

  @override
  void didUpdateWidget(PostChainedSection oldWidget) {
    super.didUpdateWidget(oldWidget);
    // Recycled list elements must not leak another post's expanded state.
    if (oldWidget.head.id != widget.head.id ||
        oldWidget.members.length != widget.members.length) {
      _expanded = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final children = widget.members;
    if (children.isEmpty) return const SizedBox.shrink();
    final lineColor = postThreadingLineColor(context);

    final hiddenCount = children.length > PostChainedSection.collapseThreshold
        ? children.length - PostChainedSection.collapseThreshold
        : 0;
    final collapsed = hiddenCount > 0 && !_expanded;
    final visibleCount = collapsed
        ? PostChainedSection.collapseThreshold
        : children.length;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var index = 0; index < visibleCount; index++)
          _ChainedPostRow(
            post: children[index],
            // When collapsed the expand row is the thread's end, not this row.
            isLast: !collapsed && index == children.length - 1,
            lineColor: lineColor,
            onPostTap: widget.onPostTap,
          ),
        if (collapsed)
          _ChainedExpandRow(
            hiddenCount: hiddenCount,
            lineColor: lineColor,
            onTap: () => setState(() => _expanded = true),
          ),
      ],
    );
  }
}

class _ChainedPostRow extends StatelessWidget {
  final SnPost post;
  final bool isLast;
  final bool connectToBottom;
  final Color lineColor;
  final void Function(String)? onPostTap;

  const _ChainedPostRow({
    required this.post,
    required this.isLast,
    this.connectToBottom = false,
    required this.lineColor,
    this.onPostTap,
  });

  @override
  Widget build(BuildContext context) {
    // The rail is painted cleanly between avatars (never behind them), with a
    // uniform breathing gap below each avatar and above the next. When
    // [connectToBottom] is true (last row of a preceding chain), the bottom
    // edge stays square so it joins the host PostHeader's upper rail seamlessly.
    return Stack(
      children: [
        if (!isLast)
          Positioned(
            left: 16 - (kPostThreadingLineWidth / 2),
            top: 32 + kPostThreadingAvatarGap,
            bottom: connectToBottom ? 0 : kPostThreadingAvatarGap,
            child: Container(
              width: kPostThreadingLineWidth,
              decoration: BoxDecoration(
                color: lineColor,
                borderRadius: connectToBottom
                    ? const BorderRadius.vertical(top: Radius.circular(999))
                    : BorderRadius.circular(999),
              ),
            ),
          ),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              width: 32,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  PostAvatar(item: post),
                  if (!isLast) const Gap(kChainedRowGap),
                ],
              ),
            ),
            const Gap(12),
            Expanded(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  PostActionableItem(
                    item: post,
                    isShowReference: false,
                    padding: EdgeInsets.zero,
                    hideAvatar: true,
                    onPostTap: onPostTap,
                  ),
                  if (!isLast) const Gap(kChainedRowGap),
                ],
              ),
            ),
          ],
        ),
      ],
    );
  }
}

/// Row shown when a chain is collapsed: carries a 3-dot ellipsis rail and a
/// tappable "show N more" control that expands the remaining members.
class _ChainedExpandRow extends StatelessWidget {
  final int hiddenCount;
  final Color lineColor;
  final VoidCallback onTap;
  final bool expandsUpward;

  const _ChainedExpandRow({
    required this.hiddenCount,
    required this.lineColor,
    required this.onTap,
    this.expandsUpward = false,
  });

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        SizedBox(
          width: 32,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            spacing: 4,
            children: [
              for (var i = 0; i < 3; i++)
                Container(
                  width: 3,
                  height: 3,
                  decoration: BoxDecoration(
                    color: lineColor,
                    shape: BoxShape.circle,
                  ),
                ),
            ],
          ),
        ),
        const Gap(12),
        Expanded(
          child: Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              onPressed: onTap,
              style: const ButtonStyle(
                visualDensity: VisualDensity(horizontal: 0, vertical: -2),
                padding: WidgetStatePropertyAll(
                  EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                ),
              ),
              icon: Icon(
                expandsUpward ? Symbols.expand_less : Symbols.expand_more,
                size: 18,
              ),
              label: Text('showMoreChainedPosts'.plural(hiddenCount)),
            ),
          ),
        ),
      ],
    );
  }
}

/// The chain members that precede a post, rendered in the same rail language as
/// [PostChainedSection] so a chained post opened on its own still shows what it
/// continues from. The head comes first and the rail of the last row runs to its
/// bottom edge, leaving the host post to connect it to its own avatar.
///
/// Long preambles collapse the way chains collapse members, keeping the rows
/// closest to the post.
class PostChainPrecedingSection extends StatefulWidget {
  final List<SnPost> posts;
  final void Function(String)? onPostTap;

  static const int collapseThreshold = 3;

  const PostChainPrecedingSection({
    super.key,
    required this.posts,
    this.onPostTap,
  });

  @override
  State<PostChainPrecedingSection> createState() =>
      _PostChainPrecedingSectionState();
}

class _PostChainPrecedingSectionState extends State<PostChainPrecedingSection> {
  bool _expanded = false;

  @override
  void didUpdateWidget(PostChainPrecedingSection oldWidget) {
    super.didUpdateWidget(oldWidget);
    // Recycled elements must not leak another chain's expanded state.
    if (oldWidget.posts.length != widget.posts.length ||
        (widget.posts.isNotEmpty &&
            oldWidget.posts.isNotEmpty &&
            oldWidget.posts.last.id != widget.posts.last.id)) {
      _expanded = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    if (widget.posts.isEmpty) return const SizedBox.shrink();
    final lineColor = postThreadingLineColor(context);

    final hiddenCount =
        widget.posts.length > PostChainPrecedingSection.collapseThreshold
        ? widget.posts.length - PostChainPrecedingSection.collapseThreshold
        : 0;
    final collapsed = hiddenCount > 0 && !_expanded;
    final firstVisible = collapsed ? hiddenCount : 0;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (collapsed)
          _ChainedExpandRow(
            hiddenCount: hiddenCount,
            lineColor: lineColor,
            expandsUpward: true,
            onTap: () => setState(() => _expanded = true),
          ),
        for (var index = firstVisible; index < widget.posts.length; index++)
          _ChainedPostRow(
            // The rail never ends here: the post below continues it.
            post: widget.posts[index],
            isLast: false,
            connectToBottom: index == widget.posts.length - 1,
            lineColor: lineColor,
            onPostTap: widget.onPostTap,
          ),
      ],
    );
  }
}
