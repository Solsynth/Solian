import 'dart:convert';
import 'dart:io' show File;

import 'package:auto_route/auto_route.dart';
import 'package:desktop_drop/desktop_drop.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:file_picker/file_picker.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:island/auth/login_modal.dart';
import 'package:island/core/config.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/content/markdown.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/measure_height.dart';
import 'package:island/shared/widgets/page_app_bar.dart';
import 'package:island/shared/widgets/pill_surface.dart';
import 'package:island/shared/widgets/responsive_sidebar.dart';
import 'package:island/thoughts/personality_api.dart';
import 'package:island/thoughts/thoughts_controller.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:pasteboard/pasteboard.dart';
import 'package:path_provider/path_provider.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// Thoughts: a live conversation with a personality agent, with the account's
/// other threads in a responsive sidebar.
///
/// Moved here from the app that used to host it: the tab keeps the thread log
/// (user turns, streamed replies, reasoning and tool traces) and the run
/// controls it always had.
@RoutePage()
class ThoughtsScreen extends HookConsumerWidget {
  const ThoughtsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final chat = ref.watch(thoughtsControllerProvider);
    final controller = ref.read(thoughtsControllerProvider.notifier);
    final token = ref.watch(tokenProvider);
    final agents =
        ref.watch(personalityAgentsProvider).value ??
        const <SnPersonalityAgent>[];

    final inputController = useTextEditingController();
    final focusNode = useFocusNode();
    final wideScreen = MediaQuery.sizeOf(context).width > kWideScreenWidth;
    // An open panel when wide, an on-demand sheet when narrow.
    final showThreads = useState(wideScreen);
    final composerHeight = useState(0.0);

    final agentId = chat.agentId ?? (agents.isEmpty ? null : agents.first.id);
    final activeAgent = _findAgent(agents, agentId);
    final agentName = _agentLabel(agents, agentId);
    final conversations =
        ref.watch(personalityConversationsProvider).value ??
        const <SnPersonalityConversation>[];
    final activeTitle = _conversationTitle(conversations, chat.conversationId);

    void send() {
      if (chat.busy || chat.attachmentsUploading) return;
      final text = inputController.text;
      if (text.trim().isEmpty && chat.pendingAttachments.isEmpty) return;
      inputController.clear();
      focusNode.requestFocus();
      controller.send(text);
    }

    Future<void> attach() async {
      final files = await FilePicker.pickFiles(type: FileType.image);
      if (files.isEmpty) return;
      await controller.attachImages([
        for (final file in files)
          if (file.xFile.path.isNotEmpty)
            UniversalFile(
              data: file.xFile,
              type: UniversalFileType.image,
              displayName: file.name,
            ),
      ]);
    }

    Future<void> attachFiles(List<UniversalFile> files) async {
      await controller.attachImages(files);
    }

    Future<void> linkCloudFile() async {
      final picked = await showModalBottomSheet<SnCloudFile>(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (_) => const _CloudFilePickerSheet(),
      );
      if (picked == null) return;
      controller.linkCloudFile(fileId: picked.id, name: picked.name);
    }

    void openThreads() {
      if (wideScreen) {
        showThreads.value = !showThreads.value;
        return;
      }
      showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (sheetContext) => SheetScaffold(
          titleText: 'conversations'.tr(),
          onClose: () => Navigator.of(sheetContext).pop(),
          child: _ThreadList(
            activeId: chat.conversationId,
            onSelect: (id) {
              Navigator.of(sheetContext).pop();
              controller.openConversation(id);
            },
          ),
        ),
      );
    }

    final thread = chat.bubbles.isEmpty
        ? Padding(
            padding: EdgeInsets.only(
              bottom: composerHeight.value > 0 ? composerHeight.value : 96.0,
            ),
            child: _ThoughtsEmptyState(
              agentName: agentName,
              activeAgent: activeAgent,
              agents: agents,
              busy: chat.busy,
              onSelectAgent: controller.selectAgent,
            ),
          )
        : _ThoughtThread(
            bubbles: chat.bubbles,
            busy: chat.busy,
            onToggleTrace: controller.toggleTrace,
            bottomInset: composerHeight.value,
          );

    // The pill floats over the page; the scaffold reserves its band, so the
    // body starts below it and both panes share the rest. The composer floats
    // over the thread in liquid glass, with the messages scrolling behind it.
    final mainContent = token == null
        ? const _SignedOutPanel()
        : Stack(
            children: [
              Positioned.fill(
                child: Column(
                  children: [
                    if (chat.error != null)
                      _ErrorBanner(
                        message: chat.error!,
                        onDismiss: controller.dismissError,
                      ),
                    Expanded(child: thread),
                  ],
                ),
              ),
              Positioned(
                left: 0,
                right: 0,
                bottom: 0,
                child: MeasureHeight(
                  onHeight: (height) => composerHeight.value = height,
                  child: _Composer(
                    controller: inputController,
                    focusNode: focusNode,
                    attachments: chat.pendingAttachments,
                    busy: chat.busy,
                    usage: chat.conversationUsage,
                    onSend: send,
                    onStop: controller.stop,
                    onAttach: attach,
                    onAttachFiles: attachFiles,
                    onLinkCloudFile: linkCloudFile,
                    onRemoveAttachment: chat.busy
                        ? null
                        : controller.removePendingAttachment,
                    onRetryAttachment: chat.busy
                        ? null
                        : controller.retryAttachment,
                  ),
                ),
              ),
            ],
          );

    return AppScaffold(
      extendBody: true,
      body: wideScreen
          ? ResponsiveSidebar(
              sidebarBackgroundColor: Colors.transparent,
              sidebarElevation: 0,
              showSidebar: showThreads,
              sidebarWidth: 300,
              minWideSidebarWidth: 250,
              maxWideSidebarWidth: 380,
              minMainContentWidth: 360,
              mainContent: mainContent,
              sidebarContent: _SidebarPanel(
                activeId: chat.conversationId,
                busy: chat.busy,
                onSelect: controller.openConversation,
                onNewConversation: controller.newConversation,
              ),
            )
          : mainContent,
      appBar: PillAppBar(
        statusTop: MediaQuery.paddingOf(context).top,
        loading: chat.busy,
        child: Row(
          children: [
            const SolDrawerButton(),
            const Gap(SolSpace.sm),
            Expanded(
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    activeTitle ?? 'thoughts'.tr(),
                    style: theme.appBarTheme.titleTextStyle,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  if (activeTitle != null && agentName != 'thoughts'.tr())
                    Text(
                      agentName,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: theme.colorScheme.onSurfaceVariant,
                        height: 1.15,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                ],
              ),
            ),
            if (token != null) ...[
              IconButton(
                tooltip: 'conversations'.tr(),
                onPressed: openThreads,
                icon: Icon(
                  Symbols.forum_rounded,
                  fill: wideScreen && showThreads.value ? 1 : null,
                ),
              ),
              IconButton(
                tooltip: 'newConversation'.tr(),
                onPressed: chat.busy ? null : controller.newConversation,
                icon: const Icon(Symbols.edit_square_rounded),
              ),
              IconButton(
                tooltip: 'thoughtsConsoleTitle'.tr(),
                onPressed: () => context.pushRoute(AiConsoleRoute()),
                icon: const Icon(Symbols.tune_rounded),
              ),
            ],
            const Gap(SolSpace.xs),
          ],
        ),
      ),
    );
  }
}

SnPersonalityAgent? _findAgent(
  List<SnPersonalityAgent> agents,
  String? agentId,
) {
  if (agentId == null) return null;
  for (final agent in agents) {
    if (agent.id == agentId) return agent;
  }
  return null;
}

String? _conversationTitle(
  List<SnPersonalityConversation> conversations,
  String? conversationId,
) {
  if (conversationId == null) return null;
  for (final conversation in conversations) {
    if (conversation.id != conversationId) continue;
    final title = conversation.title.trim();
    return title.isEmpty ? null : title;
  }
  return null;
}

String _agentLabel(List<SnPersonalityAgent> agents, String? agentId) {
  if (agentId == null) return 'thoughts'.tr();
  for (final agent in agents) {
    if (agent.id != agentId) continue;
    final name = agent.name.trim();
    return name.isEmpty ? 'thoughts'.tr() : name;
  }
  return 'thoughts'.tr();
}

/// Welcome canvas for a fresh conversation, with an optional agent switcher
/// when the account has more than one enabled agent.
class _ThoughtsEmptyState extends StatelessWidget {
  const _ThoughtsEmptyState({
    required this.agentName,
    required this.activeAgent,
    required this.agents,
    required this.busy,
    required this.onSelectAgent,
  });

  final String agentName;
  final SnPersonalityAgent? activeAgent;
  final List<SnPersonalityAgent> agents;
  final bool busy;
  final ValueChanged<String> onSelectAgent;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final enabledAgents = [
      for (final agent in agents)
        if (agent.enabled) agent,
    ];
    final canSwitch = !busy && enabledAgents.length > 1;
    final modelLabel = activeAgent?.model?.trim() ?? '';

    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(
          horizontal: SolSpace.xxl,
          vertical: SolSpace.xl,
        ),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 440),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 64,
                height: 64,
                decoration: BoxDecoration(
                  color: scheme.primaryContainer.withValues(alpha: 0.55),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  Symbols.auto_awesome_rounded,
                  size: 30,
                  color: scheme.primary,
                ),
              ),
              const Gap(SolSpace.lg),
              Text(
                'thoughtsStartTitle'.tr(),
                textAlign: TextAlign.center,
                style: theme.textTheme.headlineSmall?.copyWith(
                  fontWeight: FontWeight.w700,
                  letterSpacing: -0.3,
                ),
              ),
              const Gap(SolSpace.xs),
              Text(
                'thoughtsStartHint'.tr(namedArgs: {'name': agentName}),
                textAlign: TextAlign.center,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: scheme.onSurfaceVariant,
                  height: 1.45,
                ),
              ),
              if (activeAgent != null) ...[
                const Gap(SolSpace.lg),
                _AgentChip(
                  agentName: agentName,
                  modelLabel: modelLabel,
                  canSwitch: canSwitch,
                  enabledAgents: enabledAgents,
                  activeAgentId: activeAgent!.id,
                  onSelectAgent: onSelectAgent,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _AgentChip extends StatelessWidget {
  const _AgentChip({
    required this.agentName,
    required this.modelLabel,
    required this.canSwitch,
    required this.enabledAgents,
    required this.activeAgentId,
    required this.onSelectAgent,
  });

  final String agentName;
  final String modelLabel;
  final bool canSwitch;
  final List<SnPersonalityAgent> enabledAgents;
  final String activeAgentId;
  final ValueChanged<String> onSelectAgent;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final pill = Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.md,
        vertical: SolSpace.xs + 2,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: SolRadius.pillRadius,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Symbols.psychology_rounded,
            size: 16,
            color: scheme.primary,
          ),
          const Gap(SolSpace.xs + 2),
          Flexible(
            child: Text(
              modelLabel.isEmpty ? agentName : '$agentName · $modelLabel',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.labelMedium?.copyWith(
                color: scheme.onSurface,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
          if (canSwitch) ...[
            const Gap(SolSpace.xs),
            Icon(
              Symbols.unfold_more_rounded,
              size: 16,
              color: scheme.onSurfaceVariant,
            ),
          ],
        ],
      ),
    );

    if (!canSwitch) return pill;

    return PopupMenuButton<String>(
      tooltip: 'thoughtsConsoleAgents'.tr(),
      onSelected: onSelectAgent,
      itemBuilder: (context) => [
        for (final agent in enabledAgents)
          PopupMenuItem<String>(
            value: agent.id,
            child: Row(
              children: [
                Icon(
                  agent.id == activeAgentId
                      ? Symbols.check_rounded
                      : Symbols.psychology_rounded,
                  size: 18,
                  color: agent.id == activeAgentId
                      ? scheme.primary
                      : scheme.onSurfaceVariant,
                ),
                const Gap(SolSpace.sm),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        agent.name.trim().isEmpty ? agent.id : agent.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          fontWeight: agent.id == activeAgentId
                              ? FontWeight.w700
                              : null,
                        ),
                      ),
                      if ((agent.model ?? '').trim().isNotEmpty)
                        Text(
                          agent.model!.trim(),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
      child: pill,
    );
  }
}

/// What stands in the page's place with no session: the sign-in, and nothing
/// that could send a message without one.
class _SignedOutPanel extends StatelessWidget {
  const _SignedOutPanel();

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(SolSpace.xxl),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Icon(
                Symbols.lock_rounded,
                size: 44,
                color: scheme.onSurfaceVariant,
              ),
              const Gap(SolSpace.md),
              Text(
                'unauthorized'.tr(),
                textAlign: TextAlign.center,
                style: theme.textTheme.titleMedium,
              ),
              const Gap(SolSpace.xs),
              Text(
                'unauthorizedHint'.tr(),
                textAlign: TextAlign.center,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const Gap(SolSpace.lg),
              FilledButton.icon(
                onPressed: () {
                  showModalBottomSheet(
                    context: context,
                    useRootNavigator: true,
                    isScrollControlled: true,
                    builder: (_) => const LoginModal(),
                  );
                },
                icon: const Icon(Symbols.login_rounded, size: 20),
                label: Text('login').tr(),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ErrorBanner extends StatelessWidget {
  const _ErrorBanner({required this.message, required this.onDismiss});

  final String message;
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.md,
        SolSpace.sm,
        SolSpace.md,
        0,
      ),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 760),
          child: Material(
            color: scheme.errorContainer,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(SolRadius.md),
            ),
            child: Padding(
              padding: const EdgeInsets.only(
                left: SolSpace.md,
                right: SolSpace.xs,
              ),
              child: Row(
                children: [
                  Icon(
                    Symbols.error_rounded,
                    size: 18,
                    color: scheme.onErrorContainer,
                  ),
                  const Gap(SolSpace.sm),
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        vertical: SolSpace.sm,
                      ),
                      child: Text(
                        message,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onErrorContainer,
                        ),
                      ),
                    ),
                  ),
                  IconButton(
                    tooltip: 'close'.tr(),
                    iconSize: 16,
                    onPressed: onDismiss,
                    icon: Icon(
                      Symbols.close_rounded,
                      color: scheme.onErrorContainer,
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// The log, newest row at the bottom edge so a growing streamed reply stays in
/// view without fighting the reader's scroll position.
class _ThoughtThread extends StatelessWidget {
  const _ThoughtThread({
    required this.bubbles,
    required this.busy,
    required this.onToggleTrace,
    this.bottomInset = 0.0,
  });

  final List<ThoughtBubble> bubbles;
  final bool busy;
  final void Function(int index) onToggleTrace;
  final double bottomInset;

  @override
  Widget build(BuildContext context) {
    return ListView.builder(
      reverse: true,
      padding: EdgeInsets.fromLTRB(
        SolSpace.md,
        SolSpace.lg,
        SolSpace.md,
        bottomInset > 0 ? bottomInset + SolSpace.sm : SolSpace.md,
      ),
      itemCount: bubbles.length + (busy ? 1 : 0),
      itemBuilder: (context, index) {
        final Widget row;
        if (busy && index == 0) {
          row = const _TurnIndicator();
        } else {
          final bubbleIndex = bubbles.length - 1 - (busy ? index - 1 : index);
          final bubble = bubbles[bubbleIndex];
          final previousKind =
              bubbleIndex > 0 ? bubbles[bubbleIndex - 1].kind : null;
          row = _BubbleRow(
            bubble: bubble,
            previousKind: previousKind,
            onToggleTrace: () => onToggleTrace(bubbleIndex),
          );
        }
        return Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 760),
            child: row,
          ),
        );
      },
    );
  }
}

class _BubbleRow extends StatelessWidget {
  const _BubbleRow({
    required this.bubble,
    required this.previousKind,
    required this.onToggleTrace,
  });

  final ThoughtBubble bubble;
  final ThoughtBubbleKind? previousKind;
  final VoidCallback onToggleTrace;

  @override
  Widget build(BuildContext context) {
    // Give each new user turn extra breathing room above it while keeping
    // traces and assistant replies tightly coupled within the same turn.
    final topGap = switch (bubble.kind) {
      ThoughtBubbleKind.user =>
        previousKind == null ? SolSpace.xs : SolSpace.lg,
      ThoughtBubbleKind.assistant =>
        previousKind == ThoughtBubbleKind.thinking ||
                previousKind == ThoughtBubbleKind.tool
            ? SolSpace.xs
            : SolSpace.sm,
      ThoughtBubbleKind.thinking || ThoughtBubbleKind.tool =>
        previousKind == ThoughtBubbleKind.user ? SolSpace.sm : SolSpace.xxs,
    };

    final child = switch (bubble.kind) {
      ThoughtBubbleKind.user => _UserBubble(bubble: bubble),
      ThoughtBubbleKind.assistant => _AssistantBubble(bubble: bubble),
      ThoughtBubbleKind.thinking => _TraceRow(
        bubble: bubble,
        onToggle: onToggleTrace,
      ),
      ThoughtBubbleKind.tool => _ToolTraceRow(
        bubble: bubble,
        onToggle: onToggleTrace,
      ),
    };

    return Padding(
      padding: EdgeInsets.only(top: topGap, bottom: SolSpace.xxs),
      child: child,
    );
  }
}

class _UserBubble extends StatelessWidget {
  const _UserBubble({required this.bubble});

  static const double _imageSize = 104;

  final ThoughtBubble bubble;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final bodyStyle = theme.textTheme.bodyMedium?.copyWith(
      color: scheme.onPrimaryContainer,
      height: 1.45,
    );
    return Align(
      alignment: Alignment.centerRight,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 560),
        child: Material(
          color: scheme.primaryContainer.withValues(alpha: 0.72),
          shape: const RoundedRectangleBorder(
            borderRadius: BorderRadius.only(
              topLeft: Radius.circular(SolRadius.lg),
              topRight: Radius.circular(SolRadius.lg),
              bottomLeft: Radius.circular(SolRadius.lg),
              bottomRight: Radius.circular(SolRadius.xs),
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.lg,
              vertical: SolSpace.md,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              mainAxisSize: MainAxisSize.min,
              children: [
                if (bubble.attachments.isNotEmpty)
                  Wrap(
                    spacing: SolSpace.sm,
                    runSpacing: SolSpace.sm,
                    children: [
                      for (final attachment in bubble.attachments)
                        SizedBox.square(
                          dimension: _imageSize,
                          child: ClipRRect(
                            borderRadius: BorderRadius.circular(SolRadius.sm),
                            child: _AttachmentPicture(attachment: attachment),
                          ),
                        ),
                    ],
                  ),
                if (bubble.text.isNotEmpty)
                  Padding(
                    padding: EdgeInsets.only(
                      top: bubble.attachments.isEmpty ? 0 : SolSpace.sm,
                    ),
                    // What was typed is markdown too: a pasted link, inline
                    // code or a mention reads the way it would in the reply
                    // it earns, in the app's own type.
                    child: MarkdownTextContent(
                      content: bubble.text,
                      isSelectable: true,
                      noMentionChip: false,
                      textStyle: bodyStyle,
                      linkStyle: bodyStyle?.copyWith(
                        decoration: TextDecoration.underline,
                        decorationColor: scheme.onPrimaryContainer,
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Assistant reply, on the app's own surface. [MarkdownTextContent] renders it
/// with the same markdown the rest of the app does.
class _AssistantBubble extends HookWidget {
  const _AssistantBubble({required this.bubble});

  final ThoughtBubble bubble;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final copied = useState(false);
    final showFooter = !bubble.streaming && bubble.text.trim().isNotEmpty;
    final turnTokens = bubble.usage?.totalTokens ?? 0;

    Future<void> copyReply() async {
      await Clipboard.setData(ClipboardData(text: bubble.text));
      copied.value = true;
      await Future<void>.delayed(const Duration(milliseconds: 1400));
      if (context.mounted) copied.value = false;
    }

    return Align(
      alignment: Alignment.centerLeft,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 680),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Material(
              color: scheme.surfaceContainer,
              shape: const RoundedRectangleBorder(
                borderRadius: BorderRadius.only(
                  topLeft: Radius.circular(SolRadius.lg),
                  topRight: Radius.circular(SolRadius.lg),
                  bottomRight: Radius.circular(SolRadius.lg),
                  bottomLeft: Radius.circular(SolRadius.xs),
                ),
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: SolSpace.lg,
                  vertical: SolSpace.md + 2,
                ),
                child: MarkdownTextContent(
                  content: bubble.text,
                  isSelectable: true,
                  noMentionChip: false,
                ),
              ),
            ),
            if (showFooter)
              Padding(
                padding: const EdgeInsets.only(
                  left: SolSpace.xs,
                  top: SolSpace.xxs,
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Tooltip(
                      message: copied.value ? 'copied'.tr() : 'copy'.tr(),
                      child: InkWell(
                        onTap: copyReply,
                        borderRadius: SolRadius.pillRadius,
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: SolSpace.sm,
                            vertical: SolSpace.xs,
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(
                                copied.value
                                    ? Symbols.check_rounded
                                    : Symbols.content_copy_rounded,
                                size: 13,
                                color: copied.value
                                    ? scheme.primary
                                    : scheme.onSurfaceVariant,
                              ),
                              const Gap(SolSpace.xs),
                              Text(
                                copied.value ? 'copied'.tr() : 'copy'.tr(),
                                style: theme.textTheme.labelSmall?.copyWith(
                                  fontSize: 11,
                                  color: copied.value
                                      ? scheme.primary
                                      : scheme.onSurfaceVariant,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                    if (turnTokens > 0) ...[
                      const Gap(SolSpace.sm),
                      Text(
                        thoughtTokensSpent(turnTokens),
                        style: theme.textTheme.labelSmall?.copyWith(
                          fontSize: 11,
                          color: scheme.onSurfaceVariant.withValues(
                            alpha: 0.72,
                          ),
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                      ),
                    ],
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _TraceRow extends StatelessWidget {
  const _TraceRow({required this.bubble, required this.onToggle});

  final ThoughtBubble bubble;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final detailStyle = theme.textTheme.bodySmall?.copyWith(
      fontSize: 12,
      height: 1.55,
      color: scheme.onSurfaceVariant,
    );
    final snippet = bubble.text.trim().split('\n').first;

    return Align(
      alignment: Alignment.centerLeft,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 680),
        child: Material(
          color: bubble.streaming
              ? scheme.primaryContainer.withValues(alpha: 0.3)
              : scheme.surfaceContainerLow,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(SolRadius.md),
          ),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onToggle,
            borderRadius: BorderRadius.circular(SolRadius.md),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: SolSpace.md,
                vertical: SolSpace.sm,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      _TraceChevron(collapsed: bubble.collapsed),
                      const Gap(6),
                      Icon(
                        Symbols.auto_awesome_rounded,
                        size: 14,
                        color: bubble.streaming
                            ? scheme.primary
                            : scheme.onSurfaceVariant,
                      ),
                      const Gap(SolSpace.xs + 2),
                      Text(
                        bubble.streaming
                            ? 'thoughtThinking'.tr()
                            : 'thoughtThought'.tr(),
                        style: theme.textTheme.labelSmall?.copyWith(
                          fontWeight: FontWeight.w600,
                          color: bubble.streaming
                              ? scheme.primary
                              : scheme.onSurfaceVariant,
                        ),
                      ),
                      if (bubble.collapsed && snippet.isNotEmpty) ...[
                        const Gap(SolSpace.sm),
                        Expanded(
                          child: Text(
                            snippet,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: detailStyle?.copyWith(
                              color: scheme.onSurfaceVariant.withValues(
                                alpha: 0.78,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                  _TraceDetail(
                    collapsed: bubble.collapsed,
                    child: SelectableText(bubble.text, style: detailStyle),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ToolTraceRow extends StatelessWidget {
  const _ToolTraceRow({required this.bubble, required this.onToggle});

  final ThoughtBubble bubble;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final monoStyle = theme.textTheme.bodySmall?.copyWith(
      fontFamily: 'monospace',
      fontSize: 11.5,
      height: 1.5,
      color: scheme.onSurfaceVariant,
    );
    final labelStyle = theme.textTheme.labelSmall?.copyWith(
      color: scheme.onSurfaceVariant,
      fontWeight: FontWeight.w700,
      letterSpacing: 0.4,
    );
    final args = bubble.toolArgs;
    final resultLabel = bubble.toolResult == null
        ? ''
        : _toolResultLabel(bubble.toolResult!);

    return Align(
      alignment: Alignment.centerLeft,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 680),
        child: Material(
          color: bubble.toolRunning
              ? scheme.primaryContainer.withValues(alpha: 0.3)
              : scheme.surfaceContainerLow,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(SolRadius.md),
          ),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onToggle,
            borderRadius: BorderRadius.circular(SolRadius.md),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: SolSpace.md,
                vertical: SolSpace.sm,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      _TraceChevron(collapsed: bubble.collapsed),
                      const Gap(6),
                      if (bubble.toolRunning)
                        const SizedBox.square(
                          dimension: 13,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      else
                        Icon(
                          Symbols.build_rounded,
                          size: 14,
                          color: scheme.onSurfaceVariant,
                        ),
                      const Gap(6),
                      Text(
                        bubble.text,
                        style: theme.textTheme.labelSmall?.copyWith(
                          fontWeight: FontWeight.w600,
                          color: bubble.toolRunning
                              ? scheme.primary
                              : scheme.onSurface,
                        ),
                      ),
                      if (bubble.collapsed && resultLabel.isNotEmpty) ...[
                        const Gap(SolSpace.sm),
                        Expanded(
                          child: Text(
                            resultLabel.replaceAll(RegExp(r'\s+'), ' ').trim(),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.labelSmall?.copyWith(
                              fontSize: 11.5,
                              color: scheme.onSurfaceVariant.withValues(
                                alpha: 0.78,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                  _TraceDetail(
                    collapsed: bubble.collapsed,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (args != null && args.isNotEmpty) ...[
                          Text('thoughtArguments'.tr(), style: labelStyle),
                          const Gap(SolSpace.xs),
                          Container(
                            width: double.infinity,
                            padding: const EdgeInsets.all(SolSpace.sm),
                            decoration: BoxDecoration(
                              color: scheme.surfaceContainerHighest.withValues(
                                alpha: 0.55,
                              ),
                              borderRadius: BorderRadius.circular(SolRadius.xs),
                            ),
                            child: SelectableText(
                              _formatToolArgs(args),
                              style: monoStyle,
                            ),
                          ),
                        ],
                        if (resultLabel.isNotEmpty) ...[
                          if (args != null && args.isNotEmpty)
                            const Gap(SolSpace.sm),
                          Text('thoughtResult'.tr(), style: labelStyle),
                          const Gap(SolSpace.xs),
                          Container(
                            width: double.infinity,
                            padding: const EdgeInsets.all(SolSpace.sm),
                            decoration: BoxDecoration(
                              color: scheme.surfaceContainerHighest.withValues(
                                alpha: 0.55,
                              ),
                              borderRadius: BorderRadius.circular(SolRadius.xs),
                            ),
                            child: SelectableText(
                              resultLabel,
                              style: monoStyle,
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _TraceChevron extends StatelessWidget {
  const _TraceChevron({required this.collapsed});

  final bool collapsed;

  @override
  Widget build(BuildContext context) {
    return AnimatedRotation(
      turns: collapsed ? 0 : 0.25,
      duration: const Duration(milliseconds: 180),
      child: Icon(
        Symbols.chevron_right_rounded,
        size: 16,
        color: Theme.of(context).colorScheme.onSurfaceVariant,
      ),
    );
  }
}

class _TraceDetail extends StatelessWidget {
  const _TraceDetail({required this.collapsed, required this.child});

  final bool collapsed;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return AnimatedCrossFade(
      duration: const Duration(milliseconds: 180),
      firstChild: const SizedBox(width: double.infinity, height: 0),
      secondChild: Padding(
        padding: const EdgeInsets.only(
          left: 22,
          top: SolSpace.sm,
          right: SolSpace.xs,
          bottom: SolSpace.xxs,
        ),
        child: child,
      ),
      crossFadeState: collapsed
          ? CrossFadeState.showFirst
          : CrossFadeState.showSecond,
    );
  }
}

String _toolResultLabel(String result) => switch (result) {
  kThoughtToolResultInterrupted => 'thoughtInterrupted'.tr(),
  kThoughtToolResultEarlierTurn => 'thoughtEarlierTurn'.tr(),
  _ => result,
};

String _formatToolArgs(Map<String, dynamic> args) {
  try {
    return const JsonEncoder.withIndent('  ').convert(args);
  } on JsonUnsupportedObjectError {
    return args.toString();
  }
}

/// The turn in flight: the assistant's slot in the log, holding the dots until
/// the turn ends.
class _TurnIndicator extends StatefulWidget {
  const _TurnIndicator();

  @override
  State<_TurnIndicator> createState() => _TurnIndicatorState();
}

class _TurnIndicatorState extends State<_TurnIndicator>
    with SingleTickerProviderStateMixin {
  static const _dotCount = 3;

  late final AnimationController _controller = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 1200),
  )..repeat();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  double _phase(int index, double offset) =>
      (_controller.value - index * offset) % 1.0;

  double _progress(int index) {
    final phase = _phase(index, 0.14);
    return phase < 0.55
        ? Curves.easeOutCubic.transform(phase / 0.55)
        : 1 - Curves.easeInCubic.transform((phase - 0.55) / 0.45);
  }

  double _lift(int index) {
    final phase = _phase(index, 0.16);
    return phase < 0.5
        ? Curves.easeOut.transform(phase / 0.5)
        : 1 - Curves.easeIn.transform((phase - 0.5) / 0.5);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final dot = scheme.onSurfaceVariant;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    return Padding(
      padding: const EdgeInsets.only(top: SolSpace.xs, bottom: SolSpace.xs),
      child: Align(
        alignment: Alignment.centerLeft,
        child: Semantics(
          label: 'thoughtThinking'.tr(),
          child: Material(
            color: scheme.surfaceContainer,
            shape: const RoundedRectangleBorder(
              borderRadius: BorderRadius.only(
                topLeft: Radius.circular(SolRadius.lg),
                topRight: Radius.circular(SolRadius.lg),
                bottomRight: Radius.circular(SolRadius.lg),
                bottomLeft: Radius.circular(SolRadius.xs),
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: SolSpace.xl,
                vertical: SolSpace.md,
              ),
              child: SizedBox(
                width: 30,
                height: 14,
                child: reduceMotion
                    ? Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: List.generate(
                          _dotCount,
                          (_) => Container(
                            margin: const EdgeInsets.symmetric(horizontal: 2),
                            width: 4.5,
                            height: 4.5,
                            decoration: BoxDecoration(
                              color: dot.withValues(alpha: 0.65),
                              shape: BoxShape.circle,
                            ),
                          ),
                        ),
                      )
                    : AnimatedBuilder(
                        animation: _controller,
                        builder: (context, _) => Row(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: List.generate(_dotCount, (index) {
                            final progress = _progress(index);
                            final size = 3.6 + progress * 1.8;
                            return Transform.translate(
                              offset: Offset(0, -_lift(index) * 1.5),
                              child: Container(
                                margin: const EdgeInsets.symmetric(
                                  horizontal: 1.8,
                                ),
                                width: size,
                                height: size,
                                decoration: BoxDecoration(
                                  color: Color.lerp(
                                    dot.withValues(alpha: 0.32),
                                    dot,
                                    progress,
                                  ),
                                  shape: BoxShape.circle,
                                ),
                              ),
                            );
                          }),
                        ),
                      ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

void _insertNewline(TextEditingController controller) {
  final text = controller.text;
  final selection = controller.selection;
  final start = selection.start >= 0 ? selection.start : text.length;
  final end = selection.end >= 0 ? selection.end : text.length;
  final newText = text.replaceRange(start, end, '\n');
  controller.value = TextEditingValue(
    text: newText,
    selection: TextSelection.collapsed(offset: start + 1),
  );
}

/// The composer, with the pending strip above the field and the run controls
/// below it, encased in floating liquid glass.
class _Composer extends HookConsumerWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.attachments,
    required this.busy,
    required this.usage,
    required this.onSend,
    required this.onStop,
    required this.onAttach,
    required this.onAttachFiles,
    required this.onLinkCloudFile,
    required this.onRemoveAttachment,
    required this.onRetryAttachment,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final List<ThoughtAttachment> attachments;
  final bool busy;
  final SnConversationUsage? usage;

  final VoidCallback onSend;
  final VoidCallback onStop;
  final VoidCallback onAttach;
  final Future<void> Function(List<UniversalFile> files) onAttachFiles;
  final VoidCallback onLinkCloudFile;
  final void Function(int index)? onRemoveAttachment;
  final void Function(int index)? onRetryAttachment;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final settings = ref.watch(appSettingsProvider);
    final reasoningEffort = ref.watch(thoughtReasoningEffortProvider);
    final isDraggingOver = useState(false);
    final isExpanded = useState(false);

    Future<void> handlePaste() async {
      try {
        final image = await Pasteboard.image;
        if (image != null && image.isNotEmpty) {
          final tempDir = await getTemporaryDirectory();
          final file = File(
            '${tempDir.path}/thought_paste_${DateTime.now().millisecondsSinceEpoch}.jpg',
          );
          await file.writeAsBytes(image);
          await onAttachFiles([
            UniversalFile(
              data: XFile(file.path),
              type: UniversalFileType.image,
              displayName: 'image.jpg',
            ),
          ]);
          return;
        }
      } catch (_) {
        // Fall back to plain text paste
      }

      final textData = await Clipboard.getData(Clipboard.kTextPlain);
      if (textData != null && textData.text != null) {
        final text = controller.text;
        final selection = controller.selection;
        final start = selection.start >= 0 ? selection.start : text.length;
        final end = selection.end >= 0 ? selection.end : text.length;
        final newText = text.replaceRange(start, end, textData.text!);
        controller.value = TextEditingValue(
          text: newText,
          selection: TextSelection.collapsed(
            offset: start + textData.text!.length,
          ),
        );
      }
    }

    Future<void> handleDroppedFiles(DropDoneDetails details) async {
      final droppedFiles = <UniversalFile>[];
      for (final xfile in details.files) {
        if (xfile.path.isEmpty) continue;
        final ext = xfile.name.split('.').last.toLowerCase();
        const imageExts = {
          'jpg',
          'jpeg',
          'png',
          'gif',
          'webp',
          'bmp',
          'heic',
          'heif',
        };
        if (imageExts.contains(ext)) {
          droppedFiles.add(
            UniversalFile(
              data: xfile,
              type: UniversalFileType.image,
              displayName: xfile.name,
            ),
          );
        }
      }
      if (droppedFiles.isNotEmpty) {
        await onAttachFiles(droppedFiles);
      }
    }

    useEffect(() {
      focusNode.onKeyEvent = (node, event) {
        if (event is! KeyDownEvent) return KeyEventResult.ignored;

        final isPaste = event.logicalKey == LogicalKeyboardKey.keyV;
        final isPasteModifierPressed =
            HardwareKeyboard.instance.isMetaPressed ||
            HardwareKeyboard.instance.isControlPressed;

        if (isPaste && isPasteModifierPressed) {
          handlePaste();
          return KeyEventResult.handled;
        }

        final isEnter =
            event.logicalKey == LogicalKeyboardKey.enter ||
            event.logicalKey == LogicalKeyboardKey.numpadEnter;
        final isShiftPressed = HardwareKeyboard.instance.isShiftPressed;
        final isMetaOrCtrlPressed =
            HardwareKeyboard.instance.isMetaPressed ||
            HardwareKeyboard.instance.isControlPressed;

        if (isEnter) {
          if (settings.enterToSend) {
            if (isShiftPressed) {
              _insertNewline(controller);
              return KeyEventResult.handled;
            } else {
              if (!busy) onSend();
              return KeyEventResult.handled;
            }
          } else {
            if (isMetaOrCtrlPressed) {
              if (!busy) onSend();
              return KeyEventResult.handled;
            }
          }
        }

        return KeyEventResult.ignored;
      };
      return null;
    }, [focusNode, settings.enterToSend, busy, controller, onSend]);

    final double horizontalMargin = isWideScreen(context)
        ? SolSpace.sm
        : SolSpace.lg;
    final double bottomMargin =
        SolSpace.lg + MediaQuery.paddingOf(context).bottom;
    final hasUsage = usage != null && usage!.totalTokens > 0;
    final showCompactStatus =
        !isExpanded.value && (reasoningEffort != null || hasUsage);

    return DropTarget(
      onDragEntered: (_) => isDraggingOver.value = true,
      onDragExited: (_) => isDraggingOver.value = false,
      onDragDone: (details) async {
        isDraggingOver.value = false;
        await handleDroppedFiles(details);
      },
      child: Padding(
        padding: EdgeInsets.fromLTRB(
          horizontalMargin,
          10,
          horizontalMargin,
          bottomMargin,
        ),
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 760),
            child: PillSurface(
              radius: BorderRadius.circular(32),
              highlight: isDraggingOver.value,
              contentPadding: const EdgeInsets.symmetric(
                vertical: 6,
                horizontal: 8,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 180),
                    switchInCurve: Curves.fastEaseInToSlowEaseOut,
                    switchOutCurve: Curves.fastEaseInToSlowEaseOut,
                    transitionBuilder: (child, animation) => SlideTransition(
                      position: Tween<Offset>(
                        begin: const Offset(0, -0.25),
                        end: Offset.zero,
                      ).animate(animation),
                      child: SizeTransition(
                        sizeFactor: animation,
                        axisAlignment: -1.0,
                        child: FadeTransition(opacity: animation, child: child),
                      ),
                    ),
                    child: showCompactStatus
                        ? Padding(
                            key: ValueKey(
                              'status-$reasoningEffort-${usage?.totalTokens ?? 0}',
                            ),
                            padding: const EdgeInsets.fromLTRB(
                              SolSpace.md,
                              SolSpace.xs,
                              SolSpace.md,
                              SolSpace.xs,
                            ),
                            child: Row(
                              children: [
                                if (reasoningEffort != null)
                                  InkWell(
                                    onTap: () => isExpanded.value = true,
                                    borderRadius: SolRadius.pillRadius,
                                    child: Container(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: SolSpace.sm,
                                        vertical: 3,
                                      ),
                                      decoration: BoxDecoration(
                                        color: scheme.primaryContainer
                                            .withValues(alpha: 0.7),
                                        borderRadius: SolRadius.pillRadius,
                                      ),
                                      child: Row(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          Icon(
                                            Symbols.psychology_rounded,
                                            size: 13,
                                            color: scheme.onPrimaryContainer,
                                          ),
                                          const Gap(SolSpace.xs),
                                          Text(
                                            _reasoningLabel(reasoningEffort),
                                            style: theme.textTheme.labelSmall
                                                ?.copyWith(
                                                  fontSize: 11,
                                                  fontWeight: FontWeight.w600,
                                                  color:
                                                      scheme.onPrimaryContainer,
                                                ),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ),
                                const Spacer(),
                                if (hasUsage)
                                  Tooltip(
                                    message: _usageTooltip(usage!),
                                    child: Text(
                                      thoughtTokensSpent(usage!.totalTokens),
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: theme.textTheme.labelSmall
                                          ?.copyWith(
                                            fontSize: 11,
                                            color: scheme.onSurfaceVariant,
                                            fontWeight: FontWeight.w500,
                                            fontFeatures: const [
                                              FontFeature.tabularFigures(),
                                            ],
                                          ),
                                    ),
                                  ),
                              ],
                            ),
                          )
                        : const SizedBox.shrink(key: ValueKey('status-none')),
                  ),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 250),
                    switchInCurve: Curves.easeOutCubic,
                    switchOutCurve: Curves.easeInCubic,
                    transitionBuilder: (child, animation) => SlideTransition(
                      position: Tween<Offset>(
                        begin: const Offset(0, 0.1),
                        end: Offset.zero,
                      ).animate(animation),
                      child: FadeTransition(
                        opacity: animation,
                        child: SizeTransition(
                          sizeFactor: animation,
                          axisAlignment: -1.0,
                          child: child,
                        ),
                      ),
                    ),
                    child: attachments.isNotEmpty
                        ? Padding(
                            key: ValueKey('attachments-${attachments.length}'),
                            padding: const EdgeInsets.only(
                              left: SolSpace.xs,
                              right: SolSpace.xs,
                              top: SolSpace.xs,
                              bottom: SolSpace.sm,
                            ),
                            child: SizedBox(
                              height: 64,
                              child: ListView.separated(
                                scrollDirection: Axis.horizontal,
                                itemCount: attachments.length,
                                separatorBuilder: (_, _) =>
                                    const Gap(SolSpace.sm),
                                itemBuilder: (context, index) =>
                                    _PendingAttachment(
                                      attachment: attachments[index],
                                      onRemove: onRemoveAttachment == null
                                          ? null
                                          : () => onRemoveAttachment!(index),
                                      onRetry: onRetryAttachment == null
                                          ? null
                                          : () => onRetryAttachment!(index),
                                    ),
                              ),
                            ),
                          )
                        : const SizedBox.shrink(
                            key: ValueKey('no-attachments'),
                          ),
                  ),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      IconButton(
                        tooltip: isExpanded.value
                            ? 'collapse'.tr()
                            : 'more'.tr(),
                        icon: AnimatedSwitcher(
                          duration: const Duration(milliseconds: 200),
                          transitionBuilder: (child, animation) =>
                              FadeTransition(opacity: animation, child: child),
                          child: isExpanded.value
                              ? const Icon(
                                  Symbols.close,
                                  key: ValueKey('composer-close'),
                                )
                              : const Icon(
                                  Symbols.add,
                                  key: ValueKey('composer-add'),
                                ),
                        ),
                        onPressed: () => isExpanded.value = !isExpanded.value,
                      ),
                      Expanded(
                        child: TextField(
                          controller: controller,
                          focusNode: focusNode,
                          maxLines: 5,
                          minLines: 1,
                          textCapitalization: TextCapitalization.sentences,
                          textInputAction: settings.enterToSend
                              ? TextInputAction.send
                              : TextInputAction.newline,
                          keyboardType: TextInputType.multiline,
                          onTapOutside: (_) =>
                              FocusManager.instance.primaryFocus?.unfocus(),
                          decoration: InputDecoration(
                            hintMaxLines: 1,
                            hintText: 'thoughtsHint'.tr(),
                            border: InputBorder.none,
                            focusedBorder: InputBorder.none,
                            isDense: true,
                            filled: false,
                            contentPadding: const EdgeInsets.symmetric(
                              horizontal: 12,
                              vertical: 12,
                            ),
                          ),
                        ),
                      ),
                      ValueListenableBuilder<TextEditingValue>(
                        valueListenable: controller,
                        builder: (context, value, _) {
                          final uploading = attachments
                              .where((attachment) => attachment.isUploading)
                              .length;
                          final canSend =
                              uploading == 0 &&
                              (value.text.trim().isNotEmpty ||
                                  attachments.any(
                                    (attachment) => attachment.isSendable,
                                  ));

                          return AnimatedSwitcher(
                            duration: const Duration(milliseconds: 180),
                            transitionBuilder: (child, animation) =>
                                ScaleTransition(
                                  scale: animation,
                                  child: child,
                                ),
                            child: busy
                                ? IconButton(
                                    key: const ValueKey('composer-stop-btn'),
                                    tooltip: 'stop'.tr(),
                                    color: scheme.error,
                                    onPressed: onStop,
                                    icon: const Icon(
                                      Symbols.stop_circle_rounded,
                                    ),
                                  )
                                : IconButton(
                                    key: const ValueKey('composer-send-btn'),
                                    tooltip: uploading > 0
                                        ? 'thoughtsUploading'.tr()
                                        : 'send'.tr(),
                                    color: scheme.primary,
                                    onPressed: canSend ? onSend : null,
                                    icon: const Icon(Symbols.send_rounded),
                                  ),
                          );
                        },
                      ),
                    ],
                  ),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 200),
                    switchInCurve: Curves.easeOutCubic,
                    switchOutCurve: Curves.easeInCubic,
                    transitionBuilder: (child, animation) => SlideTransition(
                      position: Tween<Offset>(
                        begin: const Offset(0, 0.1),
                        end: Offset.zero,
                      ).animate(animation),
                      child: FadeTransition(
                        opacity: animation,
                        child: SizeTransition(
                          sizeFactor: animation,
                          axisAlignment: -1.0,
                          child: child,
                        ),
                      ),
                    ),
                    child: isExpanded.value
                        ? Padding(
                            key: const ValueKey('composer-expanded'),
                            padding: const EdgeInsets.fromLTRB(
                              SolSpace.sm,
                              SolSpace.sm,
                              SolSpace.sm,
                              SolSpace.sm,
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Row(
                                  children: [
                                    Expanded(
                                      child: _ComposerActionTile(
                                        icon: Symbols
                                            .add_photo_alternate_rounded,
                                        label: 'attach'.tr(),
                                        onTap: busy
                                            ? null
                                            : () {
                                                isExpanded.value = false;
                                                onAttach();
                                              },
                                      ),
                                    ),
                                    const Gap(SolSpace.sm),
                                    Expanded(
                                      child: _ComposerActionTile(
                                        icon: Symbols.cloud_upload_rounded,
                                        label: 'linkAttachment'.tr(),
                                        onTap: busy
                                            ? null
                                            : () {
                                                isExpanded.value = false;
                                                onLinkCloudFile();
                                              },
                                      ),
                                    ),
                                  ],
                                ),
                                const Gap(SolSpace.sm),
                                Row(
                                  children: [
                                    const Expanded(
                                      child: Align(
                                        alignment: Alignment.centerLeft,
                                        child: SingleChildScrollView(
                                          scrollDirection: Axis.horizontal,
                                          child: _ReasoningControl(),
                                        ),
                                      ),
                                    ),
                                    if (hasUsage) ...[
                                      const Gap(SolSpace.sm),
                                      Tooltip(
                                        message: _usageTooltip(usage!),
                                        child: Container(
                                          padding: const EdgeInsets.symmetric(
                                            horizontal: SolSpace.sm,
                                            vertical: SolSpace.xs,
                                          ),
                                          decoration: BoxDecoration(
                                            color: scheme.surfaceContainerHigh
                                                .withValues(alpha: 0.7),
                                            borderRadius: SolRadius.pillRadius,
                                          ),
                                          child: Text(
                                            thoughtTokensSpent(
                                              usage!.totalTokens,
                                            ),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: theme.textTheme.labelSmall
                                                ?.copyWith(
                                                  fontSize: 11,
                                                  color:
                                                      scheme.onSurfaceVariant,
                                                  fontWeight: FontWeight.w500,
                                                  fontFeatures: const [
                                                    FontFeature.tabularFigures(),
                                                  ],
                                                ),
                                          ),
                                        ),
                                      ),
                                    ],
                                  ],
                                ),
                              ],
                            ),
                          )
                        : const SizedBox.shrink(
                            key: ValueKey('composer-collapsed'),
                          ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ComposerActionTile extends StatelessWidget {
  const _ComposerActionTile({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final disabled = onTap == null;
    final foreground = disabled
        ? scheme.onSurface.withValues(alpha: 0.38)
        : scheme.onSurface;
    return Material(
      color: scheme.surfaceContainerHigh.withValues(alpha: 0.7),
      borderRadius: BorderRadius.circular(SolRadius.md),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(SolRadius.md),
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: SolSpace.md,
            vertical: SolSpace.sm + 2,
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(icon, size: 18, color: foreground),
              const Gap(SolSpace.sm),
              Flexible(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: foreground,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

String _reasoningLabel(String level) => switch (level) {
  'low' => 'thoughtReasoningLow'.tr(),
  'medium' => 'thoughtReasoningMedium'.tr(),
  'high' => 'thoughtReasoningHigh'.tr(),
  _ => level,
};

/// The reasoning-effort dial, living where the message is written: the level is
/// a property of the turn about to be sent, not a global setting.
class _ReasoningControl extends ConsumerWidget {
  const _ReasoningControl();

  static const _levels = [
    ('low', 'thoughtReasoningLow'),
    ('medium', 'thoughtReasoningMedium'),
    ('high', 'thoughtReasoningHigh'),
  ];

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final active = ref.watch(thoughtReasoningEffortProvider);

    void choose(String effort) {
      ref
          .read(thoughtReasoningEffortProvider.notifier)
          .set(effort == active ? null : effort);
    }

    return Tooltip(
      message: active == null
          ? 'thoughtReasoningDefault'.tr()
          : 'thoughtReasoningActive'.tr(
              namedArgs: {
                'level': _levels
                    .firstWhere(
                      (level) => level.$1 == active,
                      orElse: () => (active, active),
                    )
                    .$2
                    .tr(),
              },
            ),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: scheme.surfaceContainerHigh.withValues(alpha: 0.75),
          borderRadius: BorderRadius.circular(SolRadius.pill),
        ),
        child: Padding(
          padding: const EdgeInsets.all(2),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Padding(
                padding: const EdgeInsets.only(left: 6, right: SolSpace.xs),
                child: Icon(
                  Symbols.psychology_rounded,
                  size: 14,
                  color: scheme.onSurfaceVariant,
                ),
              ),
              for (final level in _levels)
                _ReasoningSegment(
                  label: level.$2.tr(),
                  selected: level.$1 == active,
                  onTap: () => choose(level.$1),
                ),
              const Gap(SolSpace.xs),
            ],
          ),
        ),
      ),
    );
  }
}

class _ReasoningSegment extends StatelessWidget {
  const _ReasoningSegment({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    return Semantics(
      selected: selected,
      button: true,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(SolRadius.pill),
        child: AnimatedContainer(
          duration: reduceMotion
              ? Duration.zero
              : const Duration(milliseconds: 160),
          curve: Curves.easeOut,
          padding: const EdgeInsets.symmetric(
            horizontal: 9,
            vertical: SolSpace.xs,
          ),
          decoration: BoxDecoration(
            color: selected
                ? scheme.primaryContainer
                : Colors.transparent,
            borderRadius: BorderRadius.circular(SolRadius.pill),
          ),
          child: Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              fontSize: 11,
              fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
              color: selected
                  ? scheme.onPrimaryContainer
                  : scheme.onSurfaceVariant,
            ),
          ),
        ),
      ),
    );
  }
}

/// A token count short enough for a one-line footer: `512`, `12.4k`, `1.2M`.
String formatThoughtTokens(int value) {
  String scaled(double amount, String suffix) {
    final text = amount.toStringAsFixed(amount < 100 ? 1 : 0);
    final trimmed = text.endsWith('.0')
        ? text.substring(0, text.length - 2)
        : text;
    return '$trimmed$suffix';
  }

  if (value < 1000) return '$value';
  if (value < 1000000) return scaled(value / 1000, 'k');
  return scaled(value / 1000000, 'M');
}

/// The readout beside the reasoning pill: the conversation's running total.
String thoughtTokensSpent(int value) =>
    'thoughtTokensSpent'.tr(namedArgs: {'count': formatThoughtTokens(value)});

/// The full sentence behind the token readout, for the tooltip.
String _usageTooltip(SnConversationUsage usage) {
  final parts = <String>[thoughtTokensSpent(usage.totalTokens)];
  final used = usage.peakContextUsedTokens;
  final window = usage.contextWindowTokens;
  if (used != null && window != null && window > 0) {
    parts.add(
      'thoughtContextPeak'.tr(
        namedArgs: {
          'used': formatThoughtTokens(used),
          'window': formatThoughtTokens(window),
        },
      ),
    );
  }
  parts.add('thoughtRuns'.tr(namedArgs: {'count': '${usage.runs}'}));
  return parts.join('\n');
}

class _PendingAttachment extends StatelessWidget {
  const _PendingAttachment({
    required this.attachment,
    this.onRemove,
    this.onRetry,
  });

  static const double _size = 60;

  final ThoughtAttachment attachment;
  final VoidCallback? onRemove;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final failed = attachment.hasFailed;
    return SizedBox(
      width: _size,
      height: _size,
      child: Stack(
        children: [
          Positioned.fill(
            child: Tooltip(
              message: failed
                  ? attachment.error ?? 'thoughtUploadFailed'.tr()
                  : attachment.name,
              child: Material(
                color: scheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(SolRadius.sm),
                clipBehavior: Clip.antiAlias,
                child: InkWell(
                  onTap: failed ? onRetry : null,
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      _AttachmentPicture(attachment: attachment),
                      if (attachment.isUploading)
                        _UploadOverlay(progress: attachment.progress),
                      if (failed)
                        DecoratedBox(
                          decoration: BoxDecoration(
                            color: scheme.surface.withValues(alpha: 0.55),
                          ),
                          child: Center(
                            child: Icon(
                              Symbols.refresh_rounded,
                              size: 20,
                              color: scheme.error,
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
          Positioned(
            top: 0,
            right: 0,
            child: IconButton(
              tooltip: 'delete'.tr(),
              iconSize: 12,
              visualDensity: VisualDensity.compact,
              style: IconButton.styleFrom(
                backgroundColor: scheme.surfaceContainerHighest,
                minimumSize: const Size(20, 20),
                padding: EdgeInsets.zero,
                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              ),
              onPressed: onRemove,
              icon: const Icon(Symbols.close_rounded),
            ),
          ),
        ],
      ),
    );
  }
}

class _UploadOverlay extends StatelessWidget {
  const _UploadOverlay({required this.progress});

  final double? progress;

  @override
  Widget build(BuildContext context) {
    final progress = this.progress;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: Colors.black.withValues(alpha: 0.45),
        borderRadius: BorderRadius.circular(SolRadius.sm),
      ),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          if (progress != null)
            Text(
              '${(progress * 100).round()}%',
              style: const TextStyle(
                color: Colors.white,
                fontSize: 11,
                fontWeight: FontWeight.w600,
              ),
            ),
          const Gap(SolSpace.xs),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.sm),
            child: LinearProgressIndicator(
              value: progress,
              minHeight: 2,
              borderRadius: BorderRadius.circular(2),
              backgroundColor: Colors.white24,
              color: Colors.white,
            ),
          ),
        ],
      ),
    );
  }
}

/// An image attachment's picture: the file on this device while it is still
/// there, and the drive's copy otherwise.
class _AttachmentPicture extends StatelessWidget {
  const _AttachmentPicture({required this.attachment});

  final ThoughtAttachment attachment;

  @override
  Widget build(BuildContext context) {
    final path = attachment.localPath;
    final fileId = attachment.fileId ?? '';
    if (path != null && path.isNotEmpty && !kIsWeb) {
      return LayoutBuilder(
        builder: (context, constraints) {
          final side = constraints.biggest.shortestSide;
          final ratio = MediaQuery.devicePixelRatioOf(context);
          return Image.file(
            File(path),
            fit: BoxFit.cover,
            cacheWidth: side.isFinite ? (side * ratio).round() : null,
            errorBuilder: (_, _, _) => _DriveAttachmentPicture(fileId: fileId),
          );
        },
      );
    }
    return _DriveAttachmentPicture(fileId: fileId);
  }
}

class _DriveAttachmentPicture extends HookConsumerWidget {
  const _DriveAttachmentPicture({required this.fileId});

  final String fileId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final token = ref.watch(tokenProvider);
    final serverUrl = ref.watch(serverUrlProvider);
    final scheme = Theme.of(context).colorScheme;
    if (fileId.isEmpty || token == null) {
      return ColoredBox(
        color: scheme.surfaceContainerHighest,
        child: Center(
          child: Icon(
            Symbols.image_rounded,
            size: 20,
            color: scheme.onSurfaceVariant,
          ),
        ),
      );
    }
    return LayoutBuilder(
      builder: (context, constraints) {
        final side = constraints.biggest.shortestSide;
        final ratio = MediaQuery.devicePixelRatioOf(context);
        return Image.network(
          cloudFileUrl(serverUrl: serverUrl, id: fileId),
          headers: {'Authorization': 'Bearer ${token.token}'},
          fit: BoxFit.cover,
          cacheWidth: side.isFinite ? (side * ratio).round() : null,
          errorBuilder: (_, _, _) => const SizedBox.shrink(),
        );
      },
    );
  }
}

/// Docked thread panel on wide screens: adds a quiet header and hairline edge
/// so the conversation list feels grounded beside the thread canvas.
class _SidebarPanel extends StatelessWidget {
  const _SidebarPanel({
    required this.activeId,
    required this.busy,
    required this.onSelect,
    required this.onNewConversation,
  });

  final String? activeId;
  final bool busy;
  final ValueChanged<String> onSelect;
  final VoidCallback onNewConversation;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            SolSpace.lg,
            SolSpace.md,
            SolSpace.sm,
            SolSpace.xs,
          ),
          child: Row(
            children: [
              Expanded(
                child: Text(
                  'conversations'.tr(),
                  style: theme.textTheme.labelLarge?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              IconButton(
                tooltip: 'newConversation'.tr(),
                visualDensity: VisualDensity.compact,
                onPressed: busy ? null : onNewConversation,
                icon: const Icon(Symbols.edit_square_rounded, size: 18),
              ),
            ],
          ),
        ),
        Expanded(
          child: _ThreadList(activeId: activeId, onSelect: onSelect),
        ),
      ],
    );
  }
}

/// The account's threads: newest first, the open one highlighted.
class _ThreadList extends ConsumerWidget {
  const _ThreadList({required this.activeId, required this.onSelect});

  final String? activeId;
  final ValueChanged<String> onSelect;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final conversationsAsync = ref.watch(personalityConversationsProvider);
    final conversations =
        conversationsAsync.value ?? const <SnPersonalityConversation>[];

    if (conversationsAsync.isLoading && conversations.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }
    if (conversationsAsync.hasError && conversations.isEmpty) {
      return EmptyState(
        icon: Symbols.error_outline,
        title: 'failedToLoad'.tr(),
        description: personalityErrorMessage(conversationsAsync.error!),
        action: TextButton(
          onPressed: () => ref.invalidate(personalityConversationsProvider),
          child: Text('retry'.tr()),
        ),
        compact: true,
      );
    }
    if (conversations.isEmpty) {
      return EmptyState(
        icon: Symbols.forum_rounded,
        title: 'thoughtsNoConversations'.tr(),
        compact: true,
      );
    }

    return ListView.separated(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.sm,
        vertical: SolSpace.sm,
      ),
      itemCount: conversations.length,
      separatorBuilder: (_, _) => const Gap(SolSpace.xs),
      itemBuilder: (context, index) {
        final conversation = conversations[index];
        final selected = conversation.id == activeId;
        final title = conversation.title.trim().isEmpty
            ? 'thoughts'.tr()
            : conversation.title;
        return Material(
          color: selected
              ? scheme.primaryContainer.withValues(alpha: 0.65)
              : Colors.transparent,
          borderRadius: BorderRadius.circular(SolRadius.md),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: () => onSelect(conversation.id),
            borderRadius: BorderRadius.circular(SolRadius.md),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.md,
                SolSpace.sm,
                SolSpace.xs,
                SolSpace.sm,
              ),
              child: Row(
                children: [
                  Icon(
                    Symbols.chat_bubble_outline_rounded,
                    size: 18,
                    fill: selected ? 1 : null,
                    color: selected
                        ? scheme.onPrimaryContainer
                        : scheme.onSurfaceVariant,
                  ),
                  const Gap(SolSpace.md),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: selected
                                ? FontWeight.w700
                                : FontWeight.w500,
                            color: selected
                                ? scheme.onPrimaryContainer
                                : scheme.onSurface,
                          ),
                        ),
                        if (conversation.lastMessageAt != null)
                          Text(
                            conversation.lastMessageAt!.formatRelative(context),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: selected
                                  ? scheme.onPrimaryContainer.withValues(
                                      alpha: 0.78,
                                    )
                                  : scheme.onSurfaceVariant,
                            ),
                          ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: 'delete'.tr(),
                    visualDensity: VisualDensity.compact,
                    icon: Icon(
                      Symbols.delete_outline_rounded,
                      size: 18,
                      color: selected
                          ? scheme.onPrimaryContainer.withValues(alpha: 0.78)
                          : scheme.onSurfaceVariant.withValues(alpha: 0.7),
                    ),
                    onPressed: () =>
                        deleteThoughtConversation(ref, conversation.id),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }
}

/// The drive's own files, picked by id: what the attach button offers beyond a
/// fresh upload.
class _CloudFilePickerSheet extends HookConsumerWidget {
  const _CloudFilePickerSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final files = ref.watch(_driveImagesProvider);
    return SheetScaffold(
      titleText: 'linkAttachment'.tr(),
      child: files.when(
        data: (items) => items.isEmpty
            ? EmptyState(
                icon: Symbols.folder_off_rounded,
                title: 'thoughtsNoCloudFiles'.tr(),
                compact: true,
              )
            : GridView.builder(
                padding: const EdgeInsets.all(SolSpace.lg),
                gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                  maxCrossAxisExtent: 140,
                  mainAxisSpacing: SolSpace.sm,
                  crossAxisSpacing: SolSpace.sm,
                  childAspectRatio: 1,
                ),
                itemCount: items.length,
                itemBuilder: (context, index) {
                  final file = items[index];
                  return Material(
                    color: scheme.surfaceContainerHighest,
                    borderRadius: BorderRadius.circular(SolRadius.sm),
                    clipBehavior: Clip.antiAlias,
                    child: InkWell(
                      onTap: () => Navigator.of(context).pop(file),
                      child: Stack(
                        fit: StackFit.expand,
                        children: [
                          _DriveAttachmentPicture(fileId: file.id),
                          Positioned(
                            left: 0,
                            right: 0,
                            bottom: 0,
                            child: DecoratedBox(
                              decoration: BoxDecoration(
                                gradient: LinearGradient(
                                  begin: Alignment.topCenter,
                                  end: Alignment.bottomCenter,
                                  colors: [
                                    Colors.transparent,
                                    Colors.black.withValues(alpha: 0.65),
                                  ],
                                ),
                              ),
                              child: Padding(
                                padding: const EdgeInsets.fromLTRB(
                                  SolSpace.xs + 2,
                                  SolSpace.md,
                                  SolSpace.xs + 2,
                                  SolSpace.xs + 2,
                                ),
                                child: Text(
                                  file.name,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: Colors.white,
                                    fontSize: 10.5,
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  );
                },
              ),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => EmptyState(
          icon: Symbols.error_outline,
          title: 'failedToLoad'.tr(),
          description: personalityErrorMessage(error),
          action: TextButton(
            onPressed: () => ref.invalidate(_driveImagesProvider),
            child: Text('retry'.tr()),
          ),
          compact: true,
        ),
      ),
    );
  }
}

/// The account's own drive images, newest first: the files a run can hand the
/// model.
///
/// The listing is every file the account owns — the server's own filters are
/// narrower than the drive's contents — and the images are picked out here.
final _driveImagesProvider = FutureProvider.autoDispose<List<SnCloudFile>>((
  ref,
) async {
  final client = ref.watch(solarNetworkClientProvider);
  final result = await client.drive.listMyFiles(take: 60, orderDesc: true);
  return [
    for (final file in result.items)
      if (!file.isFolder && file.mimeType.startsWith('image/')) file,
  ].take(40).toList();
});
