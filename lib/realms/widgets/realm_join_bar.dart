import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/realms/screens/realms.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/pill_surface.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Floating glass join bar for a realm the current user has not joined yet.
///
/// Mirrors [ChatRoomJoinBar] so unjoined realms and unjoined chat rooms share
/// the same visual language.
class RealmJoinBar extends HookConsumerWidget {
  final SnRealm realm;
  final VoidCallback? onJoined;

  const RealmJoinBar({super.key, required this.realm, this.onJoined});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final isJoining = useState(false);

    final inviteOnly = !realm.isCommunity;

    Future<void> joinRealm() async {
      if (isJoining.value) return;
      isJoining.value = true;
      try {
        final client = ref.read(solarNetworkClientProvider);
        await client.realms.joinRealm(realm.slug);
        ref.invalidate(realmIdentityProvider(realm.slug));
        ref.invalidate(realmEffectivePermissionsProvider(realm.slug));
        ref.invalidate(myRealmEffectivePermissionsProvider);
        ref.invalidate(realmOverviewProvider(realm.slug));
        ref.invalidate(realmChatRoomsProvider(realm.slug));
        ref.invalidate(realmsJoinedProvider);
        if (context.mounted) showSnackBar('realmJoinSuccess'.tr());
        onJoined?.call();
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      } finally {
        if (context.mounted) isJoining.value = false;
      }
    }

    final hintText = inviteOnly
        ? 'realmJoinInviteOnlyHint'.tr()
        : realm.isPublic
        ? 'realmJoinPublicPreviewHint'.tr()
        : 'realmJoinPrivateHint'.tr();

    final row = Row(
      children: [
        _RealmJoinBadge(
          picture: realm.picture,
          icon: inviteOnly ? Symbols.lock : Symbols.workspaces,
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
            onPressed: isJoining.value ? null : joinRealm,
            style: FilledButton.styleFrom(
              visualDensity: VisualDensity.compact,
              minimumSize: const Size(0, 40),
              padding: const EdgeInsets.symmetric(horizontal: 14),
              shape: const StadiumBorder(),
            ),
            icon: isJoining.value
                ? SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: colorScheme.onPrimary,
                    ),
                  )
                : const Icon(Symbols.add, size: 18),
            label: Text('realmJoin'.tr()),
          ),
        ] else
          const Gap(8),
      ],
    );

    final double horizontalMargin = isWideScreen(context) ? 16 : 16;
    final double bottomMargin = 16 + MediaQuery.paddingOf(context).bottom;

    return Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 680),
        child: Container(
          margin: EdgeInsets.only(
            top: 10,
            left: horizontalMargin,
            right: horizontalMargin,
            bottom: bottomMargin,
          ),
          child: PillSurface(
            radius: BorderRadius.circular(32),
            contentPadding: const EdgeInsets.symmetric(
              vertical: 6,
              horizontal: 8,
            ),
            child: row,
          ),
        ),
      ),
    );
  }
}

class _RealmJoinBadge extends StatelessWidget {
  final IDisplayableCloudFile? picture;
  final IconData icon;

  const _RealmJoinBadge({required this.icon, this.picture});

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
