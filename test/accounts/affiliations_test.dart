import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/screens/affiliation_detail.dart';
import 'package:island/accounts/screens/affiliations.dart';
import 'package:material_ui/material_ui.dart' as mui;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final _regularAccount = SnAccount.fromJson({
  'id': 'account-1',
  'name': 'alice',
  'nick': 'Alice',
  'language': 'en-US',
  'is_superuser': false,
  'automated_id': null,
  'profile': {
    'id': 'profile-1',
    'experience': 0,
    'level': 0,
    'leveling_progress': 0.0,
    'created_at': '2026-01-01T00:00:00Z',
    'updated_at': '2026-01-01T00:00:00Z',
  },
  'perk_subscription': null,
  'activated_at': '2026-01-01T00:00:00Z',
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-01T00:00:00Z',
  'deleted_at': null,
});

class _FakeUserInfo extends UserInfoNotifier {
  @override
  Future<SnAccount?> build() async => _regularAccount;
}

SnAffiliationSpell _inviteSpell({
  String id = 'spell-1',
  String spell = 'SOLAR123',
  DateTime? affectedAt,
  DateTime? expiresAt,
}) {
  return SnAffiliationSpell.fromJson({
    'id': id,
    'spell': spell,
    'type': 0,
    'meta': {'max_usages': 1, 'skip_tests': true},
    'account_id': 'account-1',
    'affected_at': affectedAt?.toIso8601String(),
    'expires_at': expiresAt?.toIso8601String(),
    'created_at': '2026-10-01T10:00:00Z',
    'updated_at': '2026-10-01T10:00:00Z',
  });
}

void main() {
  setUpAll(() async {
    TestWidgetsFlutterBinding.ensureInitialized();
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
    EasyLocalization.logger.enableBuildModes = [];
  });

  Widget wrapWithApp(Widget child, {List<dynamic> overrides = const []}) {
    return ProviderScope(
      overrides: [
        userInfoProvider.overrideWith(_FakeUserInfo.new),
        ...overrides.cast(),
      ],
      child: mui.MaterialApp(
        theme: mui.ThemeData(
          colorScheme: mui.ColorScheme.fromSeed(seedColor: Colors.indigo),
        ),
        home: mui.Scaffold(body: child),
      ),
    );
  }

  testWidgets(
    'CreateSpellSheet shows purchase limits and ToS responsibility notice',
    (tester) async {
      await tester.pumpWidget(
        wrapWithApp(const CreateSpellSheet(canManage: false)),
      );
      await tester.pumpAndSettle();

      expect(find.text('affiliationPurchasePrice'), findsOneWidget);
      expect(find.text('affiliationPurchaseCost'), findsOneWidget);
      expect(find.text('affiliationPurchaseCostValue'), findsOneWidget);
      expect(find.text('affiliationPurchaseLimit'), findsOneWidget);
      expect(find.text('affiliationPurchaseLimitValue'), findsNWidgets(2));
      expect(find.text('affiliationPurchaseUsage'), findsOneWidget);
      expect(find.text('affiliationInviteNoticeTitle'), findsOneWidget);
      expect(find.text('affiliationInviteNoticeBody'), findsOneWidget);
    },
  );

  testWidgets(
    'CreateSpellSheet for manager toggles between tracking and invite views',
    (tester) async {
      await tester.pumpWidget(
        wrapWithApp(const CreateSpellSheet(canManage: true)),
      );
      await tester.pumpAndSettle();

      expect(find.text('affiliationKindTracking'), findsOneWidget);
      expect(find.text('affiliationInviteNoticeTitle'), findsNothing);

      await tester.tap(find.text('affiliationTypeInvite'));
      await tester.pumpAndSettle();

      expect(find.text('affiliationInviteNoticeTitle'), findsOneWidget);
      expect(find.text('affiliationPurchaseLimit'), findsOneWidget);
    },
  );

  testWidgets(
    'AffiliationDetailScreen renders spell hero, details, and invite notice',
    (tester) async {
      final spell = _inviteSpell();
      await tester.pumpWidget(
        wrapWithApp(
          const AffiliationDetailScreen(id: 'spell-1'),
          overrides: [
            affiliationSpellProvider(
              'spell-1',
            ).overrideWith((ref) async => spell),
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('SOLAR123'), findsOneWidget);
      expect(find.text('affiliationStatusActive'), findsOneWidget);
      expect(find.text('affiliationDetails'), findsOneWidget);
      expect(find.text('affiliationUsageSingle'), findsOneWidget);
      expect(find.text('affiliationOnboardingTestsSkipped'), findsOneWidget);
      expect(find.text('affiliationInviteNoticeTitle'), findsOneWidget);
      expect(find.text('affiliationInviteNoticeBody'), findsOneWidget);
    },
  );

  testWidgets(
    'AffiliationDetailScreen shows redeemed status when invite is used',
    (tester) async {
      final spell = _inviteSpell(affectedAt: DateTime.utc(2026, 10, 2, 12, 0));
      await tester.pumpWidget(
        wrapWithApp(
          const AffiliationDetailScreen(id: 'spell-1'),
          overrides: [
            affiliationSpellProvider(
              'spell-1',
            ).overrideWith((ref) async => spell),
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('affiliationStatusUsed'), findsOneWidget);
      expect(find.text('affiliationUsedAt'), findsOneWidget);
    },
  );
}
