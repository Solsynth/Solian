import 'package:flutter_test/flutter_test.dart';
import 'package:island/activity/pulsar_models.dart';

void main() {
  test('literature is a first-class Pulsar domain', () {
    expect(PulsarDomain.mediaDomains, contains(PulsarDomain.literature));
    expect(PulsarDomain.all, contains(PulsarDomain.literature));
    expect(PulsarDomain.tracksReadingProgress(PulsarDomain.book), isTrue);
    expect(PulsarDomain.tracksReadingProgress(PulsarDomain.literature), isTrue);
    expect(PulsarDomain.tracksReadingProgress(PulsarDomain.music), isFalse);
  });

  test('literature collections default to a reading list', () {
    expect(PulsarCollectionKind.all, contains(PulsarCollectionKind.reading));
    expect(
      PulsarCollectionKind.defaultForDomain(PulsarDomain.literature),
      PulsarCollectionKind.reading,
    );
    expect(
      PulsarCollectionKind.defaultForDomain(PulsarDomain.music),
      PulsarCollectionKind.playlist,
    );
    expect(
      PulsarCollectionKind.trackingForDomain(PulsarDomain.literature),
      PulsarCollectionKind.reading,
    );
    expect(
      PulsarCollectionKind.trackingForDomain(PulsarDomain.anime),
      PulsarCollectionKind.watchlist,
    );
  });
}
