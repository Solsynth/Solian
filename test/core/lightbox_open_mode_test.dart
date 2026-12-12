import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:island/core/config.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  Future<ProviderContainer> container() async {
    SharedPreferences.setMockInitialValues({});
    final prefs = await SharedPreferences.getInstance();
    final container = ProviderContainer(
      overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
    );
    addTearDown(container.dispose);
    return container;
  }

  test('media viewer opens in place by default', () async {
    final ref = await container();
    expect(ref.read(lightboxOpenModeProvider), kLightboxOpenModeInline);
  });

  test('media viewer mode persists and rejects unknown values', () async {
    SharedPreferences.setMockInitialValues({});
    final prefs = await SharedPreferences.getInstance();
    final ref = ProviderContainer(
      overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
    );
    addTearDown(ref.dispose);

    ref.read(lightboxOpenModeProvider.notifier).setMode(kLightboxOpenModeWindow);
    expect(ref.read(lightboxOpenModeProvider), kLightboxOpenModeWindow);
    expect(prefs.getString(kAppLightboxOpenMode), kLightboxOpenModeWindow);

    ref.read(lightboxOpenModeProvider.notifier).setMode('bogus');
    expect(ref.read(lightboxOpenModeProvider), kLightboxOpenModeInline);
  });
}
