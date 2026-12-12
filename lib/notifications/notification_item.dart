import 'dart:async';
import 'dart:math' as math;

import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/friend_status_toast.dart';
import 'package:island/core/desktop_multiview.dart';
import 'package:island/core/desktop_window_scope.dart';
import 'package:island/core/notification.dart';
import 'package:island/core/services/deeplink_service.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/unfold_reveal.dart';
import 'package:material_symbols_icons/material_symbols_icons.dart';
import 'package:material_ui/material_ui.dart';
import 'package:multiview_desktop/multiview_desktop.dart' as mvd;
import 'package:solar_network_sdk/solar_network_sdk.dart';

void _focusMainWindowIfSecondary(BuildContext context) {
  if (!SecondaryWindowScope.isSecondary(context) || !multiViewDesktopEnabled) {
    return;
  }
  try {
    final main = mvd.MultiViewDesktop.main;
    main.show();
    main.focus();
  } catch (_) {}
}

class NotificationItemWidget extends HookConsumerWidget {
  final NotificationItem item;
  final VoidCallback onDismiss;
  final bool isDesktop;
  final Animation<double> progress;

  const NotificationItemWidget({
    super.key,
    required this.item,
    required this.onDismiss,
    required this.isDesktop,
    required this.progress,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (item.type == NotificationItemType.friendStatus) {
      final event = item.friendStatusEvent!;
      // The capsule is its own chrome: no card, close button or progress bar.
      // It retracts to the avatar as soon as the overlay dismisses it, so the
      // exit flight shows the same bare circle as the entrance.
      return GestureDetector(
        onHorizontalDragEnd: (details) {
          final velocity = details.primaryVelocity ?? 0;
          if (velocity.abs() > 100) onDismiss();
        },
        child: FriendStatusToast(
          event: event,
          onDismiss: onDismiss,
          dismissed: item.dismissed,
        ),
      );
    }

    if (item.type == NotificationItemType.progression) {
      final event = item.progressionEvent!;
      // Same capsule family as the other top-lane toasts: drops in as a bare
      // medallion, unfolds the sentence and the reward chips beside it.
      return GestureDetector(
        onHorizontalDragEnd: (details) {
          final velocity = details.primaryVelocity ?? 0;
          if (velocity.abs() > 100) onDismiss();
        },
        onVerticalDragEnd: !isDesktop
            ? (details) {
                final velocity = details.primaryVelocity ?? 0;
                if (velocity < -100) onDismiss();
              }
            : null,
        child: ProgressionCompletionCapsule(
          event: event,
          progress: progress,
          isDesktop: isDesktop,
          dismissed: item.dismissed,
          onOpen: () {
            _focusMainWindowIfSecondary(context);
            final router =
                StackRouterScope.of(context)?.controller ??
                ref.read(routerProvider);
            if (router != null) {
              unawaited(
                router.push(
                  ProgressRoute(initialTab: event.isAchievement ? 0 : 1),
                ),
              );
            }
            onDismiss();
          },
          onDismiss: onDismiss,
        ),
      );
    }

    final notification = item.notification!;
    final rawUri = notification.meta['action_uri'] as String?;
    final hasAction = rawUri != null && rawUri.isNotEmpty;

    return GestureDetector(
      onHorizontalDragEnd: (details) {
        final velocity = details.primaryVelocity ?? 0;
        if (velocity.abs() > 100) onDismiss();
      },
      onVerticalDragEnd: !isDesktop
          ? (details) {
              final velocity = details.primaryVelocity ?? 0;
              if (velocity < -100) onDismiss();
            }
          : null,
      child: _SystemNotificationCapsule(
        notification: notification,
        progress: progress,
        isDesktop: isDesktop,
        dismissed: item.dismissed,
        onTap: hasAction
            ? () {
                _focusMainWindowIfSecondary(context);
                unawaited(handleActionUri(ref.read(routerProvider), rawUri));
                onDismiss();
              }
            : onDismiss,
        onDismiss: onDismiss,
      ),
    );
  }
}

/// Island-styled capsule for a system or pushed [SnNotification].
///
/// Follows the same flight and silhouette as [FriendStatusToast] and the task
/// pill: drops in from above the lane as a bare leading circle (avatar or topic
/// glyph wrapped in a countdown ring), then unfolds horizontally to reveal the
/// title and optional body line. Retracts back to the circle on dismiss.
class _SystemNotificationCapsule extends HookWidget {
  final SnNotification notification;
  final Animation<double> progress;
  final bool isDesktop;
  final bool dismissed;
  final VoidCallback onTap;
  final VoidCallback onDismiss;

  const _SystemNotificationCapsule({
    required this.notification,
    required this.progress,
    required this.isDesktop,
    required this.dismissed,
    required this.onTap,
    required this.onDismiss,
  });

  /// Matches [FriendStatusToast] so the horizontal unfold starts right after
  /// the overlay's entrance drop lands.
  static const Duration _expandDelay = Duration(milliseconds: 280);
  static const Duration _expandDuration = Duration(milliseconds: 320);

  /// Shorter than the overlay's exit reverse so the capsule finishes retracting
  /// while still on screen.
  static const Duration _collapseDuration = Duration(milliseconds: 160);

  static const double _leadingSize = 36;

  IconData _topicIcon(String topic) {
    return switch (topic) {
      'post.replies' => Symbols.reply,
      'wallet.transactions' => Symbols.account_balance_wallet,
      'relationships.friends.request' => Symbols.person_add,
      'invites.chat' => Symbols.chat,
      'invites.realm' => Symbols.domain,
      'auth.login' => Symbols.login,
      'posts.new' => Symbols.post_add,
      'wallet.orders.paid' => Symbols.shopping_bag,
      'posts.reactions.new' => Symbols.add_reaction,
      _ => Symbols.notifications,
    };
  }

  Color _tone(ThemeData theme) {
    final dark = theme.brightness == Brightness.dark;
    return switch (notification.topic) {
      'auth.login' => dark ? Colors.amber.shade400 : Colors.amber.shade800,
      'wallet.transactions' || 'wallet.orders.paid' =>
        dark ? Colors.green.shade400 : Colors.green.shade700,
      'relationships.friends.request' => theme.colorScheme.tertiary,
      _ => theme.colorScheme.primary,
    };
  }

  String _collapseWhitespace(String text) =>
      text.replaceAll(RegExp(r'\s+'), ' ').trim();

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final dark = theme.brightness == Brightness.dark;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    final tone = _tone(theme);

    final fill = Color.alphaBlend(
      tone.withValues(alpha: dark ? 0.18 : 0.11),
      colorScheme.surfaceContainerHigh,
    );

    final unfold = useAnimationController(
      duration: reduceMotion ? Duration.zero : _expandDuration,
      reverseDuration: reduceMotion ? Duration.zero : _collapseDuration,
      initialValue: reduceMotion ? 1 : 0,
    );
    final unfoldCurve = useMemoized(
      () => CurvedAnimation(
        parent: unfold,
        curve: Curves.easeOutCubic,
        reverseCurve: Curves.easeInCubic,
      ),
      [unfold],
    );
    useEffect(() {
      if (reduceMotion) return null;
      var alive = true;
      final timer = Timer(_expandDelay, () {
        if (alive) unfold.forward();
      });
      return () {
        alive = false;
        timer.cancel();
      };
    }, [unfold, reduceMotion]);
    useEffect(() {
      if (dismissed) unfold.reverse();
      return null;
    }, [dismissed, unfold]);

    final pfp = notification.meta['pfp'] as String?;
    final title = _collapseWhitespace(notification.title);
    final bodyText = _collapseWhitespace(notification.body);
    final subtitleText = _collapseWhitespace(notification.subtitle);

    final primaryLine = title.isNotEmpty
        ? title
        : (bodyText.isNotEmpty ? bodyText : subtitleText);
    final secondaryLine = title.isNotEmpty
        ? (bodyText.isNotEmpty ? bodyText : subtitleText)
        : (bodyText.isNotEmpty ? subtitleText : '');

    final detailParts = <String>[
      if (bodyText.isNotEmpty) bodyText,
      if (subtitleText.isNotEmpty && subtitleText != bodyText) subtitleText,
    ];
    final tooltipMessage = detailParts.length > 1 || (secondaryLine.length > 48)
        ? detailParts.join(' · ')
        : null;

    final semanticLabel = [
      if (title.isNotEmpty) title,
      if (bodyText.isNotEmpty) bodyText,
      if (subtitleText.isNotEmpty && subtitleText != bodyText) subtitleText,
    ].join('. ');

    final textMaxWidth = math.max(
      140.0,
      math.min(
        isDesktop ? 320.0 : 250.0,
        MediaQuery.sizeOf(context).width - 148,
      ),
    );

    final capsule = Material(
      color: fill,
      elevation: 3,
      shadowColor: colorScheme.shadow.withValues(alpha: 0.2),
      surfaceTintColor: Colors.transparent,
      shape: const StadiumBorder(),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        customBorder: const StadiumBorder(),
        child: Padding(
          padding: const EdgeInsets.all(6),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              _NotificationLeading(
                size: _leadingSize,
                pfp: pfp,
                icon: _topicIcon(notification.topic),
                tone: tone,
                progress: progress,
              ),
              UnfoldReveal(
                animation: unfoldCurve,
                inset: 10,
                child: Padding(
                  padding: const EdgeInsets.only(right: 4),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      ConstrainedBox(
                        constraints: BoxConstraints(maxWidth: textMaxWidth),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (primaryLine.isNotEmpty)
                              Text(
                                primaryLine,
                                maxLines: 1,
                                softWrap: false,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.labelLarge?.copyWith(
                                  color: colorScheme.onSurface,
                                  fontWeight: FontWeight.w800,
                                  letterSpacing: 0,
                                  height: 1.2,
                                ),
                              ),
                            if (secondaryLine.isNotEmpty)
                              Text(
                                secondaryLine,
                                maxLines: 1,
                                softWrap: false,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.onSurfaceVariant,
                                  fontWeight: FontWeight.w500,
                                  letterSpacing: 0,
                                  height: 1.25,
                                ),
                              ),
                          ],
                        ),
                      ),
                      const SizedBox(width: 6),
                      SizedBox(
                        width: 24,
                        height: 24,
                        child: IconButton(
                          icon: Icon(
                            Symbols.close,
                            size: 15,
                            color: colorScheme.onSurfaceVariant.withValues(
                              alpha: 0.75,
                            ),
                          ),
                          onPressed: onDismiss,
                          padding: EdgeInsets.zero,
                          constraints: const BoxConstraints(),
                          splashRadius: 14,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );

    final labelled = Semantics(
      container: true,
      button: true,
      label: semanticLabel,
      child: ExcludeSemantics(child: capsule),
    );

    return Align(
      alignment: Alignment.topCenter,
      child: tooltipMessage == null
          ? labelled
          : Tooltip(
              message: tooltipMessage,
              excludeFromSemantics: true,
              waitDuration: const Duration(milliseconds: 500),
              child: labelled,
            ),
    );
  }
}

/// Island-styled capsule for a quest or achievement completion.
///
/// Flies with the same silhouette as the system notification and the task
/// pill: drops in from above the lane as a bare medallion (a tone-tinted ring
/// with the kind's glyph in its hole and the countdown on its stroke), then
/// unfolds the eyebrow, the title and the reward chips. An achievement is
/// amber, a quest is blue — the pair of accents the progression screens
/// already use. Retracts to the medallion on dismiss.
class ProgressionCompletionCapsule extends HookWidget {
  final ProgressionCompletionEvent event;
  final Animation<double> progress;
  final bool isDesktop;
  final bool dismissed;
  final VoidCallback onOpen;
  final VoidCallback onDismiss;

  const ProgressionCompletionCapsule({
    super.key,
    required this.event,
    required this.progress,
    required this.isDesktop,
    required this.dismissed,
    required this.onOpen,
    required this.onDismiss,
  });

  /// Same beat as the system capsule so both read as one family when they
  /// land together.
  static const Duration _expandDelay = Duration(milliseconds: 280);
  static const Duration _expandDuration = Duration(milliseconds: 320);
  static const Duration _collapseDuration = Duration(milliseconds: 160);

  static const double _leadingSize = 36;

  Color _tone(ThemeData theme) {
    final dark = theme.brightness == Brightness.dark;
    return event.isAchievement
        ? (dark ? Colors.amber.shade300 : Colors.amber.shade700)
        : (dark ? Colors.lightBlue.shade300 : Colors.blue.shade700);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final dark = theme.brightness == Brightness.dark;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    final tone = _tone(theme);
    final isAchievement = event.isAchievement;

    final fill = Color.alphaBlend(
      tone.withValues(alpha: dark ? 0.18 : 0.11),
      colorScheme.surfaceContainerHigh,
    );

    final unfold = useAnimationController(
      duration: reduceMotion ? Duration.zero : _expandDuration,
      reverseDuration: reduceMotion ? Duration.zero : _collapseDuration,
      initialValue: reduceMotion ? 1 : 0,
    );
    final unfoldCurve = useMemoized(
      () => CurvedAnimation(
        parent: unfold,
        curve: Curves.easeOutCubic,
        reverseCurve: Curves.easeInCubic,
      ),
      [unfold],
    );
    useEffect(() {
      if (reduceMotion) return null;
      var alive = true;
      final timer = Timer(_expandDelay, () {
        if (alive) unfold.forward();
      });
      return () {
        alive = false;
        timer.cancel();
      };
    }, [unfold, reduceMotion]);
    useEffect(() {
      if (dismissed) unfold.reverse();
      return null;
    }, [dismissed, unfold]);

    final eyebrow = isAchievement
        ? 'achievementUnlocked'.tr()
        : 'questCompleted'.tr();
    final title = event.localizedTitle();
    final reward = event.reward;
    final hasRewards =
        reward != null &&
        (reward.experience > 0 ||
            reward.sourcePoints > 0 ||
            reward.badge != null);

    final textMaxWidth = math.max(
      140.0,
      math.min(
        isDesktop ? 340.0 : 250.0,
        MediaQuery.sizeOf(context).width - 148,
      ),
    );

    final semanticLabel = [
      eyebrow,
      title,
      if (reward != null) ...[
        if (reward.experience > 0) 'experience ${reward.experience}',
        if (reward.sourcePoints > 0) 'sourcePoints ${reward.sourcePoints}',
      ],
    ].join('. ');

    final capsule = Material(
      color: fill,
      elevation: 3,
      shadowColor: colorScheme.shadow.withValues(alpha: 0.2),
      surfaceTintColor: Colors.transparent,
      shape: const StadiumBorder(),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onOpen,
        customBorder: const StadiumBorder(),
        child: Padding(
          padding: const EdgeInsets.all(6),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              _CompletionMedallion(
                size: _leadingSize,
                icon: isAchievement
                    ? Symbols.military_tech
                    : Symbols.assignment,
                tone: tone,
                progress: progress,
              ),
              UnfoldReveal(
                animation: unfoldCurve,
                inset: 10,
                child: Padding(
                  padding: const EdgeInsets.only(right: 4),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      ConstrainedBox(
                        constraints: BoxConstraints(maxWidth: textMaxWidth),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              title.isNotEmpty ? title : eyebrow,
                              maxLines: 1,
                              softWrap: false,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelLarge?.copyWith(
                                color: colorScheme.onSurface,
                                fontWeight: FontWeight.w800,
                                letterSpacing: 0,
                                height: 1.2,
                              ),
                            ),
                            if (title.isNotEmpty || hasRewards) ...[
                              const SizedBox(height: 1),
                              Row(
                                mainAxisSize: MainAxisSize.min,
                                crossAxisAlignment: CrossAxisAlignment.center,
                                children: [
                                  if (title.isNotEmpty)
                                    Flexible(
                                      child: Text(
                                        eyebrow,
                                        maxLines: 1,
                                        softWrap: false,
                                        overflow: TextOverflow.ellipsis,
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color: tone,
                                              fontWeight: FontWeight.w700,
                                              letterSpacing: 0.1,
                                              height: 1.2,
                                            ),
                                      ),
                                    ),
                                  if (title.isNotEmpty && hasRewards)
                                    Padding(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 5,
                                      ),
                                      child: Text(
                                        '·',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color:
                                                  colorScheme.onSurfaceVariant,
                                              fontWeight: FontWeight.w700,
                                              height: 1.2,
                                            ),
                                      ),
                                    ),
                                  if (hasRewards)
                                    Flexible(
                                      child: _RewardChipRow(reward: reward),
                                    ),
                                ],
                              ),
                            ],
                          ],
                        ),
                      ),
                      const SizedBox(width: 6),
                      SizedBox(
                        width: 24,
                        height: 24,
                        child: IconButton(
                          icon: Icon(
                            Symbols.close,
                            size: 15,
                            color: colorScheme.onSurfaceVariant.withValues(
                              alpha: 0.75,
                            ),
                          ),
                          onPressed: onDismiss,
                          padding: EdgeInsets.zero,
                          constraints: const BoxConstraints(),
                          splashRadius: 14,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );

    final labelled = Semantics(
      container: true,
      button: true,
      label: semanticLabel,
      child: ExcludeSemantics(child: capsule),
    );

    return Align(alignment: Alignment.topCenter, child: labelled);
  }
}

/// The completion's anchor: a tone ring carrying the countdown, with the
/// kind's glyph in its hole. Mirrors the notification capsule's leading.
class _CompletionMedallion extends StatelessWidget {
  final double size;
  final IconData icon;
  final Color tone;
  final Animation<double> progress;

  const _CompletionMedallion({
    required this.size,
    required this.icon,
    required this.tone,
    required this.progress,
  });

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;

    return SizedBox(
      width: size,
      height: size,
      child: Stack(
        alignment: Alignment.center,
        children: [
          SizedBox.expand(
            child: AnimatedBuilder(
              animation: progress,
              builder: (context, _) {
                return CircularProgressIndicator(
                  value: progress.value.clamp(0.0, 1.0),
                  strokeWidth: 2.4,
                  strokeCap: StrokeCap.round,
                  backgroundColor: tone.withValues(alpha: dark ? 0.16 : 0.12),
                  valueColor: AlwaysStoppedAnimation<Color>(
                    tone.withValues(alpha: 0.72),
                  ),
                );
              },
            ),
          ),
          Container(
            width: size - 10,
            height: size - 10,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: tone.withValues(alpha: dark ? 0.22 : 0.16),
            ),
            child: Icon(icon, size: size * 0.42, color: tone),
          ),
        ],
      ),
    );
  }
}

/// Compact reward chips: experience, source points and a badge.
///
/// Each reward is one small icon-and-figure pair so the row stays a single
/// line inside the capsule; the badge chip carries the badge's label.
class _RewardChipRow extends StatelessWidget {
  final SnProgressRewardDefinition reward;

  const _RewardChipRow({required this.reward});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final badge = reward.badge;

    final rewardTextStyle = theme.textTheme.labelSmall?.copyWith(
      color: colorScheme.onSurfaceVariant,
      fontWeight: FontWeight.w700,
      height: 1.2,
      fontFeatures: const [FontFeature.tabularFigures()],
    );

    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (reward.experience > 0) ...[
          Icon(Symbols.star, size: 13, color: colorScheme.primary),
          const SizedBox(width: 2),
          Text('+${reward.experience}', style: rewardTextStyle),
        ],
        if (reward.sourcePoints > 0) ...[
          if (reward.experience > 0) const SizedBox(width: 6),
          Icon(Symbols.toll, size: 13, color: colorScheme.secondary),
          const SizedBox(width: 2),
          Text('+${reward.sourcePoints}', style: rewardTextStyle),
        ],
        if (badge != null) ...[
          if (reward.experience > 0 || reward.sourcePoints > 0)
            const SizedBox(width: 6),
          Icon(Symbols.military_tech, size: 13, color: Colors.amber.shade700),
          const SizedBox(width: 2),
          Flexible(
            child: Text(
              badge.label ?? 'badge'.tr(),
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
              style: rewardTextStyle,
            ),
          ),
        ],
      ],
    );
  }
}

/// Circular anchor for a system notification pill: wraps the sender's avatar or
/// topic icon inside a subtle countdown ring driven by the overlay's timer.
class _NotificationLeading extends StatelessWidget {
  final double size;
  final String? pfp;
  final IconData icon;
  final Color tone;
  final Animation<double> progress;

  const _NotificationLeading({
    required this.size,
    required this.pfp,
    required this.icon,
    required this.tone,
    required this.progress,
  });

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    final fileId = pfp;

    return SizedBox(
      width: size,
      height: size,
      child: Stack(
        alignment: Alignment.center,
        children: [
          SizedBox.expand(
            child: AnimatedBuilder(
              animation: progress,
              builder: (context, _) {
                return CircularProgressIndicator(
                  value: progress.value.clamp(0.0, 1.0),
                  strokeWidth: 2.4,
                  strokeCap: StrokeCap.round,
                  backgroundColor: tone.withValues(alpha: dark ? 0.16 : 0.12),
                  valueColor: AlwaysStoppedAnimation<Color>(
                    tone.withValues(alpha: 0.72),
                  ),
                );
              },
            ),
          ),
          if (fileId != null && fileId.isNotEmpty)
            ProfilePictureWidget(fileId: fileId, radius: (size - 8) / 2)
          else
            Icon(icon, size: size * 0.5, color: tone),
        ],
      ),
    );
  }
}
