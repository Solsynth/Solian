import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/config.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('macOS software voice processing is enabled by default', () async {
    SharedPreferences.setMockInitialValues({});
    final prefs = await SharedPreferences.getInstance();
    final container = ProviderContainer(
      overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
    );
    addTearDown(container.dispose);

    expect(container.read(macosCallSoftwareVoiceProcessingProvider), isTrue);
  });

  test('macOS software voice processing persists updates', () async {
    SharedPreferences.setMockInitialValues({});
    final prefs = await SharedPreferences.getInstance();
    final container = ProviderContainer(
      overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
    );
    addTearDown(container.dispose);

    container
        .read(macosCallSoftwareVoiceProcessingProvider.notifier)
        .setEnabled(false);
    expect(container.read(macosCallSoftwareVoiceProcessingProvider), isFalse);
    expect(prefs.getBool(kAppMacosCallSoftwareVoiceProcessing), isFalse);

    container
        .read(macosCallSoftwareVoiceProcessingProvider.notifier)
        .setEnabled(true);
    expect(container.read(macosCallSoftwareVoiceProcessingProvider), isTrue);
    expect(prefs.getBool(kAppMacosCallSoftwareVoiceProcessing), isTrue);
  });
}
