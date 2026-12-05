import 'package:flutter_test/flutter_test.dart';
import 'package:island_editor/island_editor.dart';
import 'package:material_ui/material_ui.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';

/// Regression: the empty-state placeholder must sit exactly where the first
/// typed line lands, so the content field does not look misaligned.
void main() {
  testWidgets('composer placeholder aligns with typed text', (tester) async {
    final c = SolarEditorController(
      initialMarkdown: '',
      config: const SolarEditorConfig(placeholder: 'PLACEHOLDER'),
    );
    final title = TextEditingController();
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: Padding(
          padding: const EdgeInsets.all(20),
          child: Column(children: [
            TextField(
              controller: title,
              decoration: const InputDecoration(
                hintText: 'TITLEHINT',
                border: InputBorder.none,
                filled: false,
                isCollapsed: true,
                contentPadding: EdgeInsets.symmetric(vertical: 6),
              ),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: 56,
                  maxHeight: 320,
                ),
                child: IntrinsicHeight(
                  child: SolarBlockEditor(controller: c, shrinkWrap: true),
                ),
              ),
            ),
          ]),
        ),
      ),
    ));
    await tester.pump(const Duration(milliseconds: 500));

    Offset hintTopLeft(String s) {
      final f = find.byWidgetPredicate(
        (w) => w is RichText && w.text.toPlainText().contains(s),
      );
      return tester.getTopLeft(f.first);
    }

    final placeholder = hintTopLeft('PLACEHOLDER');

    // Type into the editor and measure the real first line.
    final node = c.editorState.getNodeAtPath([0])!;
    final t = c.editorState.transaction
      ..insertTextDelta(node, 0, Delta()..insert('TYPEDTEXT'));
    await c.editorState.apply(t);
    await tester.pump(const Duration(milliseconds: 500));

    final typed = hintTopLeft('TYPEDTEXT');

    expect(placeholder.dx, typed.dx);
    expect(placeholder.dy, typed.dy);
  });
}
