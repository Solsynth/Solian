import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:irondash_message_channel/irondash_message_channel.dart';
// ignore: implementation_imports
import 'package:super_native_extensions/src/native/context.dart';

import 'package:island/core/context_menu_context.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('re-registers the native menu context after the view race', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.macOS;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);

    const engineChannel = MethodChannel('dev.irondash.engine_context');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(engineChannel, (call) async {
      if (call.method == 'getEngineHandle') return 7;
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(engineChannel, null));

    final mockContext =
        superNativeExtensionsContext as MockMessageChannelContext;
    var newContextCalls = 0;
    mockContext.registerMockMethodCallHandler('MenuManager', (call) async {
      if (call.method == 'newContext') {
        newContextCalls++;
        if (newContextCalls == 1) {
          throw PlatformException(
            code: 'super_native_extensions_error',
            message: 'invalid engine handle',
          );
        }
      }
      return null;
    });

    // The first `MenuContext.instance()` fails while registering its native
    // context and leaves the cached instance behind; priming must retry.
    await ensureNativeContextMenuReady(retryDelay: Duration.zero);

    expect(newContextCalls, 2);
  });
}
