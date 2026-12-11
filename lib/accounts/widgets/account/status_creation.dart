import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/utils/account_status_utils.dart';
import 'package:island/accounts/widgets/account/status.dart';
import 'package:island/accounts/widgets/account/status_card.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/widgets/content/cloud_file_picker.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

/// How the status expires. Presets are resolved against the moment of
/// submission, not against the moment they were tapped, so a sheet left open
/// does not publish a status that has already expired.
enum _ClearPreset { never, in30Minutes, inOneHour, inFourHours, custom }

class AccountStatusCreationSheet extends HookConsumerWidget {
  final SnAccountStatus? initialStatus;
  const AccountStatusCreationSheet({super.key, this.initialStatus});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final isEditing = initialStatus != null;

    final attitude = useState<int>(initialStatus?.attitude ?? 1);
    final statusType = useState<int>(
      initialStatus?.type ?? SnAccountStatusType.defaultType,
    );
    final clearPreset = useState<_ClearPreset>(
      initialStatus?.clearedAt == null
          ? _ClearPreset.never
          : _ClearPreset.custom,
    );
    final customClearedAt = useState<DateTime?>(initialStatus?.clearedAt);
    final labelController = useTextEditingController(
      text: initialStatus?.label ?? '',
    );
    final symbolController = useTextEditingController(
      text: initialStatus?.symbol ?? '',
    );
    // Listening to the controllers is what makes the preview live; reading
    // `.text` during build alone leaves it frozen at the initial value.
    final label = useValueListenable(labelController).text.trim();
    final symbol = useValueListenable(symbolController).text.trim();
    final icon = useState<IDisplayableCloudFile?>(initialStatus?.icon);
    final background = useState<IDisplayableCloudFile?>(
      initialStatus?.background,
    );

    final submitting = useState(false);

    DateTime? resolveClearedAt(DateTime now) => switch (clearPreset.value) {
      _ClearPreset.never => null,
      _ClearPreset.in30Minutes => now.add(const Duration(minutes: 30)),
      _ClearPreset.inOneHour => now.add(const Duration(hours: 1)),
      _ClearPreset.inFourHours => now.add(const Duration(hours: 4)),
      _ClearPreset.custom => customClearedAt.value,
    };

    String typeLabel() => switch (statusType.value) {
      SnAccountStatusType.busy => 'statusBusy'.tr(),
      SnAccountStatusType.doNotDisturb => 'statusNotDisturb'.tr(),
      SnAccountStatusType.invisible => 'statusInvisible'.tr(),
      _ => 'online'.tr(),
    };

    Future<void> pickImage({required bool forBackground}) async {
      final result = await showModalBottomSheet<SnCloudFile>(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (context) =>
            const CloudFilePicker(allowedTypes: {UniversalFileType.image}),
      );
      if (result == null) return;
      if (forBackground) {
        background.value = result;
      } else {
        icon.value = result;
      }
    }

    Future<void> pickCustomClearTime() async {
      final now = DateTime.now();
      final current = customClearedAt.value;
      final seed = (current != null && current.isAfter(now))
          ? current
          : now.add(const Duration(hours: 1));

      final date = await showDatePicker(
        context: context,
        initialDate: seed,
        firstDate: DateTime(now.year, now.month, now.day),
        lastDate: now.add(const Duration(days: 365)),
      );
      if (date == null || !context.mounted) return;

      final time = await showTimePicker(
        context: context,
        initialTime: TimeOfDay.fromDateTime(seed),
      );
      if (time == null) return;

      final picked = DateTime(
        date.year,
        date.month,
        date.day,
        time.hour,
        time.minute,
      );
      // The pickers happily return "today, earlier". A clear time in the past
      // would publish a status that disappears instantly, so keep the nearest
      // usable moment — the resolved time is shown right on the pill.
      customClearedAt.value = picked.isAfter(now)
          ? picked
          : now.add(const Duration(minutes: 5));
      clearPreset.value = _ClearPreset.custom;
    }

    Future<void> deleteStatus() async {
      final confirmed = await showConfirmAlert(
        'statusDeleteHint'.tr(),
        'delete'.tr(),
        isDanger: true,
      );
      if (!confirmed) return;

      final apiClient = ref.read(apiClientProvider);
      final name = ref.read(userInfoProvider).value?.name;
      try {
        submitting.value = true;
        await apiClient.delete('/stargate/accounts/me/statuses');
        ref.read(currentAccountStatusProvider.notifier).clearStatus();
        if (name != null) ref.invalidate(accountStatusProvider(name));
        if (!context.mounted) return;
        Navigator.pop(context);
      } catch (err) {
        showErrorAlert(err);
      } finally {
        submitting.value = false;
      }
    }

    Future<void> submitStatus() async {
      if (submitting.value) return;
      final apiClient = ref.read(apiClientProvider);
      final name = ref.read(userInfoProvider).value?.name;
      final clearedAt = resolveClearedAt(DateTime.now());

      try {
        submitting.value = true;
        final response = await apiClient.request(
          '/stargate/accounts/me/statuses',
          data: {
            'attitude': attitude.value,
            'type': statusType.value,
            'cleared_at': clearedAt?.toUtc().toIso8601String(),
            'label': label,
            'symbol': symbol.isEmpty ? null : symbol,
            'icon_id': icon.value?.id,
            'background_id': background.value?.id,
          },
          options: Options(method: isEditing ? 'PATCH' : 'POST'),
        );
        final updated = _tryParseStatus(response.data);
        if (updated != null) {
          // Publish locally first so every surface updates without a refetch.
          ref.read(currentAccountStatusProvider.notifier).setStatus(updated);
        }
        if (name != null) ref.invalidate(accountStatusProvider(name));
        if (!context.mounted) return;
        Navigator.pop(context);
      } catch (err) {
        showErrorAlert(err);
      } finally {
        submitting.value = false;
      }
    }

    final previewClearedAt = resolveClearedAt(DateTime.now());
    final indicatorColor = statusTypeIndicatorColor(statusType.value);

    final sectionStyle = theme.textTheme.labelMedium?.copyWith(
      color: colorScheme.onSurfaceVariant,
      fontWeight: FontWeight.w600,
    );

    Widget sectionHeader(String title) {
      return Padding(
        padding: const EdgeInsets.only(bottom: SolSpace.sm),
        child: Text(title, style: sectionStyle),
      );
    }

    final attitudeOptions = [
      (
        value: 0,
        icon: Symbols.sunny_rounded,
        label: 'attitudePositive'.tr(),
      ),
      (
        value: 1,
        icon: Symbols.circle_rounded,
        label: 'attitudeNeutral'.tr(),
      ),
      (
        value: 2,
        icon: Symbols.rainy_rounded,
        label: 'attitudeNegative'.tr(),
      ),
    ];

    final presenceOptions = [
      (type: SnAccountStatusType.defaultType, label: 'online'.tr()),
      (type: SnAccountStatusType.busy, label: 'statusBusy'.tr()),
      (type: SnAccountStatusType.doNotDisturb, label: 'statusNotDisturb'.tr()),
      (type: SnAccountStatusType.invisible, label: 'statusInvisible'.tr()),
    ];

    final clearOptions = [
      (preset: _ClearPreset.never, label: 'statusNoAutoClear'.tr()),
      (
        preset: _ClearPreset.in30Minutes,
        label: 'minutesAbbrev'.tr(args: ['30']),
      ),
      (preset: _ClearPreset.inOneHour, label: 'hoursAbbrev'.tr(args: ['1'])),
      (preset: _ClearPreset.inFourHours, label: 'hoursAbbrev'.tr(args: ['4'])),
      (
        preset: _ClearPreset.custom,
        label:
            clearPreset.value == _ClearPreset.custom &&
                customClearedAt.value != null
            ? DateFormat.MMMd().add_jm().format(customClearedAt.value!)
            : 'custom'.tr(),
      ),
    ];

    final hasMedia = icon.value != null || background.value != null;

    return SheetScaffold(
      heightFactor: 0.88,
      titleText: isEditing ? 'statusUpdate'.tr() : 'statusCreate'.tr(),
      actions: [
        if (isEditing)
          IconButton(
            onPressed: submitting.value ? null : deleteStatus,
            tooltip: 'delete'.tr(),
            icon: Icon(
              Symbols.delete_rounded,
              size: 20,
              color: colorScheme.error,
            ),
            style: IconButton.styleFrom(
              minimumSize: const Size(36, 36),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            ),
          ),
        TextButton.icon(
          onPressed: submitting.value ? null : submitStatus,
          icon: submitting.value
              ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Symbols.check_rounded, size: 18),
          label: Text(isEditing ? 'update'.tr() : 'create'.tr()),
        ),
      ],
      child: SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(
          SolSpace.xl,
          SolSpace.sm,
          SolSpace.xl,
          MediaQuery.of(context).padding.bottom + SolSpace.xl,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            // Same widgets the profile renders, in the same order: a status
            // without artwork is a compact line framed in a soft paper stage,
            // and only artwork earns the full card.
            AnimatedSize(
              duration: const Duration(milliseconds: 200),
              curve: Curves.easeOutCubic,
              alignment: Alignment.topCenter,
              child: !hasMedia
                  ? DecoratedBox(
                      decoration: BoxDecoration(
                        color: colorScheme.surfaceContainer,
                        borderRadius: SolRadius.cardRadius,
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.lg,
                          vertical: SolSpace.md + 2,
                        ),
                        child: AccountStatusInline(
                          indicatorIcon: Symbols.circle_rounded,
                          indicatorColor: indicatorColor,
                          title: label.isNotEmpty ? label : typeLabel(),
                          attitude: attitude.value,
                          meta: previewClearedAt == null
                              ? (symbol.isNotEmpty ? symbol : null)
                              : DateFormat.MMMd().add_jm().format(
                                  previewClearedAt,
                                ),
                          padding: EdgeInsets.zero,
                        ),
                      ),
                    )
                  : AccountStatusCard(
                      title: label.isNotEmpty ? label : typeLabel(),
                      subtitle: symbol,
                      trailingText: previewClearedAt == null
                          ? null
                          : DateFormat.MMMd().add_jm().format(previewClearedAt),
                      trailingIcon: previewClearedAt == null
                          ? null
                          : Symbols.schedule_rounded,
                      icon: icon.value,
                      background: background.value,
                      indicatorIcon: Symbols.circle_rounded,
                      indicatorColor: indicatorColor,
                      attitude: attitude.value,
                    ),
            ),
            const Gap(SolSpace.lg),

            // Status & Symbol side-by-side so primary composition stays compact
            // while preserving full input padding.
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: SolSpace.md,
              children: [
                Expanded(
                  flex: 5,
                  child: TextField(
                    controller: labelController,
                    decoration: InputDecoration(
                      labelText: 'statusLabel'.tr(),
                      hintText: 'statusCreateHint'.tr(),
                    ),
                    minLines: 1,
                    maxLines: 2,
                    textCapitalization: TextCapitalization.sentences,
                    inputFormatters: [LengthLimitingTextInputFormatter(1024)],
                    onTapOutside: (_) =>
                        FocusManager.instance.primaryFocus?.unfocus(),
                  ),
                ),
                Expanded(
                  flex: 3,
                  child: TextField(
                    controller: symbolController,
                    decoration: InputDecoration(labelText: 'statusSymbol'.tr()),
                    maxLines: 1,
                    textInputAction: TextInputAction.done,
                    inputFormatters: [LengthLimitingTextInputFormatter(128)],
                    onTapOutside: (_) =>
                        FocusManager.instance.primaryFocus?.unfocus(),
                  ),
                ),
              ],
            ),
            const Gap(SolSpace.xl),

            sectionHeader('statusAppearance'.tr()),
            Row(
              spacing: SolSpace.md,
              children: [
                Expanded(
                  child: _StatusAssetTile(
                    label: 'statusIcon'.tr(),
                    icon: Symbols.image_rounded,
                    file: icon.value,
                    onTap: () => pickImage(forBackground: false),
                    onRemove: icon.value == null
                        ? null
                        : () => icon.value = null,
                  ),
                ),
                Expanded(
                  child: _StatusAssetTile(
                    label: 'statusBackground'.tr(),
                    icon: Symbols.wallpaper_rounded,
                    file: background.value,
                    onTap: () => pickImage(forBackground: true),
                    onRemove: background.value == null
                        ? null
                        : () => background.value = null,
                  ),
                ),
              ],
            ),
            const Gap(SolSpace.xl),

            sectionHeader('statusAttitude'.tr()),
            Container(
              padding: const EdgeInsets.all(SolSpace.xs),
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainer,
                borderRadius: BorderRadius.circular(SolRadius.md),
              ),
              child: Row(
                spacing: SolSpace.xs,
                children: [
                  for (final option in attitudeOptions)
                    Expanded(
                      child: _AttitudeSegment(
                        icon: option.icon,
                        label: option.label,
                        selected: attitude.value == option.value,
                        onTap: () => attitude.value = option.value,
                      ),
                    ),
                ],
              ),
            ),
            const Gap(SolSpace.xl),

            sectionHeader('statusVisibility'.tr()),
            Column(
              spacing: SolSpace.sm,
              children: [
                Row(
                  spacing: SolSpace.sm,
                  children: [
                    Expanded(
                      child: _VisibilityTile(
                        label: presenceOptions[0].label,
                        dotColor: statusTypeIndicatorColor(
                          presenceOptions[0].type,
                        ),
                        selected: statusType.value == presenceOptions[0].type,
                        onTap: () => statusType.value = presenceOptions[0].type,
                      ),
                    ),
                    Expanded(
                      child: _VisibilityTile(
                        label: presenceOptions[1].label,
                        dotColor: statusTypeIndicatorColor(
                          presenceOptions[1].type,
                        ),
                        selected: statusType.value == presenceOptions[1].type,
                        onTap: () => statusType.value = presenceOptions[1].type,
                      ),
                    ),
                  ],
                ),
                Row(
                  spacing: SolSpace.sm,
                  children: [
                    Expanded(
                      child: _VisibilityTile(
                        label: presenceOptions[2].label,
                        dotColor: statusTypeIndicatorColor(
                          presenceOptions[2].type,
                        ),
                        selected: statusType.value == presenceOptions[2].type,
                        onTap: () => statusType.value = presenceOptions[2].type,
                      ),
                    ),
                    Expanded(
                      child: _VisibilityTile(
                        label: presenceOptions[3].label,
                        dotColor: statusTypeIndicatorColor(
                          presenceOptions[3].type,
                        ),
                        selected: statusType.value == presenceOptions[3].type,
                        onTap: () => statusType.value = presenceOptions[3].type,
                      ),
                    ),
                  ],
                ),
              ],
            ),
            const Gap(SolSpace.sm),
            Text(
              switch (statusType.value) {
                SnAccountStatusType.busy => 'statusBusyDescription'.tr(),
                SnAccountStatusType.doNotDisturb =>
                  'statusNotDisturbDescription'.tr(),
                SnAccountStatusType.invisible =>
                  'statusInvisibleDescription'.tr(),
                _ => 'statusVisibleDescription'.tr(),
              },
              style: theme.textTheme.bodySmall?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
            const Gap(SolSpace.xl),

            sectionHeader('statusClearTime'.tr()),
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                spacing: SolSpace.sm,
                children: [
                  for (final option in clearOptions)
                    _ClearTimePill(
                      label: option.label,
                      icon: option.preset == _ClearPreset.custom
                          ? Symbols.schedule_rounded
                          : null,
                      selected: clearPreset.value == option.preset,
                      onTap: () {
                        if (option.preset == _ClearPreset.custom) {
                          pickCustomClearTime();
                        } else {
                          clearPreset.value = option.preset;
                        }
                      },
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

SnAccountStatus? _tryParseStatus(Object? data) {
  if (data is! Map) return null;
  try {
    return SnAccountStatus.fromJson(Map<String, dynamic>.from(data));
  } catch (_) {
    // The server answers with the new status, but an empty 204 body or a
    // changed envelope must not fail a write that already succeeded.
    return null;
  }
}

class _AttitudeSegment extends StatelessWidget {
  final IconData icon;
  final String label;
  final bool selected;
  final VoidCallback onTap;

  const _AttitudeSegment({
    required this.icon,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final radius = BorderRadius.circular(SolRadius.sm);

    return Semantics(
      button: true,
      selected: selected,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onTap,
          borderRadius: radius,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            curve: Curves.easeOut,
            height: 44,
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.sm),
            decoration: BoxDecoration(
              borderRadius: radius,
              color: selected
                  ? colorScheme.secondaryContainer
                  : Colors.transparent,
            ),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(
                  icon,
                  size: 18,
                  fill: 1,
                  color: selected
                      ? colorScheme.primary
                      : colorScheme.onSurfaceVariant,
                ),
                const Gap(SolSpace.xs + 2),
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.labelMedium?.copyWith(
                      color: selected
                          ? colorScheme.onSecondaryContainer
                          : colorScheme.onSurfaceVariant,
                      fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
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

class _VisibilityTile extends StatelessWidget {
  final String label;
  final Color dotColor;
  final bool selected;
  final VoidCallback onTap;

  const _VisibilityTile({
    required this.label,
    required this.dotColor,
    required this.selected,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final radius = BorderRadius.circular(SolRadius.md);

    return Semantics(
      button: true,
      selected: selected,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onTap,
          borderRadius: radius,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            curve: Curves.easeOut,
            height: 44,
            padding: const EdgeInsets.symmetric(horizontal: SolSpace.md),
            decoration: BoxDecoration(
              borderRadius: radius,
              color: selected
                  ? colorScheme.secondaryContainer
                  : colorScheme.surfaceContainer,
            ),
            child: Row(
              children: [
                Container(
                  width: 9,
                  height: 9,
                  decoration: BoxDecoration(
                    color: dotColor,
                    shape: BoxShape.circle,
                  ),
                ),
                const Gap(SolSpace.sm),
                Expanded(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: selected
                          ? colorScheme.onSecondaryContainer
                          : colorScheme.onSurface,
                      fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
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

class _ClearTimePill extends StatelessWidget {
  final String label;
  final IconData? icon;
  final bool selected;
  final VoidCallback onTap;

  const _ClearTimePill({
    required this.label,
    this.icon,
    required this.selected,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Semantics(
      button: true,
      selected: selected,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onTap,
          borderRadius: SolRadius.pillRadius,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            curve: Curves.easeOut,
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md + 2,
              vertical: SolSpace.sm + 2,
            ),
            decoration: BoxDecoration(
              borderRadius: SolRadius.pillRadius,
              color: selected
                  ? colorScheme.secondaryContainer
                  : colorScheme.surfaceContainer,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (icon != null) ...[
                  Icon(
                    icon,
                    size: 16,
                    color: selected
                        ? colorScheme.onSecondaryContainer
                        : colorScheme.onSurfaceVariant,
                  ),
                  const Gap(SolSpace.xs + 2),
                ],
                Text(
                  label,
                  style: theme.textTheme.labelLarge?.copyWith(
                    color: selected
                        ? colorScheme.onSecondaryContainer
                        : colorScheme.onSurface,
                    fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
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

class _StatusAssetTile extends StatelessWidget {
  final String label;
  final IconData icon;
  final IDisplayableCloudFile? file;
  final VoidCallback onTap;
  final VoidCallback? onRemove;

  const _StatusAssetTile({
    required this.label,
    required this.icon,
    required this.file,
    required this.onTap,
    this.onRemove,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final radius = BorderRadius.circular(SolRadius.md);

    return Semantics(
      button: true,
      label: label,
      child: Material(
        color: colorScheme.surfaceContainer,
        borderRadius: radius,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          borderRadius: radius,
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.md,
              vertical: SolSpace.sm + 2,
            ),
            child: Row(
              children: [
                if (file == null)
                  Container(
                    width: 38,
                    height: 38,
                    decoration: BoxDecoration(
                      color: colorScheme.primaryContainer.withValues(
                        alpha: 0.65,
                      ),
                      borderRadius: BorderRadius.circular(SolRadius.sm - 2),
                    ),
                    child: Icon(
                      icon,
                      size: 18,
                      fill: 1,
                      color: colorScheme.primary,
                    ),
                  )
                else
                  ClipRRect(
                    borderRadius: BorderRadius.circular(SolRadius.sm - 2),
                    child: SizedBox(
                      width: 38,
                      height: 38,
                      child: CloudFileWidget(
                        item: file!,
                        fit: BoxFit.cover,
                        useInternalGate: false,
                      ),
                    ),
                  ),
                const Gap(SolSpace.sm + 2),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.titleSmall?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      if (file == null)
                        Text(
                          'statusTapToUpload'.tr(),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                ),
                if (onRemove != null) ...[
                  const Gap(SolSpace.xs),
                  Material(
                    color: colorScheme.surfaceContainerHighest,
                    shape: const CircleBorder(),
                    clipBehavior: Clip.antiAlias,
                    child: InkWell(
                      onTap: onRemove,
                      child: Padding(
                        padding: const EdgeInsets.all(SolSpace.xs + 1),
                        child: Icon(
                          Symbols.close_rounded,
                          size: 14,
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}
