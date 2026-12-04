import 'package:cached_network_image/cached_network_image.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/utils/account_status_utils.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/accounts/widgets/account/account_pfc.dart';
import 'package:island/accounts/widgets/account/activity_presence.dart';
import 'package:island/accounts/widgets/account/friends_overview.dart';
import 'package:island/activity/pulsar_artwork.dart';
import 'package:island/core/config.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:url_launcher/url_launcher_string.dart';

final friendAccountMapProvider = Provider<Map<String, SnAccount>>((ref) {
  final friendsAsync = ref.watch(friendsOverviewProvider);
  final friends = friendsAsync.asData?.value;
  if (friends == null) return {};
  return {for (final f in friends) f.account.id: f.account};
});

Map<String, dynamic> asStringKeyedMap(dynamic value) {
  if (value is Map<String, dynamic>) return value;
  if (value is Map) {
    return value.map((key, value) => MapEntry(key.toString(), value));
  }
  return const <String, dynamic>{};
}

/// Normalizes legacy discovery-feed payloads: `type` may arrive as the old int
/// enum or a PascalCase string; both become the free-form lowercase slug.
Map<String, dynamic> normalizePresenceActivityJson(Map<String, dynamic> json) {
  final normalized = Map<String, dynamic>.from(json);
  normalized['type'] = switch (normalized['type']) {
    final String value => switch (value) {
      'Gaming' => 'gaming',
      'Music' => 'music',
      'Workout' => 'workout',
      _ => value.toLowerCase(),
    },
    final int value => switch (value) {
      1 => 'gaming',
      2 => 'music',
      3 => 'workout',
      _ => 'unknown',
    },
    final num value => switch (value.toInt()) {
      1 => 'gaming',
      2 => 'music',
      3 => 'workout',
      _ => 'unknown',
    },
    _ => 'unknown',
  };
  return normalized;
}

Map<String, dynamic> normalizeStatusJson(Map<String, dynamic> json) {
  final normalized = Map<String, dynamic>.from(json);
  normalized['attitude'] = switch (normalized['attitude']) {
    final int value => value,
    final String value => switch (value) {
      'Positive' => 0,
      'Negative' => 2,
      _ => 1,
    },
    final num value => value.toInt(),
    _ => 1,
  };
  normalized['type'] = switch (normalized['type']) {
    final int value => value,
    final String value => switch (value) {
      'Busy' => SnAccountStatusType.busy,
      'DoNotDisturb' => SnAccountStatusType.doNotDisturb,
      'Invisible' => SnAccountStatusType.invisible,
      _ => SnAccountStatusType.defaultType,
    },
    final num value => value.toInt(),
    _ => SnAccountStatusType.defaultType,
  };
  return normalized;
}

Color presenceActivityColor(String type) {
  switch (type) {
    case 'gaming':
      return Colors.purple;
    case 'music':
      return Colors.green;
    case 'workout':
    case 'fitness':
      return Colors.orange;
    default:
      return Colors.blue;
  }
}

String _resolveActivityStatusKey(String type, bool isActive) {
  if (!isActive) {
    return switch (type) {
      'gaming' => 'presenceTypePlayed',
      'music' => 'presenceTypeListened',
      _ => presenceActivityTypeKey(type),
    };
  }
  return presenceActivityTypeKey(type);
}

/// Avatar plus the row's single presence overlay: the activity glyph while
/// something is playing, a bare tinted dot otherwise.
class _PresenceAvatar extends StatelessWidget {
  final SnAccount? account;

  /// Tint of the overlay and of the placeholder avatar.
  final Color color;

  /// Glyph inside the overlay badge; null paints a bare dot (account status).
  final IconData? overlayIcon;

  /// Glyph used when the account itself could not be resolved.
  final IconData fallbackIcon;
  final double pointFill;
  final bool showActiveRing;

  const _PresenceAvatar({
    required this.account,
    required this.color,
    required this.fallbackIcon,
    this.overlayIcon,
    this.pointFill = 1,
    this.showActiveRing = false,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    final Widget avatar = account != null
        ? ProfilePictureWidget(
            file: account!.profile.picture,
            fallbackName: account!.nick,
            radius: 18,
          )
        : Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.15),
              shape: BoxShape.circle,
            ),
            child: Icon(
              fallbackIcon,
              size: 18,
              color: color,
              fill: pointFill,
            ),
          );

    return Stack(
      clipBehavior: Clip.none,
      children: [
        if (showActiveRing)
          Container(
            padding: const EdgeInsets.all(2),
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              border: Border.all(
                color: color.withValues(alpha: 0.55),
                width: 1.5,
              ),
            ),
            child: avatar,
          )
        else
          avatar,
        Positioned(
          right: -3,
          bottom: -3,
          child: Container(
            width: 18,
            height: 18,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: color,
              shape: BoxShape.circle,
              border: Border.all(
                color: colorScheme.surfaceContainerLow,
                width: 2,
              ),
            ),
            child: overlayIcon == null
                ? null
                : Icon(
                    overlayIcon,
                    size: 10,
                    color: Colors.white,
                    fill: pointFill,
                  ),
          ),
        ),
      ],
    );
  }
}

/// One compact identity line: who the row is about, how long ago it happened,
/// and an optional activity status badge.
class _PresenceMetaLine extends StatelessWidget {
  final SnAccount? account;
  final DateTime at;
  final String? activityLabel;
  final Color? activityColor;
  final bool isLive;

  const _PresenceMetaLine({
    required this.account,
    required this.at,
    this.activityLabel,
    this.activityColor,
    this.isLive = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final muted = colorScheme.onSurfaceVariant;

    return Row(
      children: [
        if (account != null) ...[
          Flexible(
            child: AccountName(
              account: account!,
              style: theme.textTheme.labelMedium?.copyWith(
                color: colorScheme.onSurface,
                fontWeight: FontWeight.w600,
              ),
              hideOverlay: true,
            ),
          ),
          const Gap(4),
          Text(
            '·',
            style: theme.textTheme.labelMedium?.copyWith(
              color: muted.withValues(alpha: 0.5),
            ),
          ),
          const Gap(4),
        ],
        if (activityLabel != null) ...[
          if (isLive && activityColor != null) ...[
            Container(
              width: 6,
              height: 6,
              decoration: BoxDecoration(
                color: activityColor,
                shape: BoxShape.circle,
              ),
            ),
            const Gap(4),
          ],
          Text(
            activityLabel!,
            style: theme.textTheme.labelSmall?.copyWith(
              color: isLive && activityColor != null
                  ? activityColor
                  : muted.withValues(alpha: 0.8),
              fontWeight: isLive ? FontWeight.w600 : FontWeight.w500,
            ),
          ),
          const Gap(4),
          Text(
            '·',
            style: theme.textTheme.labelMedium?.copyWith(
              color: muted.withValues(alpha: 0.5),
            ),
          ),
          const Gap(4),
        ],
        Text(
          at.toLocal().formatRelative(context),
          style: theme.textTheme.labelSmall?.copyWith(
            color: muted.withValues(alpha: 0.75),
          ),
        ),
      ],
    );
  }
}

/// The row's payload on one line, with its link affordance if the source gave
/// one. [secondary] renders a subtitle: smaller and muted.
class _PresenceTitleLine extends StatelessWidget {
  final String text;
  final String? url;
  final bool secondary;

  const _PresenceTitleLine({
    required this.text,
    this.url,
    this.secondary = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final style = secondary
        ? theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          )
        : theme.textTheme.bodyMedium?.copyWith(fontWeight: FontWeight.w600);

    final hasUrl = url != null && url!.isNotEmpty;
    return Row(
      spacing: 4,
      children: [
        Flexible(
          child: Text(
            text,
            style: style,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
        ),
        if (hasUrl)
          InkWell(
            onTap: () => launchUrlString(url!),
            borderRadius: BorderRadius.circular(SolRadius.xs),
            child: Padding(
              padding: const EdgeInsets.all(2),
              child: Icon(
                Symbols.open_in_new,
                size: 13,
                color: theme.colorScheme.onSurfaceVariant.withValues(
                  alpha: 0.8,
                ),
              ),
            ),
          ),
      ],
    );
  }
}

/// Artwork thumbnail for a presence activity, supporting Steam, `sha256:`
/// blobs, plain URLs, and Discord app assets.
class _PresenceArtworkThumb extends ConsumerWidget {
  final SnPresenceActivity activity;
  final Color accentColor;

  const _PresenceArtworkThumb({
    required this.activity,
    required this.accentColor,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final rawImage = activity.largeImage ?? activity.smallImage;

    if (rawImage != null && rawImage.startsWith('discord:')) {
      final key = rawImage.substring('discord:'.length);
      final urlAsync = ref.watch(discordAssetsUrlProvider(activity, key));
      final url = urlAsync.value;
      if (url == null || url.isEmpty) return const SizedBox.shrink();
      return _buildImageChain(context, [url], 0);
    }

    final urls = PulsarArtwork.presenceUrls(activity, serverUrl: serverUrl);
    if (urls.isEmpty) return const SizedBox.shrink();
    return _buildImageChain(context, urls, 0);
  }

  Widget _buildImageChain(BuildContext context, List<String> urls, int index) {
    if (index >= urls.length) return const SizedBox.shrink();
    final colorScheme = Theme.of(context).colorScheme;

    return ClipRRect(
      borderRadius: BorderRadius.circular(SolRadius.xs),
      child: CachedNetworkImage(
        imageUrl: urls[index],
        width: 48,
        height: 48,
        memCacheWidth: 96,
        fit: BoxFit.cover,
        placeholder: (context, _) => Container(
          width: 48,
          height: 48,
          color: colorScheme.surfaceContainerHighest,
          alignment: Alignment.center,
          child: Icon(
            presenceActivityIcon(activity.type),
            size: 18,
            color: accentColor.withValues(alpha: 0.7),
          ),
        ),
        errorWidget: (context, _, _) =>
            _buildImageChain(context, urls, index + 1),
      ),
    );
  }
}

/// A friend's current or recent activity ("now playing"): what they are doing,
/// with activity artwork when available.
class FriendPresenceItem extends ConsumerWidget {
  final SnPresenceActivity activity;
  final Map<String, dynamic> rawData;

  const FriendPresenceItem({
    super.key,
    required this.activity,
    required this.rawData,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final userInfo = ref.watch(userInfoProvider);
    final currentUser = userInfo.value;
    final friendMap = ref.watch(friendAccountMapProvider);
    final account = currentUser?.id == activity.accountId
        ? currentUser
        : (friendMap[activity.accountId] ?? activity.account);
    final isActive =
        (rawData['is_active'] as bool?) ??
        (activity.deletedAt == null &&
            activity.leaseExpiresAt.isAfter(DateTime.now()));
    final activityColor = presenceActivityColor(activity.type);
    final statusLabel = _resolveActivityStatusKey(activity.type, isActive).tr();
    final hasTitle = activity.title?.trim().isNotEmpty ?? false;
    final title = hasTitle ? activity.title!.trim() : statusLabel;
    final subtitle = activity.subtitle?.trim();
    final caption = activity.caption?.trim();
    final showCaption =
        caption != null && caption.isNotEmpty && caption != subtitle;

    final content = Padding(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.md,
        SolSpace.lg,
        SolSpace.md,
      ),
      child: Row(
        spacing: SolSpace.md,
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          _PresenceAvatar(
            account: account,
            color: activityColor,
            overlayIcon: presenceActivityIcon(activity.type),
            fallbackIcon: presenceActivityIcon(activity.type),
            showActiveRing: isActive,
          ),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                _PresenceMetaLine(
                  account: account,
                  at: activity.createdAt,
                  activityLabel: hasTitle ? statusLabel : null,
                  activityColor: activityColor,
                  isLive: isActive,
                ),
                const Gap(2),
                _PresenceTitleLine(text: title, url: activity.titleUrl),
                if (subtitle != null && subtitle.isNotEmpty)
                  _PresenceTitleLine(
                    text: subtitle,
                    url: activity.subtitleUrl,
                    secondary: true,
                  ),
                if (showCaption)
                  Text(
                    caption,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant.withValues(
                        alpha: 0.75,
                      ),
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
              ],
            ),
          ),
          _PresenceArtworkThumb(
            activity: activity,
            accentColor: activityColor,
          ),
        ],
      ),
    );

    if (account != null) {
      return AccountPfcRegion(uname: account.name, child: content);
    }
    return content;
  }
}

/// A friend's account status change. The dot on the avatar is the state; the
/// tinted bubble carries the status wording.
class FriendStatusItem extends ConsumerWidget {
  final SnAccountStatus status;
  final DateTime createdAt;

  const FriendStatusItem({
    super.key,
    required this.status,
    required this.createdAt,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final userInfo = ref.watch(userInfoProvider);
    final currentUser = userInfo.value;
    final friendMap = ref.watch(friendAccountMapProvider);
    final account = currentUser?.id == status.accountId
        ? currentUser
        : (friendMap[status.accountId] ?? status.account);
    final statusColor = getStatusIndicatorColor(status);
    final displayLabel = getStatusDisplayLabel(context, status);
    final displaySymbol = getStatusDisplaySymbol(status);

    final content = Padding(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.md,
        SolSpace.lg,
        SolSpace.md,
      ),
      child: Row(
        spacing: SolSpace.md,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _PresenceAvatar(
            account: account,
            color: statusColor,
            fallbackIcon: getStatusIndicatorIcon(status),
            pointFill: getStatusIndicatorFill(status),
          ),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                _PresenceMetaLine(account: account, at: createdAt),
                const Gap(4),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: SolSpace.sm + 2,
                    vertical: SolSpace.xs + 1,
                  ),
                  decoration: BoxDecoration(
                    color: statusColor.withValues(alpha: 0.1),
                    borderRadius: BorderRadius.circular(SolRadius.sm),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.center,
                    spacing: 6,
                    children: [
                      if (displaySymbol != null)
                        Text(
                          displaySymbol,
                          style: const TextStyle(fontSize: 15, height: 1.1),
                        ),
                      Flexible(
                        child: Text(
                          displayLabel,
                          style: theme.textTheme.bodySmall?.copyWith(
                            fontWeight: FontWeight.w500,
                            color: theme.colorScheme.onSurface,
                            height: 1.3,
                          ),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );

    if (account != null) {
      return AccountPfcRegion(uname: account.name, child: content);
    }
    return content;
  }
}
