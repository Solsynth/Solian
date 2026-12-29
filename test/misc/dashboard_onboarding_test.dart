import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/screens/progress.dart';
import 'package:island/core/config.dart';
import 'package:island/misc/dashboard/onboarding_card.dart';
import 'package:material_symbols_icons/material_symbols_icons.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _StubUserInfo extends UserInfoNotifier {
  final SnAccount? _account;
  _StubUserInfo(this._account);

  @override
  Future<SnAccount?> build() async => _account;
}

SnAccount _sampleAccount({String id = 'acc-1'}) {
  final now = DateTime(2026, 1, 1);
  return SnAccount(
    id: id,
    createdAt: now,
    updatedAt: now,
    deletedAt: null,
    name: 'newcomer',
    nick: 'Newcomer',
    language: 'en-US',
    activatedAt: now,
    automatedId: null,
    isSuperuser: false,
    perkSubscription: null,
    profile: SnAccountProfile(
      id: 'prof-$id',
      experience: 0,
      level: 1,
      levelingProgress: 0,
      picture: null,
      background: null,
      verification: null,
      createdAt: now,
      updatedAt: now,
      deletedAt: null,
    ),
  );
}

List<SnAchievementState> _sampleStarterAchievements({
  bool avatarDone = false,
  bool postDone = false,
  bool reactionDone = false,
}) {
  return [
    SnAchievementState(
      identifier: 'first-avatar',
      title: 'Picture Perfect',
      summary: 'Set your profile picture for the first time',
      isCompleted: avatarDone,
      reward: const SnProgressRewardDefinition(experience: 25),
    ),
    SnAchievementState(
      identifier: 'initial-post',
      title: 'Initial Commit',
      summary: 'Say hello to the Solar Network world!',
      isCompleted: postDone,
      reward: const SnProgressRewardDefinition(experience: 50),
    ),
    SnAchievementState(
      identifier: 'initial-reaction',
      title: 'People have emotion',
      summary: 'React to a post for the first time',
      isCompleted: reactionDone,
      reward: const SnProgressRewardDefinition(sourcePoints: 10),
    ),
  ];
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  group('buildDashboardOnboardingState', () {
    test('matches curated starter achievements and tracks completion', () {
      final state = buildDashboardOnboardingState(
        _sampleStarterAchievements(avatarDone: true),
      );

      expect(state, isNotNull);
      expect(state!.totalCount, 3);
      expect(state.completedCount, 1);
      expect(state.isAllCompleted, isFalse);
      expect(state.steps.map((s) => s.identifier).toList(), [
        'first-avatar',
        'initial-post',
        'initial-reaction',
      ]);
      expect(state.steps[0].isCompleted, isTrue);
      expect(state.steps[0].reward, isNull);
      expect(state.steps[1].isCompleted, isFalse);
      expect(state.steps[1].reward?.experience, 50);
    });

    test('resolves completed starter stage inside a series achievement', () {
      final state = buildDashboardOnboardingState([
        const SnAchievementState(
          identifier: 'friends-5',
          title: 'Social Butterfly',
          summary: 'Make 5 friends',
          targetCount: 5,
          progressCount: 1,
          isCompleted: false,
          seriesIdentifier: 'friends',
          seriesTotalSteps: 5,
          seriesCompletedSteps: 1,
          seriesStages: [
            SnSeriesStage(
              identifier: 'friends-1',
              title: 'It Takes Two',
              seriesOrder: 1,
              targetCount: 1,
              isCompleted: true,
            ),
            SnSeriesStage(
              identifier: 'friends-5',
              title: 'Social Butterfly',
              seriesOrder: 2,
              targetCount: 5,
              isCompleted: false,
            ),
          ],
        ),
        const SnAchievementState(
          identifier: 'initial-post',
          title: 'Initial Commit',
          summary: 'Say hello to the Solar Network world!',
          isCompleted: false,
        ),
      ]);

      expect(state, isNotNull);
      expect(state!.totalCount, 2);
      expect(state.completedCount, 1);
      final friendsStep = state.steps.firstWhere(
        (s) => s.identifier == 'friends-1',
      );
      expect(friendsStep.isCompleted, isTrue);
    });

    test('returns null once all onboarding milestones are completed', () {
      final state = buildDashboardOnboardingState(
        _sampleStarterAchievements(
          avatarDone: true,
          postDone: true,
          reactionDone: true,
        ),
      );

      expect(state, isNull);
    });

    test(
      'falls back to non-hidden single-step achievements on custom servers',
      () {
        final state = buildDashboardOnboardingState(const [
          SnAchievementState(
            identifier: 'custom-hidden',
            title: 'Secret',
            summary: 'Hidden achievement',
            hidden: true,
            targetCount: 1,
          ),
          SnAchievementState(
            identifier: 'custom-welcome',
            title: 'Welcome Aboard',
            summary: 'Say hi to the server',
            sortOrder: 1,
            targetCount: 1,
          ),
          SnAchievementState(
            identifier: 'custom-grind',
            title: 'Veteran',
            summary: 'Post 100 times',
            sortOrder: 2,
            targetCount: 100,
          ),
        ]);

        expect(state, isNotNull);
        expect(state!.steps.map((s) => s.identifier), ['custom-welcome']);
      },
    );
  });

  group('DashboardOnboardingCard widget', () {
    testWidgets('renders progress, rewards, and dismisses per account', (
      tester,
    ) async {
      SharedPreferences.setMockInitialValues({});
      final prefs = await SharedPreferences.getInstance();
      final account = _sampleAccount(id: 'acc-42');

      await tester.runAsync(() async {
        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              sharedPreferencesProvider.overrideWithValue(prefs),
              userInfoProvider.overrideWith(() => _StubUserInfo(account)),
              achievementsProvider.overrideWith(
                (ref) async => _sampleStarterAchievements(avatarDone: true),
              ),
            ],
            child: EasyLocalization(
              supportedLocales: const [Locale('en', 'US')],
              path: 'assets/i18n',
              saveLocale: false,
              child: Builder(
                builder: (context) => MaterialApp(
                  locale: const Locale('en', 'US'),
                  supportedLocales: const [Locale('en', 'US')],
                  localizationsDelegates: context.localizationDelegates,
                  home: Scaffold(
                    body: Consumer(
                      builder: (context, ref, _) {
                        final state = ref.watch(dashboardOnboardingProvider);
                        if (state == null) {
                          return const Text('onboarding-hidden');
                        }
                        return SingleChildScrollView(
                          child: DashboardOnboardingCard(state: state),
                        );
                      },
                    ),
                  ),
                ),
              ),
            ),
          ),
        );
        await Future<void>.delayed(const Duration(milliseconds: 100));
      });
      await tester.pumpAndSettle();

      expect(find.byType(DashboardOnboardingCard), findsOneWidget);
      expect(find.text('Get Started'), findsOneWidget);
      expect(find.text('1/3'), findsOneWidget);
      expect(find.text('+50 EXP'), findsOneWidget);
      expect(find.text('+10'), findsOneWidget);
      expect(find.text('View all achievements & quests'), findsOneWidget);

      // Dismissing hides the card and persists under the account's prefs key.
      await tester.tap(find.byIcon(Symbols.close));
      await tester.pumpAndSettle();

      expect(find.byType(DashboardOnboardingCard), findsNothing);
      expect(find.text('onboarding-hidden'), findsOneWidget);
      expect(
        prefs.getBool('${kDashboardOnboardingDismissedPrefix}acc-42'),
        isTrue,
      );
    });
  });
}
