import 'package:dio/dio.dart';
import 'package:dropdown_button2/dropdown_button2.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:auto_route/auto_route.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/widgets/account/account_picker.dart';
import 'package:island/accounts/widgets/activitypub/actor_profile.dart';
import 'package:island/creators/models/pub_quota_info.dart';
import 'package:island/creators/models/publisher_content_stats.dart';
import 'package:island/creators/pods/analytics.dart';
import 'package:island/creators/screens/publishers_form.dart';
import 'package:island/core/network.dart';
import 'package:island/core/services/time.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/core/services/responsive.dart';
import 'package:island/route.gr.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/page_app_bar.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/shared/widgets/confuse_spinner.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/pagination_list.dart';
import 'package:island/shared/widgets/response.dart';
import 'package:island/shared/widgets/segmented_list.dart';
import 'package:island/posts/activity_heatmap.dart';
import 'package:island/posts/widgets/publisher_leaderboard_sheet.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:styled_widget/styled_widget.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

part 'hub.g.dart';

const publisherFeatureFlags = {'followRequiresApproval', 'postsRequireFollow'};

/// Sphere's publisher member payload may omit the ModelBase timestamps while
/// the SDK model requires them; fill the epoch instead of failing the parse.
Map<String, dynamic> _publisherMemberJson(Object? raw) {
  final json = Map<String, dynamic>.from(raw as Map);
  const epoch = '1970-01-01T00:00:00.000Z';
  json['created_at'] ??= epoch;
  json['updated_at'] ??= epoch;
  return json;
}

@riverpod
Future<SnPublisherStats?> publisherStats(Ref ref, String? uname) async {
  if (uname == null) return null;
  final apiClient = ref.watch(apiClientProvider);
  final resp = await apiClient.get('/sphere/publishers/$uname/stats');
  return SnPublisherStats.fromJson(resp.data);
}

@riverpod
Future<SnHeatmap?> publisherHeatmap(Ref ref, String? uname) async {
  if (uname == null) return null;
  final apiClient = ref.watch(apiClientProvider);
  final resp = await apiClient.get('/sphere/publishers/$uname/heatmap');
  return SnHeatmap.fromJson(resp.data);
}

@riverpod
Future<SnPublisherRatingOverview?> publisherRatingOverview(
  Ref ref,
  String? uname,
) async {
  if (uname == null) return null;
  final apiClient = ref.watch(apiClientProvider);
  try {
    final resp = await apiClient.get(
      '/sphere/publishers/$uname/rating/overview',
    );
    return SnPublisherRatingOverview.fromJson(resp.data);
  } catch (err) {
    if (err is DioException && err.response?.statusCode == 404) {
      return null;
    }
    rethrow;
  }
}

@riverpod
Future<SnPublisherMember?> publisherIdentity(Ref ref, String uname) async {
  try {
    final apiClient = ref.watch(apiClientProvider);
    final response = await apiClient.get(
      '/sphere/publishers/$uname/members/me',
    );
    return SnPublisherMember.fromJson(_publisherMemberJson(response.data));
  } catch (err) {
    if (err is DioException && err.response?.statusCode == 404) {
      return null; // No identity found, user is not a member
    }
    rethrow;
  }
}

@riverpod
Future<Map<String, bool>> publisherFeatures(Ref ref, String? uname) async {
  if (uname == null) return {};
  final apiClient = ref.watch(apiClientProvider);
  final response = await apiClient.get('/sphere/publishers/$uname/features');
  return Map<String, bool>.from(response.data);
}

Future<void> enablePublisherFeature(
  WidgetRef ref,
  String publisherName,
  String flag,
) async {
  final apiClient = ref.read(apiClientProvider);
  await apiClient.post(
    '/sphere/publishers/$publisherName/features',
    data: {'flag': flag},
  );
  ref.invalidate(publisherFeaturesProvider(publisherName));
}

Future<void> disablePublisherFeature(
  WidgetRef ref,
  String publisherName,
  String flag,
) async {
  final apiClient = ref.read(apiClientProvider);
  await apiClient.delete(
    '/sphere/publishers/$publisherName/features',
    queryParameters: {'flag': flag},
  );
  ref.invalidate(publisherFeaturesProvider(publisherName));
}

@riverpod
Future<PublisherQuotaInfo> publisherQuotaInfo(Ref ref) async {
  final apiClient = ref.watch(apiClientProvider);
  final response = await apiClient.get('/sphere/publishers/quota');
  return PublisherQuotaInfo.fromJson(response.data);
}

@riverpod
Future<List<SnPublisherMember>> publisherInvites(Ref ref) async {
  final client = ref.watch(apiClientProvider);
  final resp = await client.get('/sphere/publishers/invites');
  return resp.data
      .map((e) => SnPublisherMember.fromJson(_publisherMemberJson(e)))
      .cast<SnPublisherMember>()
      .toList();
}

@riverpod
Future<SnActorStatusResponse> publisherActorStatus(
  Ref ref,
  String? publisherName,
) async {
  if (publisherName == null) throw Exception('Publisher name is required');
  final apiClient = ref.watch(apiClientProvider);
  final response = await apiClient.get(
    '/sphere/publishers/$publisherName/fediverse',
  );
  return SnActorStatusResponse.fromJson(response.data);
}

@riverpod
Future<SnPublisherSubscriptionStatus> publisherFollow(
  Ref ref,
  String publisherName,
) async {
  final client = ref.watch(solarNetworkClientProvider);
  return client.sphere.subscribeToPublisher(publisherName);
}

@riverpod
Future<SnPublisherSubscriptionStatus> publisherUnfollow(
  Ref ref,
  String publisherName,
) async {
  final client = ref.watch(solarNetworkClientProvider);
  return client.sphere.unsubscribeFromPublisher(publisherName);
}

@riverpod
Future<SnPublisherSubscriptionStatus?> publisherFollowRequest(
  Ref ref,
  String publisherName,
) async {
  try {
    final apiClient = ref.watch(apiClientProvider);
    final response = await apiClient.get(
      '/sphere/publishers/$publisherName/subscription',
    );
    return SnPublisherSubscriptionStatus.fromJson(response.data);
  } catch (err) {
    if (err is DioException && err.response?.statusCode == 404) {
      return null;
    }
    rethrow;
  }
}

@riverpod
Future<List<SnPublisherSubscription>> publisherFollowRequests(
  Ref ref,
  String publisherName,
) async {
  final client = ref.watch(solarNetworkClientProvider);
  return client.sphere.getFollowRequests(publisherName);
}

@riverpod
Future<void> publisherApproveFollow(
  Ref ref,
  String publisherName,
  String requestId,
) async {
  final apiClient = ref.watch(apiClientProvider);
  await apiClient.post(
    '/sphere/publishers/$publisherName/subscription/requests/$requestId/approve',
  );
}

@riverpod
Future<void> publisherRejectFollow(
  Ref ref,
  String publisherName,
  String requestId, {
  String? reason,
}) async {
  final apiClient = ref.watch(apiClientProvider);
  await apiClient.post(
    '/sphere/publishers/$publisherName/subscription/requests/$requestId/reject',
    data: reason != null ? {'reason': reason} : null,
  );
}

final publisherSubscriberListNotifierProvider = AsyncNotifierProvider.family
    .autoDispose(PublisherSubscriberListNotifier.new);

class PublisherSubscriberListNotifier
    extends AsyncNotifier<PaginationState<SnPublisherSubscriber>>
    with AsyncPaginationController<SnPublisherSubscriber> {
  static const int pageSize = 20;

  final String arg;
  PublisherSubscriberListNotifier(this.arg);

  @override
  FutureOr<PaginationState<SnPublisherSubscriber>> build() async {
    final items = await fetch();
    return PaginationState(
      items: items,
      isLoading: false,
      isReloading: false,
      totalCount: totalCount,
      hasMore: hasMore,
      cursor: cursor,
    );
  }

  @override
  Future<List<SnPublisherSubscriber>> fetch() async {
    final apiClient = ref.read(apiClientProvider);

    final response = await apiClient.get(
      '/sphere/publishers/$arg/subscribers',
      queryParameters: {'offset': fetchedCount.toString(), 'take': pageSize},
    );

    totalCount = int.parse(response.headers.value('X-Total') ?? '0');
    final subscribers = response.data
        .map((e) => SnPublisherSubscriber.fromJson(e))
        .cast<SnPublisherSubscriber>()
        .toList();

    return subscribers;
  }
}

@riverpod
Future<void> publisherAddSubscriber(
  Ref ref,
  String publisherName,
  String accountId,
) async {
  final apiClient = ref.watch(apiClientProvider);
  await apiClient.post(
    '/sphere/publishers/$publisherName/subscribers/$accountId',
  );
}

@riverpod
Future<void> publisherRemoveSubscriber(
  Ref ref,
  String publisherName,
  String accountId,
) async {
  final apiClient = ref.watch(apiClientProvider);
  await apiClient.delete(
    '/sphere/publishers/$publisherName/subscribers/$accountId',
  );
}

@RoutePage()
class CreatorHubListScreen extends StatelessWidget {
  const CreatorHubListScreen({super.key});

  @override
  Widget build(BuildContext context) {
    if (isWideScreen(context)) return const SizedBox.shrink();
    return const CreatorHubContentWidget();
  }
}

final publisherMemberListNotifierProvider = AsyncNotifierProvider.family
    .autoDispose(PublisherMemberListNotifier.new);

class PublisherMemberListNotifier
    extends AsyncNotifier<PaginationState<SnPublisherMember>>
    with AsyncPaginationController<SnPublisherMember> {
  static const int pageSize = 20;

  final String arg;
  PublisherMemberListNotifier(this.arg);

  @override
  FutureOr<PaginationState<SnPublisherMember>> build() async {
    final items = await fetch();
    return PaginationState(
      items: items,
      isLoading: false,
      isReloading: false,
      totalCount: totalCount,
      hasMore: hasMore,
      cursor: cursor,
    );
  }

  @override
  Future<List<SnPublisherMember>> fetch() async {
    final apiClient = ref.read(apiClientProvider);

    final response = await apiClient.get(
      '/sphere/publishers/$arg/members',
      queryParameters: {'offset': fetchedCount.toString(), 'take': pageSize},
    );

    totalCount = int.parse(response.headers.value('X-Total') ?? '0');
    final members = response.data
        .map((e) => SnPublisherMember.fromJson(_publisherMemberJson(e)))
        .cast<SnPublisherMember>()
        .toList();

    return members;
  }
}

class PublisherSelector extends StatelessWidget {
  final SnPublisher? currentPublisher;
  final List<DropdownItem<SnPublisher?>> publishersMenu;
  final ValueChanged<SnPublisher?>? onChanged;
  final bool isReadOnly;

  const PublisherSelector({
    super.key,
    required this.currentPublisher,
    required this.publishersMenu,
    this.onChanged,
    this.isReadOnly = false,
  });

  @override
  Widget build(BuildContext context) {
    if (isReadOnly) {
      return ProfilePictureWidget(
        radius: 16,
        file: currentPublisher?.picture,
        fallbackName: currentPublisher?.nick,
        borderRadius: currentPublisher?.type == 0 ? null : 12,
      ).center().padding(right: 8);
    }

    // Ensure the selected value is valid
    final currentValue = currentPublisher;
    final isValueValid =
        currentValue != null &&
        publishersMenu.any((item) => item.value?.id == currentValue.id);

    return DropdownButtonHideUnderline(
      child: DropdownButton2<SnPublisher?>(
        underline: const SizedBox.shrink(),
        // Keep the dropdown interactive even when nothing is selected.
        // The first menu entry clears the current selection.
        valueListenable: ValueNotifier<SnPublisher?>(
          isValueValid ? currentValue : null,
        ),
        customButton: Container(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
          decoration: BoxDecoration(
            color: Theme.of(context).colorScheme.surfaceContainerHighest,
            borderRadius: const BorderRadius.all(Radius.circular(20)),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 6,
            children: [
              ProfilePictureWidget(
                radius: 10,
                file: isValueValid ? currentValue.picture : null,
                fallbackName: isValueValid ? currentValue.nick : null,
                borderRadius: isValueValid && currentValue.type != 0
                    ? 12
                    : null,
              ),
              Flexible(
                child: Text(
                  isValueValid ? currentValue.nick : 'selectPublisher'.tr(),
                  style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w500,
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              Icon(
                Symbols.keyboard_arrow_down,
                size: 16,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ],
          ),
        ),
        items: publishersMenu,
        onChanged: onChanged,
        isDense: true,
        buttonStyleData: const ButtonStyleData(
          padding: EdgeInsets.zero,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.all(Radius.circular(16)),
          ),
        ),
        dropdownStyleData: DropdownStyleData(
          maxHeight: 300,
          width: 240,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(12),
            color: Theme.of(context).colorScheme.surfaceContainer,
          ),
        ),
        menuItemStyleData: const MenuItemStyleData(
          padding: EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        ),
      ),
    );
  }
}

class _PublisherUnselectedWidget extends HookConsumerWidget {
  final ValueChanged<SnPublisher> onPublisherSelected;

  const _PublisherUnselectedWidget({required this.onPublisherSelected});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final publishers = ref.watch(publishersManagedProvider);
    final publisherInvites = ref.watch(publisherInvitesProvider);
    final publisherQuota = ref.watch(publisherQuotaInfoProvider);

    final hasPublishers = publishers.value?.isNotEmpty ?? false;
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final textTheme = theme.textTheme;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: SolSpace.md,
      children: [
        ?publisherQuota.whenOrNull(
          data: (data) => HookBuilder(
            builder: (context) {
              final isCollapsed = useState(true);
              final ratio = data.total <= 0
                  ? 0.0
                  : (data.used / data.total).clamp(0.0, 1.0);
              return _HubCard(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.end,
                      children: [
                        Text(
                          '${data.used}',
                          style: textTheme.headlineMedium?.copyWith(
                            fontWeight: FontWeight.w700,
                            letterSpacing: -0.5,
                          ),
                        ),
                        Padding(
                          padding: const EdgeInsets.only(bottom: 3),
                          child: Text(
                            ' / ${data.total}',
                            style: textTheme.titleMedium?.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                        const Spacer(),
                        IconButton(
                          onPressed: () =>
                              isCollapsed.value = !isCollapsed.value,
                          icon: const Icon(Symbols.info, size: 18),
                          visualDensity: VisualDensity.compact,
                        ),
                      ],
                    ),
                    Text(
                      'publisherQuotaSlotUsed'.tr(),
                      style: textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    if (!isCollapsed.value) ...[
                      const Gap(SolSpace.md),
                      Container(
                        padding: const EdgeInsets.all(SolSpace.md),
                        decoration: BoxDecoration(
                          color: scheme.surfaceContainer,
                          borderRadius: BorderRadius.circular(SolRadius.sm),
                        ),
                        child: Text(
                          'publisherQuotaInfoHint'.tr(),
                          style: textTheme.bodySmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                    ],
                    const Gap(SolSpace.md),
                    ClipRRect(
                      borderRadius: BorderRadius.circular(SolRadius.pill),
                      child: LinearProgressIndicator(
                        value: ratio,
                        minHeight: 8,
                      ),
                    ),
                  ],
                ),
              );
            },
          ),
        ),
        if (!hasPublishers)
          _HubCard(
            padding: const EdgeInsets.symmetric(
              horizontal: SolSpace.xxl,
              vertical: 28,
            ),
            child: Column(
              children: [
                if (publishers.isLoading)
                  const Padding(
                    padding: EdgeInsets.symmetric(vertical: SolSpace.md),
                    child: ConfuseSpinner(),
                  )
                else ...[
                  Icon(
                    Symbols.info,
                    fill: 1,
                    size: 32,
                    color: scheme.onSurfaceVariant,
                  ),
                  const Gap(SolSpace.md),
                  Text(
                    'creatorHubUnselectedHint'.tr(),
                    textAlign: TextAlign.center,
                    style: textTheme.bodyLarge?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
          )
        else
          SegmentedListSection(
            children: [
              for (final publisher in publishers.value ?? const <SnPublisher>[])
                ListTile(
                  leading: ProfilePictureWidget(
                    file: publisher.picture,
                    fallbackName: publisher.nick,
                    borderRadius: publisher.type == 0 ? null : 12,
                  ),
                  title: Text(publisher.nick),
                  subtitle: Text('@${publisher.name}'),
                  onTap: () => onPublisherSelected(publisher),
                ),
            ],
          ),
        SegmentedListSection(
          children: [
            ListTile(
              leading: const CircleAvatar(child: Icon(Symbols.mail)),
              title: Text('publisherCollabInvitation').tr(),
              subtitle: Text(
                'publisherCollabInvitationCount',
              ).plural(publisherInvites.value?.length ?? 0),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () {
                showModalBottomSheet(
                  context: context,
                  isScrollControlled: true,
                  builder: (_) => const _PublisherInviteSheet(),
                );
              },
            ),
            ListTile(
              leading: const CircleAvatar(child: Icon(Symbols.add)),
              title: Text('createPublisher').tr(),
              subtitle: Text('createPublisherHint').tr(),
              trailing: const Icon(Symbols.chevron_right),
              onTap: () {
                showModalBottomSheet(
                  context: context,
                  isScrollControlled: true,
                  builder: (context) => const NewPublisherScreen(),
                ).then((value) {
                  if (value != null) {
                    ref.invalidate(publishersManagedProvider);
                  }
                });
              },
            ),
          ],
        ),
      ],
    );
  }
}

// Extracted widget for the Creator Hub content
class CreatorHubContentWidget extends HookConsumerWidget {
  const CreatorHubContentWidget({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final publishers = ref.watch(publishersManagedProvider);
    final currentPublisher = useState<SnPublisher?>(null);

    void updatePublisher() {
      showModalBottomSheet(
        context: context,
        isScrollControlled: true,
        builder: (context) =>
            EditPublisherScreen(name: currentPublisher.value!.name),
      ).then((value) async {
        if (value == null) return;
        final data = await ref.refresh(publishersManagedProvider.future);
        currentPublisher.value = data
            .where((e) => e.id == currentPublisher.value!.id)
            .firstOrNull;
      });
    }

    void deletePublisher() {
      showConfirmAlert(
        'deletePublisherHint'.tr(),
        'deletePublisher'.tr(),
        isDanger: true,
      ).then((confirm) {
        if (confirm) {
          final client = ref.watch(apiClientProvider);
          client.delete('/sphere/publishers/${currentPublisher.value!.name}');
          ref.invalidate(publishersManagedProvider);
          currentPublisher.value = null;
        }
      });
    }

    void leavePublisher() {
      final name = currentPublisher.value?.name;
      if (name == null) return;
      showConfirmAlert(
        'leavePublisherHint'.tr(),
        'leavePublisher'.tr(),
        isDanger: true,
      ).then((confirm) async {
        if (confirm != true) return;
        try {
          final client = ref.read(apiClientProvider);
          await client.delete('/sphere/publishers/$name/members/me');
          ref.invalidate(publishersManagedProvider);
          ref.invalidate(publisherIdentityProvider(name));
          currentPublisher.value = null;
        } catch (err) {
          showErrorAlert(err);
        }
      });
    }

    final List<DropdownItem<SnPublisher?>> publishersMenu = publishers.when(
      data: (data) =>
          data
              .map(
                (item) => DropdownItem<SnPublisher?>(
                  height: 64,
                  value: item,
                  child: ListTile(
                    minTileHeight: 48,
                    dense: true,
                    leading: ProfilePictureWidget(
                      radius: 16,
                      file: item.picture,
                      fallbackName: item.nick,
                      borderRadius: item.type == 0 ? null : 12,
                    ),
                    title: Text(item.nick),
                    subtitle: Text('@${item.name}'),
                    trailing: currentPublisher.value?.id == item.id
                        ? const Icon(Icons.check)
                        : null,
                    contentPadding: const EdgeInsets.symmetric(horizontal: 8),
                  ),
                ),
              )
              .toList()
            ..insert(
              0,
              DropdownItem<SnPublisher?>(
                height: 64,
                value: null,
                child: ListTile(
                  dense: true,
                  minTileHeight: 48,
                  leading: Icon(Symbols.close),
                  title: Text('clearSelection').tr(),
                ),
              ),
            ),
      loading: () => [],
      error: (_, _) => [],
    );

    final publisherStats = ref.watch(
      publisherStatsProvider(currentPublisher.value?.name),
    );

    final publisherHeatmap = ref.watch(
      publisherHeatmapProvider(currentPublisher.value?.name),
    );

    final publisherRatingOverview = ref.watch(
      publisherRatingOverviewProvider(currentPublisher.value?.name),
    );

    final publisherFeatures = ref.watch(
      publisherFeaturesProvider(currentPublisher.value?.name),
    );

    final publisherContentStats = ref.watch(
      publisherContentStatsProvider(currentPublisher.value?.name),
    );

    final publisherIdentity = currentPublisher.value != null
        ? ref.watch(publisherIdentityProvider(currentPublisher.value!.name))
        : null;
    // Only treat as owner once membership is loaded; avoid flashing Leave for owners.
    final membershipRole = publisherIdentity?.asData?.value?.role;
    final isOwner = membershipRole != null && membershipRole >= 100;
    final canLeave = membershipRole != null && membershipRole < 100;

    Widget buildNavigationWidget() {
      final leftItems = [
        ListTile(
          title: Text('stickers').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.ar_stickers, size: 22),
          onTap: () {
            context.router.push(
              CreatorStickerListRoute(pubName: currentPublisher.value!.name),
            );
          },
        ),
        ListTile(
          title: Text('posts').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.sticky_note_2, size: 22),
          onTap: () {
            context.router.push(
              CreatorPostListRoute(pubName: currentPublisher.value!.name),
            );
          },
        ),
        ListTile(
          title: Text('collections').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.collections, size: 22),
          onTap: () {
            context.router.push(
              CreatorPostCollectionsRoute(
                pubName: currentPublisher.value!.name,
              ),
            );
          },
        ),
        ListTile(
          title: Text('surveys').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.poll, size: 22),
          onTap: () {
            context.router.push(
              CreatorSurveyListRoute(pubName: currentPublisher.value!.name),
            );
          },
        ),
        ListTile(
          title: Text('publisherTags'.tr()),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.label, size: 22),
          onTap: () {
            context.router.push(
              CreatorTagManageRoute(pubName: currentPublisher.value!.name),
            );
          },
        ),
      ];

      final rightItems = [
        ListTile(
          title: Text('publisherMembers').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.group, size: 22),
          onTap: () {
            showModalBottomSheet(
              isScrollControlled: true,
              context: context,
              builder: (context) => _PublisherMemberListSheet(
                publisherUname: currentPublisher.value!.name,
              ),
            );
          },
        ),
        ListTile(
          title: Text('publisherSubscribers').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.person_add, size: 22),
          onTap: () {
            showModalBottomSheet(
              isScrollControlled: true,
              context: context,
              builder: (context) => _PublisherSubscriberSheet(
                publisherUname: currentPublisher.value!.name,
                followRequiresApproval:
                    publisherFeatures.value?['followRequiresApproval'] ?? false,
              ),
            );
          },
        ),
        ExpansionTile(
          shape: const Border(),
          collapsedShape: const Border(),
          title: Text('publisherFeatures').tr(),
          leading: const Icon(Symbols.flag, size: 22),
          tilePadding: const EdgeInsets.only(
            left: SolSpace.lg,
            right: SolSpace.xxl,
          ),
          dense: true,
          visualDensity: VisualDensity.compact,
          minTileHeight: 42,
          children: [
            ...publisherFeatures.when(
              data: (data) {
                return publisherFeatureFlags.map((flag) {
                  final isEnabled = data[flag] ?? false;
                  final keyPrefix =
                      'publisherFeature${flag[0].toUpperCase()}${flag.substring(1)}';
                  return ListTile(
                    minTileHeight: 48,
                    contentPadding: const EdgeInsets.symmetric(horizontal: 16),
                    leading: Icon(
                      Symbols.circle,
                      color: isEnabled ? Colors.green : Colors.red,
                      fill: 1,
                      size: 16,
                    ).padding(left: 2, top: 4),
                    title: Text(keyPrefix).tr(),
                    subtitle: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('${keyPrefix}Description').tr(),
                        if (!isEnabled) Text('${keyPrefix}Hint').tr().bold(),
                      ],
                    ),
                    trailing: Switch(
                      value: isEnabled,
                      onChanged: (value) async {
                        try {
                          if (value) {
                            await enablePublisherFeature(
                              ref,
                              currentPublisher.value!.name,
                              flag,
                            );
                          } else {
                            await disablePublisherFeature(
                              ref,
                              currentPublisher.value!.name,
                              flag,
                            );
                          }
                        } catch (err) {
                          showErrorAlert(err);
                        }
                      },
                    ),
                    isThreeLine: true,
                  );
                }).toList();
              },
              error: (_, _) => [],
              loading: () => [],
            ),
          ],
        ),
        ListTile(
          title: Text('editPublisher').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.edit, size: 22),
          onTap: updatePublisher,
        ),
        ListTile(
          title: Text('publisherFediverse').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.public, size: 22),
          onTap: () {
            showModalBottomSheet(
              isScrollControlled: true,
              context: context,
              builder: (context) => _PublisherFediverseSheet(
                publisherUname: currentPublisher.value!.name,
              ),
            );
          },
        ),
        ListTile(
          title: Text('verifiedDomains').tr(),
          trailing: const Icon(Symbols.chevron_right),
          leading: const Icon(Symbols.domain, size: 22),
          onTap: () {
            context.router.push(
              CreatorDomainManageRoute(pubName: currentPublisher.value!.name),
            );
          },
        ),
        if (isOwner)
          ListTile(
            title: Text('deletePublisher').tr(),
            trailing: const Icon(Symbols.chevron_right),
            leading: const Icon(Symbols.delete, size: 22),
            onTap: deletePublisher,
          )
        else if (canLeave)
          ListTile(
            title: Text('leavePublisher').tr(),
            trailing: const Icon(Symbols.chevron_right),
            leading: const Icon(Symbols.logout, size: 22),
            onTap: leavePublisher,
          ),
      ];

      return Column(
        spacing: SolSpace.lg,
        children: [
          SegmentedListSection(children: leftItems),
          SegmentedListSection(children: rightItems),
        ],
      );
    }

    // The pill's band, reserved by the body below so its first card starts
    // under the capsule. Read from this context, which sits outside the
    // scaffold: on the narrow tab shell it is the status-bar inset, and on the
    // wide layout the shell's `SafeArea` has already spent it, leaving 0.
    final statusTop = MediaQuery.paddingOf(context).top;
    // The list sliding under the pill is what drives its glass; at rest the
    // capsule is invisible and the page is just its content.
    final fade = useValueNotifier(0.0);

    return AppScaffold(
      isNoBackground: true,
      // The cards run the full height of the pane and the bar floats its glass
      // over the top of them, instead of a solid band eating into the page.
      appBarOverContent: true,
      appBar: PillAppBar(
        fade: fade,
        statusTop: statusTop,
        child: Row(
          children: [
            const SolDrawerButton(),
            const Gap(SolSpace.sm),
            // Same placement as the other root tabs: the title takes the brand
            // slot and the publisher picker stays flush right.
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'creatorHub',
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ).tr(),
              ),
            ),
            PublisherSelector(
              currentPublisher: currentPublisher.value,
              publishersMenu: publishersMenu,
              onChanged: (value) {
                // Close all nested routes when switching publishers
                context.router.navigate(const CreatorHubListRoute());
                currentPublisher.value = value;
              },
            ),
          ],
        ),
      ),
      body: publisherStats.when(
        data: (stats) => NotificationListener<ScrollNotification>(
          onNotification: (notification) => updatePillFade(notification, fade),
          child: SingleChildScrollView(
            // The pill floats over the page rather than occupying a row of its
            // own, so its band is reserved as leading padding: the first card
            // starts below the capsule and travels up underneath the glass.
            //
            // The tab shell floats the NavigationBar over the page
            // (`extendBody`), so reserve its height too or the last card ends
            // up underneath the bar.
            padding: EdgeInsets.only(
              top: statusTop + kPillAppBarHeight + SolSpace.lg,
              bottom: 24 + MediaQuery.paddingOf(context).bottom,
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: SolSpace.lg),
              child: currentPublisher.value == null
                  ? ConstrainedBox(
                      constraints: BoxConstraints(maxWidth: 640),
                      child: _PublisherUnselectedWidget(
                        onPublisherSelected: (publisher) {
                          currentPublisher.value = publisher;
                        },
                      ),
                    ).center()
                  : Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      spacing: SolSpace.lg,
                      children: [
                        if (stats != null)
                          _PublisherStatsWidget(
                            stats: stats,
                            heatmap: publisherHeatmap.value,
                          ),
                        if (publisherContentStats.value != null)
                          _PublisherContentStatsWidget(
                            stats: publisherContentStats.value!,
                          ),
                        if (publisherRatingOverview.value != null)
                          _buildRatingCardStatic(
                            context,
                            publisherRatingOverview.value!,
                          ),
                        buildNavigationWidget(),
                      ],
                    ),
            ),
          ),
        ),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (_, _) => const SizedBox.shrink(),
      ),
    );
  }
}

@RoutePage()
class CreatorHubScreen extends HookConsumerWidget {
  const CreatorHubScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isWide = isWideScreen(context);

    return AppBackground(
      isRoot: true,
      child: isWide
          ? SafeArea(
              child: Row(
                children: [
                  Flexible(
                    flex: 2,
                    child: ClipRRect(
                      borderRadius: const BorderRadius.all(Radius.circular(8)),
                      child: const CreatorHubContentWidget(),
                    ).padding(left: 16),
                  ),
                  const Gap(8),
                  Flexible(
                    flex: 3,
                    child: ClipRRect(
                      borderRadius: const BorderRadius.only(
                        topLeft: Radius.circular(SolRadius.card),
                        topRight: Radius.circular(SolRadius.card),
                      ),
                      child: AutoRouter(
                        builder: (context, child) {
                          return Card(
                            color: Theme.of(
                              context,
                            ).colorScheme.surfaceContainerLowest,
                            margin: .zero,
                            shape: RoundedRectangleBorder(
                              borderRadius: const BorderRadius.only(
                                topLeft: Radius.circular(SolRadius.card),
                                topRight: Radius.circular(SolRadius.card),
                              ),
                            ),
                            child: child,
                          );
                        },
                      ).padding(top: 16),
                    ),
                  ),
                ],
              ),
            )
          : const AutoRouter(),
    );
  }
}

class _HubCard extends StatelessWidget {
  final Widget child;
  final EdgeInsetsGeometry padding;

  const _HubCard({
    required this.child,
    this.padding = const EdgeInsets.all(SolSpace.card),
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Card(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: scheme.surfaceContainerLow,
      shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
      clipBehavior: Clip.antiAlias,
      child: Padding(padding: padding, child: child),
    );
  }
}

typedef _MetricEntry = ({IconData icon, String label, String value});

class _MetricTile extends StatelessWidget {
  final _MetricEntry metric;

  const _MetricTile({required this.metric});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      height: 96,
      padding: const EdgeInsets.all(SolSpace.lg),
      decoration: BoxDecoration(
        color: scheme.surfaceContainer,
        borderRadius: BorderRadius.circular(SolRadius.md),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Row(
            children: [
              Icon(metric.icon, size: 18, color: scheme.primary),
              const Gap(SolSpace.sm),
              Expanded(
                child: Text(
                  metric.label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
            ],
          ),
          Text(
            metric.value,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.headlineSmall?.copyWith(
              fontWeight: FontWeight.w700,
              letterSpacing: -0.5,
            ),
          ),
        ],
      ),
    );
  }
}

class _MetricGrid extends StatelessWidget {
  final List<_MetricEntry> metrics;

  const _MetricGrid({required this.metrics});

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final columns = constraints.maxWidth >= 480 ? 3 : 2;
        final rows = <List<_MetricEntry>>[
          for (var i = 0; i < metrics.length; i += columns)
            metrics.sublist(
              i,
              i + columns > metrics.length ? metrics.length : i + columns,
            ),
        ];
        return Column(
          spacing: SolSpace.sm,
          children: [
            for (final row in rows)
              Row(
                spacing: SolSpace.sm,
                children: [
                  for (final metric in row)
                    Expanded(child: _MetricTile(metric: metric)),
                ],
              ),
          ],
        );
      },
    );
  }
}

class _PublisherStatsWidget extends StatelessWidget {
  final SnPublisherStats stats;
  final SnHeatmap? heatmap;

  const _PublisherStatsWidget({required this.stats, this.heatmap});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: SolSpace.md,
      children: [
        _HubCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'creatorHubOverview'.tr(),
                style: theme.textTheme.titleMedium?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              const Gap(SolSpace.md),
              _MetricGrid(
                metrics: [
                  (
                    icon: Symbols.article,
                    label: 'postsCreatedCount'.tr(),
                    value: '${stats.postsCreated}',
                  ),
                  (
                    icon: Symbols.ar_stickers,
                    label: 'stickerPacksCreatedCount'.tr(),
                    value: '${stats.stickerPacksCreated}',
                  ),
                  (
                    icon: Symbols.sticker_rounded,
                    label: 'stickersCreatedCount'.tr(),
                    value: '${stats.stickersCreated}',
                  ),
                  (
                    icon: Symbols.thumb_up,
                    label: 'upvoteReceived'.tr(),
                    value: '${stats.upvoteReceived}',
                  ),
                  (
                    icon: Symbols.thumb_down,
                    label: 'downvoteReceived'.tr(),
                    value: '${stats.downvoteReceived}',
                  ),
                ],
              ),
            ],
          ),
        ),
        if (heatmap != null)
          ActivityHeatmapWidget(heatmap: heatmap!, forceDense: true),
      ],
    );
  }
}

class _PublisherContentStatsWidget extends StatelessWidget {
  final PublisherContentStats stats;

  const _PublisherContentStatsWidget({required this.stats});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final metrics = <_MetricEntry>[
      (
        icon: Symbols.article,
        label: 'publisherContentStatsPosts'.tr(),
        value: '${stats.postsCount}',
      ),
      (
        icon: Symbols.text_fields,
        label: 'publisherContentStatsWords'.tr(),
        value: '${stats.wordsCount}',
      ),
      (
        icon: Symbols.attach_file,
        label: 'publisherContentStatsAttachments'.tr(),
        value: '${stats.attachmentsCount}',
      ),
      (
        icon: Symbols.calendar_month,
        label: 'publisherContentStatsDaysPosted'.tr(),
        value: '${stats.daysPostedCount}',
      ),
      (
        icon: Symbols.local_fire_department,
        label: 'publisherContentStatsLongestStreak'.tr(),
        value: '${stats.longestStreakDays}',
      ),
    ];
    return _HubCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            'publisherContentStats'.tr(),
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const Gap(SolSpace.md),
          _MetricGrid(metrics: metrics),
          if (stats.firstPostedAt != null || stats.lastPostedAt != null) ...[
            const Gap(SolSpace.md),
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (stats.firstPostedAt != null)
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'publisherContentStatsFirstPosted'.tr(),
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        const Gap(2),
                        Text(
                          stats.firstPostedAt!.formatSystem(),
                          style: theme.textTheme.bodyMedium,
                        ),
                      ],
                    ),
                  ),
                if (stats.firstPostedAt != null && stats.lastPostedAt != null)
                  const Gap(SolSpace.md),
                if (stats.lastPostedAt != null)
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.end,
                      children: [
                        Text(
                          'publisherContentStatsLastPosted'.tr(),
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        const Gap(2),
                        Text(
                          stats.lastPostedAt!.formatSystem(),
                          textAlign: TextAlign.end,
                          style: theme.textTheme.bodyMedium,
                        ),
                      ],
                    ),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

Widget _buildRatingCardStatic(
  BuildContext context,
  SnPublisherRatingOverview overview,
) {
  final theme = Theme.of(context);
  final textColor = switch (overview.grade) {
    'S++' => theme.colorScheme.tertiary,
    'S+' => theme.colorScheme.tertiary,
    'S' => theme.colorScheme.primary,
    'A++' => theme.colorScheme.primary,
    'A+' => theme.colorScheme.primary,
    'A' => theme.colorScheme.primary,
    'A-' => theme.colorScheme.primary,
    'B+' => theme.colorScheme.secondary,
    'B' => theme.colorScheme.secondary,
    'C' => theme.colorScheme.onSurfaceVariant,
    'D' => theme.colorScheme.error,
    _ => theme.colorScheme.onSurfaceVariant,
  };
  final bgColor = switch (overview.grade) {
    'S++' => theme.colorScheme.tertiaryContainer,
    'S+' => theme.colorScheme.tertiaryContainer,
    'S' => theme.colorScheme.primaryContainer,
    'A++' => theme.colorScheme.primaryContainer,
    'A+' => theme.colorScheme.primaryContainer,
    'A' => theme.colorScheme.primaryContainer,
    'A-' => theme.colorScheme.primaryContainer,
    'B+' => theme.colorScheme.secondaryContainer,
    'B' => theme.colorScheme.secondaryContainer,
    'C' => theme.colorScheme.surfaceContainer,
    'D' => theme.colorScheme.errorContainer,
    _ => theme.colorScheme.surfaceContainer,
  };

  return Card(
    margin: EdgeInsets.zero,
    elevation: 0,
    color: bgColor,
    shape: const RoundedRectangleBorder(borderRadius: SolRadius.cardRadius),
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: () {
        showModalBottomSheet(
          isScrollControlled: true,
          context: context,
          builder: (context) => const PublisherLeaderboardSheet(),
        );
      },
      child: Padding(
        padding: const EdgeInsets.all(SolSpace.card),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Row(
                    children: [
                      Icon(
                        switch (overview.grade) {
                          'S++' => Symbols.emoji_events,
                          'S+' => Symbols.emoji_events,
                          'S' => Symbols.star,
                          'A++' => Symbols.trending_up,
                          'A+' => Symbols.trending_up,
                          'A' => Symbols.trending_up,
                          'A-' => Symbols.trending_up,
                          'B+' => Symbols.thumb_up,
                          'B' => Symbols.thumb_up,
                          'C' => Symbols.remove,
                          'D' => Symbols.trending_down,
                          _ => Symbols.remove,
                        },
                        color: textColor,
                        size: 24,
                      ),
                      const Gap(SolSpace.sm),
                      Text(
                        overview.grade,
                        style: theme.textTheme.headlineSmall?.copyWith(
                          fontWeight: FontWeight.bold,
                          color: textColor,
                        ),
                      ),
                    ],
                  ),
                  const Gap(SolSpace.sm),
                  Text(
                    'ratingTooltip'.tr(
                      args: [overview.rating.toStringAsFixed(1)],
                    ),
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: textColor.withValues(alpha: 0.8),
                    ),
                  ),
                ],
              ),
            ),
            const Gap(SolSpace.md),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Text(
                  _formatRatingStatic(overview.rating),
                  style: theme.textTheme.displaySmall?.copyWith(
                    fontWeight: FontWeight.bold,
                    color: textColor,
                  ),
                ),
                const Gap(SolSpace.xs),
                Text(
                  'ratingRank'.tr(args: ['${overview.rank}']),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: textColor.withValues(alpha: 0.8),
                  ),
                ),
                Text(
                  'ratingPercentile'.tr(
                    args: [overview.percentile.toStringAsFixed(1)],
                  ),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: textColor.withValues(alpha: 0.8),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    ),
  );
}

String _formatRatingStatic(double rating) {
  if (rating >= 1000000) {
    return '${(rating / 1000000).toStringAsFixed(1)}M';
  } else if (rating >= 1000) {
    return '${(rating / 1000).toStringAsFixed(1)}K';
  }
  return rating.toStringAsFixed(0);
}

class PublisherMemberState {
  final List<SnPublisherMember> members;
  final bool isLoading;
  final int total;
  final String? error;

  const PublisherMemberState({
    required this.members,
    required this.isLoading,
    required this.total,
    this.error,
  });

  PublisherMemberState copyWith({
    List<SnPublisherMember>? members,
    bool? isLoading,
    int? total,
    String? error,
  }) {
    return PublisherMemberState(
      members: members ?? this.members,
      isLoading: isLoading ?? this.isLoading,
      total: total ?? this.total,
      error: error ?? this.error,
    );
  }
}

class _PublisherMemberListSheet extends HookConsumerWidget {
  final String publisherUname;
  const _PublisherMemberListSheet({required this.publisherUname});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final publisherIdentity = ref.watch(
      publisherIdentityProvider(publisherUname),
    );
    final memberListProvider = publisherMemberListNotifierProvider(
      publisherUname,
    );
    final memberListState = ref.watch(memberListProvider);
    final memberNotifier = ref.read(memberListProvider.notifier);

    Future<void> invitePerson() async {
      final result = await showModalBottomSheet(
        useRootNavigator: true,
        isScrollControlled: true,
        context: context,
        builder: (context) => const AccountPickerSheet(),
      );
      if (result == null) return;
      try {
        final apiClient = ref.watch(apiClientProvider);
        await apiClient.post(
          '/sphere/publishers/invites/$publisherUname',
          data: {'related_user_id': result.id, 'role': 0},
        );
        memberNotifier.refresh();
      } catch (err) {
        showErrorAlert(err);
      }
    }

    return SheetScaffold(
      title: Row(
        children: [
          Flexible(child: Text('publisherMembers'.tr())),
          const Gap(8),
          Text(
            '${memberListState.value?.totalCount ?? 0}',
            style: Theme.of(context).textTheme.labelMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
      actions: [
        IconButton(
          icon: const Icon(Symbols.person_add),
          onPressed: invitePerson,
          style: IconButton.styleFrom(minimumSize: const Size(36, 36)),
        ),
        IconButton(
          icon: const Icon(Symbols.refresh),
          onPressed: () => memberNotifier.refresh(),
        ),
      ],
      child: PaginationList(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
        spacing: 8,
        provider: memberListProvider,
        notifier: memberListProvider.notifier,
        itemBuilder: (context, index, member) {
          final scheme = Theme.of(context).colorScheme;
          return Material(
            color: scheme.surfaceContainer,
            borderRadius: BorderRadius.circular(SolRadius.md),
            clipBehavior: Clip.antiAlias,
            child: ListTile(
              contentPadding: const EdgeInsets.only(left: 16, right: 12),
              leading: ProfilePictureWidget(
                file: member.account!.profile.picture,
                fallbackName: member.account!.nick,
              ),
              title: Row(
                spacing: 6,
                children: [
                  Flexible(child: Text(member.account!.nick)),
                  if (member.joinedAt == null)
                    const Icon(Symbols.pending_actions, size: 20),
                ],
              ),
              subtitle: Row(
                children: [
                  Text(
                    member.role >= 100
                        ? 'permissionOwner'
                        : member.role >= 50
                        ? 'permissionModerator'
                        : 'permissionMember',
                  ).tr(),
                  Text('·').bold().padding(horizontal: 6),
                  Expanded(child: Text("@${member.account!.name}")),
                ],
              ),
              trailing: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if ((publisherIdentity.value?.role ?? 0) >= 50)
                    IconButton(
                      icon: const Icon(Symbols.edit),
                      onPressed: () {
                        showModalBottomSheet(
                          isScrollControlled: true,
                          context: context,
                          builder: (context) => _PublisherMemberRoleSheet(
                            publisherUname: publisherUname,
                            member: member,
                          ),
                        ).then((value) {
                          if (value != null) {
                            memberNotifier.refresh();
                          }
                        });
                      },
                    ),
                  if ((publisherIdentity.value?.role ?? 0) >= 50)
                    IconButton(
                      icon: const Icon(Symbols.delete),
                      onPressed: () {
                        showConfirmAlert(
                          'removePublisherMemberHint'.tr(),
                          'removePublisherMember'.tr(),
                        ).then((confirm) async {
                          if (confirm != true) return;
                          try {
                            final apiClient = ref.watch(apiClientProvider);
                            await apiClient.delete(
                              '/sphere/publishers/$publisherUname/members/${member.accountId}',
                            );
                            memberNotifier.refresh();
                          } catch (err) {
                            showErrorAlert(err);
                          }
                        });
                      },
                    ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }
}

class _PublisherMemberRoleSheet extends HookConsumerWidget {
  final String publisherUname;
  final SnPublisherMember member;

  const _PublisherMemberRoleSheet({
    required this.publisherUname,
    required this.member,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final roleController = useTextEditingController(
      text: member.role.toString(),
    );

    return SheetScaffold(
      titleText: 'memberRoleEdit'.tr(args: [member.account?.name ?? '']),
      heightFactor: 0.5,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(24, 16, 24, 24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Autocomplete<int>(
              optionsBuilder: (TextEditingValue textEditingValue) {
                if (textEditingValue.text.isEmpty) {
                  return const [100, 50, 0];
                }
                final int? value = int.tryParse(textEditingValue.text);
                if (value == null) return const [100, 50, 0];
                return [100, 50, 0].where(
                  (option) => option.toString().contains(textEditingValue.text),
                );
              },
              onSelected: (int selection) {
                roleController.text = selection.toString();
              },
              fieldViewBuilder:
                  (context, controller, focusNode, onFieldSubmitted) {
                    return TextField(
                      controller: controller,
                      focusNode: focusNode,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: 'memberRole'.tr(),
                        helperText: 'memberRoleHint'.tr(),
                      ),
                      onTapOutside: (event) => focusNode.unfocus(),
                    );
                  },
            ),
            const Gap(16),
            FilledButton.icon(
              onPressed: () async {
                try {
                  final newRole = int.parse(roleController.text);
                  if (newRole < 0 || newRole > 100) {
                    throw 'memberRoleOutOfRange'.tr();
                  }

                  final apiClient = ref.read(apiClientProvider);
                  await apiClient.patch(
                    '/sphere/publishers/$publisherUname/members/${member.accountId}/role',
                    data: newRole,
                  );

                  if (context.mounted) Navigator.pop(context, true);
                } catch (err) {
                  showErrorAlert(err);
                }
              },
              icon: const Icon(Symbols.save),
              label: const Text('saveChanges').tr(),
            ),
          ],
        ),
      ),
    );
  }
}

class _PublisherInviteSheet extends HookConsumerWidget {
  const _PublisherInviteSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final invites = ref.watch(publisherInvitesProvider);

    Future<void> acceptInvite(SnPublisherMember invite) async {
      try {
        final client = ref.read(apiClientProvider);
        await client.post(
          '/sphere/publishers/invites/${invite.publisher!.name}/accept',
        );
        ref.invalidate(publisherInvitesProvider);
        ref.invalidate(publishersManagedProvider);
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> declineInvite(SnPublisherMember invite) async {
      try {
        final client = ref.read(apiClientProvider);
        await client.post(
          '/sphere/publishers/invites/${invite.publisher!.name}/decline',
        );
        ref.invalidate(publisherInvitesProvider);
      } catch (err) {
        showErrorAlert(err);
      }
    }

    return SheetScaffold(
      titleText: 'invites'.tr(),
      actions: [
        IconButton(
          icon: const Icon(Symbols.refresh),
          style: IconButton.styleFrom(minimumSize: const Size(36, 36)),
          onPressed: () {
            ref.invalidate(publisherInvitesProvider);
          },
        ),
      ],
      child: invites.when(
        data: (items) => items.isEmpty
            ? Center(
                child: Padding(
                  padding: const EdgeInsets.all(SolSpace.xxl),
                  child: Text(
                    'invitesEmpty'.tr(),
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              )
            : ListView.separated(
                shrinkWrap: true,
                padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
                itemCount: items.length,
                separatorBuilder: (_, _) => const Gap(SolSpace.sm),
                itemBuilder: (context, index) {
                  final invite = items[index];
                  return Material(
                    color: Theme.of(context).colorScheme.surfaceContainer,
                    borderRadius: BorderRadius.circular(SolRadius.md),
                    clipBehavior: Clip.antiAlias,
                    child: ListTile(
                      leading: ProfilePictureWidget(
                        file: invite.publisher!.picture,
                        fallbackName: invite.publisher!.nick,
                        borderRadius: invite.publisher!.type == 0 ? null : 12,
                        fallbackIcon: Symbols.group,
                      ),
                      title: Text(invite.publisher!.nick),
                      subtitle: Text(
                        invite.role >= 100
                            ? 'permissionOwner'
                            : invite.role >= 50
                            ? 'permissionModerator'
                            : 'permissionMember',
                      ).tr(),
                      trailing: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          IconButton(
                            icon: const Icon(Symbols.check),
                            onPressed: () => acceptInvite(invite),
                          ),
                          IconButton(
                            icon: const Icon(Symbols.close),
                            onPressed: () => declineInvite(invite),
                          ),
                        ],
                      ),
                    ),
                  );
                },
              ),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => ResponseErrorWidget(
          error: error,
          onRetry: () => ref.invalidate(publisherInvitesProvider),
        ),
      ),
    );
  }
}

class _PublisherFediverseSheet extends HookConsumerWidget {
  final String publisherUname;

  const _PublisherFediverseSheet({required this.publisherUname});

  static const actorTypes = [
    'Person',
    'Service',
    'Group',
    'Organization',
    'Application',
  ];

  static String actorTypeLabel(String type) => switch (type) {
    'Service' => 'publisherFediverseActorTypeService'.tr(),
    'Group' => 'publisherFediverseActorTypeGroup'.tr(),
    'Organization' => 'publisherFediverseActorTypeOrganization'.tr(),
    'Application' => 'publisherFediverseActorTypeApplication'.tr(),
    _ => 'publisherFediverseActorTypePerson'.tr(),
  };

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final actorStatus = ref.watch(publisherActorStatusProvider(publisherUname));
    final apiClient = ref.read(apiClientProvider);
    final isLoading = useState(false);

    final actor = actorStatus.value?.actor;
    // Local mirrors of the actor settings so the controls stay responsive while
    // the status provider refetches after a save.
    final actorType = useState<String?>(null);
    final isLocked = useState<bool?>(null);
    final isDiscoverable = useState<bool?>(null);

    useEffect(
      () {
        actorType.value = actor?.activitypub?.actorType ?? 'Person';
        isLocked.value = actor?.activitypub?.isLocked ?? false;
        isDiscoverable.value = actor?.activitypub?.isDiscoverable ?? true;
        return null;
      },
      [
        actor?.activitypub?.actorType,
        actor?.activitypub?.isLocked,
        actor?.activitypub?.isDiscoverable,
      ],
    );

    Future<void> saveActorSettings({
      String? nextActorType,
      bool? nextIsLocked,
      bool? nextIsDiscoverable,
    }) async {
      try {
        await apiClient.patch<Map<String, dynamic>>(
          '/sphere/publishers/$publisherUname/fediverse',
          data: {
            'actor_type': ?nextActorType,
            'is_locked': ?nextIsLocked,
            'is_discoverable': ?nextIsDiscoverable,
          },
        );
        ref.invalidate(publisherActorStatusProvider(publisherUname));
        if (context.mounted) {
          showSnackBar('publisherFediverseSettingsSaved'.tr());
        }
      } catch (err) {
        showErrorAlert(err);
        // Roll the optimistic update back to the last known server state.
        actorType.value = actor?.activitypub?.actorType ?? 'Person';
        isLocked.value = actor?.activitypub?.isLocked ?? false;
        isDiscoverable.value = actor?.activitypub?.isDiscoverable ?? true;
      }
    }

    Future<void> toggleActor() async {
      final currentStatus = actorStatus.value;
      if (currentStatus == null) return;

      final confirm = await showConfirmAlert(
        currentStatus.enabled
            ? 'publisherFediverseDisableConfirm'.tr()
            : 'publisherFediverseEnableConfirm'.tr(),
        currentStatus.enabled
            ? 'publisherFediverseDisabled'.tr()
            : 'publisherFediverseEnabled'.tr(),
        isDanger: !currentStatus.enabled,
      );
      if (confirm != true) return;

      try {
        isLoading.value = true;
        if (currentStatus.enabled) {
          await apiClient.delete(
            '/sphere/publishers/$publisherUname/fediverse',
          );
        } else {
          await apiClient.post('/sphere/publishers/$publisherUname/fediverse');
        }
        ref.invalidate(publisherActorStatusProvider(publisherUname));
        if (context.mounted) {
          Navigator.pop(context);
        }
      } catch (err) {
        showErrorAlert(err);
      } finally {
        isLoading.value = false;
      }
    }

    return SheetScaffold(
      titleText: 'publisherFediverse'.tr(),
      child: actorStatus.when(
        data: (status) => SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: SolSpace.md,
            children: [
              _HubCard(
                padding: EdgeInsets.zero,
                child: SwitchListTile(
                  value: status.enabled,
                  onChanged: isLoading.value ? null : (_) => toggleActor(),
                  title: Text(
                    status.enabled
                        ? 'publisherFediverseEnabled'.tr()
                        : 'publisherFediverseDisabled'.tr(),
                  ),
                  subtitle: Text(
                    status.enabled
                        ? 'publisherFediverseDisableHint'.tr()
                        : 'publisherFediverseEnableHint'.tr(),
                  ),
                  secondary: isLoading.value
                      ? const SizedBox(
                          width: 24,
                          height: 24,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Icon(
                          status.enabled
                              ? Icons.check_circle
                              : Icons.circle_outlined,
                          color: status.enabled ? Colors.green : Colors.grey,
                        ),
                ),
              ),
              if (status.enabled) ...[
                _HubCard(
                  padding: const EdgeInsets.symmetric(vertical: 8),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (status.actor != null)
                        ListTile(
                          leading: ActorPictureWidget(
                            actor: status.actor!,
                            radius: 24,
                          ),
                          title: Text(status.actor!.effectiveName),
                          subtitle: Text('@${status.actor!.handle}'),
                        ),
                      ListTile(
                        leading: const Icon(Symbols.link),
                        title: Text('publisherFediverseActorUri').tr(),
                        subtitle: Text(
                          status.actorUri ?? 'notAvailableShort'.tr(),
                        ),
                      ),
                      ListTile(
                        leading: const Icon(Symbols.group),
                        title: Text('publisherFediverseFollowerCount').tr(),
                        subtitle: Text(
                          status.followerCount > 0
                              ? status.followerCount.toString()
                              : 'publisherFediverseNoFollowers'.tr(),
                        ),
                      ),
                    ],
                  ),
                ),
                _HubCard(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(
                        children: [
                          const Icon(Symbols.tune, size: 20),
                          const Gap(SolSpace.sm),
                          Text(
                            'publisherFediverseSettings'.tr(),
                            style: Theme.of(context).textTheme.titleMedium
                                ?.copyWith(fontWeight: FontWeight.w600),
                          ),
                        ],
                      ),
                      const Gap(SolSpace.md),
                      DropdownButtonFormField<String>(
                        // FormField.initialValue only seeds the field on first
                        // build, so key it to the displayed value to keep the
                        // control authoritative when we roll back a failed save
                        // or the status provider refreshes.
                        key: ValueKey(actorType.value),
                        initialValue: actorType.value ?? 'Person',
                        decoration: InputDecoration(
                          labelText: 'publisherFediverseActorType'.tr(),
                          helperText: 'publisherFediverseActorTypeHint'.tr(),
                          prefixIcon: const Icon(Symbols.badge),
                        ),
                        items: [
                          for (final type in actorTypes)
                            DropdownMenuItem(
                              value: type,
                              child: Text(actorTypeLabel(type)),
                            ),
                        ],
                        onChanged: (value) {
                          if (value == null || value == actorType.value) {
                            return;
                          }
                          actorType.value = value;
                          saveActorSettings(nextActorType: value);
                        },
                      ),
                      const Gap(SolSpace.sm),
                      SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        secondary: const Icon(Symbols.lock),
                        title: Text('publisherFediverseLocked'.tr()),
                        subtitle: Text('publisherFediverseLockedHint'.tr()),
                        value: isLocked.value ?? false,
                        onChanged: (value) {
                          isLocked.value = value;
                          saveActorSettings(nextIsLocked: value);
                        },
                      ),
                      SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        secondary: const Icon(Symbols.search),
                        title: Text('publisherFediverseDiscoverable'.tr()),
                        subtitle: Text(
                          'publisherFediverseDiscoverableHint'.tr(),
                        ),
                        value: isDiscoverable.value ?? true,
                        onChanged: (value) {
                          isDiscoverable.value = value;
                          saveActorSettings(nextIsDiscoverable: value);
                        },
                      ),
                    ],
                  ),
                ),
              ],
              _HubCard(
                padding: EdgeInsets.zero,
                child: ExpansionTile(
                  shape: const Border(),
                  collapsedShape: const Border(),
                  leading: const Icon(Symbols.info),
                  title: Text('publisherFediverseWhatIs').tr(),
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                      child: Text('publisherFediverseAbout').tr(),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => ResponseErrorWidget(
          error: error,
          onRetry: () =>
              ref.invalidate(publisherActorStatusProvider(publisherUname)),
        ),
      ),
    );
  }
}

class _PublisherSubscriberSheet extends HookConsumerWidget {
  final String publisherUname;
  final bool followRequiresApproval;

  const _PublisherSubscriberSheet({
    required this.publisherUname,
    required this.followRequiresApproval,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // Pending requests are produced by either gate: the publisher feature flag
    // or the fediverse actor lock (ActivityPub manuallyApprovesFollowers). Show
    // the section when either is on, otherwise locked actors would queue
    // requests nobody can see or approve.
    final actorStatus = ref.watch(publisherActorStatusProvider(publisherUname));
    final requiresApproval =
        followRequiresApproval ||
        (actorStatus.value?.actor?.activitypub?.isLocked ?? false);
    final followRequests = requiresApproval
        ? ref.watch(publisherFollowRequestsProvider(publisherUname))
        : null;
    final subscriberListProvider = publisherSubscriberListNotifierProvider(
      publisherUname,
    );
    final subscriberListState = ref.watch(subscriberListProvider);
    final subscriberNotifier = ref.read(subscriberListProvider.notifier);
    final publisherIdentity = ref.watch(
      publisherIdentityProvider(publisherUname),
    );
    final apiClient = ref.read(apiClientProvider);

    Future<void> approveFollow(String requestId) async {
      try {
        await apiClient.post(
          '/sphere/publishers/$publisherUname/subscription/requests/$requestId/approve',
        );
        ref.invalidate(publisherFollowRequestsProvider(publisherUname));
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> rejectFollow(String requestId) async {
      final result = await showModalBottomSheet<String?>(
        context: context,
        isScrollControlled: true,
        builder: (context) => const _RejectFollowSheet(),
      );

      if (result == null) return;

      try {
        await apiClient.post(
          '/sphere/publishers/$publisherUname/subscription/requests/$requestId/reject',
          data: {'reason': result},
        );
        ref.invalidate(publisherFollowRequestsProvider(publisherUname));
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> addSubscriber() async {
      final result = await showModalBottomSheet(
        useRootNavigator: true,
        isScrollControlled: true,
        context: context,
        builder: (context) => const AccountPickerSheet(),
      );
      if (result == null) return;
      try {
        await apiClient.post(
          '/sphere/publishers/$publisherUname/subscribers/${result.id}',
        );
        subscriberNotifier.refresh();
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> removeSubscriber(String accountId) async {
      final confirm = await showConfirmAlert(
        'publisherRemoveSubscriberHint'.tr(),
        'publisherRemoveSubscriber'.tr(),
        isDanger: true,
      );
      if (confirm != true) return;
      try {
        await apiClient.delete(
          '/sphere/publishers/$publisherUname/subscribers/$accountId',
        );
        subscriberNotifier.refresh();
      } catch (err) {
        showErrorAlert(err);
      }
    }

    final isManager = (publisherIdentity.value?.role ?? 0) >= 50;

    return SheetScaffold(
      title: Row(
        children: [
          Flexible(child: Text('publisherSubscribers'.tr())),
          const Gap(8),
          Text(
            '${subscriberListState.value?.totalCount ?? 0}',
            style: Theme.of(context).textTheme.labelMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
      actions: [
        if (isManager)
          IconButton(
            icon: const Icon(Symbols.person_add),
            onPressed: addSubscriber,
            style: IconButton.styleFrom(minimumSize: const Size(36, 36)),
          ),
        IconButton(
          icon: const Icon(Symbols.refresh),
          onPressed: () {
            ref.invalidate(publisherFollowRequestsProvider(publisherUname));
            subscriberNotifier.refresh();
          },
        ),
      ],
      child: CustomScrollView(
        slivers: [
          if (followRequests != null) ...[
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
                child: Row(
                  children: [
                    const Icon(Symbols.person_add, size: 18),
                    const Gap(SolSpace.sm),
                    Text(
                      'publisherSubscribeRequests'.tr(),
                      style: Theme.of(context).textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ],
                ),
              ),
            ),
            followRequests.when(
              data: (requests) {
                final pending = requests
                    .where((r) => r.isPendingRequest)
                    .toList();
                if (pending.isEmpty) {
                  return SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                      child: Container(
                        padding: const EdgeInsets.all(SolSpace.lg),
                        decoration: BoxDecoration(
                          color: Theme.of(context).colorScheme.surfaceContainer,
                          borderRadius: BorderRadius.circular(SolRadius.md),
                        ),
                        child: Center(
                          child: Text(
                            'publisherSubscribeRequestsEmpty'.tr(),
                            style: Theme.of(context).textTheme.bodyMedium
                                ?.copyWith(
                                  color: Theme.of(
                                    context,
                                  ).colorScheme.onSurfaceVariant,
                                ),
                          ),
                        ),
                      ),
                    ),
                  );
                }
                return SliverList(
                  delegate: SliverChildBuilderDelegate((context, index) {
                    final followReq = pending[index];
                    return Padding(
                      padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                      child: Material(
                        color: Theme.of(context).colorScheme.surfaceContainer,
                        borderRadius: BorderRadius.circular(SolRadius.md),
                        clipBehavior: Clip.antiAlias,
                        child: ListTile(
                          leading: followReq.account != null
                              ? ProfilePictureWidget(
                                  file: followReq.account?.profile.picture,
                                  fallbackName: followReq.account?.nick,
                                )
                              : followReq.followerPublisher != null
                              ? ActorPictureWidget(
                                  actor: followReq.followerPublisher!,
                                  radius: 20,
                                )
                              : null,
                          title: Text(
                            followReq.account?.nick ??
                                followReq.followerPublisher?.effectiveName ??
                                'unknown'.tr(),
                          ),
                          subtitle: Text(
                            followReq.account != null
                                ? "@${followReq.account?.name ?? ''}"
                                : followReq.followerPublisher != null
                                ? '@${followReq.followerPublisher!.handle}'
                                : 'publisherFediverseRemoteRequest'.tr(),
                          ),
                          trailing: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              IconButton(
                                icon: const Icon(
                                  Symbols.check,
                                  color: Colors.green,
                                ),
                                onPressed: () => approveFollow(followReq.id),
                              ),
                              IconButton(
                                icon: const Icon(
                                  Symbols.close,
                                  color: Colors.red,
                                ),
                                onPressed: () => rejectFollow(followReq.id),
                              ),
                            ],
                          ),
                        ),
                      ),
                    );
                  }, childCount: pending.length),
                );
              },
              error: (_, _) => const SliverToBoxAdapter(child: SizedBox()),
              loading: () => const SliverToBoxAdapter(
                child: Center(child: CircularProgressIndicator()),
              ),
            ),
            const SliverToBoxAdapter(child: SizedBox(height: SolSpace.sm)),
          ],
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
              child: Row(
                children: [
                  const Icon(Symbols.group, size: 18),
                  const Gap(SolSpace.sm),
                  Text(
                    'publisherSubscribersAll'.tr(),
                    style: Theme.of(context).textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ),
            ),
          ),
          PaginationList(
            isRefreshable: false,
            isSliver: true,
            provider: subscriberListProvider,
            notifier: subscriberListProvider.notifier,
            itemBuilder: (context, index, subscriber) {
              final accountId = subscriber.subscription.accountId;
              final notify = subscriber.subscription.notify;
              // Federated followers exist only as a remote publisher, so
              // fall back to it when there is no local account row.
              final followerPublisher =
                  subscriber.subscription.followerPublisher;
              final isFederated =
                  accountId == null && followerPublisher != null;
              return Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                child: Material(
                  color: Theme.of(context).colorScheme.surfaceContainer,
                  borderRadius: BorderRadius.circular(SolRadius.md),
                  clipBehavior: Clip.antiAlias,
                  child: ListTile(
                    leading: isFederated
                        ? ActorPictureWidget(
                            actor: followerPublisher,
                            radius: 20,
                          )
                        : ProfilePictureWidget(
                            file: subscriber.account?.profile.picture,
                            fallbackName: subscriber.account?.nick,
                          ),
                    title: Text(
                      subscriber.account?.nick ??
                          followerPublisher?.effectiveName ??
                          'unknown'.tr(),
                    ),
                    subtitle: Row(
                      children: [
                        if (isFederated) ...[
                          Icon(
                            Symbols.public,
                            size: 14,
                            color: Theme.of(context).colorScheme.primary,
                          ),
                          const Gap(4),
                        ],
                        Flexible(
                          child: Text(
                            isFederated
                                ? '@${followerPublisher.handle}'
                                : "@${subscriber.account?.name ?? ''}",
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        if (!notify) ...[
                          const Gap(4),
                          Icon(
                            Symbols.notifications_off,
                            size: 14,
                            color: Theme.of(context).colorScheme.secondary,
                          ),
                        ],
                      ],
                    ),
                    trailing: isManager
                        ? Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              IconButton(
                                icon: const Icon(
                                  Symbols.delete,
                                  color: Colors.red,
                                ),
                                onPressed: accountId == null
                                    ? null
                                    : () => removeSubscriber(accountId),
                              ),
                            ],
                          )
                        : null,
                  ),
                ),
              );
            },
          ),
          const SliverToBoxAdapter(child: SizedBox(height: 16)),
        ],
      ),
    );
  }
}

class _RejectFollowSheet extends HookConsumerWidget {
  const _RejectFollowSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final reasonController = useTextEditingController();
    return SheetScaffold(
      titleText: 'publisherRejectFollowRequest'.tr(),
      heightFactor: 0.5,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(20, 12, 20, 24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            TextField(
              controller: reasonController,
              decoration: InputDecoration(
                labelText: 'publisherRejectReason'.tr(),
                helperText: 'publisherRejectReasonHint'.tr(),
              ),
              maxLines: 3,
            ),
            const Gap(16),
            FilledButton.icon(
              onPressed: () => Navigator.pop(context, reasonController.text),
              icon: const Icon(Symbols.close),
              label: const Text('publisherReject').tr(),
            ),
          ],
        ),
      ),
    );
  }
}
