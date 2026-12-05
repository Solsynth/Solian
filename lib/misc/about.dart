import 'dart:io';

import 'package:auto_route/auto_route.dart';
import 'package:device_info_plus/device_info_plus.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/core/services/udid.dart' as udid;
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart';
import 'package:island/shared/widgets/page_app_bar.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:url_launcher/url_launcher.dart';

@RoutePage()
class AboutScreen extends HookConsumerWidget {
  const AboutScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final statusTop = MediaQuery.paddingOf(context).top;
    // The pill always floats over the content (see [AppScaffold]): its
    // `preferredSize` already includes the status-bar inset, so the scaffold
    // must not reserve a second one. The body scrolls, so it starts below
    // the bar's band and slides up under the glass as it scrolls.
    return AppScaffold(
      isNoBackground: false,
      appBarOverContent: true,
      appBar: PillAppBar(
        statusTop: statusTop,
        child: Row(
          children: [
            const PageLeadingButton(),
            const Gap(SolSpace.sm),
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'about'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).appBarTheme.titleTextStyle,
                ),
              ),
            ),
          ],
        ),
      ),
      body: Padding(
        // The pill floats over the page, so the band it occupies is taken out
        // of the content by hand.
        padding: EdgeInsets.only(top: statusTop + kPillAppBarHeight),
        child: const _AboutBody(),
      ),
    );
  }
}

/// The about page's content: what this build is, what device carries it,
/// what it owes, and who made it — in the order a person asks.
class _AboutBody extends HookConsumerWidget {
  const _AboutBody();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final packageInfo = useState<PackageInfo?>(null);
    final deviceInfo = useState<BaseDeviceInfo?>(null);
    final deviceUdid = useState<String?>(null);
    final isLoading = useState(true);
    final errorMessage = useState<String?>(null);

    useEffect(() {
      Future<void> load() async {
        try {
          packageInfo.value = await PackageInfo.fromPlatform();
        } catch (e) {
          errorMessage.value = 'aboutScreenFailedToLoadPackageInfo'.tr(
            args: [e.toString()],
          );
        }

        try {
          final deviceInfoPlugin = DeviceInfoPlugin();
          deviceInfo.value = await deviceInfoPlugin.deviceInfo;
          deviceUdid.value = await udid.getUdid();
        } catch (e) {
          errorMessage.value = 'aboutScreenFailedToLoadDeviceInfo'.tr(
            args: [e.toString()],
          );
        }

        isLoading.value = false;
      }

      load();
      return null;
    }, []);

    if (isLoading.value) {
      return const Center(child: CircularProgressIndicator());
    }

    if (errorMessage.value != null && packageInfo.value == null) {
      return Center(child: Text(errorMessage.value!));
    }

    final info = packageInfo.value!;

    return ListView(
      padding: const EdgeInsets.only(bottom: SolSpace.huge),
      children: [
        _Hero(info: info),
        _SectionLabel('aboutScreenAppInfoSectionTitle'.tr()),
        _Card(
          child: Column(
            children: [
              _InfoRow(
                icon: Symbols.tag_rounded,
                label: 'aboutScreenVersionLabel'.tr(),
                value: info.version,
              ),
              _InfoRow(
                icon: Symbols.build_rounded,
                label: 'aboutScreenBuildNumberLabel'.tr(),
                value: info.buildNumber,
              ),
              if (info.packageName.isNotEmpty)
                _InfoRow(
                  icon: Symbols.inventory_2_rounded,
                  label: 'aboutScreenPackageNameLabel'.tr(),
                  value: info.packageName,
                  selectable: true,
                ),
            ],
          ),
        ),
        if (deviceInfo.value != null) ...[
          _SectionLabel('aboutScreenDeviceSectionTitle'.tr()),
          _Card(
            child: Column(
              children: [
                FutureBuilder<String>(
                  future: udid.getDeviceName(),
                  builder: (context, snapshot) {
                    final value = snapshot.hasData
                        ? snapshot.data!
                        : 'unknown'.tr();
                    return _InfoRow(
                      icon: Symbols.label_rounded,
                      label: 'aboutDeviceName'.tr(),
                      value: value,
                    );
                  },
                ),
                _InfoRow(
                  icon: Symbols.fingerprint_rounded,
                  label: 'aboutDeviceIdentifier'.tr(),
                  value: deviceUdid.value ?? 'N/A',
                  copyable: true,
                ),
              ],
            ),
          ),
        ],
        _SectionLabel('aboutScreenLinksSectionTitle'.tr()),
        _Card(
          child: Column(
            children: [
              _LinkTile(
                icon: Symbols.privacy_tip_rounded,
                title: 'aboutScreenPrivacyPolicyTitle'.tr(),
                onTap: () => _open('https://solsynth.dev/terms/privacy-policy'),
              ),
              _LinkTile(
                icon: Symbols.description_rounded,
                title: 'aboutScreenTermsOfServiceTitle'.tr(),
                onTap: () => _open('https://solsynth.dev/terms/user-agreement'),
              ),
              _LinkTile(
                icon: Symbols.code_rounded,
                title: 'aboutScreenOpenSourceLicensesTitle'.tr(),
                onTap: () {
                  showLicensePage(
                    context: context,
                    applicationName: info.appName,
                    applicationVersion: 'Version ${info.version}',
                  );
                },
                // The license list is a page the app itself draws, so it
                // gets the in-app chevron rather than the "opens outside"
                // glyph.
                external: false,
              ),
            ],
          ),
        ),
        _SectionLabel('aboutScreenDeveloperSectionTitle'.tr()),
        _Card(
          child: Column(
            children: [
              _LinkTile(
                icon: Symbols.mail_rounded,
                title: 'aboutScreenContactUsTitle'.tr(),
                subtitle: 'lily@solsynth.dev',
                onTap: () => _open('mailto:lily@solsynth.dev'),
              ),
              _LinkTile(
                icon: Symbols.copyright_rounded,
                title: 'aboutScreenLicenseTitle'.tr(),
                subtitle: 'aboutScreenLicenseContent'.tr(),
                onTap: () => _open(
                  'https://github.com/Solsynth/Solian/blob/v3/LICENSE.txt',
                ),
              ),
              if (kIsWeb || !(Platform.isMacOS || Platform.isIOS))
                _LinkTile(
                  icon: Symbols.favorite_rounded,
                  title: 'donate'.tr(),
                  subtitle: 'donateDescription'.tr(),
                  onTap: () => _open('https://afdian.com/@littlesheep'),
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            SolSpace.xxl,
            SolSpace.xxl,
            SolSpace.xxl,
            SolSpace.lg,
          ),
          child: Column(
            children: [
              Text(
                'aboutScreenCopyright'.tr(
                  args: [DateTime.now().year.toString()],
                ),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: SolSpace.xs),
              Text(
                'aboutScreenMadeWith'.tr(),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
                textAlign: TextAlign.center,
              ),
            ],
          ),
        ),
      ],
    );
  }

  static Future<void> _open(String url) async {
    final uri = Uri.parse(url);
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri, mode: LaunchMode.externalApplication);
    }
  }
}

/// The mark, the name and the one-line answer to "what is this".
///
/// The page opens on the identity, not on a bar repeating it: the pill above
/// carries the page's name, so the content starts with the thing itself.
class _Hero extends StatelessWidget {
  final PackageInfo info;

  const _Hero({required this.info});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Padding(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.xxl,
        SolSpace.lg,
        SolSpace.xxl,
        SolSpace.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ClipRRect(
            borderRadius: BorderRadius.circular(22),
            child: Image.asset(
              'assets/icons/icon.webp',
              width: 96,
              height: 96,
              filterQuality: FilterQuality.medium,
              excludeFromSemantics: true,
            ),
          ),
          const SizedBox(height: SolSpace.lg),
          Text(
            info.appName,
            style: theme.textTheme.headlineMedium?.copyWith(
              fontWeight: FontWeight.w800,
            ),
          ),
          const SizedBox(height: SolSpace.xs),
          Text(
            'aboutScreenVersionInfo'.tr(
              args: [info.version, info.buildNumber],
            ),
            style: theme.textTheme.bodyMedium?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: SolSpace.md),
          Text(
            'aboutDescription'.tr(),
            style: theme.textTheme.bodyMedium?.copyWith(
              color: scheme.onSurfaceVariant,
              height: 1.5,
            ),
          ),
        ],
      ),
    );
  }
}

/// Section label above a group of rows: a quiet eyebrow that names the
/// question the group answers, not a heading competing with the hero.
class _SectionLabel extends StatelessWidget {
  final String text;

  const _SectionLabel(this.text);

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        SolSpace.xxl,
        SolSpace.lg,
        SolSpace.xxl,
        SolSpace.sm,
      ),
      child: Text(
        text.toUpperCase(),
        style: theme.textTheme.labelSmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
          letterSpacing: 1.2,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}

/// One card's outside inset, and one row's inside inset.
const _cardMargin = EdgeInsets.symmetric(horizontal: SolSpace.xl);
const _rowPadding = EdgeInsets.symmetric(horizontal: SolSpace.lg);

/// The card primitive: a tonal island of the same paper, no border.
///
/// Rows are separated by space, never by a divider: a hairline between every
/// row reads as a table, and this page is a facts sheet. A real `Material`
/// rather than a decorated box, so rows inside paint their ink on the card's
/// fill.
class _Card extends StatelessWidget {
  final Widget child;

  const _Card({required this.child});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Padding(
      padding: _cardMargin,
      child: Material(
        color: colorScheme.surfaceContainerLow,
        elevation: 0,
        surfaceTintColor: Colors.transparent,
        shadowColor: Colors.transparent,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(SolRadius.card),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: SolSpace.sm),
          child: child,
        ),
      ),
    );
  }
}

/// One fact about the build: the label, then the value under it.
///
/// Stacked rather than set side by side: a package name or a device
/// identifier is one unbreakable word, and a trailing column narrow enough
/// for the longest of them breaks it mid-word. Under the label it has the
/// card's whole width, and the row still reads top-down like every other
/// line on the page.
class _InfoRow extends StatelessWidget {
  final IconData icon;
  final String label;
  final String value;
  final bool selectable;
  final bool copyable;

  const _InfoRow({
    required this.icon,
    required this.label,
    required this.value,
    this.selectable = false,
    this.copyable = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final style = theme.textTheme.bodyMedium;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: SolSpace.lg,
        vertical: SolSpace.md,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 20, color: scheme.onSurfaceVariant),
          const SizedBox(width: SolSpace.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: style?.copyWith(color: scheme.onSurfaceVariant),
                ),
                const SizedBox(height: SolSpace.xxs),
                selectable
                    ? SelectableText(value, style: style)
                    : Text(value, style: style),
              ],
            ),
          ),
          if (copyable)
            IconButton(
              icon: const Icon(Symbols.content_copy_rounded, size: 18),
              color: scheme.onSurfaceVariant,
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints(minWidth: 32, minHeight: 32),
              visualDensity: VisualDensity.compact,
              tooltip: 'copyToClipboardTooltip'.tr(),
              onPressed: () {
                Clipboard.setData(ClipboardData(text: value));
                showSnackBar('copiedToClipboard'.tr());
              },
            ),
        ],
      ),
    );
  }
}

/// One action row: what it opens, and where it goes.
///
/// External links show [Symbols.open_in_new_rounded] — the destination is
/// outside the app. In-app surfaces (the license page) show a chevron, the
/// same affordance every other pushed page in the app uses.
class _LinkTile extends StatelessWidget {
  final IconData icon;
  final String title;
  final String? subtitle;
  final VoidCallback onTap;
  final bool external;

  const _LinkTile({
    required this.icon,
    required this.title,
    this.subtitle,
    required this.onTap,
    this.external = true,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final subtitleText = subtitle;
    final multipleLines = subtitleText?.contains('\n') ?? false;
    return ListTile(
      leading: Padding(
        padding: EdgeInsets.only(top: multipleLines ? 8 : 0),
        child: Icon(icon, size: 22),
      ),
      title: Text(title),
      subtitle: subtitleText != null ? Text(subtitleText) : null,
      isThreeLine: multipleLines,
      trailing: Padding(
        padding: EdgeInsets.only(top: multipleLines ? 8 : 0),
        child: Icon(
          external
              ? Symbols.open_in_new_rounded
              : Symbols.chevron_right_rounded,
          size: 20,
          color: theme.colorScheme.onSurfaceVariant,
        ),
      ),
      onTap: onTap,
      contentPadding: _rowPadding,
      minLeadingWidth: 24,
    );
  }
}
