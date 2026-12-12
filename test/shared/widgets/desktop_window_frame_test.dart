import 'package:flutter_test/flutter_test.dart';
import 'package:island/shared/widgets/desktop_window_frame.dart';
import 'package:material_ui/material_ui.dart';

void main() {
  testWidgets('secondary window title bar keeps a 32px title band', (
    tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Column(
          children: [
            SecondaryWindowTitleBar(title: const Text('Room name')),
          ],
        ),
      ),
    );

    expect(find.text('Room name'), findsOneWidget);
    expect(tester.getSize(find.byType(SecondaryWindowTitleBar)).height, 32);
  });
}
