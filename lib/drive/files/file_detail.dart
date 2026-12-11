import 'dart:math' as math;
import 'dart:ui';

import 'package:auto_route/auto_route.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/widgets/account/account_name.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/widgets/content/file_action_button.dart';
import 'package:island/core/widgets/content/file_info_sheet.dart';
import 'package:island/core/widgets/content/file_viewer_contents.dart';
import 'package:island/drive/file_permissions.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart'
    show DraggableOverlaySheet;
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:photo_view/photo_view.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

final fileAuthorProvider = FutureProvider.family<SnAccount, String>((
  ref,
  accountId,
) async {
  final client = ref.watch(solarNetworkClientProvider);
  return client.accounts.getAccountById(accountId);
});

@RoutePage()
class FileDetailScreen extends HookConsumerWidget {
  final String id;
  final String? heroTag;
  final SnPost? sourcePost;

  const FileDetailScreen({
    super.key,
    required this.id,
    this.heroTag,
    this.sourcePost,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final isWide = isWideScreen(context);
    final currentUser = ref.watch(userInfoProvider).value;
    final fileAsync = ref.watch(driveFileInfoProvider(id));
    final currentItem = fileAsync.asData?.value;
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    // Animation controller for the right-side info drawer on wide screens.
    final animationController = useAnimationController(
      duration: const Duration(milliseconds: 280),
    );
    final animation = useMemoized(
      () => Tween<double>(begin: 0, end: 1).animate(
        CurvedAnimation(parent: animationController, curve: Curves.easeOutCubic),
      ),
      [animationController],
    );

    final showDrawer = useState(false);
    final chromeVisible = useState(true);
    final imageController = useMemoized(() => PhotoViewController(), const []);
    useEffect(() => imageController.dispose, [imageController]);

    useEffect(() {
      void listener() {
        if (!animationController.isAnimating &&
            animationController.value == 0) {
          showDrawer.value = false;
        }
      }

      animationController.addListener(listener);
      return () => animationController.removeListener(listener);
    }, [animationController]);

    if (fileAsync.hasError) {
      return AppScaffold(
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Symbols.error_outline,
                  size: 36,
                  color: scheme.onSurfaceVariant,
                ),
                const Gap(12),
                Text(
                  fileAsync.error.toString(),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodyMedium,
                ),
              ],
            ),
          ),
        ),
      );
    }

    if (fileAsync.isLoading || currentItem == null) {
      return const AppScaffold(
        body: Center(child: CircularProgressIndicator()),
      );
    }

    final file = currentItem;
    final isImage = file.mimeType.startsWith('image');
    final isVideo = file.mimeType.startsWith('video');
    final isDarkStage = isImage || isVideo;
    final showOwnerBar =
        file.accountId.isNotEmpty && file.accountId != currentUser?.id;
    final hasContextPanel = sourcePost != null || showOwnerBar;
    final mediaQuery = MediaQuery.of(context);
    final availableHeight =
        mediaQuery.size.height -
        mediaQuery.padding.top -
        mediaQuery.padding.bottom -
        kToolbarHeight;
    final collapsedPanelHeight = hasContextPanel ? 24.0 : 0.0;
    final minPanelHeight = collapsedPanelHeight;
    final maxPanelHeight = hasContextPanel
        ? (availableHeight * 0.45).clamp(180.0, 420.0)
        : 0.0;
    final midPanelHeight = hasContextPanel
        ? (availableHeight * 0.24).clamp(140.0, 240.0)
        : 0.0;
    final expandedPanelHeight = hasContextPanel
        ? (availableHeight * 0.34).clamp(200.0, 320.0)
        : 0.0;
    final snapPoints = hasContextPanel
        ? (() {
            final points = <double>{
              collapsedPanelHeight,
              midPanelHeight,
              expandedPanelHeight,
              maxPanelHeight,
            }.toList();
            points.sort();
            return points;
          })()
        : <double>[];
    final panelHeight = useState(hasContextPanel ? midPanelHeight : 0.0);

    void showInfoSheet() {
      if (isWide) {
        showDrawer.value = !showDrawer.value;
        if (showDrawer.value) {
          animationController.forward();
        } else {
          animationController.reverse();
        }
      } else {
        showModalBottomSheet(
          useRootNavigator: true,
          context: context,
          isScrollControlled: true,
          builder: (context) => FileInfoSheet(item: file),
        );
      }
    }

    final showTopChrome = !isImage || chromeVisible.value;

    final appBarForeground = isDarkStage
        ? MediaChromeTokens.foreground
        : scheme.onSurface;
    final overlayStyle = isDarkStage
        ? SystemUiOverlayStyle.light
        : (theme.brightness == Brightness.dark
              ? SystemUiOverlayStyle.light
              : SystemUiOverlayStyle.dark);

    return Focus(
      autofocus: true,
      onKeyEvent: (node, event) {
        if (event is! KeyDownEvent) return KeyEventResult.ignored;
        final key = event.logicalKey;
        if (key == LogicalKeyboardKey.escape) {
          if (isWide && showDrawer.value) {
            showInfoSheet();
          } else {
            Navigator.of(context).pop();
          }
          return KeyEventResult.handled;
        }
        if (key == LogicalKeyboardKey.keyI) {
          showInfoSheet();
          return KeyEventResult.handled;
        }
        if (isImage) {
          if (key == LogicalKeyboardKey.equal ||
              key == LogicalKeyboardKey.add ||
              key == LogicalKeyboardKey.numpadAdd) {
            imageController.scale =
                ((imageController.scale ?? 1.0) + 0.15).clamp(0.1, 10.0);
            return KeyEventResult.handled;
          }
          if (key == LogicalKeyboardKey.minus ||
              key == LogicalKeyboardKey.numpadSubtract) {
            imageController.scale =
                ((imageController.scale ?? 1.0) - 0.15).clamp(0.1, 10.0);
            return KeyEventResult.handled;
          }
          if (key == LogicalKeyboardKey.keyR) {
            imageController.rotation = imageController.rotation + math.pi / 2;
            return KeyEventResult.handled;
          }
          if (key == LogicalKeyboardKey.digit0) {
            imageController.scale = 1.0;
            imageController.rotation = 0;
            return KeyEventResult.handled;
          }
        }
        return KeyEventResult.ignored;
      },
      child: Stack(
        children: [
          _buildBackground(context, file, serverUrl, isDarkStage: isDarkStage),
          AppScaffold(
            isNoBackground: true,
            appBar: AppBar(
              elevation: 0,
              scrolledUnderElevation: 0,
              toolbarHeight: isDarkStage ? 64 : kToolbarHeight,
              backgroundColor: Colors.transparent,
              foregroundColor: appBarForeground,
              systemOverlayStyle: overlayStyle,
              flexibleSpace: isDarkStage
                  ? AnimatedOpacity(
                      opacity: showTopChrome ? 1.0 : 0.0,
                      duration: const Duration(milliseconds: 180),
                      child: const MediaScrimGradient(
                        fromTop: true,
                        opacity: 0.65,
                      ),
                    )
                  : null,
              leading: AnimatedOpacity(
                opacity: showTopChrome ? 1.0 : 0.0,
                duration: const Duration(milliseconds: 180),
                child: Center(
                  child: isDarkStage
                      ? MediaIconButton(
                          icon: Icons.close,
                          onPressed: () => Navigator.of(context).pop(),
                          tooltip: 'Close',
                        )
                      : IconButton(
                          icon: const Icon(Icons.close),
                          onPressed: () => Navigator.of(context).pop(),
                          tooltip: 'Close',
                        ),
                ),
              ),
              titleSpacing: 8,
              title: AnimatedOpacity(
                opacity: showTopChrome ? 1.0 : 0.0,
                duration: const Duration(milliseconds: 180),
                child: _FileTitle(file: file, isDarkStage: isDarkStage),
              ),
              actions: [
                ..._buildAppBarActions(
                  context,
                  ref,
                  file,
                  showInfoSheet,
                  isDarkStage: isDarkStage,
                  visible: showTopChrome,
                ),
              ],
            ),
            body: LayoutBuilder(
              builder: (context, constraints) {
                return AnimatedBuilder(
                  animation: animation,
                  builder: (context, child) {
                    return Stack(
                      children: [
                        Positioned(
                          left: 0,
                          top: 0,
                          bottom: 0,
                          width: constraints.maxWidth - animation.value * 400,
                          child: _buildMainContent(
                            context,
                            ref,
                            serverUrl,
                            file,
                            showOwnerBar: showOwnerBar,
                            panelHeight: panelHeight.value,
                            collapsedPanelHeight: collapsedPanelHeight,
                            minPanelHeight: minPanelHeight,
                            maxPanelHeight: maxPanelHeight,
                            snapPoints: snapPoints,
                            onPanelHeightChanged: (value) =>
                                panelHeight.value = value,
                            showChrome: chromeVisible.value,
                            onTapImage: () =>
                                chromeVisible.value = !chromeVisible.value,
                            imageController: imageController,
                          ),
                        ),
                        if (isWide)
                          Positioned(
                            right: 0,
                            top: 0,
                            bottom: 0,
                            width: 400,
                            child: Transform.translate(
                              offset: Offset((1 - animation.value) * 400, 0),
                              child: SizedBox(
                                width: 400,
                                child: Material(
                                  color: scheme.surfaceContainer,
                                  elevation: 8,
                                  child: FileInfoSheet(
                                    item: file,
                                    onClose: showInfoSheet,
                                  ),
                                ),
                              ),
                            ),
                          ),
                      ],
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }

  List<Widget> _buildAppBarActions(
    BuildContext context,
    WidgetRef ref,
    SnCloudFile item,
    VoidCallback showInfoSheet, {
    required bool isDarkStage,
    required bool visible,
  }) {
    final actions = <Widget>[];

    Widget wrapButton({
      required IconData icon,
      required String tooltip,
      required VoidCallback onPressed,
    }) {
      return AnimatedOpacity(
        opacity: visible ? 1.0 : 0.0,
        duration: const Duration(milliseconds: 180),
        child: IgnorePointer(
          ignoring: !visible,
          child: Center(
            child: isDarkStage
                ? MediaIconButton(
                    icon: icon,
                    tooltip: tooltip,
                    onPressed: onPressed,
                  )
                : IconButton(
                    icon: Icon(icon),
                    tooltip: tooltip,
                    onPressed: onPressed,
                  ),
          ),
        ),
      );
    }

    switch (item.mimeType.split('/').firstOrNull) {
      case 'image':
        if (!kIsWeb) {
          actions.add(
            wrapButton(
              icon: Symbols.download,
              tooltip: 'Save',
              onPressed: () => ref
                  .read(driveFileDownloaderProvider)
                  .saveToGallery(
                    item,
                    useDownloadsFolder:
                        HardwareKeyboard.instance.isShiftPressed,
                  ),
            ),
          );
        }
        break;
      default:
        if (!kIsWeb) {
          actions.add(
            wrapButton(
              icon: Symbols.download,
              tooltip: 'Download',
              onPressed: () => ref
                  .read(driveFileDownloaderProvider)
                  .downloadWithProgress(
                    item,
                    useDownloadsFolder:
                        HardwareKeyboard.instance.isShiftPressed,
                  ),
            ),
          );
        }
        break;
    }

    actions.add(const Gap(6));
    actions.add(
      wrapButton(
        icon: Symbols.info,
        tooltip: 'Info',
        onPressed: showInfoSheet,
      ),
    );
    actions.add(const Gap(10));

    return actions;
  }

  Widget _buildContent(
    BuildContext context,
    WidgetRef ref,
    String serverUrl,
    SnCloudFile item, {
    double bottomInset = 0,
    required bool showChrome,
    required VoidCallback onTapImage,
    required PhotoViewController imageController,
  }) {
    final uri = '$serverUrl/drive/files/${item.id}';

    Widget content = switch (item.mimeType.split('/').firstOrNull) {
      'image' => ImageFileContent(
        item: item,
        uri: uri,
        bottomInset: bottomInset,
        showChrome: showChrome,
        onTapImage: onTapImage,
        externalController: imageController,
      ),
      'video' => VideoFileContent(
        item: item,
        uri: uri,
        bottomInset: bottomInset,
      ),
      'audio' => AudioFileContent(item: item, uri: uri),
      _ when supportsFilePreview(
        filename: item.name,
        mimeType: item.mimeType,
      ) =>
        DocumentFileContent(item: item, uri: uri),
      _ => GenericFileContent(item: item),
    };

    if (heroTag != null && item.mimeType.startsWith('image') == true) {
      content = Hero(tag: heroTag!, child: content);
    }

    return content;
  }

  Widget _buildMainContent(
    BuildContext context,
    WidgetRef ref,
    String serverUrl,
    SnCloudFile item, {
    required bool showOwnerBar,
    required double panelHeight,
    required double collapsedPanelHeight,
    required double minPanelHeight,
    required double maxPanelHeight,
    required List<double> snapPoints,
    required ValueChanged<double> onPanelHeightChanged,
    required bool showChrome,
    required VoidCallback onTapImage,
    required PhotoViewController imageController,
  }) {
    final hasContextPanel = sourcePost != null || showOwnerBar;
    final content = _buildContent(
      context,
      ref,
      serverUrl,
      item,
      bottomInset: 0,
      showChrome: showChrome,
      onTapImage: onTapImage,
      imageController: imageController,
    );
    if (!hasContextPanel) return content;

    final theme = Theme.of(context);

    return DraggableOverlaySheet(
      body: content,
      padBody: true,
      minHeight: minPanelHeight,
      initialHeight: panelHeight,
      maxHeight: maxPanelHeight,
      snapHeights: snapPoints,
      backgroundColor: theme.colorScheme.surface.withValues(alpha: 0.98),
      borderRadius: const BorderRadius.vertical(
        top: Radius.circular(SolRadius.xl),
      ),
      border: Border(
        top: BorderSide(
          color: theme.colorScheme.outlineVariant.withValues(alpha: 0.35),
        ),
      ),
      onHeightChanged: onPanelHeightChanged,
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 640),
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (sourcePost != null)
                  PostItem(
                    item: sourcePost!,
                    padding: EdgeInsets.zero,
                    isCompact: true,
                    hideAttachments: true,
                    isEmbedReply: false,
                    isShowReference: false,
                    isTextSelectable: false,
                    isTranslatable: false,
                  ),
                if (sourcePost != null && showOwnerBar) const Gap(12),
                if (showOwnerBar) _buildOwnerBar(context, ref, item.accountId),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildBackground(
    BuildContext context,
    SnCloudFile item,
    String serverUrl, {
    required bool isDarkStage,
  }) {
    if (!isDarkStage) {
      return ColoredBox(color: Theme.of(context).colorScheme.surface);
    }

    final uri = '$serverUrl/drive/files/${item.id}?thumbnail=true';
    final isImage = item.mimeType.startsWith('image') == true;

    return ClipRect(
      child: Stack(
        fit: StackFit.expand,
        children: [
          const ColoredBox(color: MediaChromeTokens.stageBackground),
          Positioned.fill(
            child: isImage
                ? CloudImageWidget(
                    file: item,
                    fit: BoxFit.cover,
                    noBlurhash: true,
                  )
                : Image.network(
                    uri,
                    fit: BoxFit.cover,
                    errorBuilder: (context, error, stackTrace) =>
                        const ColoredBox(
                          color: MediaChromeTokens.stageBackground,
                        ),
                  ),
          ),
          BackdropFilter(
            filter: ImageFilter.blur(sigmaX: 44, sigmaY: 44),
            child: Container(
              color: MediaChromeTokens.stageBackground.withValues(alpha: 0.62),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildOwnerBar(BuildContext context, WidgetRef ref, String accountId) {
    final owner = ref.watch(fileAuthorProvider(accountId));
    final theme = Theme.of(context);

    return owner.when(
      data: (account) => Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(SolRadius.sm),
          onTap: () =>
              context.router.push(AccountProfileRoute(name: account.name)),
          child: Ink(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              color: theme.colorScheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(SolRadius.sm),
              border: Border.all(
                color: theme.colorScheme.outlineVariant.withValues(alpha: 0.3),
              ),
            ),
            child: Row(
              children: [
                ProfilePictureWidget(
                  file: account.profile.picture,
                  fallbackName: account.nick,
                  radius: 16,
                ),
                const Gap(10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        'Original uploader',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      const Gap(1),
                      AccountName(
                        account: account,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                        hideOverlay: true,
                      ),
                    ],
                  ),
                ),
                Icon(
                  Icons.chevron_right,
                  size: 20,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ],
            ),
          ),
        ),
      ),
      loading: () => Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(SolRadius.sm),
          border: Border.all(
            color: theme.colorScheme.outlineVariant.withValues(alpha: 0.3),
          ),
        ),
        child: Row(
          children: [
            SizedBox(
              width: 32,
              height: 32,
              child: CircularProgressIndicator(
                strokeWidth: 2,
                color: theme.colorScheme.primary,
              ),
            ),
            const Gap(12),
            Text('Loading uploader...', style: theme.textTheme.bodyMedium),
          ],
        ),
      ),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}

class _FileTitle extends StatelessWidget {
  final SnCloudFile file;
  final bool isDarkStage;

  const _FileTitle({required this.file, required this.isDarkStage});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final name = file.name.isEmpty ? 'File Details' : file.name;
    final meta = <String>[
      fileExtensionLabel(file.name, file.mimeType),
      if (file.size > 0) formatFileSize(file.size),
    ].join(' · ');

    final primaryColor = isDarkStage
        ? MediaChromeTokens.foreground
        : theme.colorScheme.onSurface;
    final secondaryColor = isDarkStage
        ? MediaChromeTokens.foregroundMuted
        : theme.colorScheme.onSurfaceVariant;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          name,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: primaryColor,
            fontSize: isDarkStage ? 15 : 16,
            fontWeight: FontWeight.w600,
          ),
        ),
        if (meta.isNotEmpty)
          Text(
            meta,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: secondaryColor,
              fontSize: 12,
              fontWeight: FontWeight.w400,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
      ],
    );
  }
}
