import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/shared/widgets/content/media_playback.dart';
import 'package:material_ui/material_ui.dart' as mui;
import 'package:media_kit/media_kit.dart';

class _FakePlayerStream implements PlayerStream {
  final playingController = StreamController<bool>.broadcast();
  final completedController = StreamController<bool>.broadcast();
  final positionController = StreamController<Duration>.broadcast();
  final durationController = StreamController<Duration>.broadcast();
  final bufferController = StreamController<Duration>.broadcast();

  @override
  Stream<bool> get playing => playingController.stream;

  @override
  Stream<bool> get completed => completedController.stream;

  @override
  Stream<Duration> get position => positionController.stream;

  @override
  Stream<Duration> get duration => durationController.stream;

  @override
  Stream<Duration> get buffer => bufferController.stream;

  Future<void> dispose() async {
    await playingController.close();
    await completedController.close();
    await positionController.close();
    await durationController.close();
    await bufferController.close();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakePlayer implements Player {
  _FakePlayer();

  final _FakePlayerStream fakeStream = _FakePlayerStream();
  PlayerState _state = const PlayerState();
  bool disposed = false;

  @override
  PlayerStream get stream => fakeStream;

  @override
  PlayerState get state => _state;

  void emitPlaying(bool value) {
    _state = _state.copyWith(playing: value);
    fakeStream.playingController.add(value);
  }

  void emitCompleted(bool value) {
    _state = _state.copyWith(
      completed: value,
      playing: value ? false : _state.playing,
    );
    fakeStream.completedController.add(value);
  }

  @override
  Future<void> open(Playable playable, {bool play = true}) async {
    if (play) emitPlaying(true);
  }

  @override
  Future<void> play() async {
    emitPlaying(true);
  }

  @override
  Future<void> pause() async {
    emitPlaying(false);
  }

  @override
  Future<void> playOrPause() async {
    if (_state.playing) {
      await pause();
    } else {
      await play();
    }
  }

  @override
  Future<void> dispose() async {
    disposed = true;
    await fakeStream.dispose();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _TestMediaPlaybackController extends MediaPlaybackController {
  _TestMediaPlaybackController(this.onCreatePlayer);

  final _FakePlayer Function() onCreatePlayer;

  @override
  Player createPlayer() => onCreatePlayer();
}

void main() {
  group('MediaPlaybackController', () {
    test('closes docked audio when playback finishes', () async {
      late _FakePlayer fakePlayer;
      final container = ProviderContainer(
        overrides: [
          mediaPlaybackProvider.overrideWith(
            () =>
                _TestMediaPlaybackController(() => fakePlayer = _FakePlayer()),
          ),
        ],
      );
      addTearDown(container.dispose);

      final controller = container.read(mediaPlaybackProvider.notifier);
      await controller.open(
        uri: 'https://example.com/song.mp3',
        title: 'song.mp3',
        kind: MediaPlaybackKind.audio,
        autoplay: true,
      );
      await Future<void>.delayed(Duration.zero);

      controller.dockWhenReleased('https://example.com/song.mp3');
      expect(container.read(mediaPlaybackProvider).docked, isTrue);

      fakePlayer.emitCompleted(true);
      await Future<void>.delayed(Duration.zero);

      final state = container.read(mediaPlaybackProvider);
      expect(state.hasMedia, isFalse);
      expect(state.docked, isFalse);
      expect(fakePlayer.disposed, isTrue);
    });

    test('closes instead of docking when released while paused', () async {
      late _FakePlayer fakePlayer;
      final container = ProviderContainer(
        overrides: [
          mediaPlaybackProvider.overrideWith(
            () =>
                _TestMediaPlaybackController(() => fakePlayer = _FakePlayer()),
          ),
        ],
      );
      addTearDown(container.dispose);

      final controller = container.read(mediaPlaybackProvider.notifier);
      await controller.open(
        uri: 'https://example.com/clip.mp4',
        title: 'clip.mp4',
        kind: MediaPlaybackKind.video,
        autoplay: true,
      );
      await Future<void>.delayed(Duration.zero);

      await fakePlayer.pause();
      await Future<void>.delayed(Duration.zero);

      controller.dockWhenReleased('https://example.com/clip.mp4');
      await Future<void>.delayed(Duration.zero);

      final state = container.read(mediaPlaybackProvider);
      expect(state.hasMedia, isFalse);
      expect(state.docked, isFalse);
      expect(fakePlayer.disposed, isTrue);
    });

    test(
      'closes if an in-flight pause arrives right after dockWhenReleased',
      () async {
        late _FakePlayer fakePlayer;
        final container = ProviderContainer(
          overrides: [
            mediaPlaybackProvider.overrideWith(
              () => _TestMediaPlaybackController(
                () => fakePlayer = _FakePlayer(),
              ),
            ),
          ],
        );
        addTearDown(container.dispose);

        final controller = container.read(mediaPlaybackProvider.notifier);
        await controller.open(
          uri: 'https://example.com/clip.mp4',
          title: 'clip.mp4',
          kind: MediaPlaybackKind.video,
          autoplay: true,
        );
        await Future<void>.delayed(Duration.zero);

        // Release happens before the async pause event arrives.
        controller.dockWhenReleased('https://example.com/clip.mp4');
        expect(container.read(mediaPlaybackProvider).docked, isTrue);

        // Late pause event from before leaving arrives within the grace window.
        fakePlayer.emitPlaying(false);
        await Future<void>.delayed(Duration.zero);

        final state = container.read(mediaPlaybackProvider);
        expect(state.hasMedia, isFalse);
        expect(state.docked, isFalse);
        expect(fakePlayer.disposed, isTrue);
      },
    );

    test('stays docked when paused intentionally after grace period', () async {
      late _FakePlayer fakePlayer;
      final container = ProviderContainer(
        overrides: [
          mediaPlaybackProvider.overrideWith(
            () =>
                _TestMediaPlaybackController(() => fakePlayer = _FakePlayer()),
          ),
        ],
      );
      addTearDown(container.dispose);

      final controller = container.read(mediaPlaybackProvider.notifier);
      await controller.open(
        uri: 'https://example.com/song.mp3',
        title: 'song.mp3',
        kind: MediaPlaybackKind.audio,
        autoplay: true,
      );
      await Future<void>.delayed(Duration.zero);

      controller.dockWhenReleased('https://example.com/song.mp3');
      expect(container.read(mediaPlaybackProvider).docked, isTrue);

      await Future<void>.delayed(const Duration(milliseconds: 400));
      fakePlayer.emitPlaying(false);
      await Future<void>.delayed(Duration.zero);

      final state = container.read(mediaPlaybackProvider);
      expect(state.hasMedia, isTrue);
      expect(state.docked, isTrue);
      expect(state.playing, isFalse);
      expect(fakePlayer.disposed, isFalse);
    });
  });

  group('Dock widgets unmount after exit animation', () {
    testWidgets('MediaPlaybackDock unmounts to SizedBox.shrink after close', (
      tester,
    ) async {
      late _FakePlayer fakePlayer;
      final container = ProviderContainer(
        overrides: [
          mediaPlaybackProvider.overrideWith(
            () =>
                _TestMediaPlaybackController(() => fakePlayer = _FakePlayer()),
          ),
        ],
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: const mui.MaterialApp(
            home: mui.Scaffold(body: MediaPlaybackDock()),
          ),
        ),
      );

      final controller = container.read(mediaPlaybackProvider.notifier);
      unawaited(
        controller.open(
          uri: 'https://example.com/song.mp3',
          title: 'Test Track',
          kind: MediaPlaybackKind.audio,
          autoplay: true,
        ),
      );
      await tester.pump();
      controller.dockWhenReleased('https://example.com/song.mp3');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      expect(find.text('Test Track'), findsOneWidget);

      await tester.runAsync(() => controller.close());
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pump();

      expect(find.text('Test Track'), findsNothing);
      expect(fakePlayer.disposed, isTrue);
    });
  });
}
