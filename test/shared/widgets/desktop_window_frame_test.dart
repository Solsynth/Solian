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
          children: [SecondaryWindowTitleBar(title: const Text('Room name'))],
        ),
      ),
    );

    expect(find.text('Room name'), findsOneWidget);
    expect(tester.getSize(find.byType(SecondaryWindowTitleBar)).height, 32);
  });

  testWidgets('double-clicking main window title bar toggles maximize', (
    tester,
  ) async {
    var toggleCount = 0;

    await tester.pumpWidget(
      MaterialApp(
        home: MvdWindowFrame(
          isDesktopPlatform: true,
          title: const Text('Solar Network'),
          onToggleMaximize: () => toggleCount++,
          child: const SizedBox.expand(),
        ),
      ),
    );

    final titleFinder = find.text('Solar Network');
    await tester.tap(titleFinder);
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(titleFinder);
    await tester.pumpAndSettle();

    expect(toggleCount, 1);
  });

  testWidgets('double-clicking secondary window title bar toggles maximize', (
    tester,
  ) async {
    var toggleCount = 0;

    await tester.pumpWidget(
      MaterialApp(
        home: Column(
          children: [
            SecondaryWindowTitleBar(
              title: const Text('Room name'),
              onToggleMaximize: () => toggleCount++,
            ),
          ],
        ),
      ),
    );

    final titleFinder = find.text('Room name');
    await tester.tap(titleFinder);
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(titleFinder);
    await tester.pumpAndSettle();

    expect(toggleCount, 1);
  });
}
