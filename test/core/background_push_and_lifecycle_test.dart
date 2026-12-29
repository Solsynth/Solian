import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/config.dart';
import 'package:island/core/lifecycle.dart';
import 'package:island/core/services/background_notification_service.dart';
import 'package:island/core/services/push_provider.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  group('computeMobileBackgroundTransition', () {
    test('non-mobile platforms never enter background or freeze ticking', () {
      const initial = MobileBackgroundState();
      for (final next in AppLifecycleState.values) {
        final result = computeMobileBackgroundTransition(
          isMobile: false,
          current: initial,
          next: next,
        );
        expect(result.isInBackground, isFalse);
        expect(result.isTickingFrozen, isFalse);
      }
    });

    test('mobile pauses and hides freeze ticking and mark background', () {
      const initial = MobileBackgroundState();

      final hidden = computeMobileBackgroundTransition(
        isMobile: true,
        current: initial,
        next: AppLifecycleState.hidden,
      );
      expect(hidden.isInBackground, isTrue);
      expect(hidden.isTickingFrozen, isTrue);

      final paused = computeMobileBackgroundTransition(
        isMobile: true,
        current: hidden,
        next: AppLifecycleState.paused,
      );
      expect(paused.isInBackground, isTrue);
      expect(paused.isTickingFrozen, isTrue);
    });

    test('mobile inactive while returning unfreezes ticking early', () {
      const frozen = MobileBackgroundState(
        isInBackground: true,
        isTickingFrozen: true,
      );
      final returning = computeMobileBackgroundTransition(
        isMobile: true,
        current: frozen,
        next: AppLifecycleState.inactive,
      );
      expect(returning.isInBackground, isTrue);
      expect(returning.isTickingFrozen, isFalse);

      final resumed = computeMobileBackgroundTransition(
        isMobile: true,
        current: returning,
        next: AppLifecycleState.resumed,
      );
      expect(resumed.isInBackground, isFalse);
      expect(resumed.isTickingFrozen, isFalse);
    });

    test('mobile inactive from foreground does not freeze ticking', () {
      const fg = MobileBackgroundState();
      final inactive = computeMobileBackgroundTransition(
        isMobile: true,
        current: fg,
        next: AppLifecycleState.inactive,
      );
      expect(inactive.isInBackground, isFalse);
      expect(inactive.isTickingFrozen, isFalse);
    });
  });

  group('SseEventParser', () {
    test('parses named events, ignores keepalive comments, handles CRLF', () {
      final parser = SseEventParser();

      expect(parser.addLine(': keepalive'), isNull);
      expect(parser.addLine(''), isNull);

      expect(parser.addLine('event: ready\r'), isNull);
      expect(parser.addLine('data: {"status":"connected"}\r'), isNull);
      final ready = parser.addLine('\r');
      expect(ready, isNotNull);
      expect(ready!.event, 'ready');
      expect(ready.data, '{"status":"connected"}');

      expect(parser.addLine('event: notification'), isNull);
      expect(parser.addLine('data: {"id":"abc",'), isNull);
      expect(parser.addLine('data: "topic":"messages.new"}'), isNull);
      final notif = parser.addLine('');
      expect(notif, isNotNull);
      expect(notif!.event, 'notification');
      expect(notif.data, '{"id":"abc",\n"topic":"messages.new"}');
    });
  });

  group('PushDeliveryMode', () {
    test('round-trips storage values with safe default', () {
      expect(
        PushDeliveryMode.fromStorage(PushDeliveryMode.firebase.storageValue),
        PushDeliveryMode.firebase,
      );
      expect(
        PushDeliveryMode.fromStorage(
          PushDeliveryMode.backgroundStream.storageValue,
        ),
        PushDeliveryMode.backgroundStream,
      );
      expect(PushDeliveryMode.fromStorage(null), PushDeliveryMode.firebase);
      expect(
        PushDeliveryMode.fromStorage('unknown_mode'),
        PushDeliveryMode.firebase,
      );
    });
  });

  group('shouldProbeFirebaseReachability', () {
    test('only probes when Android, Firebase mode, online, logged in, and not yet suggested', () {
      expect(
        shouldProbeFirebaseReachability(
          isSupportedPlatform: true,
          deliveryMode: PushDeliveryMode.firebase,
          alreadySuggested: false,
          hasConnectivity: true,
          isServerOnline: true,
          hasToken: true,
        ),
        isTrue,
      );

      expect(
        shouldProbeFirebaseReachability(
          isSupportedPlatform: false,
          deliveryMode: PushDeliveryMode.firebase,
          alreadySuggested: false,
          hasConnectivity: true,
          isServerOnline: true,
          hasToken: true,
        ),
        isFalse,
      );

      expect(
        shouldProbeFirebaseReachability(
          isSupportedPlatform: true,
          deliveryMode: PushDeliveryMode.backgroundStream,
          alreadySuggested: false,
          hasConnectivity: true,
          isServerOnline: true,
          hasToken: true,
        ),
        isFalse,
      );

      expect(
        shouldProbeFirebaseReachability(
          isSupportedPlatform: true,
          deliveryMode: PushDeliveryMode.firebase,
          alreadySuggested: true,
          hasConnectivity: true,
          isServerOnline: true,
          hasToken: true,
        ),
        isFalse,
      );

      expect(
        shouldProbeFirebaseReachability(
          isSupportedPlatform: true,
          deliveryMode: PushDeliveryMode.firebase,
          alreadySuggested: false,
          hasConnectivity: false,
          isServerOnline: true,
          hasToken: true,
        ),
        isFalse,
      );

      expect(
        shouldProbeFirebaseReachability(
          isSupportedPlatform: true,
          deliveryMode: PushDeliveryMode.firebase,
          alreadySuggested: false,
          hasConnectivity: true,
          isServerOnline: false,
          hasToken: true,
        ),
        isFalse,
      );
    });
  });

  testWidgets('showFirebaseUnreachableSseDialog renders and persists dismissal', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues({});
    final prefs = await SharedPreferences.getInstance();

    await tester.pumpWidget(
      ProviderScope(
        overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
        child: MaterialApp(
          home: Consumer(
            builder: (context, ref, _) => Scaffold(
              body: ElevatedButton(
                onPressed: () => showFirebaseUnreachableSseDialog(context, ref),
                child: const Text('Trigger'),
              ),
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Trigger'));
    await tester.pumpAndSettle();

    expect(find.byType(AlertDialog), findsOneWidget);
    expect(find.text('firebaseUnreachableDialogTitle'), findsOneWidget);
    expect(find.text('firebaseUnreachableDialogSwitch'), findsOneWidget);
    expect(find.text('firebaseUnreachableDialogDismiss'), findsOneWidget);

    await tester.tap(find.text('firebaseUnreachableDialogDismiss'));
    await tester.pumpAndSettle();

    expect(find.byType(AlertDialog), findsNothing);
    expect(prefs.getBool(kAppFirebaseFallbackSuggested), isTrue);
  });
}
