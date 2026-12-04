/// The on-device web fetch plugin.
///
/// Fetching from the user's own connection avoids bot checks aimed at the
/// server's address, and only makes requests the server would have made anyway
/// — which is why it is on by default and eager.
library;

import 'package:easy_localization/easy_localization.dart';
import 'package:island/thoughts/plugins/local_tool.dart';
import 'package:island/thoughts/plugins/local_web_tools.dart';
import 'package:island/thoughts/plugins/plugin.dart';

/// The key the single web switch was stored under before fetch became a switch
/// of its own.
///
/// The plugin inherits it rather than starting from its own default, so the
/// choice every user who already made it stands — including a user who had
/// turned it off and must not find a network capability granted back to them.
const String kLocalWebToolsStoreKey = 'solian_thought_local_tools_web';

/// Fetch pages from the user's own connection.
///
/// A site that challenges the server's address with a captcha is fetched from
/// the user's own, so this is the fetch that reliably works.
class WebFetchPlugin extends SnPlugin {
  const WebFetchPlugin();

  @override
  String get id => 'web_fetch';

  @override
  String get label => 'thoughtsSkillWebFetchLabel'.tr();

  @override
  String get description => 'thoughtsSkillWebFetchDescription'.tr();

  @override
  String get summary =>
      'Fetch pages from the user\'s own connection, where a captcha aimed at '
      'the server\'s address cannot stop them';

  @override
  bool get enabledByDefault => true;

  @override
  List<String> get inheritedStoreKeys => const [kLocalWebToolsStoreKey];

  @override
  Map<String, String> get overrides => const {'read_webpage': 'web_fetch'};

  @override
  List<SnLocalTool> buildTools(SnPluginContext context) => [
    buildLocalWebFetchTool(context.http),
  ];

  @override
  List<String> systemPrompt(SnPluginContext context) => const [
    'Web fetch that runs on the user\'s own device is loaded: '
        'local_web_fetch leaves from the user\'s IP address, so a page that '
        'challenges the server\'s address is read from the user\'s own '
        'connection instead.',
  ];
}
