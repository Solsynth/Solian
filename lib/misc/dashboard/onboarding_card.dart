import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/screens/progress.dart';
import 'package:island/core/config.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/utils/text.dart';
import 'package:island/misc/tabs_screen.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:material_symbols_icons/material_symbols_icons.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

const kDashboardOnboardingDismissedPrefix = 'dashboard_onboarding_dismissed_';

typedef _OnboardingDestination =
    void Function(BuildContext context, StackRouter fallbackRouter);

class _OnboardingMilestoneSpec {
  final String identifier;
  final IconData icon;
  final _OnboardingDestination open;

  const _OnboardingMilestoneSpec({
    required this.identifier,
    required this.icon,
    required this.open,
  });
}

/// Opens the account page [route] from the account tab's nested stack, so the
/// page has the tab's landing page beneath it and back pops there. The tab is
/// switched first because an unbuilt tab's nested router holds only the route
/// `navigatePath` resolves to.
void _openAccountPage(
  BuildContext context,
  StackRouter fallbackRouter,
  PageRouteInfo route,
  String fallbackPath,
) {
  if (openTabNestedRoute(context, AccountRoute.name, route)) return;
  fallbackRouter.navigatePath(fallbackPath);
}

/// Switches to the tab destination named [routeName] in place.
void _openTab(
  BuildContext context,
  StackRouter fallbackRouter,
  String routeName,
  String fallbackPath,
) {
  if (openTabDestination(context, routeName)) return;
  fallbackRouter.navigatePath(fallbackPath);
}

/// Curated starter achievements from the backend progression system, ordered
/// as a natural getting-started journey for new Solar Network users.
final _kCuratedOnboardingSpecs = <_OnboardingMilestoneSpec>[
  _OnboardingMilestoneSpec(
    identifier: 'first-avatar',
    icon: Symbols.face,
    open: (context, router) => _openAccountPage(
      context,
      router,
      const AccountUpdateProfileRoute(),
      '/account/me/update',
    ),
  ),
  _OnboardingMilestoneSpec(
    identifier: 'initial-post',
    icon: Symbols.edit_square,
    open: (context, router) => router.push(PostComposeRoute()),
  ),
  _OnboardingMilestoneSpec(
    identifier: 'initial-reaction',
    icon: Symbols.favorite,
    open: (context, router) =>
        _openTab(context, router, ExploreRoute.name, '/explore'),
  ),
  _OnboardingMilestoneSpec(
    identifier: 'initial-realm-join',
    icon: Symbols.public,
    open: (context, router) =>
        _openTab(context, router, RealmListRoute.name, '/realms'),
  ),
  _OnboardingMilestoneSpec(
    identifier: 'friends-1',
    icon: Symbols.person_add,
    open: (context, router) => _openAccountPage(
      context,
      router,
      const RelationshipRoute(),
      '/account/relationships',
    ),
  ),
  _OnboardingMilestoneSpec(
    identifier: 'initial-chat',
    icon: Symbols.chat_bubble,
    open: (context, router) =>
        _openTab(context, router, ChatRoute.name, '/chat'),
  ),
];

String _resolveAchievementTitle(String identifier, String fallback) {
  final key = 'achievementTitle${identifier.toCamelCase()}';
  final translated = key.tr();
  return translated == key ? fallback : translated;
}

String _resolveAchievementSummary(String identifier, String fallback) {
  final key = 'achievementSummary${identifier.toCamelCase()}';
  final translated = key.tr();
  return translated == key ? fallback : translated;
}

IconData _iconForBackendAchievement(String? icon) {
  switch (icon) {
    case 'ink':
    case 'post':
      return Symbols.edit_square;
    case 'spark':
    case 'reaction':
      return Symbols.favorite;
    case 'message-circle':
    case 'chat':
    case 'messages-square':
      return Symbols.chat_bubble;
    case 'flag':
    case 'publisher':
      return Symbols.flag;
    case 'globe':
    case 'realm':
      return Symbols.public;
    default:
      return Symbols.military_tech;
  }
}

/// A single onboarding milestone derived from backend progression state.
class DashboardOnboardingStep {
  final String identifier;
  final String title;
  final String summary;
  final IconData icon;
  final bool isCompleted;
  final SnProgressRewardDefinition? reward;
  final void Function(BuildContext context, StackRouter fallbackRouter)
  onNavigate;

  const DashboardOnboardingStep({
    required this.identifier,
    required this.title,
    required this.summary,
    required this.icon,
    required this.isCompleted,
    required this.onNavigate,
    this.reward,
  });
}

/// Resolved onboarding checklist for the current user.
class DashboardOnboardingState {
  final List<DashboardOnboardingStep> steps;

  const DashboardOnboardingState({required this.steps});

  int get completedCount => steps.where((s) => s.isCompleted).length;
  int get totalCount => steps.length;
  bool get isAllCompleted => steps.isNotEmpty && completedCount == steps.length;
  double get progress => totalCount > 0 ? completedCount / totalCount : 0.0;
}

/// Tracks whether the current account has dismissed the dashboard onboarding
/// card, persisted per account in [SharedPreferences].
final dashboardOnboardingDismissedProvider =
    NotifierProvider<DashboardOnboardingDismissedNotifier, bool>(
      DashboardOnboardingDismissedNotifier.new,
    );

class DashboardOnboardingDismissedNotifier extends Notifier<bool> {
  String _prefsKey(String? accountId) {
    if (accountId == null || accountId.isEmpty) {
      return '${kDashboardOnboardingDismissedPrefix}default';
    }
    return '$kDashboardOnboardingDismissedPrefix$accountId';
  }

  @override
  bool build() {
    final accountId = ref.watch(userInfoProvider.select((u) => u.value?.id));
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getBool(_prefsKey(accountId)) ?? false;
  }

  void dismiss() {
    final accountId = ref.read(userInfoProvider).value?.id;
    final prefs = ref.read(sharedPreferencesProvider);
    prefs.setBool(_prefsKey(accountId), true);
    state = true;
  }
}

/// Builds a [DashboardOnboardingState] from the backend achievements list.
/// Returns `null` when there are no eligible milestones or all are completed.
DashboardOnboardingState? buildDashboardOnboardingState(
  List<SnAchievementState> achievements,
) {
  final enabled = achievements.where((a) => a.isEnabled).toList();
  if (enabled.isEmpty) return null;

  final steps = <DashboardOnboardingStep>[];

  for (final spec in _kCuratedOnboardingSpecs) {
    SnAchievementState? directMatch;
    SnAchievementState? seriesOwner;
    SnSeriesStage? stageMatch;

    for (final achievement in enabled) {
      if (achievement.identifier == spec.identifier) {
        directMatch = achievement;
        break;
      }
      for (final stage in achievement.seriesStages) {
        if (stage.identifier == spec.identifier) {
          seriesOwner = achievement;
          stageMatch = stage;
          break;
        }
      }
      if (stageMatch != null) break;
    }

    if (directMatch != null) {
      steps.add(
        DashboardOnboardingStep(
          identifier: spec.identifier,
          title: _resolveAchievementTitle(spec.identifier, directMatch.title),
          summary: _resolveAchievementSummary(
            spec.identifier,
            directMatch.summary,
          ),
          icon: spec.icon,
          isCompleted: directMatch.isCompleted,
          reward: directMatch.isCompleted ? null : directMatch.reward,
          onNavigate: spec.open,
        ),
      );
    } else if (seriesOwner != null && stageMatch != null) {
      steps.add(
        DashboardOnboardingStep(
          identifier: spec.identifier,
          title: _resolveAchievementTitle(spec.identifier, stageMatch.title),
          summary: _resolveAchievementSummary(
            spec.identifier,
            seriesOwner.summary,
          ),
          icon: spec.icon,
          isCompleted: stageMatch.isCompleted,
          reward: stageMatch.isCompleted ? null : seriesOwner.reward,
          onNavigate: spec.open,
        ),
      );
    }
  }

  // Fallback for servers with custom progression definitions: surface up to
  // 5 non-hidden single-step starter achievements.
  if (steps.isEmpty) {
    final fallback =
        enabled.where((a) => !a.hidden && a.targetCount <= 1).toList()
          ..sort((a, b) => a.sortOrder.compareTo(b.sortOrder));

    for (final achievement in fallback.take(5)) {
      steps.add(
        DashboardOnboardingStep(
          identifier: achievement.identifier,
          title: _resolveAchievementTitle(
            achievement.identifier,
            achievement.title,
          ),
          summary: _resolveAchievementSummary(
            achievement.identifier,
            achievement.summary,
          ),
          icon: _iconForBackendAchievement(achievement.icon),
          isCompleted: achievement.isCompleted,
          reward: achievement.isCompleted ? null : achievement.reward,
          onNavigate: (context, router) => _openAccountPage(
            context,
            router,
            ProgressRoute(),
            '/account/me/progress',
          ),
        ),
      );
    }
  }

  if (steps.isEmpty) return null;

  final state = DashboardOnboardingState(steps: steps);
  if (state.isAllCompleted) return null;
  return state;
}

/// Provides the active onboarding checklist for the dashboard, or `null` when
/// the card should stay hidden (unauthenticated, dismissed, loading/error, or
/// already finished).
final dashboardOnboardingProvider =
    Provider.autoDispose<DashboardOnboardingState?>((ref) {
      final isAuthenticated = ref.watch(
        userInfoProvider.select((u) => u.value != null),
      );
      if (!isAuthenticated) return null;

      final isDismissed = ref.watch(dashboardOnboardingDismissedProvider);
      if (isDismissed) return null;

      final achievementsAsync = ref.watch(achievementsProvider);
      return achievementsAsync.whenOrNull(data: buildDashboardOnboardingState);
    });

/// Dashboard onboarding card backed by the Solar Network progression system.
/// Guides new users through their first milestones and hides automatically
/// once every milestone is completed or dismissed.
class DashboardOnboardingCard extends ConsumerWidget {
  final DashboardOnboardingState state;

  const DashboardOnboardingCard({super.key, required this.state});

  StackRouter _resolveRouter(BuildContext context, WidgetRef ref) {
    return StackRouterScope.of(context)?.controller ?? ref.read(routerProvider);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Card(
      margin: EdgeInsets.zero,
      color: colorScheme.surfaceContainerLow,
      elevation: 0,
      shadowColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(
              SolSpace.card,
              SolSpace.lg,
              SolSpace.md,
              SolSpace.sm,
            ),
            child: Row(
              children: [
                Container(
                  width: 32,
                  height: 32,
                  decoration: BoxDecoration(
                    color: colorScheme.primaryContainer.withValues(alpha: 0.55),
                    borderRadius: BorderRadius.circular(SolRadius.xs + 2),
                  ),
                  child: Icon(
                    Symbols.rocket_launch,
                    size: 18,
                    color: colorScheme.primary,
                  ),
                ),
                const Gap(SolSpace.md),
                Expanded(
                  child: Text(
                    'dashboardOnboardingTitle'.tr(),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                const Gap(SolSpace.sm),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: SolSpace.sm + 2,
                    vertical: SolSpace.xs,
                  ),
                  decoration: BoxDecoration(
                    color: colorScheme.primaryContainer,
                    borderRadius: SolRadius.pillRadius,
                  ),
                  child: Text(
                    '${state.completedCount}/${state.totalCount}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: colorScheme.onPrimaryContainer,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                const Gap(SolSpace.xs),
                IconButton(
                  icon: const Icon(Symbols.close, size: 18),
                  tooltip: 'dashboardOnboardingDismiss'.tr(),
                  visualDensity: VisualDensity.compact,
                  color: colorScheme.onSurfaceVariant,
                  onPressed: () {
                    ref
                        .read(dashboardOnboardingDismissedProvider.notifier)
                        .dismiss();
                  },
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.card),
            child: Text(
              'dashboardOnboardingSubtitle'.tr(),
              style: theme.textTheme.bodySmall?.copyWith(
                color: colorScheme.onSurfaceVariant,
                height: 1.4,
              ),
            ),
          ),
          const Gap(SolSpace.md),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.card),
            child: ClipRRect(
              borderRadius: SolRadius.pillRadius,
              child: LinearProgressIndicator(
                value: state.progress,
                minHeight: 6,
                backgroundColor: colorScheme.surfaceContainerHighest,
              ),
            ),
          ),
          const Gap(SolSpace.md),
          for (final step in state.steps)
            _OnboardingStepRow(
              step: step,
              onTap: step.isCompleted
                  ? null
                  : () =>
                        step.onNavigate(context, _resolveRouter(context, ref)),
            ),
          const Gap(SolSpace.xs),
          InkWell(
            onTap: () {
              _openAccountPage(
                context,
                _resolveRouter(context, ref),
                ProgressRoute(),
                '/account/me/progress',
              );
            },
            child: Padding(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.card,
                SolSpace.sm + 2,
                SolSpace.card,
                SolSpace.lg,
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      'dashboardOnboardingViewProgress'.tr(),
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: colorScheme.onSurfaceVariant,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                  Icon(
                    Symbols.chevron_right,
                    size: 16,
                    color: colorScheme.onSurfaceVariant,
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _OnboardingStepRow extends StatelessWidget {
  final DashboardOnboardingStep step;
  final VoidCallback? onTap;

  const _OnboardingStepRow({required this.step, this.onTap});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final reward = step.reward;
    final rewardLabel = _formatRewardLabel(reward);

    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: SolSpace.card,
          vertical: SolSpace.sm + 2,
        ),
        child: Row(
          children: [
            Container(
              width: 32,
              height: 32,
              decoration: BoxDecoration(
                color: step.isCompleted
                    ? colorScheme.primary.withValues(alpha: 0.14)
                    : colorScheme.surfaceContainerHigh,
                shape: BoxShape.circle,
              ),
              child: Icon(
                step.isCompleted ? Symbols.check_circle : step.icon,
                size: 18,
                fill: step.isCompleted ? 1 : 0,
                color: step.isCompleted
                    ? colorScheme.primary
                    : colorScheme.onSurfaceVariant,
              ),
            ),
            const Gap(SolSpace.md),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Text(
                          step.title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: FontWeight.w600,
                            color: step.isCompleted
                                ? colorScheme.onSurfaceVariant
                                : colorScheme.onSurface,
                            decoration: step.isCompleted
                                ? TextDecoration.lineThrough
                                : null,
                          ),
                        ),
                      ),
                      if (rewardLabel != null) ...[
                        const Gap(SolSpace.sm),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: SolSpace.xs + 2,
                            vertical: 1,
                          ),
                          decoration: BoxDecoration(
                            color: colorScheme.primaryContainer.withValues(
                              alpha: 0.5,
                            ),
                            borderRadius: BorderRadius.circular(SolRadius.xs),
                          ),
                          child: Text(
                            rewardLabel,
                            style: theme.textTheme.labelSmall?.copyWith(
                              fontSize: 10,
                              color: colorScheme.primary,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                  const Gap(2),
                  Text(
                    step.summary,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant.withValues(
                        alpha: step.isCompleted ? 0.7 : 1.0,
                      ),
                    ),
                  ),
                ],
              ),
            ),
            if (!step.isCompleted) ...[
              const Gap(SolSpace.sm),
              Icon(
                Symbols.chevron_right,
                size: 16,
                color: colorScheme.onSurfaceVariant,
              ),
            ],
          ],
        ),
      ),
    );
  }

  String? _formatRewardLabel(SnProgressRewardDefinition? reward) {
    if (reward == null) return null;
    if (reward.experience > 0) return '+${reward.experience} EXP';
    if (reward.sourcePoints > 0) return '+${reward.sourcePoints}';
    return null;
  }
}
