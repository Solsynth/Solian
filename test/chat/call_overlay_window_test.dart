import 'dart:typed_data';
import 'dart:ui' show PointerDeviceKind;

import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/chat/pods/call.dart';
import 'package:island/chat/widgets/call_overlay_window.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:livekit_client/livekit_client.dart' as lk;
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class _EmptyResponseAdapter implements HttpClientAdapter {
  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions _,
    Stream<Uint8List>? _,
    Future<void>? _,
  ) async => ResponseBody.fromString(
    '{}',
    200,
    headers: {
      Headers.contentTypeHeader: ['application/json'],
    },
  );
}

class _FakeLkParticipant extends Fake implements lk.Participant {
  @override
  final bool isSpeaking;

  @override
  final double audioLevel;

  @override
  final DateTime? lastSpokeAt;

  _FakeLkParticipant({
    this.isSpeaking = false,
    this.audioLevel = 0.0,
    this.lastSpokeAt,
  });
}

CallParticipantLive _makeLive({
  required String identity,
  required String name,
  bool isSpeaking = false,
  double audioLevel = 0.0,
  DateTime? lastSpokeAt,
}) {
  return CallParticipantLive(
    participant: CallParticipant(
      identity: identity,
      name: name,
      joinedAt: DateTime(2026, 12, 12, 12, 0, 0),
    ),
    remoteParticipant: _FakeLkParticipant(
      isSpeaking: isSpeaking,
      audioLevel: audioLevel,
      lastSpokeAt: lastSpokeAt,
    ),
  );
}

void main() {
  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  test(
    'overlay opacity and scale providers default to 1.0 and clamp',
    () async {
      final preferences = await SharedPreferences.getInstance();
      final container = ProviderContainer(
        overrides: [sharedPreferencesProvider.overrideWithValue(preferences)],
      );
      addTearDown(container.dispose);

      expect(container.read(desktopCallOverlayOpacityProvider), 1.0);
      expect(container.read(desktopCallOverlayScaleProvider), 1.0);

      container
          .read(desktopCallOverlayOpacityProvider.notifier)
          .setOpacity(0.05);
      expect(container.read(desktopCallOverlayOpacityProvider), 0.2);

      container.read(desktopCallOverlayScaleProvider.notifier).setScale(2.5);
      expect(container.read(desktopCallOverlayScaleProvider), 1.6);
    },
  );

  test('resolveCallOverlayAxis switches between vertical and horizontal', () {
    expect(resolveCallOverlayAxis(const Size(240, 320)), Axis.vertical);
    expect(resolveCallOverlayAxis(const Size(240, 240)), Axis.vertical);
    expect(resolveCallOverlayAxis(const Size(420, 120)), Axis.horizontal);
    expect(resolveCallOverlayAxis(const Size(480, 88)), Axis.horizontal);
  });

  test('sortOverlayParticipants prioritizes speakers then recent speakers', () {
    final now = DateTime(2026, 12, 12, 12, 0, 0);
    final silentAlpha = _makeLive(identity: 'a', name: 'Alice');
    final recentSpeaker = _makeLive(
      identity: 'b',
      name: 'Bob',
      lastSpokeAt: now.subtract(const Duration(seconds: 5)),
    );
    final quietSpeaker = _makeLive(
      identity: 'c',
      name: 'Charlie',
      isSpeaking: true,
      audioLevel: 0.3,
    );
    final loudSpeaker = _makeLive(
      identity: 'd',
      name: 'Dana',
      isSpeaking: true,
      audioLevel: 0.9,
    );

    final sorted = sortOverlayParticipants([
      silentAlpha,
      recentSpeaker,
      quietSpeaker,
      loudSpeaker,
    ]);

    expect(sorted.map((p) => p.participant.identity).toList(), [
      'd',
      'c',
      'b',
      'a',
    ]);
  });

  test(
    'controller degrades safely when multiViewDesktopEnabled is false',
    () async {
      final id = await CallOverlayWindowController.instance.open();
      expect(id, -1);
      expect(CallOverlayWindowController.instance.isOpen, isFalse);
    },
  );

  testWidgets('call overlay window builds with localization delegates', (
    tester,
  ) async {
    final preferences = await SharedPreferences.getInstance();
    final dio = Dio()..httpClientAdapter = _EmptyResponseAdapter();

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(preferences),
          apiClientProvider.overrideWithValue(dio),
        ],
        child: const CallOverlayWindowApp(viewId: 1),
      ),
    );
    await tester.pump();

    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'desktop call overlay hides chrome at rest and reveals controls on hover',
    (tester) async {
      final preferences = await SharedPreferences.getInstance();
      final dio = Dio()..httpClientAdapter = _EmptyResponseAdapter();

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            sharedPreferencesProvider.overrideWithValue(preferences),
            apiClientProvider.overrideWithValue(dio),
          ],
          child: Consumer(
            builder: (context, ref, _) => MaterialApp(
              theme: ref.watch(themeProvider).dark,
              home: const Center(
                child: SizedBox(
                  width: 240,
                  height: 320,
                  child: DesktopCallOverlayBody(),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // At rest, hover chrome is hidden (opacity 0).
      final opacitiesAtRest = tester
          .widgetList<AnimatedOpacity>(find.byType(AnimatedOpacity))
          .map((w) => w.opacity)
          .toList();
      expect(opacitiesAtRest, everyElement(0.0));

      // Hover over the overlay to reveal controls.
      final gesture = await tester.createGesture(kind: PointerDeviceKind.mouse);
      await gesture.addPointer(location: Offset.zero);
      addTearDown(gesture.removePointer);
      await gesture.moveTo(
        tester.getCenter(find.byType(DesktopCallOverlayBody)),
      );
      await tester.pumpAndSettle();

      final opacitiesHovered = tester
          .widgetList<AnimatedOpacity>(find.byType(AnimatedOpacity))
          .map((w) => w.opacity)
          .toList();
      expect(opacitiesHovered, contains(1.0));

      // Toggle speakers-only mode while hovered.
      await tester.tap(find.byIcon(Symbols.group).first);
      await tester.pumpAndSettle();
      expect(find.byIcon(Symbols.record_voice_over), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('desktop call overlay adapts cleanly to slim horizontal strip', (
    tester,
  ) async {
    final preferences = await SharedPreferences.getInstance();
    final dio = Dio()..httpClientAdapter = _EmptyResponseAdapter();

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(preferences),
          apiClientProvider.overrideWithValue(dio),
        ],
        child: Consumer(
          builder: (context, ref, _) => MaterialApp(
            theme: ref.watch(themeProvider).dark,
            home: const Center(
              child: SizedBox(
                width: 480,
                height: 88,
                child: DesktopCallOverlayBody(),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final gesture = await tester.createGesture(kind: PointerDeviceKind.mouse);
    await gesture.addPointer(location: Offset.zero);
    addTearDown(gesture.removePointer);
    await gesture.moveTo(tester.getCenter(find.byType(DesktopCallOverlayBody)));
    await tester.pumpAndSettle();

    expect(find.byIcon(Symbols.mic), findsOneWidget);
    expect(find.byIcon(Symbols.call_end), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
