import 'dart:math' as math;
import 'dart:ui';

import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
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
import 'package:island/core/widgets/content/file_detail_window.dart';
import 'package:island/core/widgets/content/file_info_sheet.dart';
import 'package:island/core/widgets/content/file_viewer_contents.dart';
import 'package:island/drive/file_permissions.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/posts/widgets/compose/post_item.dart';
import 'package:island/route.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/content/media_playback.dart';
import 'package:island_ui_foundation/island_ui_foundation.dart'
    show DraggableOverlaySheet;
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:photo_view/photo_view.dart';
import 'package:share_plus/share_plus.dart';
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

  /// Host-provided close behavior. Native windows pass a callback that closes
  /// the window; the route host pops instead.
  final VoidCallback? onClose;

  const FileDetailScreen({
    super.key,
    required this.id,
    this.heroTag,
    this.sourcePost,
    this.onClose,
  });

  static const double _drawerWidth = 380;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final serverUrl = ref.watch(serverUrlProvider);
    final isWide = isWideScreen(context);
    final currentUser = ref.watch(userInfoProvider).value;
    final fileAsync = ref.watch(driveFileInfoProvider(id));
    final currentItem = fileAsync.asData?.value;
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    void closeViewer() {
      final close = onClose;
      if (close != null) {
        close();
        return;
      }
      Navigator.of(context).pop();
    }

    void openPictureInPicture(String uri) {
      final docked = ref.read(mediaPlaybackProvider.notifier).dockNow(uri: uri);
      if (!docked) return;
      // Hand the video to the PiP dock before this viewer unmounts, then
      // close it so the dock is the only player left on screen.
      closeViewer();
    }

    final drawerController = useAnimationController(
      duration: const Duration(milliseconds: 260),
    );
    final drawerAnimation = useMemoized(
      () =>
          CurvedAnimation(parent: drawerController, curve: Curves.easeOutCubic),
      [drawerController],
    );

    final isDrawerOpen = useState(false);
    final chromeVisible = useState(true);
    final imageController = useMemoized(() => PhotoViewController(), const []);
    useEffect(() => imageController.dispose, [imageController]);

    if (fileAsync.hasError) {
      return AppScaffold(
        isNoBackground: false,
        appBar: AppBar(
          backgroundColor: Colors.transparent,
          elevation: 0,
          scrolledUnderElevation: 0,
        ),
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 400),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    Symbols.error_outline,
                    size: 40,
                    color: scheme.onSurfaceVariant,
                  ),
                  const Gap(12),
                  Text(
                    fileAsync.error.toString(),
                    textAlign: TextAlign.center,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    }

    if (fileAsync.isLoading || currentItem == null) {
      return AppScaffold(
        isNoBackground: true,
        appBar: AppBar(
          backgroundColor: Colors.transparent,
          elevation: 0,
          scrolledUnderElevation: 0,
        ),
        body: const Center(child: CircularProgressIndicator()),
      );
    }

    final file = currentItem;
    final isImage = file.mimeType.startsWith('image');
    final isVideo = file.mimeType.startsWith('video');
    final isDarkStage = isImage || isVideo;
    final videoUri = isVideo ? '$serverUrl/drive/files/${file.id}' : null;
    final canOpenPictureInPicture =
        videoUri != null &&
        ref.watch(
          mediaPlaybackProvider.select(
            (playback) =>
                playback.kind == MediaPlaybackKind.video &&
                playback.uri == videoUri,
          ),
        );

    // The PiP replaces this viewer, so tapping it should bring the file back
    // instead of leaving a player that can only be closed.
    useEffect(() {
      if (videoUri == null) return null;
      final router = StackRouterScope.of(context)?.controller;
      final inWindow = onClose != null;
      ref.read(mediaPlaybackProvider.notifier).setViewerRestore(videoUri, () {
        if (inWindow) {
          openFileDetailWindow(
            id: id,
            heroTag: heroTag,
            sourcePost: sourcePost,
          );
          return;
        }
        router?.push(
          FileDetailRoute(id: id, heroTag: heroTag, sourcePost: sourcePost),
        );
      });
      return null;
    }, [videoUri]);

    final showOwnerBar =
        file.accountId.isNotEmpty && file.accountId != currentUser?.id;
    final hasContextPanel = sourcePost != null || showOwnerBar;

    final screenSize = MediaQuery.sizeOf(context);
    final screenPadding = MediaQuery.paddingOf(context);
    final availableHeight =
        screenSize.height -
        screenPadding.top -
        screenPadding.bottom -
        kToolbarHeight;
    final hasOnlyOwnerBar = sourcePost == null && showOwnerBar;
    final collapsedPanelHeight = hasContextPanel ? 32.0 : 0.0;
    final maxPanelHeight = !hasContextPanel
        ? 0.0
        : hasOnlyOwnerBar
        ? 168.0
        : (availableHeight * 0.45).clamp(180.0, 420.0);
    final midPanelHeight = !hasContextPanel
        ? 0.0
        : hasOnlyOwnerBar
        ? 108.0
        : (availableHeight * 0.24).clamp(140.0, 240.0);
    final expandedPanelHeight = !hasContextPanel
        ? 0.0
        : hasOnlyOwnerBar
        ? 128.0
        : (availableHeight * 0.34).clamp(200.0, 320.0);
    final snapPoints = hasContextPanel
        ? (<double>{
            collapsedPanelHeight,
            midPanelHeight,
            expandedPanelHeight,
            maxPanelHeight,
          }.toList()..sort())
        : <double>[];
    final panelHeight = useState(hasContextPanel ? midPanelHeight : 0.0);

    void toggleInfoPanel() {
      if (isWide) {
        isDrawerOpen.value = !isDrawerOpen.value;
        if (isDrawerOpen.value) {
          drawerController.forward();
        } else {
          drawerController.reverse();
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

    final scaffold = AppScaffold(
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
                child: const MediaScrimGradient(fromTop: true, opacity: 0.65),
              )
            : null,
        leading: AnimatedOpacity(
          opacity: showTopChrome ? 1.0 : 0.0,
          duration: const Duration(milliseconds: 180),
          child: Center(
            child: isDarkStage
                ? MediaIconButton(
                    icon: Icons.close,
                    onPressed: closeViewer,
                    tooltip: 'close'.tr(),
                  )
                : IconButton(
                    icon: const Icon(Icons.close),
                    onPressed: closeViewer,
                    tooltip: 'close'.tr(),
                  ),
          ),
        ),
        titleSpacing: 4,
        title: AnimatedOpacity(
          opacity: showTopChrome ? 1.0 : 0.0,
          duration: const Duration(milliseconds: 180),
          child: _FileHeaderTitle(file: file, isDarkStage: isDarkStage),
        ),
        actions: _buildAppBarActions(
          context,
          ref,
          file,
          toggleInfoPanel,
          isDarkStage: isDarkStage,
          isInfoOpen: isWide && isDrawerOpen.value,
          visible: showTopChrome,
          onOpenPictureInPicture: canOpenPictureInPicture
              ? () => openPictureInPicture(videoUri)
              : null,
        ),
        bottom: !isDarkStage
            ? PreferredSize(
                preferredSize: const Size.fromHeight(1),
                child: Divider(
                  height: 1,
                  thickness: 1,
                  color: scheme.outlineVariant.withValues(alpha: 0.2),
                ),
              )
            : null,
      ),
      body: LayoutBuilder(
        builder: (context, constraints) {
          final sideDrawerPanel = isWide
              ? DecoratedBox(
                  decoration: BoxDecoration(
                    color: scheme.surfaceContainerLow,
                    border: Border(
                      left: BorderSide(
                        color: scheme.outlineVariant.withValues(alpha: 0.28),
                      ),
                    ),
                  ),
                  child: FileInfoSheet(
                    item: file,
                    isSidePanel: true,
                    onClose: toggleInfoPanel,
                  ),
                )
              : null;

          return AnimatedBuilder(
            animation: drawerAnimation,
            child: sideDrawerPanel,
            builder: (context, drawerChild) {
              final drawerOffset = isWide
                  ? drawerAnimation.value * _drawerWidth
                  : 0.0;
              return Stack(
                children: [
                  Positioned(
                    left: 0,
                    top: 0,
                    bottom: 0,
                    width: math.max(0.0, constraints.maxWidth - drawerOffset),
                    child: _buildMainContent(
                      context,
                      ref,
                      serverUrl,
                      file,
                      showOwnerBar: showOwnerBar,
                      panelHeight: panelHeight.value,
                      minPanelHeight: collapsedPanelHeight,
                      maxPanelHeight: maxPanelHeight,
                      snapPoints: snapPoints,
                      onPanelHeightChanged: (v) => panelHeight.value = v,
                      showChrome: chromeVisible.value,
                      onTapImage: () =>
                          chromeVisible.value = !chromeVisible.value,
                      imageController: imageController,
                    ),
                  ),
                  if (isWide &&
                      drawerChild != null &&
                      drawerAnimation.value > 0)
                    Positioned(
                      right: 0,
                      top: 0,
                      bottom: 0,
                      width: _drawerWidth,
                      child: Transform.translate(
                        offset: Offset(
                          (1 - drawerAnimation.value) * _drawerWidth,
                          0,
                        ),
                        child: drawerChild,
                      ),
                    ),
                ],
              );
            },
          );
        },
      ),
    );

    return Focus(
      autofocus: true,
      onKeyEvent: (node, event) {
        if (event is! KeyDownEvent) return KeyEventResult.ignored;
        final key = event.logicalKey;
        if (key == LogicalKeyboardKey.escape) {
          if (isWide && isDrawerOpen.value) {
            toggleInfoPanel();
          } else {
            closeViewer();
          }
          return KeyEventResult.handled;
        }
        if (key == LogicalKeyboardKey.keyI) {
          toggleInfoPanel();
          return KeyEventResult.handled;
        }
        if (isImage) {
          if (key == LogicalKeyboardKey.equal ||
              key == LogicalKeyboardKey.add ||
              key == LogicalKeyboardKey.numpadAdd) {
            imageController.scale = ((imageController.scale ?? 1.0) + 0.15)
                .clamp(0.1, 10.0);
            return KeyEventResult.handled;
          }
          if (key == LogicalKeyboardKey.minus ||
              key == LogicalKeyboardKey.numpadSubtract) {
            imageController.scale = ((imageController.scale ?? 1.0) - 0.15)
                .clamp(0.1, 10.0);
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
      child: isDarkStage
          ? Stack(
              children: [_buildMediaStageBackground(file, serverUrl), scaffold],
            )
          : scaffold,
    );
  }

  List<Widget> _buildAppBarActions(
    BuildContext context,
    WidgetRef ref,
    SnCloudFile item,
    VoidCallback onToggleInfo, {
    required bool isDarkStage,
    required bool isInfoOpen,
    required bool visible,
    VoidCallback? onOpenPictureInPicture,
  }) {
    final scheme = Theme.of(context).colorScheme;
    final actions = <Widget>[];

    Widget wrapButton({
      required IconData icon,
      required String tooltip,
      required VoidCallback onPressed,
      bool selected = false,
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
                    icon: Icon(icon, color: selected ? scheme.primary : null),
                    tooltip: tooltip,
                    onPressed: onPressed,
                  ),
          ),
        ),
      );
    }

    if (!kIsWeb) {
      final isImage = item.mimeType.startsWith('image');
      actions.add(
        wrapButton(
          icon: Symbols.download,
          tooltip: isImage ? 'save'.tr() : 'download'.tr(),
          onPressed: () {
            final downloader = ref.read(driveFileDownloaderProvider);
            final useDownloads = HardwareKeyboard.instance.isShiftPressed;
            if (isImage) {
              downloader.saveToGallery(item, useDownloadsFolder: useDownloads);
            } else {
              downloader.downloadWithProgress(
                item,
                useDownloadsFolder: useDownloads,
              );
            }
          },
        ),
      );
    }

    if (!item.isFolder) {
      actions.add(const Gap(4));
      actions.add(
        Builder(
          builder: (btnContext) => wrapButton(
            icon: Symbols.share,
            tooltip: 'share'.tr(),
            onPressed: () {
              final box = btnContext.findRenderObject() as RenderBox?;
              SharePlus.instance.share(
                ShareParams(
                  uri: Uri.parse(buildFileShareUrl(item.id)),
                  sharePositionOrigin: box == null
                      ? null
                      : box.localToGlobal(Offset.zero) & box.size,
                ),
              );
            },
          ),
        ),
      );
    }

    actions.add(const Gap(4));
    if (onOpenPictureInPicture != null) {
      actions.add(
        wrapButton(
          icon: Symbols.picture_in_picture_alt,
          tooltip: 'pictureInPicture'.tr(),
          onPressed: onOpenPictureInPicture,
        ),
      );
      actions.add(const Gap(4));
    }
    actions.add(
      wrapButton(
        icon: Symbols.info,
        tooltip: 'info'.tr(),
        selected: isInfoOpen,
        onPressed: onToggleInfo,
      ),
    );
    actions.add(const Gap(8));

    return actions;
  }

  Widget _buildContent(
    BuildContext context,
    String serverUrl,
    SnCloudFile item, {
    required bool showChrome,
    required VoidCallback onTapImage,
    required PhotoViewController imageController,
  }) {
    final uri = '$serverUrl/drive/files/${item.id}';
    final previewKind = detectFilePreviewKind(
      filename: item.name,
      mimeType: item.mimeType,
    );
    final preferWebView =
        previewKind == FilePreviewKind.presentation ||
        previewKind == FilePreviewKind.spreadsheet;

    Widget content = switch (item.mimeType.split('/').firstOrNull) {
      'image' => ImageFileContent(
        item: item,
        uri: uri,
        showChrome: showChrome,
        onTapImage: onTapImage,
        externalController: imageController,
      ),
      'video' => VideoFileContent(item: item, uri: uri),
      'audio' => AudioFileContent(item: item, uri: uri),
      _ when preferWebView => WebPreviewFileContent(
        item: item,
        fallbackBuilder: (_) => DocumentFileContent(
          item: item,
          uri: uri,
          showFrame: false,
          allowWebFallback: false,
        ),
      ),
      _ when previewKind != FilePreviewKind.unsupported => DocumentFileContent(
        item: item,
        uri: uri,
        showFrame: false,
      ),
      _ => WebPreviewFileContent(item: item),
    };

    if (heroTag != null && item.mimeType.startsWith('image')) {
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
      serverUrl,
      item,
      showChrome: showChrome,
      onTapImage: onTapImage,
      imageController: imageController,
    );
    if (!hasContextPanel) return content;

    final scheme = Theme.of(context).colorScheme;

    return DraggableOverlaySheet(
      body: content,
      padBody: true,
      minHeight: minPanelHeight,
      initialHeight: panelHeight,
      maxHeight: maxPanelHeight,
      snapHeights: snapPoints,
      backgroundColor: scheme.surfaceContainerLow.withValues(alpha: 0.96),
      borderRadius: SolRadius.sheetRadius,
      border: Border(
        top: BorderSide(color: scheme.outlineVariant.withValues(alpha: 0.3)),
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

  Widget _buildMediaStageBackground(SnCloudFile item, String serverUrl) {
    final uri = '$serverUrl/drive/files/${item.id}?thumbnail=true';
    final isImage = item.mimeType.startsWith('image');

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
                    errorBuilder: (_, _, _) => const ColoredBox(
                      color: MediaChromeTokens.stageBackground,
                    ),
                  ),
          ),
          BackdropFilter(
            filter: ImageFilter.blur(sigmaX: 44, sigmaY: 44),
            child: ColoredBox(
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
    final scheme = theme.colorScheme;

    return owner.when(
      data: (account) => Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(SolRadius.sm),
          onTap: () {
            final route = AccountProfileRoute(name: account.name);
            final router = StackRouterScope.of(context)?.controller;
            if (router != null) {
              router.push(route);
            } else {
              // A native window has its own navigator; send the profile to the
              // main app and close this window.
              ref.read(routerProvider).push(route);
              onClose?.call();
            }
          },
          child: Ink(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(SolRadius.sm),
              border: Border.all(
                color: scheme.outlineVariant.withValues(alpha: 0.28),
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
                        'filePreviewOriginalUploader'.tr(),
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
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
                  color: scheme.onSurfaceVariant,
                ),
              ],
            ),
          ),
        ),
      ),
      loading: () => Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
        child: Row(
          children: [
            SizedBox(
              width: 24,
              height: 24,
              child: CircularProgressIndicator(
                strokeWidth: 2,
                color: scheme.primary,
              ),
            ),
            const Gap(12),
            Text(
              'filePreviewLoadingUploader'.tr(),
              style: theme.textTheme.bodyMedium,
            ),
          ],
        ),
      ),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}

class _FileHeaderTitle extends StatelessWidget {
  final SnCloudFile file;
  final bool isDarkStage;

  const _FileHeaderTitle({required this.file, required this.isDarkStage});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final name = file.name.isEmpty ? 'filePreviewDetailsTitle'.tr() : file.name;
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
          style: theme.textTheme.titleSmall?.copyWith(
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
            style: theme.textTheme.labelSmall?.copyWith(
              color: secondaryColor,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
      ],
    );
  }
}
