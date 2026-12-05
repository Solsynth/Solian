import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/chat/models/redirect_data.dart';
import 'package:island/chat/widgets/message_item.dart';
import 'package:island/core/config.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

const _sourceRoomName = 'General';
const _now = 1712000000000;

Map<String, dynamic> _sender({
  required String memberId,
  required String accountId,
  String? memberNick,
  required String accountName,
  required String accountNick,
}) {
  return {
    'id': memberId,
    'chat_room_id': 'room-source',
    'account_id': accountId,
    'nick': memberNick,
    'realm_nick': null,
    'account': {
      'id': accountId,
      'name': accountName,
      'nick': accountNick,
      'language': 'en',
      'region': 'US',
      'activated_at': null,
      'is_superuser': false,
      'automated_id': null,
      'profile': {
        'id': 'profile-$accountId',
        'experience': 0,
        'level': 1,
        'leveling_progress': 0,
        'picture': null,
        'background': null,
        'created_at': _now,
        'updated_at': _now,
      },
      // Redirect snapshots store timestamps as epoch milliseconds.
      'created_at': _now,
      'updated_at': _now,
    },
  };
}

Map<String, dynamic> _historyRedirect({
  int messageCount = 3,
  String aliceMemberNick = '',
  String aliceAccountNick = '',
}) {
  final messages = [
    {
      'id': 'message-1',
      'type': 'text',
      'content': 'first\n  message',
      'sender_id': 'member-alice',
      'attachments': <dynamic>[],
      'created_at': _now,
    },
    {
      'id': 'message-2',
      'type': 'text',
      'content': 'second message',
      'sender_id': 'member-bob',
      'attachments': <dynamic>[],
      'created_at': _now + 1000,
    },
    {
      'id': 'message-3',
      'type': 'text',
      'content': 'third message',
      'sender_id': 'member-carol',
      'attachments': <dynamic>[],
      'created_at': _now + 2000,
    },
  ];

  return {
    'version': 2,
    'kind': 'history_segment',
    'source_room_id': 'room-source',
    'source_room': {
      'id': 'room-source',
      'name': _sourceRoomName,
      'type': 'Group',
    },
    'range': {'message_count': messageCount},
    'sender_map': {
      'member-alice': _sender(
        memberId: 'member-alice',
        accountId: 'account-alice',
        memberNick: aliceMemberNick,
        accountName: 'alice',
        accountNick: aliceAccountNick,
      ),
      'member-bob': _sender(
        memberId: 'member-bob',
        accountId: 'account-bob',
        memberNick: 'Bob',
        accountName: 'bob',
        accountNick: 'Bob',
      ),
      'member-carol': _sender(
        memberId: 'member-carol',
        accountId: 'account-carol',
        memberNick: '',
        accountName: 'carol',
        accountNick: '',
      ),
    },
    'messages': messages,
    'redirected_by': _sender(
      memberId: 'member-dave',
      accountId: 'account-dave',
      memberNick: '',
      accountName: 'dave',
      accountNick: '',
    ),
    'redirected_to_room': {'id': 'room-destination', 'name': 'Announcements'},
  };
}

Widget _wrap(Widget child, {required SharedPreferences preferences}) {
  return ProviderScope(
    overrides: [sharedPreferencesProvider.overrideWithValue(preferences)],
    child: EasyLocalization(
      supportedLocales: const [Locale('en', 'US')],
      path: 'assets/i18n',
      saveLocale: false,
      child: Builder(
        builder: (context) => MaterialApp(
          locale: const Locale('en', 'US'),
          supportedLocales: const [Locale('en', 'US')],
          localizationsDelegates: context.localizationDelegates,
          theme: ThemeData(
            colorScheme: ColorScheme.fromSeed(seedColor: Colors.indigo),
          ),
          home: Scaffold(
            body: Center(child: SizedBox(width: 360, child: child)),
          ),
        ),
      ),
    ),
  );
}

Future<void> _pump(
  WidgetTester tester,
  Widget child, {
  required SharedPreferences preferences,
}) async {
  await tester.runAsync(() async {
    await tester.pumpWidget(_wrap(child, preferences: preferences));
    await Future<void>.delayed(const Duration(milliseconds: 100));
  });
  await tester.pumpAndSettle();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    SharedPreferences.setMockInitialValues({});
    await EasyLocalization.ensureInitialized();
  });

  group('SnRedirectData history senders', () {
    test('blank member nick falls through to the account name', () {
      final redirect = SnRedirectData.fromJson(_historyRedirect());

      expect(redirect.messageCount, 3);
      expect(redirect.historyMessages, hasLength(3));
      expect(redirect.historyMessageSenderName(0), 'alice');
      expect(redirect.historyMessageSenderAccountName(0), 'alice');
    });

    test('account nick wins over account name when both exist', () {
      final redirect = SnRedirectData.fromJson(
        _historyRedirect(aliceAccountNick: 'Alice'),
      );

      expect(redirect.historyMessageSenderName(0), 'Alice');
    });

    test('parses redirect account timestamps stored as epoch milliseconds', () {
      final redirect = SnRedirectData.fromJson(_historyRedirect());

      final account = redirect.historyMessageSenderAccount(0);
      expect(account, isNotNull);
      expect(account!.id, 'account-alice');
      expect(account.name, 'alice');
      expect(
        account.createdAt,
        DateTime.fromMillisecondsSinceEpoch(_now, isUtc: true),
      );
    });

    test('preview collapses whitespace into a single line', () {
      final redirect = SnRedirectData.fromJson(_historyRedirect());

      expect(redirect.historyMessagePreviewText(0), 'first message');
    });
  });

  testWidgets(
    'history card previews the first messages and opens a named sheet',
    (tester) async {
      SharedPreferences.setMockInitialValues({});
      final preferences = await SharedPreferences.getInstance();
      await tester.binding.setSurfaceSize(const Size(600, 900));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final redirect = SnRedirectData.fromJson(_historyRedirect());
      await _pump(
        tester,
        RedirectMessageCard(redirect: redirect, textColor: Colors.black),
        preferences: preferences,
      );

      expect(
        find.text('Redirected history from $_sourceRoomName'),
        findsOneWidget,
      );
      expect(find.text('3 messages'), findsOneWidget);
      expect(find.textContaining('alice: first message'), findsOneWidget);
      expect(find.textContaining('Bob: second message'), findsOneWidget);
      expect(find.text('+1 more'), findsOneWidget);

      await tester.tap(find.byType(RedirectMessageCard));
      await tester.pumpAndSettle();

      expect(find.byType(SelectionArea), findsOneWidget);
      expect(find.byType(AccountName), findsNWidgets(3));
      expect(
        find.descendant(
          of: find.byType(ListView),
          matching: find.text('alice'),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(
          of: find.byType(ListView),
          matching: find.text('carol'),
        ),
        findsOneWidget,
      );
    },
  );
}
