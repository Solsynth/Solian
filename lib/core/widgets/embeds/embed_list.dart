import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:auto_route/auto_route.dart';
import 'package:island/accounts/widgets/account/pulsar_shelf.dart';
import 'package:island/activity/pulsar_models.dart';
import 'package:island/activity/work_detail_screen.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/theme.dart';

import 'package:island/route.gr.dart';
import 'package:island/creators/screens/survey/survey_list.dart';
import 'package:island/surveys/widgets/survey_submit.dart';
import 'package:island/core/widgets/embeds/link.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/wallets/widgets/fund_envelope.dart';
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:latlong2/latlong.dart';
import 'package:map_launcher/map_launcher.dart';
import 'package:material_symbols_icons/material_symbols_icons.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';

class EmbedListWidget extends ConsumerStatefulWidget {
  final List<dynamic> embeds;
  final bool isInteractive;
  final bool isFullPost;
  final EdgeInsets renderingPadding;
  final double? maxWidth;

  const EmbedListWidget({
    super.key,
    required this.embeds,
    this.isInteractive = true,
    this.isFullPost = false,
    this.renderingPadding = EdgeInsets.zero,
    this.maxWidth,
  });

  @override
  ConsumerState<EmbedListWidget> createState() => _EmbedListWidgetState();
}

class _EmbedListWidgetState extends ConsumerState<EmbedListWidget>
    with AutomaticKeepAliveClientMixin<EmbedListWidget> {
  bool _isExpanded = false;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    // Read the initial mode synchronously. Deferring this to the first frame
    // makes every newly mounted chat row animate from collapsed to expanded.
    _isExpanded = ref.read(appSettingsProvider).linkCollapseMode == 'expand';
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final linkEmbeds = widget.embeds.where((e) => e['type'] == 'link').toList();
    final otherEmbeds = widget.embeds
        .where((e) => e['type'] != 'link')
        .toList();
    final theme = Theme.of(context);

    final content = Column(
      children: [
        if (linkEmbeds.isNotEmpty)
          Container(
            margin: EdgeInsets.only(
              top: 8,
              left: widget.renderingPadding.left,
              right: widget.renderingPadding.right,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Header row with expand/collapse
                InkWell(
                  onTap: () {
                    setState(() {
                      _isExpanded = !_isExpanded;
                    });
                  },
                  borderRadius: BorderRadius.circular(8),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 6,
                    ),
                    child: Row(
                      children: [
                        Icon(
                          Symbols.link,
                          size: 18,
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                        const Gap(8),
                        Text(
                          'embedLinks'.plural(linkEmbeds.length),
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: FontWeight.w500,
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                        const Spacer(),
                        Text(
                          _isExpanded ? 'collapse'.tr() : 'expand'.tr(),
                          style: theme.textTheme.labelMedium?.copyWith(
                            color: theme.colorScheme.primary,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                // Animated content
                AnimatedCrossFade(
                  firstChild: _buildExpandedContent(linkEmbeds),
                  secondChild: _buildCollapsedContent(linkEmbeds),
                  crossFadeState: _isExpanded
                      ? CrossFadeState.showFirst
                      : CrossFadeState.showSecond,
                  duration: const Duration(milliseconds: 200),
                ),
              ],
            ),
          ),
        ...otherEmbeds.map(
          (embedData) => switch (embedData['type']) {
            'survey' => _SurveyEmbedCard(
              surveyId: embedData['id']?.toString(),
              margin: EdgeInsets.symmetric(
                horizontal: widget.renderingPadding.left,
                vertical: 8,
              ),
              isInteractive: widget.isInteractive,
            ),
            'fund' =>
              embedData['id'] == null
                  ? const Text('Fund envelope was unavailable...')
                  : FundEnvelopeWidget(
                      fundId: embedData['id'],
                      margin: EdgeInsets.symmetric(
                        horizontal: widget.renderingPadding.left,
                        vertical: 8,
                      ),
                    ),
            'location' => _LocationEmbedCard(
              name: embedData['name']?.toString(),
              address: embedData['address']?.toString(),
              wkt: embedData['wkt']?.toString(),
              margin: EdgeInsets.symmetric(
                horizontal: widget.renderingPadding.left,
                vertical: 8,
              ),
            ),
            'calendar_event' =>
              embedData['id'] == null
                  ? const Text('Calendar event was unavailable...')
                  : _CalendarEventEmbedCard(
                      eventId: embedData['id'],
                      margin: EdgeInsets.symmetric(
                        horizontal: widget.renderingPadding.left,
                        vertical: 8,
                      ),
                    ),
            'notable_day' =>
              embedData['id'] == null
                  ? const Text('Notable day was unavailable...')
                  : _NotableDayEmbedCard(
                      notableDayId: embedData['id'],
                      margin: EdgeInsets.symmetric(
                        horizontal: widget.renderingPadding.left,
                        vertical: 8,
                      ),
                    ),
            'work_status' => _WorkStatusEmbedCard(
              embedData: Map<String, dynamic>.from(embedData as Map),
              margin: EdgeInsets.symmetric(
                horizontal: widget.renderingPadding.left,
                vertical: 8,
              ),
            ),
            _ => Text('Unable show embed: ${embedData['type']}'),
          },
        ),
      ],
    );

    final maxWidth = widget.maxWidth;
    if (maxWidth == null) return content;

    return ConstrainedBox(
      constraints: BoxConstraints(maxWidth: maxWidth),
      child: content,
    );
  }

  Widget _buildExpandedContent(List<dynamic> linkEmbeds) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: linkEmbeds.length == 1
          ? EmbedLinkWidget(link: SnScrappedLink.fromJson(linkEmbeds.first))
          : SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: linkEmbeds
                    .map(
                      (embedData) => SizedBox(
                        width: 180,
                        child: EmbedLinkWidget(
                          link: SnScrappedLink.fromJson(embedData),
                          margin: const EdgeInsets.only(right: 8),
                        ),
                      ),
                    )
                    .toList(),
              ),
            ),
    );
  }

  Widget _buildCollapsedContent(List<dynamic> linkEmbeds) {
    if (linkEmbeds.isEmpty) {
      return const SizedBox.shrink();
    }

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: EmbedLinkWidget(
        link: SnScrappedLink.fromJson(linkEmbeds.first),
        isCompact: true,
      ),
    );
  }
}

class _LocationEmbedCard extends ConsumerWidget {
  final String? name;
  final String? address;
  final String? wkt;
  final EdgeInsets margin;

  const _LocationEmbedCard({
    this.name,
    this.address,
    this.wkt,
    required this.margin,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Card(
      margin: margin,
      elevation: 0,
      color: colorScheme.surfaceContainerLow,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => _showLocationDetailSheet(
          context,
          name: name,
          address: address,
          wkt: wkt,
        ),
        child: _LocationEmbedContent(
          name: name,
          address: address,
          wkt: wkt,
          theme: theme,
          colorScheme: colorScheme,
        ),
      ),
    );
  }
}

void _showLocationDetailSheet(
  BuildContext context, {
  String? name,
  String? address,
  String? wkt,
}) {
  showModalBottomSheet(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (context) =>
        _LocationDetailSheet(name: name, address: address, wkt: wkt),
  );
}

class _LocationDetailSheet extends StatelessWidget {
  final String? name;
  final String? address;
  final String? wkt;

  const _LocationDetailSheet({this.name, this.address, this.wkt});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    LatLng? point;
    if (wkt != null) {
      final match = RegExp(
        r'POINT\s*\(([\d.-]+)\s+([\d.-]+)\)',
      ).firstMatch(wkt!);
      if (match != null) {
        final lon = double.tryParse(match.group(1)!);
        final lat = double.tryParse(match.group(2)!);
        if (lat != null && lon != null) {
          point = LatLng(lat, lon);
        }
      }
    }

    return SheetScaffold(
      titleText: name ?? 'location'.tr(),
      heightFactor: 0.75,
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (point != null)
            Card(
              elevation: 0,
              clipBehavior: Clip.antiAlias,
              child: SizedBox(
                height: 250,
                child: FlutterMap(
                  options: MapOptions(
                    initialCenter: point,
                    initialZoom: 15,
                    interactionOptions: const InteractionOptions(
                      flags: InteractiveFlag.all,
                    ),
                  ),
                  children: [
                    TileLayer(
                      urlTemplate:
                          'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                      userAgentPackageName: 'com.island.app',
                    ),
                    MarkerLayer(
                      markers: [
                        Marker(
                          point: point,
                          child: const Icon(
                            Icons.location_on,
                            color: Colors.red,
                            size: 48,
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          const SizedBox(height: 16),
          if (name != null)
            Card(
              elevation: 0,
              color: colorScheme.primaryContainer,
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Row(
                  children: [
                    Icon(
                      Symbols.location_on,
                      size: 32,
                      color: colorScheme.onPrimaryContainer,
                    ),
                    const SizedBox(width: 16),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            name!,
                            style: theme.textTheme.titleMedium?.copyWith(
                              color: colorScheme.onPrimaryContainer,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                          if (address != null)
                            Text(
                              address!,
                              style: theme.textTheme.bodyMedium?.copyWith(
                                color: colorScheme.onPrimaryContainer
                                    .withOpacity(0.8),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          if (point != null) ...[
            const SizedBox(height: 16),
            Text(
              'coordinates'.tr(),
              style: theme.textTheme.titleSmall?.copyWith(
                color: colorScheme.primary,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 8),
            Card(
              elevation: 0,
              shape: RoundedRectangleBorder(
                side: BorderSide(color: colorScheme.outlineVariant),
                borderRadius: BorderRadius.circular(12),
              ),
              color: colorScheme.surface,
              child: Column(
                children: [
                  _buildDetailTile(
                    context,
                    icon: Icons.arrow_upward,
                    title: 'latitude'.tr(),
                    subtitle: point.latitude.toStringAsFixed(6),
                  ),
                  Divider(
                    height: 1,
                    indent: 56,
                    endIndent: 16,
                    color: colorScheme.outlineVariant,
                  ),
                  _buildDetailTile(
                    context,
                    icon: Icons.arrow_forward,
                    title: 'longitude'.tr(),
                    subtitle: point.longitude.toStringAsFixed(6),
                  ),
                  if (!kIsWeb) ...[
                    const Divider(height: 1),
                    SizedBox(
                      width: double.infinity,
                      child: Padding(
                        padding: const EdgeInsets.all(8),
                        child: OutlinedButton.icon(
                          onPressed: () {
                            final p = point;
                            if (p != null) {
                              _openLocationInMaps(
                                context,
                                point: p,
                                title: name,
                              );
                            }
                          },
                          icon: const Icon(Icons.map, size: 18),
                          label: Text('openInMaps'.tr()),
                        ),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildDetailTile(
    BuildContext context, {
    required IconData icon,
    required String title,
    required String subtitle,
  }) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return ListTile(
      leading: Icon(icon, color: colorScheme.primary),
      title: Text(
        title,
        style: theme.textTheme.bodyMedium?.copyWith(
          color: colorScheme.onSurfaceVariant,
        ),
      ),
      subtitle: Text(
        subtitle,
        style: theme.textTheme.bodyLarge?.copyWith(
          color: colorScheme.onSurface,
          fontWeight: FontWeight.w500,
        ),
      ),
    );
  }
}

Future<void> _openLocationInMaps(
  BuildContext context, {
  required LatLng point,
  String? title,
}) async {
  if (kIsWeb) {
    showSnackBar('openInMapsUnavailableOnWeb'.tr());
    return;
  }
  final destination = Location.coords(
    point.latitude,
    point.longitude,
    title: title ?? 'location'.tr(),
  );
  final directions = MapLauncher.directions(destination);
  final availableMaps = await directions
      .getSupportedMaps([MapApp.apple, MapApp.google, MapApp.waze])
      .then((maps) => maps.where((map) => map.isInstalled).toList());
  if (availableMaps.isEmpty) return;

  if (availableMaps.length == 1) {
    await availableMaps.first.show();
    return;
  }

  if (!context.mounted) return;
  final selected = await showModalBottomSheet<SupportedMap>(
    context: context,
    builder: (context) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
            child: Text(
              'openInMaps'.tr(),
              style: Theme.of(
                context,
              ).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
          ...availableMaps.map(
            (map) => ListTile(
              leading: Icon(
                Symbols.map,
                color: Theme.of(context).colorScheme.primary,
              ),
              title: Text(map.name),
              onTap: () => Navigator.pop(context, map),
            ),
          ),
        ],
      ),
    ),
  );

  if (selected != null) {
    await selected.show();
  }
}

class _LocationEmbedContent extends StatelessWidget {
  final String? name;
  final String? address;
  final String? wkt;
  final ThemeData theme;
  final ColorScheme colorScheme;

  const _LocationEmbedContent({
    this.name,
    this.address,
    this.wkt,
    required this.theme,
    required this.colorScheme,
  });

  @override
  Widget build(BuildContext context) {
    LatLng? point;
    if (wkt != null) {
      final match = RegExp(
        r'POINT\s*\(([\d.-]+)\s+([\d.-]+)\)',
      ).firstMatch(wkt!);
      if (match != null) {
        final lon = double.tryParse(match.group(1)!);
        final lat = double.tryParse(match.group(2)!);
        if (lat != null && lon != null) {
          point = LatLng(lat, lon);
        }
      }
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (point != null)
          SizedBox(
            height: 120,
            child: ClipRRect(
              borderRadius: const BorderRadius.vertical(
                top: Radius.circular(12),
              ),
              child: FlutterMap(
                options: MapOptions(
                  initialCenter: point,
                  initialZoom: 14,
                  interactionOptions: const InteractionOptions(
                    flags: InteractiveFlag.none,
                  ),
                ),
                children: [
                  TileLayer(
                    urlTemplate:
                        'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                    userAgentPackageName: 'com.island.app',
                  ),
                  MarkerLayer(
                    markers: [
                      Marker(
                        point: point,
                        child: const Icon(
                          Icons.location_on,
                          color: Colors.red,
                          size: 36,
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        Padding(
          padding: const EdgeInsets.all(16),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              CircleAvatar(
                backgroundColor: colorScheme.primaryContainer,
                child: Icon(
                  Symbols.location_on,
                  color: colorScheme.onPrimaryContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (name != null)
                      Text(
                        name!,
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    if (address != null) ...[
                      if (name != null) const SizedBox(height: 4),
                      Text(
                        address!,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                    if (point != null) ...[
                      const SizedBox(height: 4),
                      Text(
                        '${point.latitude.toStringAsFixed(4)}, ${point.longitude.toStringAsFixed(4)}',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              Icon(Symbols.chevron_right, color: colorScheme.onSurfaceVariant),
            ],
          ),
        ),
      ],
    );
  }
}

class _SurveyEmbedCard extends ConsumerWidget {
  final String? surveyId;
  final EdgeInsets margin;
  final bool isInteractive;

  const _SurveyEmbedCard({
    required this.surveyId,
    required this.margin,
    required this.isInteractive,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (surveyId == null) {
      return Card(
        margin: margin,
        elevation: 0,
        color: Theme.of(context).colorScheme.surfaceContainerLow,
        child: const Padding(
          padding: EdgeInsets.all(16),
          child: Text('Survey was unavailable...'),
        ),
      );
    }

    final surveyAsync = ref.watch(surveyWithStatsProvider(surveyId!));

    return Card.filled(
      margin: margin,
      color: Theme.of(context).colorScheme.surfaceContainerLowest,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      clipBehavior: Clip.antiAlias,
      child: AnimatedSize(
        duration: const Duration(milliseconds: 280),
        curve: Curves.easeOutCubic,
        alignment: Alignment.topCenter,
        child: AnimatedSwitcher(
          duration: const Duration(milliseconds: 240),
          switchInCurve: Curves.easeOutCubic,
          switchOutCurve: Curves.easeInCubic,
          layoutBuilder: (currentChild, previousChildren) => Stack(
            alignment: Alignment.topCenter,
            children: [
              ...previousChildren,
              ?currentChild,
            ],
          ),
          child: surveyAsync.when(
            loading: () => const Padding(
              key: ValueKey('survey_loading'),
              padding: EdgeInsets.all(20),
              child: Center(child: CircularProgressIndicator()),
            ),
            error: (error, _) => Padding(
              key: const ValueKey('survey_error'),
              padding: const EdgeInsets.all(16),
              child: Text('Failed to load survey: $error'),
            ),
            data: (survey) {
              if (survey.questions.length == 1) {
                return Padding(
                  key: ValueKey('survey_inline_${survey.id}'),
                  padding: const EdgeInsets.all(16),
                  child: SurveySubmit(
                    surveyId: survey.id,
                    visualStyle: SurveySubmitVisualStyle.compact,
                    disableCollapse: true,
                    isInitiallyExpanded: true,
                    showProgress: false,
                    isReadonly: !isInteractive,
                    onSubmit: (_) {},
                  ),
                );
              }

              return InkWell(
                key: ValueKey('survey_summary_${survey.id}'),
                onTap: isInteractive
                    ? () => showSurveySubmitSheet(context, surveyId: surveyId!)
                    : null,
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (survey.title != null)
                        Text(
                          survey.title!,
                          style: Theme.of(context).textTheme.titleMedium
                              ?.copyWith(fontWeight: FontWeight.w700),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      if (survey.description != null &&
                          survey.description!.isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.only(top: 4),
                          child: Text(
                            survey.description!,
                            style: Theme.of(context).textTheme.bodySmall
                                ?.copyWith(
                                  color: Theme.of(
                                    context,
                                  ).colorScheme.onSurfaceVariant,
                                ),
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      Padding(
                        padding: const EdgeInsets.only(top: 10),
                        child: Row(
                          children: [
                            Text(
                              'surveyEditorQuestionsConfigured'.plural(
                                survey.questions.length,
                              ),
                              style: Theme.of(context).textTheme.bodySmall
                                  ?.copyWith(
                                    color: Theme.of(
                                      context,
                                    ).colorScheme.onSurfaceVariant,
                                  ),
                            ),
                            const Spacer(),
                            if (survey.userAnswer != null &&
                                survey.userAnswer!.answer.isNotEmpty)
                              Padding(
                                padding: const EdgeInsets.only(right: 6),
                                child: Icon(
                                  Icons.check_circle,
                                  size: 18,
                                  color: Theme.of(context).colorScheme.primary,
                                ),
                              ),
                            if (isInteractive)
                              Icon(
                                Icons.chevron_right,
                                size: 20,
                                color: Theme.of(
                                  context,
                                ).colorScheme.onSurfaceVariant,
                              ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              );
            },
          ),
        ),
      ),
    );
  }
}

final calendarEventDetailProvider = FutureProvider.autoDispose
    .family<SnUserCalendarEvent, (String, String)>((ref, params) async {
      final (username, eventId) = params;
      final client = ref.watch(solarNetworkClientProvider);
      return client.accounts.getUserCalendarEvent(username, eventId);
    });

final accountByIdProvider = FutureProvider.autoDispose
    .family<SnAccount, String>((ref, accountId) async {
      final client = ref.watch(solarNetworkClientProvider);
      return client.accounts.getAccountById(accountId);
    });

class _CalendarEventEmbedCard extends ConsumerWidget {
  final String eventId;
  final EdgeInsets margin;

  const _CalendarEventEmbedCard({required this.eventId, required this.margin});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // First fetch the event using the authenticated endpoint to get the account
    final eventAsync = ref.watch(
      calendarEventDetailProvider(('unknown', eventId)),
    );
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Card(
      margin: margin,
      elevation: 0,
      color: colorScheme.surfaceContainerLow,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () {
          final event = eventAsync.value;
          if (event?.account == null) return;

          // Navigate to the event detail page using the account username
          context.router.push(
            CalendarEventDetailRoute(
              username: event!.account!.name,
              eventId: eventId,
            ),
          );
        },
        child: eventAsync.when(
          data: (event) {
            final now = DateTime.now();
            final isPast = event.startTime.isBefore(now);
            final daysDiff = event.startTime.difference(now).inDays;

            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (event.background != null)
                  ClipRRect(
                    borderRadius: const BorderRadius.vertical(
                      top: Radius.circular(12),
                    ),
                    child: SizedBox(
                      height: 100,
                      width: double.infinity,
                      child: CloudFileWidget(
                        item: event.background!,
                        fit: BoxFit.cover,
                        useInternalGate: false,
                      ),
                    ),
                  ),
                Padding(
                  padding: const EdgeInsets.all(16),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      CircleAvatar(
                        backgroundColor: colorScheme.primaryContainer,
                        child: event.icon != null
                            ? ClipOval(
                                child: SizedBox(
                                  width: 40,
                                  height: 40,
                                  child: CloudFileWidget(
                                    item: event.icon!,
                                    fit: BoxFit.cover,
                                    useInternalGate: false,
                                  ),
                                ),
                              )
                            : Icon(
                                Symbols.calendar_month,
                                color: colorScheme.onPrimaryContainer,
                              ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              event.title,
                              style: theme.textTheme.titleMedium?.copyWith(
                                fontWeight: FontWeight.w600,
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            const SizedBox(height: 4),
                            Text(
                              DateFormat.yMMMd().format(event.startTime),
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colorScheme.onSurfaceVariant,
                              ),
                            ),
                            if (event.description != null &&
                                event.description!.isNotEmpty) ...[
                              const SizedBox(height: 4),
                              Text(
                                event.description!,
                                style: theme.textTheme.bodySmall,
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ],
                            const SizedBox(height: 8),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 4,
                              ),
                              decoration: BoxDecoration(
                                color: isPast
                                    ? colorScheme.surfaceContainerHighest
                                    : colorScheme.primaryContainer,
                                borderRadius: BorderRadius.circular(12),
                              ),
                              child: Text(
                                isPast
                                    ? 'countdownDaysPast'.tr(
                                        args: ['${daysDiff.abs()}'],
                                      )
                                    : 'countdownDaysFuture'.tr(
                                        args: ['$daysDiff'],
                                      ),
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: isPast
                                      ? colorScheme.onSurfaceVariant
                                      : colorScheme.onPrimaryContainer,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),
                      Icon(
                        Symbols.chevron_right,
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ],
                  ),
                ),
              ],
            );
          },
          loading: () => const Padding(
            padding: EdgeInsets.all(24),
            child: Center(child: CircularProgressIndicator()),
          ),
          error: (_, _) => Padding(
            padding: const EdgeInsets.all(16),
            child: Text('calendarEventUnavailable'.tr()),
          ),
        ),
      ),
    );
  }
}

class _NotableDayEmbedCard extends StatelessWidget {
  final String notableDayId;
  final EdgeInsets margin;

  const _NotableDayEmbedCard({
    required this.notableDayId,
    required this.margin,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    // Notable days don't have a detail endpoint, so we show a simple card
    // The notable day data should come from the embed itself
    return Card(
      margin: margin,
      elevation: 0,
      color: colorScheme.surfaceContainerLow,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Row(
          children: [
            CircleAvatar(
              backgroundColor: colorScheme.tertiaryContainer,
              child: Icon(
                Symbols.celebration,
                color: colorScheme.onTertiaryContainer,
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'notableDay'.tr(),
                    style: theme.textTheme.titleMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    'notableDayEmbedHint'.tr(),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            Icon(Symbols.celebration, color: colorScheme.tertiary),
          ],
        ),
      ),
    );
  }
}

class _WorkStatusEmbedCard extends StatelessWidget {
  final Map<String, dynamic> embedData;
  final EdgeInsets margin;

  const _WorkStatusEmbedCard({
    required this.embedData,
    required this.margin,
  });

  List<String> _artworkUrls() {
    final rawList = embedData['artwork_urls'];
    if (rawList is List) {
      final urls = rawList
          .map((e) => e?.toString().trim() ?? '')
          .where((e) => e.isNotEmpty)
          .toList();
      if (urls.isNotEmpty) return urls;
    }
    final single = embedData['artwork']?.toString().trim();
    if (single != null && single.isNotEmpty) return [single];
    return const [];
  }

  int? _asInt(dynamic value) {
    if (value is int) return value;
    if (value is num) return value.toInt();
    return int.tryParse(value?.toString() ?? '');
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    final domain = embedData['domain']?.toString();
    final title = embedData['title']?.toString().trim();
    final subtitle = embedData['subtitle']?.toString().trim();
    final collectionName = embedData['collection_name']?.toString().trim();
    final status = embedData['status']?.toString().trim();
    final rating = _asInt(embedData['rating']);
    final progress = _asInt(embedData['progress']);
    final volumeProgress = _asInt(embedData['volume_progress']);
    final note = embedData['note']?.toString().trim();
    final catalogId = embedData['catalog_id']?.toString().trim();
    final hasWorkLink = catalogId != null && catalogId.isNotEmpty;
    final hasNote = note != null && note.isNotEmpty;
    final artwork = _artworkUrls();
    final statusColor = PulsarWorkStatus.color(context, status);

    final metaParts = <String>[
      if (collectionName != null && collectionName.isNotEmpty) collectionName,
      if (subtitle != null && subtitle.isNotEmpty) subtitle,
    ];

    return Card(
      margin: margin,
      elevation: 0,
      color: colorScheme.surfaceContainerLowest,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: hasWorkLink
            ? () => WorkDetailScreen.show(context, catalogId: catalogId)
            : (hasNote
                  ? () => _showNoteSheet(
                      context,
                      title: title ?? 'Unknown',
                      metaParts: metaParts,
                      domain: domain,
                      artwork: artwork,
                      status: status,
                      rating: rating,
                      note: note,
                    )
                  : null),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    width: 52,
                    height: domain == PulsarDomain.music ? 52 : 76,
                    child: PulsarCover(
                      artwork: artwork,
                      fallbackIcon: PulsarDomain.icon(domain),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(
                              PulsarDomain.icon(domain),
                              size: 14,
                              color: colorScheme.primary,
                            ),
                            const SizedBox(width: 4),
                            Expanded(
                              child: Text(
                                'pulsarWorkStatuses'.tr(),
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colorScheme.primary,
                                  fontWeight: FontWeight.w600,
                                ),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                            if (hasWorkLink && hasNote)
                              InkWell(
                                borderRadius: BorderRadius.circular(
                                  SolRadius.xs,
                                ),
                                onTap: () => _showNoteSheet(
                                  context,
                                  title: title ?? 'Unknown',
                                  metaParts: metaParts,
                                  domain: domain,
                                  artwork: artwork,
                                  status: status,
                                  rating: rating,
                                  note: note,
                                ),
                                child: Padding(
                                  padding: const EdgeInsets.all(2),
                                  child: Icon(
                                    Symbols.sticky_note_2,
                                    size: 15,
                                    color: colorScheme.primary,
                                  ),
                                ),
                              ),
                            if (hasWorkLink) ...[
                              const SizedBox(width: 2),
                              Icon(
                                Symbols.chevron_right,
                                size: 16,
                                color: colorScheme.onSurfaceVariant,
                              ),
                            ],
                          ],
                        ),
                        const SizedBox(height: 4),
                        Text(
                          (title != null && title.isNotEmpty)
                              ? title
                              : 'Unknown',
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                        ),
                        if (metaParts.isNotEmpty) ...[
                          const SizedBox(height: 2),
                          Text(
                            metaParts.join(' · '),
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: colorScheme.onSurfaceVariant,
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ],
                        if ((status != null && status.isNotEmpty) ||
                            rating != null ||
                            progress != null) ...[
                          const SizedBox(height: 8),
                          Wrap(
                            spacing: SolSpace.xs,
                            runSpacing: SolSpace.xs,
                            children: [
                              if (status != null && status.isNotEmpty)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: SolSpace.sm,
                                    vertical: 2,
                                  ),
                                  decoration: BoxDecoration(
                                    color: statusColor.withValues(alpha: 0.14),
                                    borderRadius: BorderRadius.circular(
                                      SolRadius.chip,
                                    ),
                                  ),
                                  child: Text(
                                    PulsarWorkStatus.label(status),
                                    style: theme.textTheme.labelSmall?.copyWith(
                                      color: statusColor,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ),
                              if (rating != null)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: SolSpace.sm,
                                    vertical: 2,
                                  ),
                                  decoration: BoxDecoration(
                                    color: colorScheme.surfaceContainerHigh,
                                    borderRadius: BorderRadius.circular(
                                      SolRadius.chip,
                                    ),
                                  ),
                                  child: Row(
                                    mainAxisSize: MainAxisSize.min,
                                    spacing: 2,
                                    children: [
                                      Icon(
                                        Symbols.star_rounded,
                                        size: 13,
                                        color: colorScheme.primary,
                                      ),
                                      Text(
                                        '$rating/10',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              fontWeight: FontWeight.w600,
                                            ),
                                      ),
                                    ],
                                  ),
                                ),
                              if (progress != null)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: SolSpace.sm,
                                    vertical: 2,
                                  ),
                                  decoration: BoxDecoration(
                                    color: colorScheme.surfaceContainerHigh,
                                    borderRadius: BorderRadius.circular(
                                      SolRadius.chip,
                                    ),
                                  ),
                                  child: Text(
                                    volumeProgress != null
                                        ? '$volumeProgress vol · $progress'
                                        : '$progress',
                                    style: theme.textTheme.labelSmall,
                                  ),
                                ),
                            ],
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
              if (note != null && note.isNotEmpty) ...[
                const SizedBox(height: 10),
                Container(
                  padding: const EdgeInsets.all(SolSpace.sm),
                  decoration: BoxDecoration(
                    color: colorScheme.surfaceContainer,
                    borderRadius: BorderRadius.circular(SolRadius.sm),
                  ),
                  child: Text(
                    note,
                    style: theme.textTheme.bodySmall?.copyWith(height: 1.4),
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  void _showNoteSheet(
    BuildContext context, {
    required String title,
    required List<String> metaParts,
    required String? domain,
    required List<String> artwork,
    required String? status,
    required int? rating,
    required String note,
  }) {
    final theme = Theme.of(context);
    final statusColor = PulsarWorkStatus.color(context, status);

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => SheetScaffold(
        titleText: 'pulsarNote'.tr(),
        child: SingleChildScrollView(
          padding: EdgeInsets.fromLTRB(
            SolSpace.lg,
            SolSpace.md,
            SolSpace.lg,
            MediaQuery.paddingOf(context).bottom + SolSpace.lg,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: SolSpace.md,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: SolSpace.md,
                children: [
                  SizedBox(
                    width: 56,
                    height: domain == PulsarDomain.music ? 56 : 84,
                    child: PulsarCover(
                      artwork: artwork,
                      fallbackIcon: PulsarDomain.icon(domain),
                    ),
                  ),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      spacing: SolSpace.xs,
                      children: [
                        Text(
                          title,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        if (metaParts.isNotEmpty)
                          Text(
                            metaParts.join(' · '),
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          ),
                        if (status != null || rating != null)
                          Wrap(
                            spacing: SolSpace.xs,
                            runSpacing: SolSpace.xs,
                            children: [
                              if (status != null)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: SolSpace.sm,
                                    vertical: 2,
                                  ),
                                  decoration: BoxDecoration(
                                    color: statusColor.withValues(alpha: 0.14),
                                    borderRadius: BorderRadius.circular(
                                      SolRadius.chip,
                                    ),
                                  ),
                                  child: Text(
                                    PulsarWorkStatus.label(status),
                                    style: theme.textTheme.labelSmall?.copyWith(
                                      color: statusColor,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ),
                              if (rating != null)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: SolSpace.sm,
                                    vertical: 2,
                                  ),
                                  decoration: BoxDecoration(
                                    color: theme.colorScheme.surfaceContainerHigh,
                                    borderRadius: BorderRadius.circular(
                                      SolRadius.chip,
                                    ),
                                  ),
                                  child: Row(
                                    mainAxisSize: MainAxisSize.min,
                                    spacing: 2,
                                    children: [
                                      Icon(
                                        Symbols.star_rounded,
                                        size: 13,
                                        color: theme.colorScheme.primary,
                                      ),
                                      Text(
                                        '$rating/10',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              fontWeight: FontWeight.w600,
                                            ),
                                      ),
                                    ],
                                  ),
                                ),
                            ],
                          ),
                      ],
                    ),
                  ),
                ],
              ),
              Container(
                padding: const EdgeInsets.all(SolSpace.md),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainer,
                  borderRadius: BorderRadius.circular(SolRadius.sm),
                ),
                child: SelectableText(
                  note,
                  style: theme.textTheme.bodyMedium?.copyWith(height: 1.5),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
