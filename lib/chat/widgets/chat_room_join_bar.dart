import 'package:collection/collection.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/pods/chat_room.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/pill_surface.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// The join affordance for a chat room the current user has not joined.
///
/// When [floating] is true (the default, used at the bottom of a chat room),
/// it renders inside the same floating glass [PillSurface] capsule and margins
/// as [ChatInput], so unjoined rooms align visually with joined rooms.
///
/// When [floating] is false (used inline inside cards such as
/// [ChatDetailScreen]), it renders as a compact inset pill without bottom
/// safe-area margins.
///
/// Realm-linked rooms require a realm membership first: the bar explains that
/// and offers to join the realm, chaining into the chat join after.
/// Non-community rooms cannot be self-joined at all and say so instead.
class ChatRoomJoinBar extends HookConsumerWidget {
  final SnChatRoom room;
  final VoidCallback? onJoined;
  final bool floating;

  const ChatRoomJoinBar({
    super.key,
    required this.room,
    this.onJoined,
    this.floating = true,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final identity = ref.watch(chatRoomIdentityProvider(room.id));
    final joinedRealms = ref.watch(realmsJoinedProvider);

    final joinedRealm = room.realmId == null
        ? null
        : joinedRealms.value?.firstWhereOrNull(
            (realm) => realm.id == room.realmId,
          );
    final linkedRealm = joinedRealm ?? room.realm;
    final needsRealmJoin = room.realmId != null && joinedRealm == null;
    final inviteOnly = !room.isCommunity;

    Future<void> joinRoom() async {
      showLoadingModal(context);
      try {
        final apiClient = ref.read(apiClientProvider);
        await apiClient.post('/messager/chat/${room.id}/members/me');
        ref.invalidate(chatRoomIdentityProvider(room.id));
        ref.invalidate(chatRoomProvider(room.id));
        ref.invalidate(chatRoomJoinedProvider);
        if (context.mounted) showSnackBar('chatJoinSuccess'.tr());
        onJoined?.call();
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      } finally {
        if (context.mounted) hideLoadingModal(context);
      }
    }

    Future<void> joinRealmThenRoom() async {
      final realmSlug = linkedRealm?.slug;
      if (realmSlug == null || realmSlug.isEmpty) return;
      showLoadingModal(context);
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.joinRealm(realmSlug);
        ref.invalidate(realmsJoinedProvider);
        if (context.mounted) hideLoadingModal(context);
        await joinRoom();
      } catch (err) {
        if (context.mounted) {
          hideLoadingModal(context);
          showErrorAlert(err);
        }
      }
    }

    if (identity.value != null || identity.isLoading) {
      return const SizedBox.shrink();
    }

    final realmName = linkedRealm?.name.isNotEmpty == true
        ? linkedRealm!.name
        : linkedRealm?.slug ?? '';

    final hintText = inviteOnly
        ? 'chatJoinInviteOnlyHint'.tr()
        : needsRealmJoin
        ? 'chatJoinRealmRequiredHint'.tr(namedArgs: {'realm': realmName})
        : 'chatJoinHint'.tr();

    final row = Row(
      children: [
        _JoinBadge(
          picture: needsRealmJoin ? linkedRealm?.picture : room.picture,
          icon: inviteOnly
              ? Symbols.lock
              : needsRealmJoin
              ? Symbols.public
              : Symbols.group,
        ),
        const Gap(10),
        Expanded(
          child: Text(
            hintText,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.bodySmall?.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        if (!inviteOnly) ...[
          const Gap(10),
          FilledButton.icon(
            onPressed: needsRealmJoin
                ? (linkedRealm?.slug.isNotEmpty == true
                      ? joinRealmThenRoom
                      : null)
                : joinRoom,
            style: FilledButton.styleFrom(
              visualDensity: VisualDensity.compact,
              minimumSize: const Size(0, 40),
              padding: const EdgeInsets.symmetric(horizontal: 14),
              shape: const StadiumBorder(),
            ),
            icon: const Icon(Symbols.add, size: 18),
            label: Text(
              needsRealmJoin ? 'chatJoinRealmAndChat'.tr() : 'chatJoin'.tr(),
            ),
          ),
        ] else
          const Gap(8),
      ],
    );

    if (!floating) {
      return Container(
        margin: const EdgeInsets.only(top: 12),
        padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 8),
        decoration: BoxDecoration(
          color: colorScheme.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(28),
          border: Border.all(
            color: colorScheme.outlineVariant.withValues(alpha: 0.45),
          ),
        ),
        child: row,
      );
    }

    // Match ChatInput's floating pill geometry and margins so the bottom bar
    // sits in the exact same slot before and after joining a room.
    final double horizontalMargin = isWideScreen(context) ? 8 : 16;
    final double bottomMargin = 16 + MediaQuery.paddingOf(context).bottom;

    return Container(
      margin: EdgeInsets.only(
        top: 10,
        left: horizontalMargin,
        right: horizontalMargin,
        bottom: bottomMargin,
      ),
      child: PillSurface(
        radius: BorderRadius.circular(32),
        contentPadding: const EdgeInsets.symmetric(vertical: 6, horizontal: 8),
        child: row,
      ),
    );
  }
}

class _JoinBadge extends StatelessWidget {
  final IDisplayableCloudFile? picture;
  final IconData icon;

  const _JoinBadge({required this.icon, this.picture});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final file = picture;
    return Container(
      width: 40,
      height: 40,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: theme.colorScheme.secondaryContainer,
      ),
      child: file == null
          ? Icon(icon, size: 20, color: theme.colorScheme.onSecondaryContainer)
          : CloudImageWidget(file: file, fit: BoxFit.cover, imageOnly: true),
    );
  }
}
