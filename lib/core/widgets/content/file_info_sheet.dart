import 'dart:convert';

import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/accounts/widgets/account/account_picker.dart';
import 'package:island/core/utils/file_icon_utils.dart';
import 'package:island/drive/file_permissions.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:share_plus/share_plus.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:url_launcher/url_launcher_string.dart';

/// Canonical web sharing URL for a drive file.
String buildFileShareUrl(String fileId) => 'https://fs.solian.app/files/$fileId';

class FileInfoSheet extends ConsumerWidget {
  final IDisplayableCloudFile item;
  final VoidCallback? onClose;
  final bool isSidePanel;

  const FileInfoSheet({
    super.key,
    required this.item,
    this.onClose,
    this.isSidePanel = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    // Live-subscribe when viewing a SnCloudFile so permission edits or metadata
    // refreshes update this sheet without reopening it.
    final liveFile = item is SnCloudFile
        ? ref.watch(driveFileInfoProvider(item.id)).asData?.value ??
              (item as SnCloudFile)
        : null;
    final currentItem = liveFile ?? item;
    final file = liveFile;

    final exifData = currentItem.fileMeta['exif'];
    final hash = currentItem.hash;
    final permissionStatus = file?.permissionStatus;
    final isFolder = currentItem.isFolder;
    final shareUrl = buildFileShareUrl(currentItem.id);
    final mimeTypeLabel = isFolder ? 'folder'.tr() : currentItem.mimeType;

    final dimensions =
        (currentItem.width != null &&
            currentItem.height != null &&
            currentItem.width! > 0 &&
            currentItem.height! > 0)
        ? '${currentItem.width!.round()} × ${currentItem.height!.round()}'
        : null;

    final headerMeta = <String>[
      mimeTypeLabel,
      if (!isFolder && currentItem.size > 0) formatFileSize(currentItem.size),
      ?dimensions,
    ].join(' · ');

    final dateFormatter = DateFormat.yMMMd().add_Hm();
    final bottomInset = MediaQuery.paddingOf(context).bottom;

    void copyValue(String value, {String? messageKey}) {
      Clipboard.setData(ClipboardData(text: value));
      showSnackBar((messageKey ?? 'copiedToClipboard').tr());
    }

    Future<void> shareLink(BuildContext anchorContext) async {
      final box = anchorContext.findRenderObject() as RenderBox?;
      await SharePlus.instance.share(
        ShareParams(
          uri: Uri.parse(shareUrl),
          sharePositionOrigin: box == null
              ? null
              : box.localToGlobal(Offset.zero) & box.size,
        ),
      );
    }

    final detailRows = <_DetailRowData>[
      _DetailRowData(
        icon: Symbols.tag,
        label: 'ID',
        value: currentItem.id,
        monospace: true,
        onCopy: () => copyValue(currentItem.id, messageKey: 'fileIdCopied'),
      ),
      if (currentItem.name.isNotEmpty)
        _DetailRowData(
          icon: Symbols.file_present,
          label: 'Name',
          value: currentItem.name,
          onCopy: () => copyValue(currentItem.name),
        ),
      if (!isFolder)
        _DetailRowData(
          icon: Symbols.description,
          label: 'mimeType'.tr(),
          value: currentItem.mimeType,
        ),
      if (!isFolder && currentItem.size > 0)
        _DetailRowData(
          icon: Symbols.data_usage,
          label: 'fileSize'.tr(),
          value: formatFileSize(currentItem.size),
          monospace: true,
        ),
      if (dimensions != null)
        _DetailRowData(
          icon: Symbols.aspect_ratio,
          label: 'dimensions',
          value: dimensions,
          monospace: true,
          useRawLabel: false,
        ),
      if (hash != null && hash.isNotEmpty)
        _DetailRowData(
          icon: Symbols.fingerprint,
          label: 'fileHash'.tr(),
          value: hash,
          monospace: true,
          onCopy: () => copyValue(hash),
        ),
      if (file?.usage case final usage? when usage.isNotEmpty)
        _DetailRowData(
          icon: Symbols.asterisk,
          label: 'fileUsage'.tr(),
          value: usage,
        ),
      if (file?.applicationType case final appType? when appType.isNotEmpty)
        _DetailRowData(
          icon: Symbols.category,
          label: 'applicationType'.tr(),
          value: appType,
        ),
      if (file != null && isFolder)
        _DetailRowData(
          icon: Symbols.folder_copy,
          label: 'children'.tr(),
          value: file.childrenCount.toString(),
          monospace: true,
        ),
      if (file != null)
        _DetailRowData(
          icon: Symbols.schedule,
          label: 'physicalPassportCreatedAt'.tr(),
          value: dateFormatter.format(file.createdAt.toLocal()),
          monospace: true,
        ),
    ];

    return SheetScaffold(
      onClose: onClose,
      showDragHandle: !isSidePanel,
      height: isSidePanel ? double.infinity : null,
      heightFactor: isSidePanel ? 1.0 : 0.85,
      title: Row(
        children: [
          Icon(Symbols.info, size: 20, color: scheme.primary),
          const Gap(SolSpace.sm),
          Expanded(
            child: Text(
              'fileInfoTitle'.tr(),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ),
      child: SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(
          SolSpace.lg,
          SolSpace.xs,
          SolSpace.lg,
          SolSpace.xxl + bottomInset,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _FileSummaryCard(
              item: currentItem,
              file: file,
              subtitle: headerMeta,
              permissionStatus: permissionStatus,
            ),
            if (!isFolder) ...[
              const Gap(SolSpace.md),
              _ShareLinkCard(
                shareUrl: shareUrl,
                onCopy: () => copyValue(shareUrl),
                onShare: shareLink,
                onOpenInBrowser: () => launchUrlString(
                  shareUrl,
                  mode: LaunchMode.externalApplication,
                ),
              ),
            ],
            if (file != null) ...[
              const Gap(SolSpace.md),
              _PermissionsCard(
                permissionStatus: permissionStatus,
                onManage: () => _showPermissionManager(context, ref, file),
              ),
            ],
            const Gap(SolSpace.md),
            _InfoCardGroup(
              children: [
                for (var i = 0; i < detailRows.length; i++) ...[
                  _DetailRow(data: detailRows[i]),
                  if (i < detailRows.length - 1)
                    Divider(
                      height: 1,
                      indent: 48,
                      color: scheme.outlineVariant.withValues(alpha: 0.35),
                    ),
                ],
              ],
            ),
            if (exifData is Map && exifData.isNotEmpty) ...[
              const Gap(SolSpace.md),
              _MetadataExpansionCard(
                icon: Symbols.photo_camera,
                title: 'exifData'.tr(),
                entries: exifData.entries
                    .map(
                      (e) => MapEntry(
                        '${e.key}'.contains('-')
                            ? '${e.key}'.split('-').last
                            : '${e.key}',
                        e.value,
                      ),
                    )
                    .toList(),
                onCopy: (value) => copyValue(value),
              ),
            ],
            if (currentItem.fileMeta.isNotEmpty) ...[
              const Gap(SolSpace.md),
              _MetadataExpansionCard(
                icon: Symbols.data_object,
                title: 'fileMetadata'.tr(),
                entries: currentItem.fileMeta.entries.toList(),
                onCopy: (value) => copyValue(value),
              ),
            ],
            if (currentItem.userMeta.isNotEmpty) ...[
              const Gap(SolSpace.md),
              _MetadataExpansionCard(
                icon: Symbols.tune,
                title: 'userMetadata'.tr(),
                entries: currentItem.userMeta.entries.toList(),
                onCopy: (value) => copyValue(value),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Future<void> _showPermissionManager(
    BuildContext context,
    WidgetRef ref,
    SnCloudFile file,
  ) async {
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => FilePermissionEditorSheet(file: file),
    );
    ref.invalidate(driveFileInfoProvider(file.id));
    ref.invalidate(driveFilePermissionsProvider(file.id));
  }
}

class _InfoCardGroup extends StatelessWidget {
  final List<Widget> children;

  const _InfoCardGroup({required this.children});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: SolRadius.cardRadius,
      ),
      child: ClipRRect(
        borderRadius: SolRadius.cardRadius,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: children,
        ),
      ),
    );
  }
}

class _FileSummaryCard extends StatelessWidget {
  final IDisplayableCloudFile item;
  final SnCloudFile? file;
  final String subtitle;
  final SnFilePermissionStatus? permissionStatus;

  const _FileSummaryCard({
    required this.item,
    required this.file,
    required this.subtitle,
    required this.permissionStatus,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Container(
      padding: const EdgeInsets.all(SolSpace.lg),
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 52,
            height: 52,
            decoration: BoxDecoration(
              color: scheme.surfaceContainerLowest,
              borderRadius: BorderRadius.circular(SolRadius.sm),
            ),
            child: Center(
              child: file == null
                  ? Icon(
                      Symbols.insert_drive_file,
                      size: 28,
                      color: scheme.primary,
                    )
                  : getFileIcon(file!, size: 28, tinyPreview: false),
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.name.isEmpty ? 'untitled'.tr() : item.name,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const Gap(SolSpace.xs),
                Text(
                  subtitle,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
                if (permissionStatus != null) ...[
                  const Gap(SolSpace.sm),
                  _FileInfoBadge(
                    icon: permissionStatus!.readable
                        ? Symbols.lock_open
                        : Symbols.lock,
                    label: permissionStatus!.visibility.tr(),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _ShareLinkCard extends StatelessWidget {
  final String shareUrl;
  final VoidCallback onCopy;
  final Future<void> Function(BuildContext anchorContext) onShare;
  final VoidCallback onOpenInBrowser;

  const _ShareLinkCard({
    required this.shareUrl,
    required this.onCopy,
    required this.onShare,
    required this.onOpenInBrowser,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Container(
      padding: const EdgeInsets.all(SolSpace.md),
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            borderRadius: BorderRadius.circular(SolRadius.sm),
            onTap: onCopy,
            child: Container(
              padding: const EdgeInsets.symmetric(
                horizontal: SolSpace.md,
                vertical: 10,
              ),
              decoration: BoxDecoration(
                color: scheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(SolRadius.sm),
              ),
              child: Row(
                children: [
                  Icon(Symbols.link, size: 18, color: scheme.primary),
                  const Gap(SolSpace.sm),
                  Expanded(
                    child: Text(
                      shareUrl,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurface,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ),
                  const Gap(SolSpace.xs),
                  Icon(
                    Symbols.content_copy,
                    size: 16,
                    color: scheme.onSurfaceVariant,
                  ),
                ],
              ),
            ),
          ),
          const Gap(SolSpace.sm),
          Row(
            children: [
              Expanded(
                child: FilledButton.tonalIcon(
                  onPressed: onCopy,
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(0, 40),
                    padding: const EdgeInsets.symmetric(
                      horizontal: SolSpace.md,
                    ),
                  ),
                  icon: const Icon(Symbols.content_copy, size: 18),
                  label: Text(
                    'copyLink'.tr(),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ),
              const Gap(SolSpace.sm),
              Builder(
                builder: (btnContext) => IconButton.filledTonal(
                  tooltip: 'share'.tr(),
                  onPressed: () => onShare(btnContext),
                  icon: const Icon(Symbols.share, size: 19),
                ),
              ),
              const Gap(SolSpace.xs),
              IconButton.filledTonal(
                tooltip: 'openInBrowser'.tr(),
                onPressed: onOpenInBrowser,
                icon: const Icon(Symbols.open_in_new, size: 19),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _PermissionsCard extends StatelessWidget {
  final SnFilePermissionStatus? permissionStatus;
  final VoidCallback onManage;

  const _PermissionsCard({
    required this.permissionStatus,
    required this.onManage,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final subtitle = [
      permissionStatus == null
          ? 'public'.tr()
          : permissionStatus!.visibility.tr(),
      if (permissionStatus?.inheritedFrom != null) 'inheritedFromParent'.tr(),
    ].join(' · ');

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.md,
        vertical: SolSpace.sm,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Row(
        children: [
          Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(
              color: scheme.primaryContainer.withValues(alpha: 0.65),
              borderRadius: BorderRadius.circular(SolRadius.xs),
            ),
            child: Icon(
              permissionStatus?.readable == true
                  ? Symbols.lock_open
                  : Symbols.lock,
              size: 18,
              color: scheme.onPrimaryContainer,
            ),
          ),
          const Gap(SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  'permissions'.tr(),
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                Text(
                  subtitle,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          TextButton(onPressed: onManage, child: Text('manage'.tr())),
        ],
      ),
    );
  }
}

class _DetailRowData {
  final IconData icon;
  final String label;
  final String value;
  final bool monospace;
  final VoidCallback? onCopy;
  final bool useRawLabel;

  const _DetailRowData({
    required this.icon,
    required this.label,
    required this.value,
    this.monospace = false,
    this.onCopy,
    this.useRawLabel = true,
  });
}

class _DetailRow extends StatelessWidget {
  final _DetailRowData data;

  const _DetailRow({required this.data});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final label = data.useRawLabel
        ? data.label
        : (data.label == 'dimensions' ? 'Dimensions' : data.label);

    return InkWell(
      onTap: data.onCopy,
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: SolSpace.md,
          vertical: 11,
        ),
        child: Row(
          children: [
            Icon(data.icon, size: 19, color: scheme.onSurfaceVariant),
            const Gap(SolSpace.md),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    label,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  const Gap(2),
                  Text(
                    data.value,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontFeatures: data.monospace
                          ? const [FontFeature.tabularFigures()]
                          : null,
                    ),
                  ),
                ],
              ),
            ),
            if (data.onCopy != null) ...[
              const Gap(SolSpace.xs),
              IconButton(
                tooltip: 'copy'.tr(),
                visualDensity: VisualDensity.compact,
                icon: Icon(
                  Symbols.content_copy,
                  size: 17,
                  color: scheme.onSurfaceVariant,
                ),
                onPressed: data.onCopy,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _MetadataExpansionCard extends StatelessWidget {
  final IconData icon;
  final String title;
  final List<MapEntry<String, dynamic>> entries;
  final ValueChanged<String> onCopy;

  const _MetadataExpansionCard({
    required this.icon,
    required this.title,
    required this.entries,
    required this.onCopy,
  });

  static String _formatValue(dynamic value) {
    if (value == null) return 'N/A';
    if (value is String) return value.isEmpty ? 'N/A' : value;
    if (value is num || value is bool) return '$value';
    return jsonEncode(value);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return DecoratedBox(
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: SolRadius.cardRadius,
      ),
      child: ClipRRect(
        borderRadius: SolRadius.cardRadius,
        child: Theme(
          data: theme.copyWith(dividerColor: Colors.transparent),
          child: ExpansionTile(
            leading: Icon(icon, size: 19, color: scheme.onSurfaceVariant),
            tilePadding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md,
              vertical: 2,
            ),
            childrenPadding: const EdgeInsets.only(bottom: SolSpace.sm),
            title: Row(
              children: [
                Expanded(
                  child: Text(
                    title,
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                Text(
                  '${entries.length}',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
            children: [
              for (final entry in entries)
                Builder(
                  builder: (context) {
                    final formatted = _formatValue(entry.value);
                    return ListTile(
                      dense: true,
                      visualDensity: VisualDensity.compact,
                      contentPadding: const EdgeInsets.symmetric(
                        horizontal: SolSpace.md,
                      ),
                      title: Text(
                        entry.key,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelMedium?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                      subtitle: Text(
                        formatted,
                        maxLines: 3,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurface,
                        ),
                      ),
                      onTap: () => onCopy(formatted),
                    );
                  },
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _FileInfoBadge extends StatelessWidget {
  final IconData icon;
  final String label;

  const _FileInfoBadge({required this.icon, required this.label});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: SolRadius.pillRadius,
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 4),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 13, color: scheme.onSurfaceVariant),
            const Gap(5),
            Text(
              label,
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                color: scheme.onSurface,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PermissionRuleTile extends StatelessWidget {
  final SnFilePermission permission;
  final VoidCallback onRemove;

  const _PermissionRuleTile({required this.permission, required this.onRemove});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final subjectLabel = permission.subjectId.isEmpty
        ? permission.subjectType.tr()
        : permission.subjectId;
    final icon = switch (permission.permission) {
      'manage' => Symbols.admin_panel_settings,
      'write' => Symbols.edit,
      _ => Symbols.visibility,
    };
    final permissionLabel = switch (permission.permission) {
      'read' => 'filePermissionRead'.tr(),
      'write' => 'filePermissionWrite'.tr(),
      _ => permission.permission.tr(),
    };
    return ListTile(
      dense: true,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16),
      leading: Icon(icon, color: scheme.primary),
      title: Text(subjectLabel, maxLines: 1, overflow: TextOverflow.ellipsis),
      subtitle: Text('${permission.subjectType.tr()} · $permissionLabel'),
      trailing: IconButton(
        tooltip: 'delete'.tr(),
        onPressed: onRemove,
        icon: const Icon(Symbols.close, size: 19),
      ),
    );
  }
}

class _PermissionSectionLabel extends StatelessWidget {
  final String title;
  final String? trailing;

  const _PermissionSectionLabel({required this.title, this.trailing});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
      child: Row(
        children: [
          Text(
            title,
            style: theme.textTheme.labelLarge?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          if (trailing != null) ...[
            const Spacer(),
            Text(
              trailing!,
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _PermissionEmptyState extends StatelessWidget {
  const _PermissionEmptyState();

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(24, 30, 24, 34),
      child: Column(
        children: [
          Icon(Symbols.rule, size: 34, color: scheme.onSurfaceVariant),
          const SizedBox(height: 10),
          Text(
            'private'.tr(),
            style: Theme.of(
              context,
            ).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700),
          ),
        ],
      ),
    );
  }
}

class FilePermissionEditorSheet extends HookConsumerWidget {
  final SnCloudFile file;

  const FilePermissionEditorSheet({super.key, required this.file});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final permissionsAsync = ref.watch(driveFilePermissionsProvider(file.id));
    final workingItems = useState<List<SnFilePermission>>([]);
    final loaded = useState(false);
    final subjectType = useState('public');
    final subjectIdController = useTextEditingController();
    final permission = useState('read');

    useEffect(() {
      permissionsAsync.whenData((items) {
        if (!loaded.value) {
          workingItems.value = List.of(items);
          loaded.value = true;
        }
      });
      return null;
    }, [permissionsAsync]);

    Future<void> addRule() async {
      if (subjectType.value == 'public' || subjectType.value == 'private') {
        workingItems.value = [
          ...workingItems.value,
          SnFilePermission(
            id: null,
            fileId: file.id,
            subjectType: subjectType.value,
            subjectId: '',
            permission: permission.value,
            createdAt: null,
            updatedAt: null,
            deletedAt: null,
          ),
        ];
        return;
      }

      if (subjectType.value == 'account') {
        final account = await showModalBottomSheet<SnAccount>(
          context: context,
          isScrollControlled: true,
          useRootNavigator: true,
          builder: (context) => const AccountPickerSheet(),
        );
        if (account == null) return;
        workingItems.value = [
          ...workingItems.value,
          SnFilePermission(
            id: null,
            fileId: file.id,
            subjectType: 'account',
            subjectId: account.id,
            permission: permission.value,
            createdAt: null,
            updatedAt: null,
            deletedAt: null,
          ),
        ];
        return;
      }

      final subjectId = subjectIdController.text.trim();
      if (subjectId.isEmpty) return;
      workingItems.value = [
        ...workingItems.value,
        SnFilePermission(
          id: null,
          fileId: file.id,
          subjectType: 'scope',
          subjectId: subjectId,
          permission: permission.value,
          createdAt: null,
          updatedAt: null,
          deletedAt: null,
        ),
      ];
      subjectIdController.clear();
    }

    Future<void> save() async {
      showLoadingModal(context);
      try {
        await ref
            .read(solarNetworkClientProvider)
            .drive
            .updateFilePermissions(file.id, workingItems.value);
        if (context.mounted) {
          Navigator.of(context).pop();
        }
        showSnackBar('save'.tr());
      } catch (error) {
        showSnackBar(error.toString());
      } finally {
        if (context.mounted) {
          hideLoadingModal(context);
        }
      }
    }

    final inherited = file.permissionStatus?.inheritedFrom != null;
    final visibility = file.permissionStatus?.visibility.tr() ?? 'public'.tr();

    return SheetScaffold(
      title: Row(
        children: [
          Icon(Symbols.lock, color: scheme.primary),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              'permissions'.tr(),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ListTile(
            contentPadding: const EdgeInsets.symmetric(horizontal: 16),
            leading: Icon(
              file.isFolder ? Symbols.folder : Symbols.insert_drive_file,
              color: scheme.primary,
            ),
            title: Text(
              file.name.isEmpty ? 'untitled'.tr() : file.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            subtitle: Text(
              [
                visibility,
                if (inherited) 'inheritedFromParent'.tr(),
              ].join(' · '),
            ),
          ),
          _PermissionSectionLabel(title: 'filePermissionAddRule'.tr()),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                ChoiceChip(
                  avatar: const Icon(Symbols.public, size: 17),
                  label: Text('public').tr(),
                  selected: subjectType.value == 'public',
                  onSelected: (_) => subjectType.value = 'public',
                ),
                ChoiceChip(
                  avatar: const Icon(Symbols.lock, size: 17),
                  label: Text('private').tr(),
                  selected: subjectType.value == 'private',
                  onSelected: (_) => subjectType.value = 'private',
                ),
                ChoiceChip(
                  avatar: const Icon(Symbols.person, size: 17),
                  label: Text('account').tr(),
                  selected: subjectType.value == 'account',
                  onSelected: (_) => subjectType.value = 'account',
                ),
                ChoiceChip(
                  avatar: const Icon(Symbols.key, size: 17),
                  label: Text('scope').tr(),
                  selected: subjectType.value == 'scope',
                  onSelected: (_) => subjectType.value = 'scope',
                ),
              ],
            ),
          ),
          const SizedBox(height: 12),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                ChoiceChip(
                  label: Text('filePermissionRead').tr(),
                  selected: permission.value == 'read',
                  onSelected: (_) => permission.value = 'read',
                ),
                ChoiceChip(
                  label: Text('filePermissionWrite').tr(),
                  selected: permission.value == 'write',
                  onSelected: (_) => permission.value = 'write',
                ),
                ChoiceChip(
                  label: Text('manage').tr(),
                  selected: permission.value == 'manage',
                  onSelected: (_) => permission.value = 'manage',
                ),
              ],
            ),
          ),
          if (subjectType.value == 'scope') ...[
            const SizedBox(height: 12),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: TextField(
                controller: subjectIdController,
                decoration: InputDecoration(
                  labelText: 'scope'.tr(),
                  hintText: 'files.manage',
                  prefixIcon: const Icon(Symbols.key),
                  isDense: true,
                ),
              ),
            ),
          ],
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
            child: OutlinedButton.icon(
              onPressed: addRule,
              icon: const Icon(Symbols.add),
              label: Text('add').tr(),
            ),
          ),
          const Divider(height: 24),
          _PermissionSectionLabel(
            title: 'filePermissionCurrentRules'.tr(),
            trailing: '${workingItems.value.length}',
          ),
          Expanded(
            child: permissionsAsync.when(
              data: (_) => workingItems.value.isEmpty
                  ? const SingleChildScrollView(child: _PermissionEmptyState())
                  : ListView.builder(
                      padding: const EdgeInsets.only(bottom: 12),
                      itemCount: workingItems.value.length,
                      itemBuilder: (context, index) {
                        final perm = workingItems.value[index];
                        return _PermissionRuleTile(
                          permission: perm,
                          onRemove: () {
                            workingItems.value = List.of(workingItems.value)
                              ..removeAt(index);
                          },
                        );
                      },
                    ),
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (error, stack) => Center(
                child: Padding(
                  padding: const EdgeInsets.all(24),
                  child: Text(error.toString(), textAlign: TextAlign.center),
                ),
              ),
            ),
          ),
          SafeArea(
            top: false,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
              child: Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () => Navigator.of(context).pop(),
                      child: Text('cancel').tr(),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: FilledButton(
                      onPressed: save,
                      child: Text('save').tr(),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class FileInspectorSheet extends ConsumerWidget {
  const FileInspectorSheet({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final file = ref.watch(driveInspectorFileProvider);
    if (file == null) {
      return const Center(child: Text('No file selected'));
    }
    return FileInfoSheet(
      item: file,
      isSidePanel: true,
      onClose: () =>
          ref.read(driveInspectorFileProvider.notifier).setFile(null),
    );
  }
}
