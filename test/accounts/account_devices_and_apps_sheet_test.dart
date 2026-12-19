import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/accounts/models/authorized_app.dart';
import 'package:island/accounts/widgets/account/account_authorized_apps.dart';
import 'package:island/accounts/widgets/account/account_devices.dart';
import 'package:material_ui/material_ui.dart';
import 'package:riverpod/misc.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final _now = DateTime.utc(2026, 12, 19, 12);

SnAuthSession _session(
  String id, {
  bool current = false,
  bool online = false,
  String? label,
  String category = 'device',
}) {
  return SnAuthSession(
    id: id,
    label: label ?? 'Solian Desktop',
    lastGrantedAt: _now,
    type: 0,
    accountId: 'account-1',
    createdAt: _now,
    updatedAt: _now,
    isCurrent: current,
    isOnline: online,
    category: category,
    ipAddress: '127.0.0.1',
  );
}

class _FakeDevices extends AuthDevicesNotifier {
  @override
  Future<PaginationState<SnAuthDeviceWithSession>> build() async {
    return PaginationState(
      items: [
        SnAuthDeviceWithSession(
          id: 'device-1',
          deviceId: 'dev-1',
          deviceName: 'MacBook Pro',
          deviceLabel: 'Work MacBook',
          accountId: 'account-1',
          platform: 4,
          sessions: [_session('s-1', current: true, online: true)],
          isCurrent: true,
          isOnline: true,
          trusted: true,
        ),
        SnAuthDeviceWithSession(
          id: 'device-2',
          deviceId: 'dev-2',
          deviceName: 'Safari on macOS',
          deviceLabel: null,
          accountId: 'account-1',
          platform: 1,
          sessions: [_session('s-2', label: 'Safari', category: 'browser')],
        ),
      ],
      isLoading: false,
      isReloading: false,
      totalCount: 2,
      hasMore: false,
      cursor: null,
    );
  }
}

class _FakeAuthorizedApps extends AuthorizedAppsNotifier {
  @override
  Future<PaginationState<AuthorizedApp>> build() async {
    return PaginationState(
      items: const [
        AuthorizedApp(
          id: 'auth-1',
          appId: 'app-1',
          appName: 'Solar Reader',
          appDescription: 'Third-party reader client for Solar Network',
          picture: null,
          background: null,
          scopes: ['openid', 'profile', 'email'],
          lastUsedAt: '2026-12-19T10:00:00Z',
        ),
      ],
      isLoading: false,
      isReloading: false,
      totalCount: 1,
      hasMore: false,
      cursor: null,
    );
  }
}

Future<void> _pumpSheet(
  WidgetTester tester, {
  required Widget child,
  required List<Override> overrides,
}) async {
  final container = ProviderContainer(overrides: overrides);
  addTearDown(container.dispose);

  await tester.runAsync(() async {
    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: container,
        child: EasyLocalization(
          supportedLocales: const [Locale('en', 'US')],
          path: 'assets/i18n',
          saveLocale: false,
          child: Builder(
            builder: (context) => MaterialApp(
              locale: const Locale('en', 'US'),
              supportedLocales: const [Locale('en', 'US')],
              localizationsDelegates: context.localizationDelegates,
              home: Scaffold(body: Center(child: child)),
            ),
          ),
        ),
      ),
    );
    await Future<void>.delayed(const Duration(milliseconds: 100));
  });
  await tester.pumpAndSettle();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  testWidgets('AccountSessionSheet renders devices and sessions tabs', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(600, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final sessions = [
      _session('s-1', current: true, online: true, label: 'Work MacBook'),
      _session('s-2', label: 'Safari Browser', category: 'browser'),
    ];

    await _pumpSheet(
      tester,
      child: const AccountSessionSheet(initialIndex: 0),
      overrides: [
        authDevicesProvider.overrideWith(_FakeDevices.new),
        authSessionsProvider().overrideWith(
          (ref) async => PaginatedResult<SnAuthSession>(
            items: sessions,
            totalCount: sessions.length,
            hasMore: false,
          ),
        ),
      ],
    );

    expect(find.text('Work MacBook'), findsOneWidget);
    expect(find.text('Web Browsers'), findsOneWidget);

    // Expand web browsers disclosure
    await tester.tap(find.text('Web Browsers'));
    await tester.pumpAndSettle();
    expect(find.text('Safari on macOS'), findsOneWidget);

    // Switch to Sessions tab
    await tester.tap(find.text('Sessions'));
    await tester.pumpAndSettle();
    expect(find.text('Safari Browser'), findsOneWidget);
    expect(find.text('Logout All Other Sessions'), findsOneWidget);

    // Expand a session tile to reveal provenance details
    await tester.tap(find.text('Safari Browser'));
    await tester.pumpAndSettle();
    expect(find.text('127.0.0.1'), findsOneWidget);
    expect(find.text('Logout Session'), findsOneWidget);
  });

  testWidgets('AccountAuthorizedAppsSheet renders app card and scopes editor', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(600, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await _pumpSheet(
      tester,
      child: const AccountAuthorizedAppsSheet(),
      overrides: [authorizedAppsProvider.overrideWith(_FakeAuthorizedApps.new)],
    );

    expect(find.text('Solar Reader'), findsOneWidget);
    expect(find.text('openid'), findsOneWidget);
    expect(find.text('Edit Permissions'), findsOneWidget);
    expect(find.text('Revoke Access'), findsOneWidget);

    // Open scopes editor sheet
    await tester.tap(find.text('Edit Permissions'));
    await tester.pumpAndSettle();
    expect(find.text('Permissions'), findsOneWidget);
    expect(find.text('Add custom scope'), findsOneWidget);
  });
}
