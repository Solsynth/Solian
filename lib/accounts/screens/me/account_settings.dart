import 'dart:io' show Platform;

import 'package:flutter/foundation.dart' show kIsWeb;

import 'package:gap/gap.dart';

import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter_nfc_kit/flutter_nfc_kit.dart';
import 'package:ndef/ndef.dart' as ndef;
import 'package:freezed_annotation/freezed_annotation.dart';
import 'package:island/core/services/nfc_scan_service.dart';

import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:url_launcher/url_launcher_string.dart';
import 'package:island/accounts/widgets/account/account_devices.dart';
import 'package:island/accounts/widgets/account/account_authorized_apps.dart';
import 'package:island/accounts/widgets/account/ai_console.dart';
import 'package:island/accounts/widgets/name_change_card_sheet.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/accounts/screens/me/settings_auth_factors.dart';
import 'package:island/accounts/screens/me/settings_connections.dart';
import 'package:island/accounts/screens/me/settings_contacts.dart';
import 'package:island/accounts/screens/me/settings_webdav.dart';
import 'package:island/activity/pulsar_models.dart';
import 'package:island/activity/pulsar_pod.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:island/chat/widgets/chat_groups_manager.dart';
import 'package:island/core/config.dart';
import 'package:island/core/database.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';
import 'package:island/core/server_compatibility.dart';
import 'package:island/posts/widgets/compose/post_watch_sheet.dart';
import 'package:island/creators/screens/publishers_form.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/empty_state.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:island/route.gr.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

part 'account_settings.g.dart';
part 'account_settings.freezed.dart';

bool get _supportsPhysicalPassportScan =>
    !kIsWeb && (Platform.isAndroid || Platform.isIOS);

@riverpod
Future<List<SnAuthFactor>> authFactors(Ref ref) async {
  final client = ref.read(solarNetworkClientProvider);
  return await client.auth.getFactors();
}

@riverpod
Future<List<SnContactMethod>> contactMethods(Ref ref) async {
  final client = ref.read(solarNetworkClientProvider);
  return await client.auth.getContacts();
}

@riverpod
Future<List<SnAccountConnection>> accountConnections(Ref ref) async {
  final client = ref.read(solarNetworkClientProvider);
  return await client.auth.getConnections();
}

@riverpod
Future<SnPublishingSettings> publishingSettings(Ref ref) async {
  final client = ref.read(solarNetworkClientProvider);
  return await client.sphere.getPublishingSettings();
}

@riverpod
Future<SnFediverseAvailabilityResponse> fediverseAvailability(Ref ref) async {
  final client = ref.read(solarNetworkClientProvider);
  return await client.sphere.getFediverseAvailability();
}

@riverpod
List<SnNotificationTopic> notificationTopics(Ref ref) {
  final client = ref.read(solarNetworkClientProvider);
  return client.notifications.getTopics();
}

@riverpod
Future<Map<String, SnNotificationPreferenceLevel>> notificationPreferences(
  Ref ref,
) async {
  final client = ref.read(solarNetworkClientProvider);
  final prefs = await client.notifications.getPreferences();
  return {for (var p in prefs) p.topic: p.preference};
}

@riverpod
Future<List<SnNotificationPushSubscription>> notificationSubscriptions(
  Ref ref,
) async {
  final client = ref.read(solarNetworkClientProvider);
  return await client.notifications.getSubscriptions();
}

@riverpod
Future<bool> hasFediverseIdentity(Ref ref) async {
  final results = await Future.wait<bool>([
    ref
        .watch(publishingSettingsProvider.future)
        .then(
          (settings) => settings.defaultFediversePublisherId != null,
          onError: (Object error, StackTrace stackTrace) => false,
        ),
    ref
        .watch(fediverseAvailabilityProvider.future)
        .then(
          (response) => response.publishers.any((p) => p.isEnabled),
          onError: (Object error, StackTrace stackTrace) => false,
        ),
  ]);

  return results.any((value) => value);
}

@riverpod
Future<String> securityPreferencesMode(Ref ref) async {
  final client = ref.read(solarNetworkClientProvider);
  final data = await client.stargate.getSecurityPreferences();
  return (data['mode'] as String?) ?? 'default';
}

Widget _buildLeadingIcon(
  BuildContext context,
  IconData icon, {
  Color? background,
  Color? color,
}) {
  final colorScheme = Theme.of(context).colorScheme;
  return Container(
    width: 40,
    height: 40,
    decoration: BoxDecoration(
      color: background ?? colorScheme.surfaceContainerHighest,
      borderRadius: BorderRadius.circular(SolRadius.md),
    ),
    child: Icon(icon, size: 20, color: color ?? colorScheme.onSurfaceVariant),
  );
}

Widget _buildCountBadge(BuildContext context, int count) {
  final colorScheme = Theme.of(context).colorScheme;
  return Container(
    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
    decoration: BoxDecoration(
      color: colorScheme.surfaceContainerHighest,
      borderRadius: BorderRadius.circular(SolRadius.pill),
    ),
    child: Text(
      '$count',
      style: TextStyle(
        fontSize: 12,
        fontWeight: FontWeight.w600,
        color: colorScheme.onSurfaceVariant,
      ),
    ),
  );
}

@RoutePage()
class AccountSettingsScreen extends HookConsumerWidget {
  const AccountSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    Future<void> requestAccountDeletion() async {
      final confirm = await showConfirmAlert(
        'accountDeletionHint'.tr(),
        'accountDeletion'.tr(),
        isDanger: true,
      );
      if (!confirm || !context.mounted) return;
      try {
        showLoadingModal(context);
        final client = ref.read(solarNetworkClientProvider);
        await withSudoRetry(
          context,
          ref,
          () => client.accounts.deleteCurrentAccount(),
          onBeforePrompt: () => hideLoadingModal(context),
        );
        if (context.mounted) {
          showSnackBar('accountDeletionSent'.tr());
        }
      } catch (err) {
        showErrorAlert(err);
      } finally {
        if (context.mounted) hideLoadingModal(context);
      }
    }

    final devicesCount = ref
        .watch(authDevicesProvider)
        .whenOrNull(data: (data) => data.totalCount ?? data.items.length);
    final sessionsCount = ref
        .watch(authSessionsProvider())
        .whenOrNull(data: (data) => data.totalCount);

    // Group settings into categories for better organization
    final profileSettings = [
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.person_edit),
        title: Text('updateYourProfile').tr(),
        subtitle: Text('updateYourProfileDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          context.router.push(const AccountUpdateProfileRoute());
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.badge),
        title: Text('changeName').tr(),
        subtitle: Text('changeNameDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const NameChangeCardSheet(),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.dashboard_customize),
        title: Text('editBoard').tr(),
        subtitle: Text('editBoardDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          context.router.push(const AccountBoardEditRoute());
        },
      ),
    ];

    final securitySettings = [
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.devices),
        title: Text('authDevicesTab').tr(),
        subtitle: Text('authSessionsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (devicesCount != null) _buildCountBadge(context, devicesCount),
            const Gap(8),
            const Icon(Symbols.chevron_right),
          ],
        ),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const AccountSessionSheet(initialIndex: 0),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.key),
        title: Text('authSessionsTab').tr(),
        subtitle: Text('authSessions').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (sessionsCount != null) _buildCountBadge(context, sessionsCount),
            const Gap(8),
            const Icon(Symbols.chevron_right),
          ],
        ),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const AccountSessionSheet(initialIndex: 1),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.apps),
        title: Text('authorizedApps').tr(),
        subtitle: Text('authorizedAppsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const AccountAuthorizedAppsSheet(),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.auto_awesome_rounded),
        title: Text('thoughtsConsoleTitle').tr(),
        subtitle: Text('aiConsoleDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const AiConsoleSheet(),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.lock),
        title: Text('securityMode').tr(),
        subtitle: ref
            .watch(securityPreferencesModeProvider)
            .when(
              data: (mode) => Text(switch (mode) {
                'lockdown' => 'securityModeLockdown'.tr(),
                'lockoff' => 'securityModeLockoff'.tr(),
                _ => 'securityModeDefault'.tr(),
              }).fontSize(12),
              loading: () => const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
              error: (_, _) => Text('securityModeDefault'.tr()).fontSize(12),
            ),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () async {
          final currentMode =
              ref.read(securityPreferencesModeProvider).value ?? 'default';
          if (!context.mounted) return;
          final selected = await showModalBottomSheet<String>(
            context: context,
            isScrollControlled: true,
            builder: (context) => SheetScaffold(
              titleText: 'securityMode'.tr(),
              heightFactor: 0.45,
              child: SafeArea(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
                      child: Text(
                        'securityModeDescription'.tr(),
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                    _SecurityModeOption(
                      value: 'default',
                      label: 'securityModeDefault'.tr(),
                      description: 'securityModeDefaultDescription'.tr(),
                      isSelected: currentMode == 'default',
                    ),
                    _SecurityModeOption(
                      value: 'lockdown',
                      label: 'securityModeLockdown'.tr(),
                      description: 'securityModeLockdownDescription'.tr(),
                      isSelected: currentMode == 'lockdown',
                    ),
                    _SecurityModeOption(
                      value: 'lockoff',
                      label: 'securityModeLockoff'.tr(),
                      description: 'securityModeLockoffDescription'.tr(),
                      isSelected: currentMode == 'lockoff',
                    ),
                  ],
                ),
              ),
            ),
          );
          if (selected == null || selected == currentMode || !context.mounted) {
            return;
          }
          try {
            showLoadingModal(context);
            final client = ref.read(solarNetworkClientProvider);
            await withSudoRetry(
              context,
              ref,
              () => client.stargate.updateSecurityPreferences(mode: selected),
              onBeforePrompt: () => hideLoadingModal(context),
            );
            ref.invalidate(securityPreferencesModeProvider);
          } catch (err) {
            showErrorAlert(err);
          } finally {
            if (context.mounted) {
              hideLoadingModal(context);
            }
          }
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.link),
        title: Text('accountConnections').tr(),
        subtitle: Text('accountConnectionsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const _AccountConnectionsSheet(),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.security),
        title: Text('accountAuthFactor').tr(),
        subtitle: Text('accountAuthFactorDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const _AccountAuthFactorsSheet(),
          );
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.nfc),
        title: Text('physicalPassports').tr(),
        subtitle: Text('physicalPassportsEmptyDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          context.router.push(const PhysicalPassportRoute());
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.contact_mail),
        title: Text('accountContactMethod').tr(),
        subtitle: Text('accountContactMethodDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const _AccountContactMethodsSheet(),
          );
        },
      ),
    ];

    final defaultPublisherSettings = [
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.edit),
        title: Text('defaultPublisher').tr(),
        subtitle: Text('defaultPublisherDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            useSafeArea: true,
            builder: (context) => const _DefaultPublisherSheet(),
          );
        },
      ),
    ];

    final notificationPreferencesSettings = [
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.notifications),
        title: Text('notificationPreferences').tr(),
        subtitle: Text('notificationPreferencesDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            builder: (context) => const NotificationTopicsSheet(),
          ).then((value) {
            if (value == true) {
              ref.invalidate(notificationPreferencesProvider);
            }
          });
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.cell_tower),
        title: Text('notificationSubscriptions').tr(),
        subtitle: Text(
          'notificationSubscriptionsDescription',
        ).tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            builder: (context) => const NotificationSubscriptionsSheet(),
          ).then((value) {
            if (value == true) {
              ref.invalidate(notificationSubscriptionsProvider);
            }
          });
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.notifications_active),
        title: Text('postWatchSettings').tr(),
        subtitle: Text('postWatchSettingsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () => showPostWatchSheet(context),
      ),
    ];

    final activitySettings = [
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.history),
        title: Text('actionLogs').tr(),
        subtitle: Text('actionLogsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          context.router.push(const ActionLogsRoute());
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.gavel),
        title: Text('punishments').tr(),
        subtitle: Text('punishmentsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          context.router.push(const PunishmentsRoute());
        },
      ),
      if (serverFeatureEnabled(
        ref.watch(serverCapabilitiesProvider).value,
        'affiliations',
      ))
        ListTile(
          minLeadingWidth: 44,
          leading: _buildLeadingIcon(context, Symbols.auto_fix_high),
          title: Text('affiliations').tr(),
          subtitle: Text('affiliationsDescription').tr().fontSize(12),
          contentPadding: const EdgeInsets.symmetric(
            horizontal: 20,
            vertical: 2,
          ),
          trailing: const Icon(Symbols.chevron_right),
          onTap: () {
            context.router.push(const AffiliationRoute());
          },
        ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.report),
        title: Text('tickets').tr(),
        subtitle: Text('ticketsWebPortalDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.open_in_new),
        onTap: () => launchUrlString(
          'https://id.solian.app',
          mode: LaunchMode.externalApplication,
        ),
      ),
    ];

    final dangerZoneSettings = [
      ListTile(
        minLeadingWidth: 44,
        title: Text(
          'accountDeletion'.tr(),
          style: TextStyle(
            color: Theme.of(context).colorScheme.error,
            fontWeight: FontWeight.w600,
          ),
        ),
        subtitle: Text('accountDeletionDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        leading: _buildLeadingIcon(
          context,
          Symbols.delete_forever,
          background: Theme.of(
            context,
          ).colorScheme.error.withValues(alpha: 0.15),
          color: Theme.of(context).colorScheme.error,
        ),
        trailing: Icon(
          Symbols.chevron_right,
          color: Theme.of(context).colorScheme.error,
        ),
        onTap: requestAccountDeletion,
      ),
    ];

    final integrationsSettings = [
      const _BangumiSyncSettingsTile(),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.group),
        title: Text('settingsChatGroups').tr(),
        subtitle: Text('settingsChatGroupsDesc').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () async {
          final accountId = ref.read(userInfoProvider).value?.id;
          if (accountId == null) return;

          final client = ref.read(apiClientProvider);
          final db = ref.read(databaseProvider);
          final groups =
              ref.read(chatGroupsProvider).value ?? const <SnChatGroup>[];

          final changed = await showChatGroupsManagerSheet(
            context,
            client: client,
            db: db,
            accountId: accountId,
            groups: groups,
          );
          if (changed) {
            ref.invalidate(chatGroupsProvider);
          }
        },
      ),
      ListTile(
        minLeadingWidth: 44,
        leading: _buildLeadingIcon(context, Symbols.cloud_sync),
        title: Text('storageSettings').tr(),
        subtitle: Text('storageSettingsDescription').tr().fontSize(12),
        contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
        trailing: const Icon(Symbols.chevron_right),
        onTap: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            builder: (context) => const StorageSettingsSheet(),
          );
        },
      ),
    ];

    // Create a responsive layout based on screen width
    Widget buildSettingsList() {
      return Column(
        spacing: SolSpace.xl,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _SettingsSection(
            title: 'accountProfileTitle',
            children: profileSettings,
          ),
          _SettingsSection(
            title: 'accountPublishingTitle',
            children: defaultPublisherSettings,
          ),
          _SettingsSection(
            title: 'accountNotificationPreferencesTitle',
            children: notificationPreferencesSettings,
          ),
          _SettingsSection(
            title: 'accountActivityTitle',
            children: activitySettings,
          ),
          _SettingsSection(
            title: 'accountSecurityTitle',
            children: securitySettings,
          ),
          _SettingsSection(
            title: 'accountIntegrationsTitle',
            children: integrationsSettings,
          ),
          _SettingsSection(
            title: 'accountDangerZoneTitle',
            isDanger: true,
            children: dangerZoneSettings,
          ),
        ],
      ).padding(horizontal: SolSpace.page);
    }

    return AppScaffold(
      appBar: AppBar(
        title: Text('accountSettings').tr(),
        leading: const AutoLeadingButton(),
      ),
      body: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(vertical: SolSpace.page),
        child: buildSettingsList(),
      ),
    );
  }
}

class _AccountConnectionsSheet extends ConsumerWidget {
  const _AccountConnectionsSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connectionsAsync = ref.watch(accountConnectionsProvider);

    return SheetScaffold(
      titleText: 'accountConnections'.tr(),
      heightFactor: 0.6,
      child: SafeArea(
        child: connectionsAsync.when(
          data: (connections) => ListView(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
            children: [
              for (final connection in connections) ...[
                Material(
                  color: Theme.of(context).colorScheme.surfaceContainer,
                  borderRadius: BorderRadius.circular(SolRadius.md),
                  clipBehavior: Clip.antiAlias,
                  child: ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 2,
                    ),
                    title: Text(
                      getLocalizedProviderName(connection.provider),
                    ).tr(),
                    subtitle: connection.meta['email'] != null
                        ? Text(connection.meta['email'])
                        : Text(connection.providedIdentifier),
                    leading: CircleAvatar(
                      child: getProviderIcon(
                        connection.provider,
                        size: 16,
                        color: Theme.of(context).colorScheme.onPrimaryContainer,
                      ),
                    ),
                    trailing: const Icon(Symbols.chevron_right),
                    onTap: () {
                      showModalBottomSheet(
                        context: context,
                        builder: (context) =>
                            AccountConnectionSheet(connection: connection),
                      ).then((value) {
                        if (value == true) {
                          ref.invalidate(accountConnectionsProvider);
                        }
                      });
                    },
                  ),
                ),
                const Gap(6),
              ],
              Material(
                color: Theme.of(context).colorScheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(SolRadius.md),
                clipBehavior: Clip.antiAlias,
                child: ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 2,
                  ),
                  title: Text('accountConnectionAdd').tr(),
                  leading: const Icon(Symbols.add),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: () {
                    showModalBottomSheet(
                      context: context,
                      builder: (context) => const AccountConnectionNewSheet(),
                    ).then((value) {
                      if (value == true) {
                        ref.invalidate(accountConnectionsProvider);
                      }
                    });
                  },
                ),
              ),
            ],
          ),
          error: (err, _) => ResponseErrorWidget(
            error: err,
            onRetry: () => ref.invalidate(accountConnectionsProvider),
          ),
          loading: () => const ResponseLoadingWidget(),
        ),
      ),
    );
  }
}

class _AccountAuthFactorsSheet extends ConsumerWidget {
  const _AccountAuthFactorsSheet();

  Future<void> _requestResetPassword(
    BuildContext context,
    WidgetRef ref,
  ) async {
    final confirm = await showConfirmAlert(
      'accountPasswordChangeDescription'.tr(),
      'accountPasswordChange'.tr(),
    );
    if (!confirm || !context.mounted) return;
    final captchaTk = await CaptchaScreen.show(context);
    if (captchaTk == null) return;
    try {
      if (context.mounted) showLoadingModal(context);
      final userInfo = ref.read(userInfoProvider);
      // Note: Password reset is not yet in the typed API, using raw Dio
      final dio = ref.read(apiClientProvider);
      await dio.post(
        '/stargate/accounts/recovery/password',
        data: {'account': userInfo.value!.name, 'captcha_token': captchaTk},
      );
      if (context.mounted) {
        showSnackBar('accountPasswordChangeSent'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final authFactors = ref.watch(authFactorsProvider);

    return SheetScaffold(
      titleText: 'accountAuthFactor'.tr(),
      heightFactor: 0.6,
      child: SafeArea(
        child: authFactors.when(
          data: (factors) => ListView(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
            children: [
              for (final factor in factors) ...[
                Material(
                  color: Theme.of(context).colorScheme.surfaceContainer,
                  borderRadius: BorderRadius.circular(SolRadius.md),
                  clipBehavior: Clip.antiAlias,
                  child: ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 2,
                    ),
                    title: Text(
                      kFactorTypes[factor.type]!.$1,
                      style: factor.enabledAt == null
                          ? const TextStyle(
                              decoration: TextDecoration.lineThrough,
                            )
                          : null,
                    ).tr(),
                    subtitle: Text(
                      kFactorTypes[factor.type]!.$2,
                      style: factor.enabledAt == null
                          ? const TextStyle(
                              decoration: TextDecoration.lineThrough,
                            )
                          : null,
                    ).tr(),
                    leading: CircleAvatar(
                      backgroundColor: factor.enabledAt == null
                          ? Theme.of(context).colorScheme.secondaryContainer
                          : Theme.of(context).colorScheme.primaryContainer,
                      child: Icon(kFactorTypes[factor.type]!.$3),
                    ),
                    trailing: const Icon(Symbols.chevron_right),
                    isThreeLine: true,
                    onTap: () {
                      if (factor.type == 0) {
                        _requestResetPassword(context, ref);
                        return;
                      }
                      showModalBottomSheet(
                        context: context,
                        builder: (context) => AuthFactorSheet(factor: factor),
                      ).then((value) {
                        if (value == true) {
                          ref.invalidate(authFactorsProvider);
                        }
                      });
                    },
                  ),
                ),
                const Gap(6),
              ],
              Material(
                color: Theme.of(context).colorScheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(SolRadius.md),
                clipBehavior: Clip.antiAlias,
                child: ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 2,
                  ),
                  title: Text('authFactorNew').tr(),
                  leading: const Icon(Symbols.add),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: () {
                    showModalBottomSheet(
                      context: context,
                      isScrollControlled: true,
                      builder: (context) => const AuthFactorNewSheet(),
                    ).then((value) {
                      if (value == true) {
                        ref.invalidate(authFactorsProvider);
                      }
                    });
                  },
                ),
              ),
            ],
          ),
          error: (err, _) => ResponseErrorWidget(
            error: err,
            onRetry: () => ref.invalidate(authFactorsProvider),
          ),
          loading: () => const ResponseLoadingWidget(),
        ),
      ),
    );
  }
}

class _AccountContactMethodsSheet extends ConsumerWidget {
  const _AccountContactMethodsSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final contactsAsync = ref.watch(contactMethodsProvider);

    return SheetScaffold(
      titleText: 'accountContactMethod'.tr(),
      heightFactor: 0.6,
      child: SafeArea(
        child: contactsAsync.when(
          data: (contacts) => ListView(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
            children: [
              for (final contact in contacts) ...[
                Material(
                  color: Theme.of(context).colorScheme.surfaceContainer,
                  borderRadius: BorderRadius.circular(SolRadius.md),
                  clipBehavior: Clip.antiAlias,
                  child: ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 2,
                    ),
                    title: Text(
                      contact.content,
                      style: contact.verifiedAt == null
                          ? const TextStyle(
                              decoration: TextDecoration.lineThrough,
                            )
                          : null,
                    ),
                    subtitle: Text(
                      contact.type == 0
                          ? 'contactMethodTypeEmail'.tr()
                          : 'contactMethodTypePhone'.tr(),
                      style: contact.verifiedAt == null
                          ? const TextStyle(
                              decoration: TextDecoration.lineThrough,
                            )
                          : null,
                    ),
                    leading: CircleAvatar(
                      backgroundColor: contact.verifiedAt == null
                          ? Theme.of(context).colorScheme.secondaryContainer
                          : Theme.of(context).colorScheme.primaryContainer,
                      child: Icon(
                        contact.type == 0 ? Symbols.mail : Symbols.phone,
                      ),
                    ),
                    trailing: const Icon(Symbols.chevron_right),
                    isThreeLine: false,
                    onTap: () {
                      showModalBottomSheet(
                        context: context,
                        builder: (context) =>
                            ContactMethodSheet(contact: contact),
                      ).then((value) {
                        if (value == true) {
                          ref.invalidate(contactMethodsProvider);
                        }
                      });
                    },
                  ),
                ),
                const Gap(6),
              ],
              Material(
                color: Theme.of(context).colorScheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(SolRadius.md),
                clipBehavior: Clip.antiAlias,
                child: ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 2,
                  ),
                  title: Text('contactMethodNew').tr(),
                  leading: const Icon(Symbols.add),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: () {
                    showModalBottomSheet(
                      context: context,
                      builder: (context) => const ContactMethodNewSheet(),
                    ).then((value) {
                      if (value == true) {
                        ref.invalidate(contactMethodsProvider);
                      }
                    });
                  },
                ),
              ),
            ],
          ),
          error: (err, _) => ResponseErrorWidget(
            error: err,
            onRetry: () => ref.invalidate(contactMethodsProvider),
          ),
          loading: () => const ResponseLoadingWidget(),
        ),
      ),
    );
  }
}

class _DefaultPublisherSheet extends ConsumerWidget {
  const _DefaultPublisherSheet();

  Future<void> _showPublisherPicker(
    BuildContext context,
    WidgetRef ref,
    String? currentId,
    List<SnPublisher> publishers,
    String type,
  ) async {
    final selected = await showModalBottomSheet<String?>(
      context: context,
      builder: (context) => _PublisherPickerSheet(
        publishers: publishers,
        currentId: currentId,
        type: type,
      ),
    );
    if (selected == null) return;
    if (context.mounted) showLoadingModal(context);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.sphere.updatePublishingSettings(
        defaultPostingPublisherId: type == 'posting' ? selected : null,
        defaultReplyPublisherId: type == 'reply' ? selected : null,
      );
      ref.invalidate(publishingSettingsProvider);
      if (context.mounted) {
        showSnackBar('settingsSaved'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }

  Future<void> _showFediversePublisherPicker(
    BuildContext context,
    WidgetRef ref,
    String? currentId,
    SnFediverseAvailabilityResponse fediversePublishers,
  ) async {
    final selected = await showModalBottomSheet<String?>(
      context: context,
      builder: (context) => _FediversePublisherPickerSheet(
        publishers: fediversePublishers,
        currentId: currentId,
      ),
    );
    if (selected == null) return;
    if (context.mounted) showLoadingModal(context);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.sphere.updatePublishingSettings(
        defaultFediversePublisherId: selected,
      );
      ref.invalidate(publishingSettingsProvider);
      if (context.mounted) {
        showSnackBar('settingsSaved'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final publishingSettings = ref.watch(publishingSettingsProvider);
    final publishers = ref.watch(publishersManagedProvider);
    final fediverseAvailability = ref.watch(fediverseAvailabilityProvider);

    return SheetScaffold(
      titleText: 'defaultPublisher'.tr(),
      heightFactor: 0.55,
      child: SafeArea(
        child: publishingSettings.when(
          data: (settings) => publishers.when(
            data: (publisherList) => fediverseAvailability.when(
              data: (fediversePublishers) => ListView(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
                children: [
                  Material(
                    color: Theme.of(context).colorScheme.surfaceContainer,
                    borderRadius: BorderRadius.circular(SolRadius.md),
                    clipBehavior: Clip.antiAlias,
                    child: _PublisherListTile(
                      title: 'defaultPostingPublisher'.tr(),
                      publisherId: settings.defaultPostingPublisherId,
                      publishers: publisherList,
                      onTap: () => _showPublisherPicker(
                        context,
                        ref,
                        settings.defaultPostingPublisherId,
                        publisherList,
                        'posting',
                      ),
                    ),
                  ),
                  const Gap(6),
                  Material(
                    color: Theme.of(context).colorScheme.surfaceContainer,
                    borderRadius: BorderRadius.circular(SolRadius.md),
                    clipBehavior: Clip.antiAlias,
                    child: _PublisherListTile(
                      title: 'defaultReplyPublisher'.tr(),
                      publisherId: settings.defaultReplyPublisherId,
                      publishers: publisherList,
                      onTap: () => _showPublisherPicker(
                        context,
                        ref,
                        settings.defaultReplyPublisherId,
                        publisherList,
                        'reply',
                      ),
                    ),
                  ),
                  const Gap(6),
                  Material(
                    color: Theme.of(context).colorScheme.surfaceContainer,
                    borderRadius: BorderRadius.circular(SolRadius.md),
                    clipBehavior: Clip.antiAlias,
                    child: _FediversePublisherListTile(
                      title: 'defaultFediversePublisher'.tr(),
                      publisherId: settings.defaultFediversePublisherId,
                      fediversePublishers: fediversePublishers,
                      onTap: () => _showFediversePublisherPicker(
                        context,
                        ref,
                        settings.defaultFediversePublisherId,
                        fediversePublishers,
                      ),
                    ),
                  ),
                ],
              ),
              error: (err, _) => ResponseErrorWidget(
                error: err,
                onRetry: () => ref.invalidate(fediverseAvailabilityProvider),
              ),
              loading: () => const ResponseLoadingWidget(),
            ),
            error: (err, _) => ResponseErrorWidget(
              error: err,
              onRetry: () => ref.invalidate(publishersManagedProvider),
            ),
            loading: () => const ResponseLoadingWidget(),
          ),
          error: (err, _) => ResponseErrorWidget(
            error: err,
            onRetry: () => ref.invalidate(publishingSettingsProvider),
          ),
          loading: () => const ResponseLoadingWidget(),
        ),
      ),
    );
  }
}

class _BangumiSyncSettingsTile extends ConsumerWidget {
  const _BangumiSyncSettingsTile();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connectionAsync = ref.watch(pulsarBangumiConnectionProvider);
    final current = connectionAsync.value;
    final subtitle = current?.linked == true
        ? '@${current!.remoteUsername}'
        : 'pulsarBangumiDescription'.tr();

    return ListTile(
      minLeadingWidth: 44,
      leading: _buildLeadingIcon(context, Symbols.sync_alt),
      title: Text('pulsarBangumiSync'.tr()),
      subtitle: Text(subtitle).fontSize(12),
      contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 2),
      trailing: const Icon(Symbols.chevron_right),
      onTap: () {
        showModalBottomSheet(
          context: context,
          isScrollControlled: true,
          useSafeArea: true,
          builder: (context) => const _BangumiSyncSheet(),
        );
      },
    );
  }
}

class _BangumiSyncSheet extends ConsumerWidget {
  const _BangumiSyncSheet();

  String _policyLabel(String value) {
    return switch (value) {
      'local' => 'pulsarBangumiConflictLocal'.tr(),
      'newest' => 'pulsarBangumiConflictNewest'.tr(),
      _ => 'pulsarBangumiConflictRemote'.tr(),
    };
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connectionAsync = ref.watch(pulsarBangumiConnectionProvider);

    Future<void> link() async {
      final serverUrl = ref.read(serverUrlProvider);
      final accessToken = ref.read(tokenProvider);
      if (accessToken == null) return;
      final url =
          '$serverUrl/stargate/auth/login/bangumi?tk=${accessToken.token}';
      final launched = await launchUrlString(
        url,
        mode: LaunchMode.externalApplication,
      );
      if (!launched) {
        if (context.mounted) showSnackBar('pulsarBangumiSyncFailed'.tr());
        return;
      }
      if (context.mounted) {
        showSnackBar('pulsarBangumiLinkHint'.tr());
        ref.invalidate(pulsarBangumiConnectionProvider);
      }
    }

    Future<void> syncNow() async {
      showLoadingModal(context);
      try {
        final result = await ref.read(pulsarClientProvider).syncBangumiNow();
        if (!context.mounted) return;
        showSnackBar(
          '${'pulsarBangumiSyncDone'.tr()} · ${result.pulled}↓ ${result.pushed}↑',
        );
        ref.invalidate(pulsarBangumiConnectionProvider);
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      } finally {
        if (context.mounted) hideLoadingModal(context);
      }
    }

    Future<void> update({bool? syncEnabled, String? conflictPolicy}) async {
      try {
        showLoadingModal(context);
        await ref
            .read(pulsarClientProvider)
            .updateBangumiConnection(
              syncEnabled: syncEnabled,
              conflictPolicy: conflictPolicy,
            );
        ref.invalidate(pulsarBangumiConnectionProvider);
      } catch (err) {
        if (context.mounted) showErrorAlert(err);
      } finally {
        if (context.mounted) hideLoadingModal(context);
      }
    }

    Future<void> pickPolicy(String current) async {
      final selected = await showModalBottomSheet<String>(
        context: context,
        isScrollControlled: true,
        builder: (context) => SheetScaffold(
          titleText: 'pulsarBangumiConflictPolicy'.tr(),
          heightFactor: 0.45,
          child: SafeArea(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final policy in const ['remote', 'local', 'newest'])
                  ListTile(
                    leading: Icon(
                      policy == current
                          ? Symbols.radio_button_checked
                          : Symbols.radio_button_unchecked,
                      color: policy == current
                          ? Theme.of(context).colorScheme.primary
                          : Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                    title: Text(_policyLabel(policy)),
                    onTap: () => Navigator.pop(context, policy),
                  ),
              ],
            ),
          ),
        ),
      );
      if (selected == null || selected == current) return;
      await update(conflictPolicy: selected);
    }

    return SheetScaffold(
      titleText: 'pulsarBangumiSync'.tr(),
      heightFactor: 0.7,
      child: SafeArea(
        child: connectionAsync.when(
          data: (connection) {
            if (!connection.configured) {
              return ListView(
                padding: const EdgeInsets.only(bottom: 16),
                children: [
                  ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 20,
                      vertical: 2,
                    ),
                    leading: const Icon(Symbols.info),
                    title: Text('pulsarBangumiNotConfigured'.tr()).fontSize(13),
                  ),
                ],
              );
            }
            if (!connection.linked) {
              return SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(20, 4, 20, 16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      'pulsarBangumiDescription'.tr(),
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const Gap(12),
                    FilledButton.tonalIcon(
                      onPressed: link,
                      icon: const Icon(Symbols.link),
                      label: Text('pulsarBangumiLink'.tr()),
                    ),
                  ],
                ),
              );
            }

            final avatarUrl = connection.avatarUrl;
            final collectionSummary = connection.collections.isEmpty
                ? 'none'.tr()
                : connection.collections
                      .map(
                        (collection) =>
                            '${PulsarDomain.label(collection.domain)} ${collection.items}',
                      )
                      .join(' · ');
            return ListView(
              padding: const EdgeInsets.only(bottom: 16),
              children: [
                ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 20,
                    vertical: 2,
                  ),
                  leading: CircleAvatar(
                    backgroundImage: avatarUrl.startsWith('http')
                        ? NetworkImage(avatarUrl)
                        : null,
                    child: avatarUrl.startsWith('http')
                        ? null
                        : const Icon(Symbols.person),
                  ),
                  title: Text(
                    connection.nickname.isNotEmpty
                        ? connection.nickname
                        : connection.remoteUsername,
                  ),
                  subtitle: Text('@${connection.remoteUsername}').fontSize(12),
                  trailing: Badge(
                    label: Text('pulsarBangumiSync'.tr()),
                    backgroundColor: Theme.of(context).colorScheme.primary,
                    textColor: Theme.of(context).colorScheme.onPrimary,
                  ),
                ),
                SwitchListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 20,
                    vertical: 2,
                  ),
                  secondary: const Icon(Symbols.sync),
                  title: Text('pulsarBangumiSyncEnabled'.tr()),
                  value: connection.syncEnabled,
                  onChanged: (value) => update(syncEnabled: value),
                ),
                ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 20,
                    vertical: 2,
                  ),
                  leading: const Icon(Symbols.balance),
                  title: Text('pulsarBangumiConflictPolicy'.tr()),
                  subtitle: Text(
                    _policyLabel(connection.conflictPolicy),
                  ).fontSize(12),
                  trailing: const Icon(Symbols.chevron_right),
                  onTap: () => pickPolicy(connection.conflictPolicy),
                ),
                ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 20,
                    vertical: 2,
                  ),
                  leading: const Icon(Symbols.collections_bookmark),
                  title: Text('pulsarBangumiCollections'.tr()),
                  subtitle: Text(collectionSummary).fontSize(12),
                ),
                ListTile(
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 20,
                    vertical: 2,
                  ),
                  leading: const Icon(Symbols.schedule),
                  title: Text('pulsarBangumiLastSynced'.tr()),
                  subtitle: Text(
                    connection.lastSyncedAt == null
                        ? 'pulsarBangumiNeverSynced'.tr()
                        : DateFormat.yMMMd().add_Hm().format(
                            connection.lastSyncedAt!.toLocal(),
                          ),
                  ).fontSize(12),
                ),
                if (connection.lastError.isNotEmpty)
                  ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 20,
                      vertical: 2,
                    ),
                    leading: Icon(
                      Symbols.error,
                      color: Theme.of(context).colorScheme.error,
                    ),
                    title: Text('pulsarBangumiSyncFailed'.tr()),
                    subtitle: Text(
                      connection.lastError,
                      style: TextStyle(
                        color: Theme.of(context).colorScheme.error,
                      ),
                    ).fontSize(12),
                  ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 4, 20, 12),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      FilledButton.tonalIcon(
                        onPressed: syncNow,
                        icon: const Icon(Symbols.sync),
                        label: Text('pulsarBangumiSyncNow'.tr()),
                      ),
                      const Gap(8),
                      Text(
                        'pulsarBangumiManageHint'.tr(),
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            );
          },
          error: (err, _) => ResponseErrorWidget(
            error: err,
            onRetry: () => ref.invalidate(pulsarBangumiConnectionProvider),
          ),
          loading: () => const ResponseLoadingWidget(),
        ),
      ),
    );
  }
}

// Helper widget for displaying settings sections with titles
class _SettingsSection extends StatelessWidget {
  final String title;
  final List<Widget> children;
  final bool isDanger;

  const _SettingsSection({
    required this.title,
    required this.children,
    this.isDanger = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Card(
      elevation: 0,
      margin: EdgeInsets.zero,
      clipBehavior: Clip.antiAlias,
      color: isDanger
          ? colorScheme.errorContainer.withValues(alpha: 0.22)
          : colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(SolRadius.card),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(
              SolSpace.xl,
              SolSpace.lg,
              SolSpace.xl,
              SolSpace.sm,
            ),
            child: Text(
              title.tr(),
              style: theme.textTheme.titleSmall?.copyWith(
                color: isDanger ? colorScheme.error : colorScheme.primary,
                fontWeight: FontWeight.bold,
                letterSpacing: 0.2,
              ),
            ),
          ),
          ...children,
          const Gap(SolSpace.sm),
        ],
      ),
    );
  }
}

class _PublisherListTile extends StatelessWidget {
  final String title;
  final String? publisherId;
  final List<SnPublisher> publishers;
  final VoidCallback onTap;

  const _PublisherListTile({
    required this.title,
    required this.publisherId,
    required this.publishers,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final publisher = publisherId != null
        ? publishers.where((p) => p.id == publisherId).firstOrNull
        : null;

    return ListTile(
      minLeadingWidth: 48,
      contentPadding: const EdgeInsets.only(
        left: 16,
        right: 17,
        top: 8,
        bottom: 4,
      ),
      leading: publisher != null
          ? ProfilePictureWidget(
              file: publisher.picture,
              fallbackName: publisher.nick,
            )
          : const CircleAvatar(child: Icon(Symbols.close)),
      title: Text(title),
      subtitle: Text(
        publisher != null ? '@${publisher.name}' : 'none'.tr(),
      ).fontSize(12),
      trailing: const Icon(Symbols.chevron_right),
      onTap: onTap,
    );
  }
}

class _FediversePublisherListTile extends StatelessWidget {
  final String title;
  final String? publisherId;
  final SnFediverseAvailabilityResponse fediversePublishers;
  final VoidCallback onTap;

  const _FediversePublisherListTile({
    required this.title,
    required this.publisherId,
    required this.fediversePublishers,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final publisher = publisherId != null
        ? fediversePublishers.publishers
              .where((p) => p.publisherId == publisherId)
              .firstOrNull
        : null;

    return ListTile(
      minLeadingWidth: 48,
      contentPadding: const EdgeInsets.only(
        left: 16,
        right: 17,
        top: 2,
        bottom: 8,
      ),
      leading: CircleAvatar(
        backgroundImage: publisher?.avatarUrl != null
            ? NetworkImage(publisher!.avatarUrl!)
            : null,
        child: publisher?.avatarUrl == null
            ? const Icon(Symbols.language)
            : null,
      ),
      title: Text(title),
      subtitle: Text(
        publisher != null ? publisher.fediverseHandle : 'none'.tr(),
      ).fontSize(12),
      trailing: const Icon(Symbols.chevron_right),
      onTap: onTap,
    );
  }
}

class _PublisherPickerSheet extends StatelessWidget {
  final List<SnPublisher> publishers;
  final String? currentId;
  final String type;

  const _PublisherPickerSheet({
    required this.publishers,
    required this.currentId,
    required this.type,
  });

  @override
  Widget build(BuildContext context) {
    final selectedColor = Theme.of(context).colorScheme.primary;
    return SheetScaffold(
      titleText: type == 'posting'
          ? 'selectPostingPublisher'.tr()
          : 'selectReplyPublisher'.tr(),
      child: publishers.isEmpty
          ? Center(child: Text('publishersEmpty').tr().fontSize(17).bold())
          : ListView.builder(
              itemCount: publishers.length + 1,
              itemBuilder: (context, index) {
                if (index == 0) {
                  return ListTile(
                    leading: const Icon(Symbols.close),
                    title: Text('none').tr(),
                    selected: currentId == null,
                    trailing: currentId == null
                        ? Icon(Symbols.check, color: selectedColor)
                        : null,
                    onTap: () => Navigator.of(context).pop(null),
                  );
                }
                final publisher = publishers[index - 1];
                final isSelected = publisher.id == currentId;
                return ListTile(
                  leading: ProfilePictureWidget(
                    file: publisher.picture,
                    fallbackName: publisher.nick,
                  ),
                  title: Text(publisher.nick),
                  subtitle: Text('@${publisher.name}'),
                  selected: isSelected,
                  trailing: isSelected
                      ? Icon(Symbols.check, color: selectedColor)
                      : null,
                  onTap: () => Navigator.of(context).pop(publisher.id),
                );
              },
            ),
    );
  }
}

class _FediversePublisherPickerSheet extends StatelessWidget {
  final SnFediverseAvailabilityResponse publishers;
  final String? currentId;

  const _FediversePublisherPickerSheet({
    required this.publishers,
    required this.currentId,
  });

  @override
  Widget build(BuildContext context) {
    final selectedColor = Theme.of(context).colorScheme.primary;
    return SheetScaffold(
      titleText: 'selectFediversePublisher'.tr(),
      child: publishers.publishers.isEmpty
          ? Center(
              child: Text('noFediversePublishers').tr().fontSize(17).bold(),
            )
          : ListView.builder(
              itemCount: publishers.publishers.length + 1,
              itemBuilder: (context, index) {
                if (index == 0) {
                  return ListTile(
                    leading: const Icon(Symbols.close),
                    title: Text('none').tr(),
                    selected: currentId == null,
                    trailing: currentId == null
                        ? Icon(Symbols.check, color: selectedColor)
                        : null,
                    onTap: () => Navigator.of(context).pop(null),
                  );
                }
                final publisher = publishers.publishers[index - 1];
                final isSelected = publisher.publisherId == currentId;
                return ListTile(
                  leading: CircleAvatar(
                    backgroundImage: publisher.avatarUrl != null
                        ? NetworkImage(publisher.avatarUrl!)
                        : null,
                    child: publisher.avatarUrl == null
                        ? Text(
                            avatarFallbackText(publisher.publisherName) ?? '?',
                          )
                        : null,
                  ),
                  title: Text(publisher.publisherName),
                  subtitle: Text(publisher.fediverseHandle),
                  selected: isSelected,
                  trailing: isSelected
                      ? Icon(Symbols.check, color: selectedColor)
                      : null,
                  onTap: () => Navigator.of(context).pop(publisher.publisherId),
                );
              },
            ),
    );
  }
}

class NotificationPreferenceSheet extends HookConsumerWidget {
  final SnNotificationTopic topic;
  final SnNotificationPreferenceLevel currentPreference;

  const NotificationPreferenceSheet({
    super.key,
    required this.topic,
    required this.currentPreference,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return SheetScaffold(
      titleText: topic.description,
      heightFactor: 0.5,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ListTile(
            leading: const Icon(Symbols.notifications),
            title: Text('notificationPreferenceNormal').tr(),
            subtitle: Text(
              'notificationPreferenceNormalDesc',
            ).tr().fontSize(12),
            trailing: currentPreference == SnNotificationPreferenceLevel.normal
                ? Icon(
                    Symbols.check,
                    color: Theme.of(context).colorScheme.primary,
                  )
                : null,
            onTap: () => _setPreference(
              context,
              ref,
              SnNotificationPreferenceLevel.normal,
            ),
          ),
          ListTile(
            leading: const Icon(Symbols.notifications_off),
            title: Text('notificationPreferenceSilent').tr(),
            subtitle: Text(
              'notificationPreferenceSilentDesc',
            ).tr().fontSize(12),
            trailing: currentPreference == SnNotificationPreferenceLevel.silent
                ? Icon(
                    Symbols.check,
                    color: Theme.of(context).colorScheme.primary,
                  )
                : null,
            onTap: () => _setPreference(
              context,
              ref,
              SnNotificationPreferenceLevel.silent,
            ),
          ),
          ListTile(
            leading: const Icon(Symbols.block),
            title: Text('notificationPreferenceReject').tr(),
            subtitle: Text(
              'notificationPreferenceRejectDesc',
            ).tr().fontSize(12),
            trailing: currentPreference == SnNotificationPreferenceLevel.reject
                ? Icon(
                    Symbols.check,
                    color: Theme.of(context).colorScheme.primary,
                  )
                : null,
            onTap: () => _setPreference(
              context,
              ref,
              SnNotificationPreferenceLevel.reject,
            ),
          ),
          if (currentPreference != SnNotificationPreferenceLevel.normal)
            ListTile(
              leading: Icon(
                Symbols.restore,
                color: Theme.of(context).colorScheme.error,
              ),
              title: Text('notificationResetToDefault').tr(),
              onTap: () => _resetPreference(context, ref),
            ),
        ],
      ),
    );
  }

  Future<void> _setPreference(
    BuildContext context,
    WidgetRef ref,
    SnNotificationPreferenceLevel preference,
  ) async {
    showLoadingModal(context);
    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.notifications.setPreference(topic.topic, preference);
      if (context.mounted) {
        Navigator.pop(context, true);
        showSnackBar('settingsSaved'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }

  Future<void> _resetPreference(BuildContext context, WidgetRef ref) async {
    final confirm = await showConfirmAlert(
      'notificationResetHint'.tr(),
      'notificationReset'.tr(),
    );
    if (!confirm || !context.mounted) return;

    showLoadingModal(context);
    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.notifications.deletePreference(topic.topic);
      if (context.mounted) {
        Navigator.pop(context, true);
        showSnackBar('settingsSaved'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (context.mounted) hideLoadingModal(context);
    }
  }
}

class NotificationTopicsSheet extends ConsumerWidget {
  const NotificationTopicsSheet({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final topics = ref.read(notificationTopicsProvider);
    final prefs = ref.watch(notificationPreferencesProvider);

    return SheetScaffold(
      titleText: 'notificationPreferences'.tr(),
      heightFactor: 0.8,
      actions: [
        IconButton(
          icon: const Icon(Symbols.add),
          onPressed: () {
            Navigator.pop(context);
            showModalBottomSheet(
              context: context,
              isScrollControlled: true,
              builder: (context) => const NotificationCustomTopicSheet(),
            ).then((value) {
              if (value == true) {
                ref.invalidate(notificationPreferencesProvider);
              }
            });
          },
        ),
      ],
      child: prefs.when(
        data: (preferenceMap) => ListView.builder(
          itemCount: topics.length,
          itemBuilder: (context, index) {
            final topic = topics[index];
            final currentPref =
                preferenceMap[topic.topic] ??
                SnNotificationPreferenceLevel.normal;
            return ListTile(
              minLeadingWidth: 48,
              contentPadding: const EdgeInsets.only(
                left: 16,
                right: 17,
                top: 2,
                bottom: 4,
              ),
              title: Text(topic.description),
              subtitle: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    topic.topic,
                    style: TextStyle(
                      fontSize: 11,
                      color: Theme.of(context).colorScheme.outline,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    _getPreferenceLabel(currentPref),
                    style: TextStyle(
                      fontSize: 11,
                      color: _getPreferenceColor(context, currentPref),
                    ),
                  ),
                ],
              ),
              leading: CircleAvatar(
                backgroundColor: Theme.of(context).colorScheme.primaryContainer,
                child: Icon(_getPreferenceIcon(currentPref), size: 16),
              ).padding(top: 4),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () {
                Navigator.pop(context);
                showModalBottomSheet(
                  context: context,
                  isScrollControlled: true,
                  builder: (context) => NotificationPreferenceSheet(
                    topic: topic,
                    currentPreference: currentPref,
                  ),
                ).then((value) {
                  if (value == true) {
                    ref.invalidate(notificationPreferencesProvider);
                  }
                });
              },
            );
          },
        ),
        error: (err, _) => ResponseErrorWidget(
          error: err,
          onRetry: () => ref.invalidate(notificationPreferencesProvider),
        ),
        loading: () => const ResponseLoadingWidget(),
      ),
    );
  }

  String _getPreferenceLabel(SnNotificationPreferenceLevel level) {
    switch (level) {
      case SnNotificationPreferenceLevel.normal:
        return 'notificationPreferenceNormal'.tr();
      case SnNotificationPreferenceLevel.silent:
        return 'notificationPreferenceSilent'.tr();
      case SnNotificationPreferenceLevel.reject:
        return 'notificationPreferenceReject'.tr();
    }
  }

  Color _getPreferenceColor(
    BuildContext context,
    SnNotificationPreferenceLevel level,
  ) {
    switch (level) {
      case SnNotificationPreferenceLevel.normal:
        return Theme.of(context).colorScheme.primary;
      case SnNotificationPreferenceLevel.silent:
        return Theme.of(context).colorScheme.tertiary;
      case SnNotificationPreferenceLevel.reject:
        return Theme.of(context).colorScheme.error;
    }
  }

  IconData _getPreferenceIcon(SnNotificationPreferenceLevel level) {
    switch (level) {
      case SnNotificationPreferenceLevel.normal:
        return Symbols.notifications;
      case SnNotificationPreferenceLevel.silent:
        return Symbols.notifications_off;
      case SnNotificationPreferenceLevel.reject:
        return Symbols.block;
    }
  }
}

class NotificationCustomTopicSheet extends ConsumerStatefulWidget {
  const NotificationCustomTopicSheet({super.key});

  @override
  ConsumerState<NotificationCustomTopicSheet> createState() =>
      _NotificationCustomTopicSheetState();
}

class _NotificationCustomTopicSheetState
    extends ConsumerState<NotificationCustomTopicSheet> {
  final _topicController = TextEditingController();
  final _descriptionController = TextEditingController();
  bool _isLoading = false;

  @override
  void dispose() {
    _topicController.dispose();
    _descriptionController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return SheetScaffold(
      titleText: 'notificationAddCustom'.tr(),
      child: Padding(
        padding: EdgeInsets.only(
          left: 24,
          right: 24,
          top: 16,
          bottom: MediaQuery.of(context).viewInsets.bottom + 24,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            TextField(
              controller: _topicController,
              decoration: InputDecoration(
                labelText: 'notificationCustomTopic'.tr(),
                hintText: 'notificationCustomTopicHint'.tr(),
              ),
            ),
            const SizedBox(height: 16),
            TextField(
              controller: _descriptionController,
              decoration: InputDecoration(
                labelText: 'notificationCustomDescription'.tr(),
              ),
            ),
            const SizedBox(height: 24),
            FilledButton(
              onPressed: _isLoading ? null : _submit,
              child: _isLoading
                  ? const SizedBox(
                      height: 20,
                      width: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text('add'.tr()),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _submit() async {
    final topic = _topicController.text.trim();
    final description = _descriptionController.text.trim();

    if (topic.isEmpty || description.isEmpty) {
      showSnackBar('notificationCustomTopicError'.tr());
      return;
    }

    setState(() => _isLoading = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.notifications.addCustomTopic(topic, description);
      if (mounted) {
        Navigator.pop(context, true);
        showSnackBar('settingsSaved'.tr());
      }
    } catch (err) {
      showErrorAlert(err);
    } finally {
      if (mounted) setState(() => _isLoading = false);
    }
  }
}

class NotificationSubscriptionsSheet extends ConsumerWidget {
  const NotificationSubscriptionsSheet({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final subscriptions = ref.watch(notificationSubscriptionsProvider);

    return SheetScaffold(
      titleText: 'notificationSubscriptions'.tr(),
      heightFactor: 0.8,
      child: subscriptions.when(
        data: (subs) => subs.isEmpty
            ? EmptyState(
                icon: Symbols.cell_tower,
                title: 'notificationSubscriptionsEmpty'.tr(),
                compact: true,
              )
            : ListView.builder(
                padding: EdgeInsets.zero,
                itemCount: subs.length,
                itemBuilder: (context, index) {
                  final sub = subs[index];
                  final presentation =
                      _NotificationSubscriptionPresentation.forProvider(
                        sub.provider,
                      );
                  return ListTile(
                    minLeadingWidth: 48,
                    contentPadding: const EdgeInsets.only(
                      left: 16,
                      right: 17,
                      top: 2,
                      bottom: 4,
                    ),
                    title: Text(presentation.label),
                    subtitle: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (sub.deviceName != null &&
                            sub.deviceName!.isNotEmpty)
                          Text(sub.deviceName!),
                        const SizedBox(height: 2),
                        Text(
                          presentation.roleHint,
                          style: TextStyle(
                            fontSize: 11,
                            color: Theme.of(context).colorScheme.outline,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          sub.deviceId,
                          style: TextStyle(
                            fontSize: 11,
                            color: Theme.of(context).colorScheme.outline,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          sub.isActivated
                              ? 'notificationSubscriptionActive'.tr()
                              : 'notificationSubscriptionInactive'.tr(),
                          style: TextStyle(
                            fontSize: 11,
                            color: sub.isActivated
                                ? Theme.of(context).colorScheme.primary
                                : Theme.of(context).colorScheme.outline,
                          ),
                        ),
                      ],
                    ),
                    leading: CircleAvatar(
                      backgroundColor: Theme.of(
                        context,
                      ).colorScheme.primaryContainer,
                      child: Icon(presentation.icon, size: 16),
                    ).padding(top: 4),
                    trailing: const Icon(Symbols.chevron_right),
                    onTap: () {
                      showModalBottomSheet(
                        context: context,
                        isScrollControlled: true,
                        builder: (context) =>
                            NotificationSubscriptionDetailSheet(
                              subscription: sub,
                            ),
                      ).then((value) {
                        if (value == true) {
                          ref.invalidate(notificationSubscriptionsProvider);
                        }
                      });
                    },
                  );
                },
              ),
        error: (err, _) => ResponseErrorWidget(
          error: err,
          onRetry: () => ref.invalidate(notificationSubscriptionsProvider),
        ),
        loading: () => const ResponseLoadingWidget(),
      ),
    );
  }
}

class NotificationSubscriptionDetailSheet extends ConsumerWidget {
  final SnNotificationPushSubscription subscription;

  const NotificationSubscriptionDetailSheet({
    super.key,
    required this.subscription,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final presentation = _NotificationSubscriptionPresentation.forProvider(
      subscription.provider,
    );

    Future<void> unsubscribe() async {
      final confirm = await showConfirmAlert(
        'notificationSubscriptionDeleteHint'.tr(),
        'notificationSubscriptionDelete'.tr(),
        isDanger: true,
      );
      if (!confirm || !context.mounted) return;
      try {
        showLoadingModal(context);
        final client = ref.read(solarNetworkClientProvider);
        await client.notifications.deleteSubscription(subscription.id);
        if (context.mounted) {
          Navigator.pop(context, true);
          showSnackBar('settingsSaved'.tr());
        }
      } catch (err) {
        showErrorAlert(err);
      } finally {
        if (context.mounted) hideLoadingModal(context);
      }
    }

    return SheetScaffold(
      titleText: 'notificationSubscriptionDetail'.tr(),
      heightFactor: 0.5,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.all(20),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  presentation.icon,
                  size: 32,
                  color: Theme.of(context).colorScheme.primary,
                ),
                const SizedBox(height: 12),
                Text(
                  presentation.label,
                  style: Theme.of(context).textTheme.titleMedium,
                ),
                const SizedBox(height: 4),
                if (subscription.deviceName != null &&
                    subscription.deviceName!.isNotEmpty) ...[
                  Text(
                    subscription.deviceName!,
                    style: Theme.of(context).textTheme.bodyMedium,
                  ),
                  const SizedBox(height: 4),
                ],
                Text(
                  presentation.roleHint,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  subscription.deviceId,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Icon(
                      subscription.isActivated
                          ? Symbols.check_circle
                          : Symbols.cancel,
                      size: 16,
                      color: subscription.isActivated
                          ? Theme.of(context).colorScheme.primary
                          : Theme.of(context).colorScheme.outline,
                    ),
                    const SizedBox(width: 6),
                    Text(
                      subscription.isActivated
                          ? 'notificationSubscriptionActive'.tr()
                          : 'notificationSubscriptionInactive'.tr(),
                      style: TextStyle(
                        fontSize: 13,
                        color: subscription.isActivated
                            ? Theme.of(context).colorScheme.primary
                            : Theme.of(context).colorScheme.outline,
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 8),
            child: FilledButton.tonalIcon(
              style: FilledButton.styleFrom(
                backgroundColor: Theme.of(context).colorScheme.errorContainer,
                foregroundColor: Theme.of(context).colorScheme.onErrorContainer,
                minimumSize: const Size.fromHeight(48),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(SolRadius.control),
                ),
              ),
              icon: const Icon(Symbols.delete),
              label: Text('notificationSubscriptionDelete'.tr()),
              onPressed: unsubscribe,
            ),
          ),
        ],
      ),
    );
  }
}

class _NotificationSubscriptionPresentation {
  final String label;
  final String roleHint;
  final IconData icon;

  const _NotificationSubscriptionPresentation({
    required this.label,
    required this.roleHint,
    required this.icon,
  });

  factory _NotificationSubscriptionPresentation.forProvider(
    SnNotificationPushSubscriptionProvider provider,
  ) {
    return switch (provider) {
      SnNotificationPushSubscriptionProvider.fcm =>
        const _NotificationSubscriptionPresentation(
          label: 'Firebase Cloud Messaging',
          roleHint:
              'Standard push notifications on Android and supported web flows.',
          icon: Symbols.android,
        ),
      SnNotificationPushSubscriptionProvider.apple =>
        const _NotificationSubscriptionPresentation(
          label: 'Apple Push (APNs)',
          roleHint:
              'Standard alerts, badges, and message notifications on Apple devices.',
          icon: Symbols.phone_iphone,
        ),
      SnNotificationPushSubscriptionProvider.sop =>
        const _NotificationSubscriptionPresentation(
          label: 'Solar Network Push (SOP)',
          roleHint:
              'Solar Network native stream-based delivery for this device session.',
          icon: Symbols.cloud,
        ),
      SnNotificationPushSubscriptionProvider.unifiedPush =>
        const _NotificationSubscriptionPresentation(
          label: 'UnifiedPush',
          roleHint: 'Self-hosted push endpoint registration.',
          icon: Symbols.link,
        ),
      SnNotificationPushSubscriptionProvider.appk =>
        const _NotificationSubscriptionPresentation(
          label: 'Apple PushKit',
          roleHint: 'VoIP push delivery for incoming calls on iPhone and iPad.',
          icon: Symbols.call,
        ),
    };
  }
}

@freezed
sealed class SnPhysicalPassport with _$SnPhysicalPassport {
  const factory SnPhysicalPassport({
    required String id,
    String? label,
    required bool isActive,
    required bool isLocked,
    required bool isEncrypted,
    DateTime? lastSeenAt,
    required DateTime createdAt,
    String? uid,
  }) = _SnPhysicalPassport;

  factory SnPhysicalPassport.fromJson(Map<String, dynamic> json) =>
      _$SnPhysicalPassportFromJson(json);
}

final physicalPassportsProvider =
    FutureProvider.autoDispose<List<SnPhysicalPassport>>((ref) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.dio.get('/stargate/nfc/tags');
      return (response.data as List)
          .map((e) => SnPhysicalPassport.fromJson(e))
          .toList();
    });

@RoutePage()
class PhysicalPassportScreen extends HookConsumerWidget {
  const PhysicalPassportScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final passportsAsync = ref.watch(physicalPassportsProvider);
    final user = ref.watch(userInfoProvider);
    final isAdmin = user.value?.isSuperuser == true;

    return AppScaffold(
      appBar: AppBar(
        title: Text('physicalPassports').tr(),
        leading: const AutoLeadingButton(),
        actions: [
          if (isAdmin && _supportsPhysicalPassportScan)
            IconButton(
              icon: const Icon(Symbols.admin_panel_settings),
              tooltip: 'adminRegisterEncryptedTag'.tr(),
              onPressed: () => _showAdminRegisterSheet(context, ref),
            ),
          const Gap(8),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(physicalPassportsProvider);
        },
        child: passportsAsync.when(
          data: (passports) {
            if (passports.isEmpty) {
              final canAdd = _supportsPhysicalPassportScan && isAdmin;
              return EmptyState(
                icon: Symbols.badge,
                title: 'physicalPassportsEmpty'.tr(),
                description:
                    (canAdd
                            ? 'physicalPassportsEmptyDescription'
                            : 'physicalPassportsEmptyIssuedByAdmin')
                        .tr(),
                action: canAdd
                    ? FilledButton.icon(
                        onPressed: () => _showAddSheet(context, ref),
                        icon: const Icon(Symbols.add),
                        label: Text('addPhysicalPassport').tr(),
                      )
                    : null,
              );
            }
            return ListView.builder(
              padding: const EdgeInsets.symmetric(vertical: 8),
              itemCount: passports.length,
              itemBuilder: (context, index) {
                final passport = passports[index];
                return _PhysicalPassportListItem(
                  passport: passport,
                  onTap: () => _showDetailSheet(context, ref, passport),
                );
              },
            );
          },
          error: (error, _) => ResponseErrorWidget(
            error: error,
            onRetry: () => ref.invalidate(physicalPassportsProvider),
          ),
          loading: () => const ResponseLoadingWidget(),
        ),
      ),
      floatingActionButton: passportsAsync.maybeWhen(
        data: (passports) =>
            _supportsPhysicalPassportScan &&
                isAdmin &&
                passports.isNotEmpty &&
                user.value != null
            ? FloatingActionButton.extended(
                onPressed: () => _showAddSheet(context, ref),
                icon: const Icon(Symbols.add),
                label: Text('addPhysicalPassport').tr(),
              )
            : null,
        orElse: () => null,
      ),
    );
  }

  void _showAddSheet(BuildContext context, WidgetRef ref) {
    if (!_supportsPhysicalPassportScan) return;
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => const _AddPhysicalPassportSheet(),
    ).then((_) {
      ref.invalidate(physicalPassportsProvider);
    });
  }

  void _showDetailSheet(
    BuildContext context,
    WidgetRef ref,
    SnPhysicalPassport passport,
  ) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => _PhysicalPassportDetailSheet(passport: passport),
    ).then((_) {
      ref.invalidate(physicalPassportsProvider);
    });
  }

  void _showAdminRegisterSheet(BuildContext context, WidgetRef ref) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => const _AdminRegisterEncryptedTagSheet(),
    ).then((_) {
      ref.invalidate(physicalPassportsProvider);
    });
  }
}

class _PhysicalPassportListItem extends StatelessWidget {
  final SnPhysicalPassport passport;
  final VoidCallback onTap;

  const _PhysicalPassportListItem({
    required this.passport,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return Card(
      elevation: 0,
      color: colorScheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(SolRadius.card),
      ),
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(SolRadius.card),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Row(
            children: [
              Container(
                width: 48,
                height: 48,
                decoration: BoxDecoration(
                  color: passport.isLocked
                      ? colorScheme.tertiaryContainer
                      : colorScheme.primaryContainer,
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  passport.isLocked ? Symbols.lock : Symbols.badge,
                  color: passport.isLocked
                      ? colorScheme.onTertiaryContainer
                      : colorScheme.onPrimaryContainer,
                ),
              ),
              const Gap(16),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      passport.label ?? 'physicalPassportUnnamed'.tr(),
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                    if (passport.lastSeenAt != null) ...[
                      Text(
                        'physicalPassportLastSeen'.tr(
                          args: [
                            _formatRelativeTime(context, passport.lastSeenAt!),
                          ],
                        ),
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                    const Gap(8),
                    Wrap(
                      spacing: 8,
                      runSpacing: 4,
                      children: [
                        if (!passport.isActive)
                          _StatusChip(
                            label: 'physicalPassportInactive'.tr(),
                            color: colorScheme.onErrorContainer,
                            icon: Symbols.error,
                          ),
                        if (passport.isLocked)
                          _StatusChip(
                            label: 'physicalPassportLocked'.tr(),
                            color: colorScheme.onTertiaryContainer,
                            icon: Symbols.lock,
                          ),
                        if (passport.isEncrypted)
                          _StatusChip(
                            label: 'physicalPassportEncrypted'.tr(),
                            color: colorScheme.onPrimaryContainer,
                            icon: Symbols.lock,
                          ),
                      ],
                    ),
                  ],
                ),
              ),
              Icon(Symbols.chevron_right, color: colorScheme.onSurfaceVariant),
            ],
          ),
        ),
      ),
    );
  }

  String _formatRelativeTime(BuildContext context, DateTime dateTime) {
    final now = DateTime.now();
    final difference = now.difference(dateTime);

    if (difference.inDays > 0) {
      return 'timeDaysAgo'.tr(args: [difference.inDays.toString()]);
    } else if (difference.inHours > 0) {
      return 'timeHoursAgo'.tr(args: [difference.inHours.toString()]);
    } else if (difference.inMinutes > 0) {
      return 'timeMinutesAgo'.tr(args: [difference.inMinutes.toString()]);
    } else {
      return 'timeJustNow'.tr();
    }
  }
}

class _StatusChip extends StatelessWidget {
  final String label;
  final IconData icon;
  final Color color;

  const _StatusChip({
    required this.label,
    required this.icon,
    required this.color,
  });

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 4,
      children: [
        Icon(icon, color: color, size: 16),
        Text(
          label,
          style: Theme.of(context).textTheme.labelSmall?.copyWith(color: color),
        ),
      ],
    );
  }
}

class _AddPhysicalPassportSheet extends ConsumerStatefulWidget {
  const _AddPhysicalPassportSheet();

  @override
  ConsumerState<_AddPhysicalPassportSheet> createState() =>
      _AddPhysicalPassportSheetState();
}

class _AddPhysicalPassportSheetState
    extends ConsumerState<_AddPhysicalPassportSheet> {
  final _formKey = GlobalKey<FormState>();
  final _labelController = TextEditingController();
  final _uidController = TextEditingController();
  bool _isSubmitting = false;
  bool _isScanning = false;
  String? _scannedUid;
  NFCTag? _scannedTag;

  @override
  void dispose() {
    _labelController.dispose();
    _uidController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return SheetScaffold(
      titleText: 'addPhysicalPassport'.tr(),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Form(
          key: _formKey,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'addPhysicalPassportDescription'.tr(),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              const Gap(24),
              FilledButton.tonalIcon(
                onPressed: !_supportsPhysicalPassportScan || _isScanning
                    ? null
                    : _scanPassport,
                icon: _isScanning
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.nfc),
                label: Text(
                  _isScanning ? 'scanning'.tr() : 'scanPhysicalPassport'.tr(),
                ),
              ),
              if (_scannedUid != null) ...[
                const Gap(24),
                Card(
                  elevation: 0,
                  margin: EdgeInsets.zero,
                  color: colorScheme.primaryContainer,
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(
                              Symbols.check_circle,
                              color: colorScheme.primary,
                              size: 20,
                            ),
                            const Gap(8),
                            Text(
                              'physicalPassportScanned'.tr(),
                              style: Theme.of(context).textTheme.titleSmall
                                  ?.copyWith(
                                    color: colorScheme.primary,
                                    fontWeight: FontWeight.bold,
                                  ),
                            ),
                          ],
                        ),
                        const Gap(12),
                        Text(
                          'UID: $_scannedUid',
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(fontFamily: 'monospace'),
                        ),
                        const Gap(12),
                        Text(
                          'Tag Type: ${_scannedTag?.type}',
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(fontFamily: 'monospace'),
                        ),
                        const Gap(12),
                        Text('NDEF Type: ${_scannedTag?.ndefType}'),
                      ],
                    ),
                  ),
                ),
              ],
              const Gap(24),
              TextFormField(
                controller: _labelController,
                decoration: InputDecoration(
                  labelText: 'physicalPassportLabel'.tr(),
                  hintText: 'physicalPassportLabelHint'.tr(),
                  prefixIcon: const Icon(Symbols.label),
                ),
                maxLength: 64,
              ),
              const Gap(16),
              TextFormField(
                controller: _uidController,
                decoration: InputDecoration(
                  labelText: 'physicalPassportUid'.tr(),
                  hintText: 'physicalPassportUidHint'.tr(),
                  prefixIcon: const Icon(Symbols.tag),
                ),
                enabled: false,
              ),
              const Gap(24),
              if (_scannedTag?.type == .iso7816)
                Text(
                  'encryptedTagRegsiterHint'.tr(),
                  style: Theme.of(
                    context,
                  ).textTheme.bodyMedium?.copyWith(color: colorScheme.tertiary),
                  textAlign: TextAlign.center,
                )
              else
                FilledButton(
                  onPressed: _isSubmitting || _scannedUid == null
                      ? null
                      : _register,
                  child: _isSubmitting
                      ? const SizedBox(
                          width: 20,
                          height: 20,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Text('registerPhysicalPassport').tr(),
                ),
              const Gap(16),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _scanPassport() async {
    if (!_supportsPhysicalPassportScan) return;
    setState(() => _isScanning = true);

    try {
      final availability = await NfcScanService().checkAvailability();
      if (availability != NFCAvailability.available) {
        if (mounted) {
          showErrorAlert(Exception('nfcNotAvailable'.tr()));
        }
        return;
      }

      final tag = await NfcScanService().scanTag();
      final uid = tag.id;

      setState(() {
        _scannedUid = uid;
        _scannedTag = tag;
        _uidController.text = uid;
      });
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      // Always finish NFC session to prevent iOS session leak
      await NfcScanService().finish();
      if (mounted) {
        setState(() => _isScanning = false);
      }
    }
  }

  Future<void> _register() async {
    if (!_formKey.currentState!.validate()) return;
    if (_scannedUid == null) return;

    setState(() => _isSubmitting = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      final response = await client.dio.post(
        '/stargate/nfc/tags',
        data: {
          'uid': _scannedUid,
          if (_labelController.text.trim().isNotEmpty)
            'label': _labelController.text.trim(),
        },
      );
      final passport = SnPhysicalPassport.fromJson(response.data);
      ref.invalidate(physicalPassportsProvider);

      if (!mounted) return;

      Navigator.of(context).pop();
      showSnackBar('physicalPassportRegistered'.tr());
      await _showWriteDeepLinkSheet(_scannedTag!, passport);
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }

  Future<void> _showWriteDeepLinkSheet(
    NFCTag tag,
    SnPhysicalPassport passport,
  ) async {
    bool isWriting = true;
    bool writeSuccess = false;

    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      enableDrag: false,
      isDismissible: false,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheetState) {
          if (isWriting) {
            _performWrite(tag, passport)
                .then((result) {
                  if (ctx.mounted) {
                    setSheetState(() {
                      isWriting = false;
                      writeSuccess = result;
                    });
                  }
                })
                .catchError((e) {
                  if (ctx.mounted) {
                    setSheetState(() {
                      isWriting = false;
                      writeSuccess = false;
                    });
                  }
                });
          }

          return SheetScaffold(
            heightFactor: 0.4,
            titleText: 'nfcWritingDeepLink'.tr(),
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (isWriting) ...[
                    const CircularProgressIndicator().center(),
                    const Gap(16),
                    Text('nfcTapToWrite'.tr()),
                  ] else ...[
                    Icon(
                      writeSuccess ? Symbols.check_circle : Symbols.error,
                      size: 48,
                      color: writeSuccess
                          ? Theme.of(ctx).colorScheme.primary
                          : Theme.of(ctx).colorScheme.error,
                    ),
                    const Gap(16),
                    Text(
                      writeSuccess
                          ? 'nfcWriteSuccess'.tr()
                          : 'nfcWriteFailed'.tr(),
                    ),
                    const Gap(24),
                    FilledButton(
                      onPressed: () => Navigator.pop(ctx),
                      child: Text('done').tr(),
                    ),
                  ],
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  Future<bool> _performWrite(NFCTag tag, SnPhysicalPassport passport) async {
    try {
      final availability = await FlutterNfcKit.nfcAvailability;
      if (availability != NFCAvailability.available) {
        return false;
      }

      await FlutterNfcKit.poll(iosAlertMessage: 'nfcTapToWrite'.tr());

      final deepLink = 'solian://phpass/${passport.id}';
      final uriRecord = ndef.UriRecord.fromUri(Uri.parse(deepLink));
      await FlutterNfcKit.writeNDEFRecords([uriRecord]);

      await FlutterNfcKit.finish(iosAlertMessage: 'Success');
      return true;
    } catch (e) {
      await FlutterNfcKit.finish(iosErrorMessage: e.toString());
      return false;
    }
  }
}

class _PhysicalPassportDetailSheet extends ConsumerStatefulWidget {
  final SnPhysicalPassport passport;

  const _PhysicalPassportDetailSheet({required this.passport});

  @override
  ConsumerState<_PhysicalPassportDetailSheet> createState() =>
      _PhysicalPassportDetailSheetState();
}

class _PhysicalPassportDetailSheetState
    extends ConsumerState<_PhysicalPassportDetailSheet> {
  late TextEditingController _labelController;
  late bool _isActive;
  bool _isEditing = false;
  bool _isSubmitting = false;

  @override
  void initState() {
    super.initState();
    _labelController = TextEditingController(text: widget.passport.label ?? '');
    _isActive = widget.passport.isActive;
  }

  @override
  void dispose() {
    _labelController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final passport = widget.passport;

    return SheetScaffold(
      titleText: 'physicalPassportDetails'.tr(),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Container(
                  width: 56,
                  height: 56,
                  decoration: BoxDecoration(
                    color: passport.isLocked
                        ? colorScheme.tertiaryContainer
                        : colorScheme.primaryContainer,
                    shape: BoxShape.circle,
                  ),
                  child: Icon(
                    passport.isLocked ? Symbols.lock : Symbols.badge,
                    color: passport.isLocked
                        ? colorScheme.onTertiaryContainer
                        : colorScheme.onPrimaryContainer,
                    size: 28,
                  ),
                ),
                const Gap(16),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (_isEditing)
                        TextFormField(
                          controller: _labelController,
                          decoration: InputDecoration(
                            labelText: 'physicalPassportLabel'.tr(),
                            isDense: true,
                          ),
                          maxLength: 64,
                        )
                      else
                        Text(
                          passport.label ?? 'physicalPassportUnnamed'.tr(),
                          style: Theme.of(context).textTheme.titleLarge,
                        ),
                      if (!_isEditing && (passport.uid?.isNotEmpty ?? false))
                        Text(
                          'UID: ${passport.uid}',
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                                fontFamily: 'monospace',
                              ),
                        ),
                      if (!passport.isLocked && passport.isEncrypted)
                        Padding(
                          padding: const EdgeInsets.only(top: 4),
                          child: Row(
                            children: [
                              Icon(
                                Symbols.lock,
                                size: 14,
                                color: colorScheme.primary,
                              ),
                              const Gap(4),
                              Text(
                                'Encrypted (NTAG424)',
                                style: Theme.of(context).textTheme.bodySmall
                                    ?.copyWith(
                                      color: colorScheme.primary,
                                      fontWeight: FontWeight.bold,
                                    ),
                              ),
                            ],
                          ),
                        ),
                    ],
                  ),
                ),
              ],
            ),
            const Gap(16),
            if (!passport.isLocked && !passport.isEncrypted) ...[
              FilledButton.tonalIcon(
                onPressed: _isSubmitting ? null : _writePassport,
                icon: _isSubmitting
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.edit),
                label: Text('writePhysicalPassport'.tr()),
              ),
              const Gap(8),
            ],
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Symbols.schedule),
              title: Text('physicalPassportCreatedAt'.tr()),
              subtitle: Text(_formatDateTime(passport.createdAt)),
            ),
            if (passport.lastSeenAt != null)
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Symbols.visibility),
                title: Text('physicalPassportLastSeenAt'.tr()),
                subtitle: Text(_formatDateTime(passport.lastSeenAt!)),
              ),
            const Gap(24),
            if (!passport.isLocked && !_isEditing) ...[
              if (!passport.isEncrypted)
                ...([
                  const Gap(8),
                  FilledButton.tonalIcon(
                    onPressed: _isSubmitting ? null : _writePassport,
                    icon: _isSubmitting
                        ? const SizedBox(
                            width: 20,
                            height: 20,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Symbols.edit),
                    label: Text('writePhysicalPassport'.tr()),
                  ),
                ]),
              FilledButton.tonalIcon(
                onPressed: _isSubmitting ? null : _lockPassport,
                icon: _isSubmitting
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.lock),
                label: Text('lockPhysicalPassport'.tr()),
              ),
              const Gap(8),
              FilledButton.tonalIcon(
                onPressed: () => setState(() => _isEditing = true),
                icon: const Icon(Symbols.edit),
                label: Text('editPhysicalPassport'.tr()),
              ),
              const Gap(8),
              FilledButton.tonalIcon(
                style: FilledButton.styleFrom(
                  backgroundColor: colorScheme.errorContainer,
                  foregroundColor: colorScheme.onErrorContainer,
                ),
                onPressed: _isSubmitting ? null : _deletePassport,
                icon: _isSubmitting
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.delete),
                label: Text('physicalPassportDelete'.tr()),
              ),
            ],
            if (_isEditing) ...[
              Row(
                children: [
                  Expanded(
                    child: FilledButton.tonal(
                      onPressed: _isSubmitting
                          ? null
                          : () {
                              setState(() {
                                _isEditing = false;
                                _labelController.text = passport.label ?? '';
                                _isActive = passport.isActive;
                              });
                            },
                      child: Text('cancel'.tr()),
                    ),
                  ),
                  const Gap(8),
                  Expanded(
                    child: FilledButton(
                      onPressed: _isSubmitting ? null : _saveChanges,
                      child: _isSubmitting
                          ? const SizedBox(
                              width: 20,
                              height: 20,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Text('save'.tr()),
                    ),
                  ),
                ],
              ),
            ],
            const Gap(16),
          ],
        ),
      ),
    );
  }

  Future<void> _saveChanges() async {
    if (_isSubmitting) return;
    setState(() => _isSubmitting = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.dio.patch(
        '/stargate/nfc/tags/${widget.passport.id}',
        data: {
          'label': _labelController.text.trim().isEmpty
              ? null
              : _labelController.text.trim(),
          'is_active': _isActive,
        },
      );
      ref.invalidate(physicalPassportsProvider);
      if (mounted) {
        setState(() => _isEditing = false);
        showSnackBar('physicalPassportUpdated'.tr());
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }

  Future<void> _lockPassport() async {
    final confirm = await showConfirmAlert(
      'physicalPassportLockConfirm'.tr(),
      'lockPhysicalPassport'.tr(),
    );
    if (!confirm) return;

    setState(() => _isSubmitting = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.dio.post('/stargate/nfc/tags/${widget.passport.id}/lock');
      ref.invalidate(physicalPassportsProvider);
      if (mounted) {
        showSnackBar('physicalPassportLocked'.tr());
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }

  Future<void> _deletePassport() async {
    final confirm = await showConfirmAlert(
      'physicalPassportDeleteConfirm'.tr(),
      'physicalPassportDelete'.tr(),
      isDanger: true,
    );
    if (!confirm) return;

    setState(() => _isSubmitting = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.dio.delete('/stargate/nfc/tags/${widget.passport.id}');
      ref.invalidate(physicalPassportsProvider);
      if (mounted) {
        showSnackBar('physicalPassportDeleted'.tr());
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }

  Future<void> _writePassport() async {
    if (!_supportsPhysicalPassportScan) return;
    setState(() => _isSubmitting = true);

    try {
      final availability = await FlutterNfcKit.nfcAvailability;
      if (availability != NFCAvailability.available) {
        if (mounted) {
          showErrorAlert(Exception('nfcNotAvailable'.tr()));
        }
        return;
      }

      await FlutterNfcKit.poll(iosAlertMessage: 'nfcTapToWrite'.tr());

      final deepLink = 'solian://phpass/${widget.passport.id}';
      final uriRecord = ndef.UriRecord.fromUri(Uri.parse(deepLink));
      await FlutterNfcKit.writeNDEFRecords([uriRecord]);

      await FlutterNfcKit.finish(iosAlertMessage: 'Success');

      if (mounted) {
        showSnackBar('nfcTagWritten'.tr());
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (mounted) {
        await FlutterNfcKit.finish(iosErrorMessage: e.toString());
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }

  String _formatDateTime(DateTime dateTime) {
    return DateFormat.yMMMd().add_Hm().format(dateTime.toLocal());
  }
}

class _AdminRegisterEncryptedTagSheet extends ConsumerStatefulWidget {
  const _AdminRegisterEncryptedTagSheet();

  @override
  ConsumerState<_AdminRegisterEncryptedTagSheet> createState() =>
      _AdminRegisterEncryptedTagSheetState();
}

class _AdminRegisterEncryptedTagSheetState
    extends ConsumerState<_AdminRegisterEncryptedTagSheet> {
  final _formKey = GlobalKey<FormState>();
  final _uidController = TextEditingController();
  final _sunKeyController = TextEditingController();
  final _assignedUserIdController = TextEditingController();
  bool _isSubmitting = false;
  bool _isScanning = false;
  String? _scannedUid;
  NFCTag? _scannedTag;

  @override
  void dispose() {
    _uidController.dispose();
    _sunKeyController.dispose();
    _assignedUserIdController.dispose();
    super.dispose();
  }

  void _generateSunKey() {
    final rng = Random.secure();
    final key = List.generate(16, (_) => rng.nextInt(256));
    _sunKeyController.text = base64Encode(key);
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return SheetScaffold(
      titleText: 'adminRegisterEncryptedTag'.tr(),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Form(
          key: _formKey,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'adminRegisterEncryptedTagDescription'.tr(),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              const Gap(24),
              FilledButton.tonalIcon(
                onPressed: _isScanning ? null : _scanTag,
                icon: _isScanning
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.nfc),
                label: Text(_isScanning ? 'scanning'.tr() : 'scanTag'.tr()),
              ),
              if (_scannedUid != null) ...[
                const Gap(16),
                Card(
                  elevation: 0,
                  color: colorScheme.primaryContainer,
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(
                              Symbols.check_circle,
                              color: colorScheme.primary,
                              size: 20,
                            ),
                            const Gap(8),
                            Text(
                              'tagScanned'.tr(),
                              style: Theme.of(context).textTheme.titleSmall
                                  ?.copyWith(
                                    color: colorScheme.primary,
                                    fontWeight: FontWeight.bold,
                                  ),
                            ),
                          ],
                        ),
                        const Gap(12),
                        Text(
                          'UID: $_scannedUid',
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(fontFamily: 'monospace'),
                        ),
                        const Gap(12),
                        Text(
                          'Tag Type: ${_scannedTag?.type}',
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(fontFamily: 'monospace'),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
              const Gap(24),
              TextFormField(
                controller: _uidController,
                decoration: InputDecoration(
                  labelText: 'tagUid'.tr(),
                  hintText: 'tagUidHint'.tr(),
                  prefixIcon: const Icon(Symbols.tag),
                ),
                enabled: false,
              ),
              const Gap(16),
              TextFormField(
                controller: _sunKeyController,
                decoration: InputDecoration(
                  labelText: 'physicalPassportSunKey'.tr(),
                  hintText: 'physicalPassportSunKeyHint'.tr(),
                  prefixIcon: const Icon(Symbols.key),
                  suffixIcon: IconButton(
                    icon: const Icon(Symbols.autorenew),
                    tooltip: 'generateKey'.tr(),
                    onPressed: _generateSunKey,
                  ),
                ),
                validator: (value) {
                  if (value == null || value.trim().isEmpty) {
                    return 'sunKeyRequired'.tr();
                  }
                  return null;
                },
              ),
              Text(
                'physicalPassportSunKeyDescription'.tr(),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ).padding(horizontal: 8, top: 4),
              const Gap(16),
              TextFormField(
                controller: _assignedUserIdController,
                decoration: InputDecoration(
                  labelText: 'assignedUserId'.tr(),
                  hintText: 'assignedUserIdHint'.tr(),
                  prefixIcon: const Icon(Symbols.person),
                ),
              ),
              Text(
                'assignedUserIdDescription'.tr(),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ).padding(horizontal: 8, top: 4),
              const Gap(32),
              FilledButton(
                onPressed: _isSubmitting || _scannedUid == null
                    ? null
                    : _registerEncryptedTag,
                child: _isSubmitting
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : Text('registerEncryptedTag').tr(),
              ),
              const Gap(16),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _scanTag() async {
    if (!_supportsPhysicalPassportScan) return;
    setState(() => _isScanning = true);

    try {
      final availability = await NfcScanService().checkAvailability();
      if (availability != NFCAvailability.available) {
        if (mounted) {
          showErrorAlert(Exception('nfcNotAvailable'.tr()));
        }
        return;
      }

      final tag = await NfcScanService().scanTag();
      final uid = tag.id;

      setState(() {
        _scannedUid = uid;
        _scannedTag = tag;
        _uidController.text = uid;
      });
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      // Always finish NFC session to prevent iOS session leak
      await NfcScanService().finish();
      if (mounted) {
        setState(() => _isScanning = false);
      }
    }
  }

  Future<void> _registerEncryptedTag() async {
    if (!_formKey.currentState!.validate()) return;
    if (_scannedUid == null) return;

    setState(() => _isSubmitting = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.dio.post(
        '/stargate/admin/nfc/tags',
        data: {
          'uid': _scannedUid,
          'sun_key': _sunKeyController.text.trim(),
          if (_assignedUserIdController.text.trim().isNotEmpty)
            'assigned_user_id': _assignedUserIdController.text.trim(),
        },
      );
      ref.invalidate(physicalPassportsProvider);

      if (!mounted) return;

      Navigator.of(context).pop();
      showSnackBar('encryptedTagRegistered'.tr());
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }
}

class _ClaimByUidSheet extends ConsumerStatefulWidget {
  const _ClaimByUidSheet();

  @override
  ConsumerState<_ClaimByUidSheet> createState() => _ClaimByUidSheetState();
}

class _ClaimByUidSheetState extends ConsumerState<_ClaimByUidSheet> {
  final _formKey = GlobalKey<FormState>();
  final _uidController = TextEditingController();
  bool _isSubmitting = false;

  @override
  void dispose() {
    _uidController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return SheetScaffold(
      titleText: 'claimEncryptedTag'.tr(),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Form(
          key: _formKey,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'claimEncryptedTagDescription'.tr(),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              const Gap(24),
              TextFormField(
                controller: _uidController,
                decoration: InputDecoration(
                  labelText: 'tagUid'.tr(),
                  hintText: 'claimTagUidHint'.tr(),
                  prefixIcon: const Icon(Symbols.tag),
                ),
                textCapitalization: TextCapitalization.characters,
                validator: (value) {
                  if (value == null || value.trim().isEmpty) {
                    return 'tagUidRequired'.tr();
                  }
                  return null;
                },
              ),
              const Gap(32),
              FilledButton.icon(
                onPressed: _isSubmitting ? null : _claimTag,
                icon: _isSubmitting
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.card_membership),
                label: Text('claimTag').tr(),
              ),
              const Gap(16),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _claimTag() async {
    if (!_formKey.currentState!.validate()) return;

    setState(() => _isSubmitting = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.dio.post(
        '/stargate/nfc/tags/claim',
        data: {'uid': _uidController.text.trim().toUpperCase()},
      );
      ref.invalidate(physicalPassportsProvider);

      if (!mounted) return;

      Navigator.of(context).pop();
      showSnackBar('tagClaimed'.tr());
    } catch (e) {
      if (mounted) {
        showErrorAlert(e);
      }
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }
}

@freezed
sealed class SnScanResult with _$SnScanResult {
  const factory SnScanResult({
    required String id,
    required SnAccount? account,
    @Default(false) bool isFriend,
    @Default(false) bool isClaimed,
    @Default([]) List<String> actions,
  }) = _SnScanResult;

  factory SnScanResult.fromJson(Map<String, dynamic> json) =>
      _$SnScanResultFromJson(json);
}

class _SecurityModeOption extends StatelessWidget {
  final String value;
  final String label;
  final String description;
  final bool isSelected;

  const _SecurityModeOption({
    required this.value,
    required this.label,
    required this.description,
    required this.isSelected,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: Container(
        decoration: BoxDecoration(
          color: isSelected
              ? scheme.primaryContainer.withValues(alpha: 0.35)
              : scheme.surfaceContainerLow,
          borderRadius: BorderRadius.circular(SolRadius.md),
        ),
        child: ListTile(
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(SolRadius.md),
          ),
          leading: Icon(
            isSelected
                ? Symbols.radio_button_checked
                : Symbols.radio_button_unchecked,
            color: isSelected ? scheme.primary : scheme.onSurfaceVariant,
          ),
          title: Text(label),
          subtitle: Text(description).fontSize(12),
          onTap: () => Navigator.pop(context, value),
        ),
      ),
    );
  }
}
