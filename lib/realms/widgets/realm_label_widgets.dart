import 'package:easy_localization/easy_localization.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/network.dart';
import 'package:island/core/utils/text.dart';
import 'package:island/realms/models/realm_overview.dart';
import 'package:island/realms/pods/realm_detail_pods.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';

class RealmLabelsTab extends ConsumerWidget {
  final String realmSlug;

  const RealmLabelsTab({super.key, required this.realmSlug});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final realmLabels = ref.watch(realmLabelsProvider(realmSlug));
    final boostStatus = ref.watch(realmBoostStatusProvider(realmSlug));
    final boost = boostStatus.asData?.value;
    final boostLevel = boost?.boostLevel ?? 0;
    final labelCap = boost?.labelCap ?? 0;

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                'realmLabels'.tr(),
                style: theme.textTheme.titleMedium,
              ),
            ),
            IconButton(
              tooltip: 'actionRefreshLabels'.tr(),
              onPressed: () => ref.invalidate(realmLabelsProvider(realmSlug)),
              icon: const Icon(Symbols.refresh),
            ),
            FilledButton.tonalIcon(
              onPressed: boostLevel < 1
                  ? null
                  : () {
                      showModalBottomSheet(
                        context: context,
                        isScrollControlled: true,
                        useRootNavigator: true,
                        builder: (_) =>
                            RealmLabelEditorSheet(realmSlug: realmSlug),
                      );
                    },
              icon: const Icon(Symbols.add),
              label: Text('add'.tr()),
            ),
          ],
        ),
        const Gap(8),
        Text(
          boostLevel < 1
              ? 'boostRequiredToUnlockLabels'.tr()
              : 'labelsUsage'.tr(
                  namedArgs: {
                    'used': (realmLabels.asData?.value.length ?? 0).toString(),
                    'total': labelCap.toString(),
                  },
                ),
          style: theme.textTheme.bodySmall,
        ),
        const Gap(12),
        realmLabels.when(
          loading: () => const Center(child: CircularProgressIndicator()),
          error: (error, _) =>
              Text('Error: $error', style: theme.textTheme.bodySmall),
          data: (labels) {
            if (labels.isEmpty) {
              return EmptyState(
                compact: true,
                icon: Symbols.label,
                title: 'noLabelsCreated'.tr(),
              );
            }
            return Column(
              children: labels.map((label) {
                final labelColor = label.color?.parseHexColor();
                return Container(
                  margin: const EdgeInsets.only(bottom: 8),
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: (labelColor ?? theme.colorScheme.primary).withValues(
                      alpha: 0.10,
                    ),
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: Row(
                    children: [
                      if ((label.icon ?? '').isNotEmpty) ...[
                        Text(label.icon!),
                        const Gap(8),
                      ],
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              label.name,
                              style: TextStyle(
                                fontWeight: FontWeight.w700,
                                color: labelColor,
                              ),
                            ),
                            if ((label.description ?? '').isNotEmpty)
                              Text(
                                label.description!,
                                style: theme.textTheme.bodySmall,
                              ),
                          ],
                        ),
                      ),
                      IconButton(
                        tooltip: 'actionEditLabel'.tr(),
                        onPressed: boostLevel < 1
                            ? null
                            : () {
                                showModalBottomSheet(
                                  context: context,
                                  isScrollControlled: true,
                                  useRootNavigator: true,
                                  builder: (_) => RealmLabelEditorSheet(
                                    realmSlug: realmSlug,
                                    label: label,
                                  ),
                                );
                              },
                        icon: const Icon(Symbols.edit),
                      ),
                      IconButton(
                        tooltip: 'actionDeleteLabel'.tr(),
                        onPressed: boostLevel < 1
                            ? null
                            : () {
                                showConfirmAlert(
                                  'Delete this label?',
                                  label.name,
                                  isDanger: true,
                                ).then((confirm) async {
                                  if (confirm != true) return;
                                  try {
                                    final client = ref.read(
                                      solarNetworkClientProvider,
                                    );
                                    await client.realms.deleteLabel(
                                      slug: realmSlug,
                                      labelId: label.id,
                                    );
                                    ref.invalidate(
                                      realmLabelsProvider(realmSlug),
                                    );
                                    ref.invalidate(
                                      realmMemberListNotifierProvider(
                                        realmSlug,
                                      ),
                                    );
                                    ref.invalidate(
                                      realmIdentityProvider(realmSlug),
                                    );
                                  } catch (err) {
                                    showErrorAlert(err);
                                  }
                                });
                              },
                        icon: const Icon(Symbols.delete),
                      ),
                    ],
                  ),
                );
              }).toList(),
            );
          },
        ),
      ],
    );
  }
}

class RealmLabelEditorSheet extends HookConsumerWidget {
  const RealmLabelEditorSheet({super.key, required this.realmSlug, this.label});

  final String realmSlug;
  final RealmLabel? label;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final nameController = useTextEditingController(text: label?.name ?? '');
    final descriptionController = useTextEditingController(
      text: label?.description ?? '',
    );
    final colorController = useTextEditingController(text: label?.color ?? '');
    final iconController = useTextEditingController(text: label?.icon ?? '');

    return SheetScaffold(
      titleText: label == null ? 'Create Label' : 'Edit Label',
      heightFactor: 0.6,
      child: SingleChildScrollView(
        padding: EdgeInsets.only(
          left: 16,
          right: 16,
          top: 16,
          bottom: MediaQuery.of(context).viewInsets.bottom + 16,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            TextField(
              controller: nameController,
              decoration: const InputDecoration(labelText: 'Name'),
            ),
            const Gap(12),
            TextField(
              controller: descriptionController,
              maxLines: 3,
              decoration: const InputDecoration(labelText: 'Description'),
            ),
            const Gap(12),
            TextField(
              controller: colorController,
              decoration: const InputDecoration(
                labelText: 'Color',
                hintText: '#FFB347',
              ),
            ),
            const Gap(12),
            TextField(
              controller: iconController,
              decoration: const InputDecoration(
                labelText: 'Icon',
                hintText: 'emoji or short symbol',
              ),
            ),
            const Gap(16),
            FilledButton.icon(
              onPressed: () async {
                if (nameController.text.trim().isEmpty) {
                  showSnackBar('Name is required.');
                  return;
                }

                try {
                  final client = ref.read(solarNetworkClientProvider);
                  if (label == null) {
                    await client.realms.createLabel(
                      slug: realmSlug,
                      name: nameController.text.trim(),
                      description: descriptionController.text.trim().isEmpty
                          ? null
                          : descriptionController.text.trim(),
                      color: colorController.text.trim().isEmpty
                          ? null
                          : colorController.text.trim(),
                    );
                  } else {
                    await client.realms.updateLabel(
                      slug: realmSlug,
                      labelId: label!.id,
                      data: {
                        'name': nameController.text.trim(),
                        'description': descriptionController.text.trim().isEmpty
                            ? null
                            : descriptionController.text.trim(),
                        'color': colorController.text.trim().isEmpty
                            ? null
                            : colorController.text.trim(),
                        'icon': iconController.text.trim().isEmpty
                            ? null
                            : iconController.text.trim(),
                      },
                    );
                  }
                  ref.invalidate(realmLabelsProvider(realmSlug));
                  if (context.mounted) Navigator.pop(context, true);
                } catch (err) {
                  showErrorAlert(err);
                }
              },
              icon: const Icon(Symbols.save),
              label: Text(label == null ? 'create'.tr() : 'saveChanges'.tr()),
            ),
          ],
        ),
      ),
    );
  }
}
