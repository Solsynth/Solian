import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/widgets/chat_room_list_tile.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/posts/pods/post_list.dart';
import 'package:island/posts/widgets/compose/post_list.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/widgets/realm_identity_widgets.dart';
import 'package:island/realms/widgets/realm_join_bar.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/measure_height.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:styled_widget/styled_widget.dart';

/// Read-only preview for a realm the user has not joined yet.
///
/// Public realms show the realm overview, public chat rooms, and public posts
/// with a floating glass [RealmJoinBar] at the bottom (matching
/// `PublicRoomPreview` in chat). Private realms show the overview card and a
/// compact locked empty state above the join bar.
class RealmUnjoinedPreview extends HookConsumerWidget {
  final SnRealm realm;
  final String slug;

  const RealmUnjoinedPreview({
    super.key,
    required this.realm,
    required this.slug,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final bottomChromeHeight = useState(88.0);
    final wide = isWideScreen(context);
    final realmChatRooms = realm.isPublic
        ? ref.watch(realmChatRoomsProvider(slug))
        : const AsyncValue<List<SnChatRoom>>.data([]);

    Widget buildPublicChatRoomsCard() {
      return realmChatRooms.when(
        loading: () => const SizedBox.shrink(),
        error: (_, _) => const SizedBox.shrink(),
        data: (rooms) {
          if (rooms.isEmpty) return const SizedBox.shrink();
          return Card(
            margin: EdgeInsets.zero,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  'chatTabGroup',
                ).tr().bold().padding(horizontal: 20, top: 12, bottom: 4),
                for (final room in rooms)
                  ChatRoomListTile(
                    room: room,
                    showPublicBadge: true,
                    onTap: () =>
                        context.router.navigate(ChatRoomRoute(id: room.id)),
                  ),
              ],
            ),
          );
        },
      );
    }

    Widget content;
    if (!realm.isPublic) {
      content = ListView(
        padding: EdgeInsets.fromLTRB(
          wide ? 24 : 12,
          12,
          wide ? 24 : 12,
          bottomChromeHeight.value + 16,
        ),
        children: [
          Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 680),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  RealmBasisCard(
                    data: realm,
                    slug: slug,
                    showJoinButton: false,
                  ),
                  const Gap(24),
                  EmptyState(
                    compact: true,
                    icon: realm.isCommunity ? Symbols.group_add : Symbols.lock,
                    title: 'realmNotJoined'.tr(),
                    description: realm.isCommunity
                        ? 'realmJoinPrivateHint'.tr()
                        : 'realmJoinInviteOnlyHint'.tr(),
                  ),
                ],
              ),
            ),
          ),
        ],
      );
    } else if (wide) {
      content = Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const SizedBox(width: 12),
          Flexible(
            flex: 3,
            child: Card(
              shape: const RoundedRectangleBorder(
                borderRadius: BorderRadius.only(
                  topLeft: Radius.circular(8),
                  topRight: Radius.circular(8),
                ),
              ),
              margin: const EdgeInsets.fromLTRB(0, 8, 0, 0),
              child: CustomScrollView(
                slivers: [
                  const SliverGap(12),
                  SliverToBoxAdapter(
                    child: RealmPinnedPostsCard(
                      realmSlug: slug,
                    ).padding(horizontal: 8),
                  ),
                  SliverPostList(
                    query: PostListQuery(realm: slug, pinned: false),
                    flush: true,
                  ),
                  SliverToBoxAdapter(
                    child: SizedBox(height: bottomChromeHeight.value + 12),
                  ),
                ],
              ),
            ),
          ),
          const Gap(8),
          Flexible(
            flex: 2,
            child: ListView(
              padding: EdgeInsets.only(
                top: 8,
                bottom: bottomChromeHeight.value + 12,
              ),
              children: [
                RealmBasisCard(data: realm, slug: slug, showJoinButton: false),
                const Gap(8),
                buildPublicChatRoomsCard(),
              ],
            ),
          ),
          const SizedBox(width: 12),
        ],
      );
    } else {
      content = CustomScrollView(
        slivers: [
          SliverAppBar(
            pinned: true,
            leading: AutoLeadingButton(),
            title: Text(realm.name),
          ),
          const SliverGap(12),
          SliverToBoxAdapter(
            child: RealmBasisCard(
              data: realm,
              slug: slug,
              showJoinButton: false,
            ).padding(horizontal: 12),
          ),
          SliverToBoxAdapter(
            child: buildPublicChatRoomsCard().padding(horizontal: 12, top: 12),
          ),
          SliverToBoxAdapter(
            child: RealmPinnedPostsCard(realmSlug: slug).padding(top: 8),
          ),
          SliverPostList(query: PostListQuery(realm: slug, pinned: false)),
          SliverToBoxAdapter(
            child: SizedBox(height: bottomChromeHeight.value + 12),
          ),
        ],
      );
    }

    return Stack(
      children: [
        Positioned.fill(child: content),
        Positioned(
          left: 0,
          right: 0,
          bottom: 0,
          child: MeasureHeight(
            onHeight: (height) => bottomChromeHeight.value = height,
            child: RealmJoinBar(realm: realm),
          ),
        ),
      ],
    );
  }
}
