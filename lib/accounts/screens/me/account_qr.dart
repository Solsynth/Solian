import 'dart:async';
import 'dart:io';

import 'package:ndef/records/well_known/uri.dart';
import 'package:island/accounts/screens/me/account_settings.dart';
import 'package:island/accounts/widgets/account/account_nameplate.dart';
import 'package:island/core/services/nfc_scan_service.dart';
import 'package:auto_route/auto_route.dart';
import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:file_saver/file_saver.dart';
import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:gap/gap.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/auth/models/authorize_client_info.dart';
import 'package:island/auth/public_app.dart';
import 'package:island/auth/widgets/auth_consent.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/core/network/api_error.dart';
import 'package:island/core/utils/currency.dart';
import 'package:island/core/services/deeplink_service.dart';
import 'package:island/core/services/event_bus.dart';
import 'package:island/core/theme.dart';
import 'package:island/discovery/widgets/pill_app_bar.dart';
import 'package:island/drive/widgets/cloud_files.dart';
import 'package:island/route.gr.dart';
import 'package:island/misc/tabs_screen.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:island/shared/widgets/app_scaffold.dart' hide PageBackButton;
import 'package:island/shared/widgets/layouts/sheet_scaffold.dart';
import 'package:island/shared/widgets/page_app_bar.dart';
import 'package:path_provider/path_provider.dart';
import 'package:island/wallets/wallet.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:mobile_scanner/mobile_scanner.dart';
import 'package:qr_flutter/qr_flutter.dart';
import 'package:relative_time/relative_time.dart';
import 'package:screenshot/screenshot.dart';
import 'package:share_plus/share_plus.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:solar_network_sdk/solar_network_sdk.dart';
import 'package:url_launcher/url_launcher.dart';

/// Opens the wallet tab of the tab shell the account pages live in.
///
/// Pushing a tab route stacks a second `TabsScreen` — from inside the shell as
/// well as from above it — and the two collide on the shared scaffold key.
/// This asks the shell for the tab when the caller is inside it, and otherwise
/// navigates, which pops back to the shell and switches it there.
/// `openTabDestination` documents the collision.
void openWalletFromAccount(BuildContext context) {
  if (openTabDestination(context, WalletRoute.name)) return;
  context.router.navigate(const WalletRoute());
}

@RoutePage()
class AccountQrScreen extends HookConsumerWidget {
  const AccountQrScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final user = ref.watch(userInfoProvider);
    final wallet = ref.watch(walletCurrentProvider);
    final supportsPhysicalPassportScan =
        !kIsWeb && (Platform.isAndroid || Platform.isIOS);
    final theme = Theme.of(context);
    final statusTop = MediaQuery.paddingOf(context).top;
    final activeTransferRequest = useState<WalletTransferRequestData?>(null);
    final selectedSection = useState<_QrSectionId>(_QrSectionId.profile);
    final profileQrShot = useMemoized(ScreenshotController.new);
    final transferQrShot = useMemoized(ScreenshotController.new);

    if (user.value == null) {
      return AppScaffold(
        appBarOverContent: true,
        appBar: PillAppBar(
          statusTop: statusTop,
          child: Row(
            children: [
              const PageLeadingButton(),
              const Gap(SolSpace.sm),
              Expanded(
                child: Text(
                  'accountQrCodeTitle'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.appBarTheme.titleTextStyle,
                ),
              ),
            ],
          ),
        ),
        body: const SizedBox.shrink(),
      );
    }

    final account = user.value!;
    final profileUrl = 'https://solian.app/accounts/${account.name}';
    final transferWallet = wallet.value;
    final requestData = activeTransferRequest.value;
    final transferQrData = requestData != null
        ? buildWalletTransferRequestShareUrl(requestData.id)
        : transferWallet?.publicId != null
        ? buildWalletTransferQrData(
            publicId: transferWallet!.publicId!,
            displayName: account.nick,
          )
        : null;
    final transferShareLink = requestData != null
        ? buildWalletTransferRequestShareUrl(requestData.id)
        : transferWallet?.publicId != null
        ? buildWalletTransferQrData(
            publicId: transferWallet!.publicId!,
            displayName: account.nick,
          )
        : null;

    Future<void> startTransferFromRequest(String requestId) async {
      try {
        showLoadingModal(context);
        if (context.mounted) hideLoadingModal(context);
        await handleWalletTransferRequestDeepLink(
          context: context,
          ref: ref,
          requestId: requestId,
        );
      } catch (err) {
        if (context.mounted) hideLoadingModal(context);
        showErrorAlert(err);
      }
    }

    Future<void> enableWalletId(String walletId) async {
      try {
        showLoadingModal(context);
        await ref
            .read(solarNetworkClientProvider)
            .wallet
            .enablePublicId(walletId);
        ref.invalidate(walletCurrentProvider);
        ref.invalidate(walletListProvider);
        if (context.mounted) {
          hideLoadingModal(context);
          showSnackBar('walletPublicIdEnabled'.tr());
        }
      } catch (err) {
        if (context.mounted) hideLoadingModal(context);
        showErrorAlert(err);
      }
    }

    Future<void> createTransferRequestFlow(SnWallet wallet) async {
      final draft = await showModalBottomSheet<_TransferRequestDraft>(
        context: context,
        useRootNavigator: true,
        isScrollControlled: true,
        builder: (context) => _TransferRequestSheet(
          walletId: wallet.id,
          walletPublicId: wallet.publicId!,
        ),
      );
      if (draft == null) return;

      try {
        if (!context.mounted) return;
        showLoadingModal(context);
        final request = await createWalletTransferRequest(
          ref,
          amount: draft.amount,
          currency: draft.currency,
          walletId: wallet.id,
          remark: draft.remark,
          expirationHours: draft.expirationHours,
          freeze: draft.freeze,
          requireConfirmation: draft.requireConfirmation,
        );
        activeTransferRequest.value = request;
        if (context.mounted) {
          hideLoadingModal(context);
          showSnackBar('accountQrRequestCreated'.tr());
        }
      } catch (err) {
        if (context.mounted) hideLoadingModal(context);
        showErrorAlert(err);
      }
    }

    Future<Uint8List?> captureQrCard(ScreenshotController controller) async {
      return await controller.capture(
        pixelRatio: MediaQuery.of(context).devicePixelRatio,
      );
    }

    Future<void> shareQrImage(
      ScreenshotController controller, {
      required String fileName,
      String? fallbackText,
    }) async {
      try {
        final bytes = await captureQrCard(controller);
        if (bytes == null) return;

        if (kIsWeb) {
          if (fallbackText != null) {
            await SharePlus.instance.share(ShareParams(text: fallbackText));
          }
          return;
        }

        final directory = await getTemporaryDirectory();
        final file = File('${directory.path}/$fileName.png');
        await file.writeAsBytes(bytes, flush: true);
        await Share.shareXFiles([XFile(file.path)]);
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> saveQrImage(
      ScreenshotController controller, {
      required String fileName,
    }) async {
      try {
        final bytes = await captureQrCard(controller);
        if (bytes == null) return;
        await FileSaver.instance.saveFile(
          name: fileName,
          bytes: bytes,
          fileExtension: 'png',
          mimeType: MimeType.png,
        );
        showSnackBar('accountQrImageSaved'.tr());
      } catch (err) {
        showErrorAlert(err);
      }
    }

    Future<void> openScanner() async {
      final value = await showModalBottomSheet<String>(
        context: context,
        isScrollControlled: true,
        builder: (context) => const _AccountQrScannerSheet(),
      );
      if (value == null || !context.mounted) return;

      final qrChallengeId = parseAuthQrChallengeId(value);
      if (qrChallengeId != null) {
        await handleQrLoginChallengeScan(
          context: context,
          ref: ref,
          qrChallengeId: qrChallengeId,
        );
        return;
      }

      final requestId = parseWalletTransferRequestId(value);
      if (requestId != null) {
        await startTransferFromRequest(requestId);
        return;
      }

      final transferPayload = parseWalletTransferQrPayload(value);
      if (transferPayload != null) {
        await handleWalletTransferPayloadDeepLink(
          context: context,
          ref: ref,
          payload: transferPayload,
        );
        return;
      }

      // ponytail: matches /auth/device?code=XXXX-XXXX from the doc
      final deviceCode = _parseDeviceAuthUserCode(value);
      if (deviceCode != null) {
        await _checkAndShowDeviceApproval(context, ref, deviceCode);
        return;
      }

      final target = _resolveScannedAccountName(value);
      if (target != null) {
        await context.router.push(AccountProfileRoute(name: target));
        return;
      }

      final uri = Uri.tryParse(value);
      if (uri != null && solianLinkToRoutePath(uri) != null) {
        eventBus.fire(SolianDeepLinkEvent(uri));
        return;
      }

      if (uri != null && (uri.hasScheme || uri.hasAuthority)) {
        await launchUrl(uri, mode: LaunchMode.externalApplication);
        return;
      }

      showSnackBar('accountQrScanUnsupported'.tr());
    }

    Future<void> openNfcScanner() async {
      if (!supportsPhysicalPassportScan) return;
      await showModalBottomSheet(
        context: context,
        isScrollControlled: true,
        useRootNavigator: true,
        builder: (context) => const _PhysicalPassportScanSheet(),
      );
    }

    Widget buildProfileMode() {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Screenshot(
            controller: profileQrShot,
            child: _QrPanel(
              data: profileUrl,
              embedImage: account.profilePicture != null
                  ? CloudImageWidget.provider(
                      file: account.profilePicture!,
                      serverUrl: ref.watch(serverUrlProvider),
                    )
                  : null,
              caption: '@${account.name}',
            ),
          ),
          const Gap(SolSpace.lg),
          Row(
            spacing: SolSpace.md,
            children: [
              Expanded(
                child: FilledButton.tonalIcon(
                  onPressed: () => shareQrImage(
                    profileQrShot,
                    fileName: 'profile-qr',
                    fallbackText: profileUrl,
                  ),
                  icon: const Icon(Symbols.share),
                  label: Text('share').tr(),
                ),
              ),
              Expanded(
                child: FilledButton.tonalIcon(
                  onPressed: () =>
                      saveQrImage(profileQrShot, fileName: 'profile-qr'),
                  icon: const Icon(Symbols.download),
                  label: Text('save').tr(),
                ),
              ),
            ],
          ),
        ],
      );
    }

    Widget buildTransferMode() {
      return wallet.when(
        data: (currentWallet) {
          if (currentWallet == null) {
            return _TransferUnavailableCard(
              onOpenWallet: () => openWalletFromAccount(context),
              messageKey: 'accountQrWalletUnavailable',
            );
          }
          if (currentWallet.publicId == null) {
            return _TransferUnavailableCard(
              onOpenWallet: () => openWalletFromAccount(context),
              onEnableWalletId: () => enableWalletId(currentWallet.id),
              messageKey: 'accountQrTransferUnavailable',
            );
          }

          final hasRequest = activeTransferRequest.value != null;
          final requestDetail = hasRequest
              ? 'accountQrTransferRequestSummary'.tr(
                  namedArgs: {
                    'amount': activeTransferRequest.value!.amount
                        .toStringAsFixed(2),
                    'currency': walletCurrencyShort(
                      activeTransferRequest.value!.currency,
                    ),
                    'expiry': DateFormat.yMd().add_Hm().format(
                      activeTransferRequest.value!.expiresAt,
                    ),
                  },
                )
              : null;

          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (transferQrData != null)
                Screenshot(
                  controller: transferQrShot,
                  child: _QrPanel(
                    data: transferQrData,
                    embedImage: const AssetImage('assets/icons/icon.webp'),
                    caption: hasRequest
                        ? '${activeTransferRequest.value!.amount.toStringAsFixed(2)} ${walletCurrencyShort(activeTransferRequest.value!.currency)}'
                        : currentWallet.publicId,
                  ),
                ),
              const Gap(SolSpace.lg),
              _QrDataStrip(
                label: hasRequest
                    ? 'accountQrTransferRequestLabel'.tr()
                    : 'walletPublicId'.tr(),
                value: hasRequest
                    ? transferShareLink!
                    : currentWallet.publicId!,
                detail: requestDetail,
                copyMessage: hasRequest
                    ? 'copied'.tr()
                    : 'walletPublicIdCopied'.tr(),
              ),
              const Gap(SolSpace.lg),
              if (transferQrData != null) ...[
                Row(
                  spacing: SolSpace.md,
                  children: [
                    Expanded(
                      child: FilledButton.tonalIcon(
                        onPressed: () => shareQrImage(
                          transferQrShot,
                          fileName: 'transfer-qr',
                          fallbackText: transferShareLink,
                        ),
                        icon: const Icon(Symbols.share),
                        label: Text('share').tr(),
                      ),
                    ),
                    Expanded(
                      child: FilledButton.tonalIcon(
                        onPressed: () => saveQrImage(
                          transferQrShot,
                          fileName: 'transfer-qr',
                        ),
                        icon: const Icon(Symbols.download),
                        label: Text('save').tr(),
                      ),
                    ),
                  ],
                ),
                const Gap(SolSpace.md),
              ],
              FilledButton.icon(
                onPressed: () => createTransferRequestFlow(currentWallet),
                icon: const Icon(Symbols.request_quote),
                label: Text(
                  hasRequest
                      ? 'accountQrRequestRefresh'.tr()
                      : 'accountQrRequestCreate'.tr(),
                ),
              ),
              if (hasRequest) ...[
                const Gap(SolSpace.sm),
                TextButton.icon(
                  onPressed: () => activeTransferRequest.value = null,
                  icon: const Icon(Symbols.qr_code_2),
                  label: Text('accountQrRequestClear').tr(),
                ),
              ],
            ],
          );
        },
        loading: () => const Padding(
          padding: EdgeInsets.symmetric(vertical: SolSpace.xxxl),
          child: Center(child: CircularProgressIndicator.adaptive()),
        ),
        error: (_, _) => _TransferUnavailableCard(
          onOpenWallet: () => openWalletFromAccount(context),
          messageKey: 'accountQrTransferUnavailable',
        ),
      );
    }

    final modeContent = switch (selectedSection.value) {
      _QrSectionId.profile => buildProfileMode(),
      _QrSectionId.transfer => buildTransferMode(),
      _QrSectionId.deviceAuth => const _DeviceAuthSection(),
    };

    final pageHorizontal = solPagePadding(context);

    return AppScaffold(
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
                  'accountQrCodeTitle'.tr(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.appBarTheme.titleTextStyle,
                ),
              ),
            ),
            if (supportsPhysicalPassportScan)
              IconButton(
                onPressed: openNfcScanner,
                tooltip: 'scanPhysicalPassport'.tr(),
                icon: const Icon(Symbols.nfc),
              ),
            IconButton(
              onPressed: openScanner,
              tooltip: 'accountQrScannerTitle'.tr(),
              icon: const Icon(Symbols.qr_code_scanner),
            ),
          ],
        ),
      ),
      body: ListView(
        padding: EdgeInsets.fromLTRB(
          pageHorizontal.left,
          statusTop + kPillAppBarHeight + SolSpace.sm,
          pageHorizontal.right,
          SolSpace.huge + MediaQuery.viewPaddingOf(context).bottom,
        ),
        children: [
          Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 560),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  _QrIdentityHero(account: account, profileUrl: profileUrl),
                  const Gap(SolSpace.lg),
                  _QrModeSegmentBar(
                    selected: selectedSection.value,
                    transferLabel: activeTransferRequest.value != null
                        ? 'accountQrTransferRequestSectionTitle'.tr()
                        : 'accountQrTransferSectionTitle'.tr(),
                    onChanged: (section) => selectedSection.value = section,
                  ),
                  const Gap(SolSpace.lg),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 220),
                    switchInCurve: Curves.easeOutCubic,
                    switchOutCurve: Curves.easeInCubic,
                    child: KeyedSubtree(
                      key: ValueKey(selectedSection.value),
                      child: _QrContentFrame(
                        title: switch (selectedSection.value) {
                          _QrSectionId.profile =>
                            'accountQrProfileSectionTitle'.tr(),
                          _QrSectionId.transfer =>
                            activeTransferRequest.value != null
                                ? 'accountQrTransferRequestSectionTitle'.tr()
                                : 'accountQrTransferSectionTitle'.tr(),
                          _QrSectionId.deviceAuth =>
                            'accountQrDeviceAuthSectionTitle'.tr(),
                        },
                        subtitle: switch (selectedSection.value) {
                          _QrSectionId.profile => 'accountQrCodeHint'.tr(),
                          _QrSectionId.transfer =>
                            activeTransferRequest.value != null
                                ? 'accountQrTransferRequestHint'.tr()
                                : 'accountQrTransferHint'.tr(),
                          _QrSectionId.deviceAuth =>
                            'accountQrDeviceAuthHint'.tr(),
                        },
                        child: modeContent,
                      ),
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

class _QrIdentityHero extends StatelessWidget {
  final SnAccount account;
  final String profileUrl;

  const _QrIdentityHero({required this.account, required this.profileUrl});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final hasBackground = account.profile.background != null;
    final ink = hasBackground ? Colors.white : colorScheme.onSurface;
    final mutedInk = hasBackground
        ? Colors.white.withValues(alpha: 0.78)
        : colorScheme.onSurfaceVariant;
    final badgeBg = hasBackground
        ? Colors.black.withValues(alpha: 0.34)
        : colorScheme.surfaceContainerHigh;

    return ClipRRect(
      borderRadius: SolRadius.cardRadius,
      child: Container(
        decoration: BoxDecoration(color: colorScheme.surfaceContainerLow),
        child: Stack(
          children: [
            if (hasBackground)
              Positioned.fill(
                child: CloudImageWidget(
                  file: account.profile.background!,
                  fit: BoxFit.cover,
                  imageOnly: true,
                ),
              ),
            if (hasBackground)
              Positioned.fill(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    gradient: LinearGradient(
                      begin: Alignment.topCenter,
                      end: Alignment.bottomCenter,
                      colors: [
                        Colors.black.withValues(alpha: 0.16),
                        Colors.black.withValues(alpha: 0.74),
                      ],
                    ),
                  ),
                ),
              ),
            Padding(
              padding: SolInsets.card,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.sm + 2,
                          vertical: SolSpace.xs,
                        ),
                        decoration: BoxDecoration(
                          color: badgeBg,
                          borderRadius: SolRadius.pillRadius,
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(Symbols.qr_code_2, size: 15, color: ink),
                            const Gap(SolSpace.xs + 2),
                            Text(
                              'SOLARPASS',
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: ink,
                                letterSpacing: 1.2,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ],
                        ),
                      ),
                      const Spacer(),
                      Icon(
                        Symbols.verified_user,
                        size: 18,
                        color: hasBackground
                            ? Colors.white.withValues(alpha: 0.85)
                            : colorScheme.primary,
                      ),
                    ],
                  ),
                  Gap(hasBackground ? SolSpace.huge : SolSpace.xl),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.center,
                    children: [
                      ProfilePictureWidget(
                        file: account.profile.picture,
                        fallbackName: account.nick,
                        radius: 26,
                      ),
                      const Gap(SolSpace.md),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              account.nick,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.titleLarge?.copyWith(
                                color: ink,
                                fontWeight: FontWeight.w700,
                                letterSpacing: -0.3,
                              ),
                            ),
                            const Gap(SolSpace.xxs),
                            Text(
                              '@${account.name}',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.bodyMedium?.copyWith(
                                color: mutedInk,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  const Gap(SolSpace.lg),
                  Material(
                    color: badgeBg,
                    borderRadius: BorderRadius.circular(SolRadius.sm),
                    clipBehavior: Clip.antiAlias,
                    child: InkWell(
                      onTap: () {
                        Clipboard.setData(ClipboardData(text: profileUrl));
                        showSnackBar('copied'.tr());
                      },
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.md,
                          vertical: SolSpace.sm,
                        ),
                        child: Row(
                          children: [
                            Icon(Symbols.link, size: 16, color: mutedInk),
                            const Gap(SolSpace.sm),
                            Expanded(
                              child: Text(
                                profileUrl,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.bodySmall?.copyWith(
                                  color: ink.withValues(alpha: 0.88),
                                  fontFamily: 'monospace',
                                ),
                              ),
                            ),
                            const Gap(SolSpace.sm),
                            Icon(
                              Symbols.content_copy,
                              size: 15,
                              color: mutedInk,
                            ),
                          ],
                        ),
                      ),
                    ),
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

class _QrModeSegmentBar extends StatelessWidget {
  final _QrSectionId selected;
  final String transferLabel;
  final ValueChanged<_QrSectionId> onChanged;

  const _QrModeSegmentBar({
    required this.selected,
    required this.transferLabel,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final segments = [
      (
        value: _QrSectionId.profile,
        icon: Symbols.person,
        label: 'accountQrProfileSectionTitle'.tr(),
      ),
      (
        value: _QrSectionId.transfer,
        icon: Symbols.swap_horiz,
        label: transferLabel,
      ),
      (
        value: _QrSectionId.deviceAuth,
        icon: Symbols.phonelink_lock,
        label: 'accountQrDeviceAuthSectionTitle'.tr(),
      ),
    ];

    return Container(
      padding: const EdgeInsets.all(SolSpace.xs),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.menuRadius,
      ),
      child: Row(
        children: [
          for (var i = 0; i < segments.length; i++) ...[
            if (i > 0) const Gap(SolSpace.xs),
            Expanded(
              child: _buildItem(
                theme: theme,
                colorScheme: colorScheme,
                icon: segments[i].icon,
                label: segments[i].label,
                isSelected: segments[i].value == selected,
                onTap: () => onChanged(segments[i].value),
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildItem({
    required ThemeData theme,
    required ColorScheme colorScheme,
    required IconData icon,
    required String label,
    required bool isSelected,
    required VoidCallback onTap,
  }) {
    final fg = isSelected
        ? colorScheme.onPrimaryContainer
        : colorScheme.onSurfaceVariant;

    return Material(
      color: Colors.transparent,
      borderRadius: BorderRadius.circular(SolRadius.md),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          padding: const EdgeInsets.symmetric(
            horizontal: SolSpace.sm,
            vertical: SolSpace.sm + 2,
          ),
          decoration: BoxDecoration(
            color: isSelected
                ? colorScheme.primaryContainer
                : Colors.transparent,
            borderRadius: BorderRadius.circular(SolRadius.md),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(icon, size: 18, color: fg),
              const Gap(SolSpace.xs),
              Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.labelMedium?.copyWith(
                  color: fg,
                  fontWeight: isSelected ? FontWeight.w700 : FontWeight.w500,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _QrContentFrame extends StatelessWidget {
  final String title;
  final String subtitle;
  final Widget child;

  const _QrContentFrame({
    required this.title,
    required this.subtitle,
    required this.child,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    return Container(
      padding: SolInsets.card,
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerLow,
        borderRadius: SolRadius.cardRadius,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          const Gap(SolSpace.xs),
          Text(
            subtitle,
            style: theme.textTheme.bodySmall?.copyWith(
              color: colorScheme.onSurfaceVariant,
              height: 1.4,
            ),
          ),
          const Gap(SolSpace.xl),
          child,
        ],
      ),
    );
  }
}

class _QrDataStrip extends StatelessWidget {
  final String label;
  final String value;
  final String? detail;
  final String? copyMessage;

  const _QrDataStrip({
    required this.label,
    required this.value,
    this.detail,
    this.copyMessage,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(
        SolSpace.lg,
        SolSpace.md,
        SolSpace.sm,
        SolSpace.md,
      ),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainer,
        borderRadius: BorderRadius.circular(SolRadius.md),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
                const Gap(SolSpace.xs),
                SelectableText(
                  value,
                  style: theme.textTheme.titleSmall?.copyWith(
                    color: colorScheme.onSurface,
                    fontWeight: FontWeight.w700,
                    fontFamily: 'monospace',
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
                if (detail != null) ...[
                  const Gap(SolSpace.sm),
                  Text(
                    detail!,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
          ),
          IconButton(
            onPressed: () {
              Clipboard.setData(ClipboardData(text: value));
              showSnackBar(copyMessage ?? 'copied'.tr());
            },
            tooltip: 'copy'.tr(),
            icon: Icon(
              Symbols.content_copy,
              size: 18,
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _QrPanel extends StatelessWidget {
  final String data;
  final ImageProvider<Object>? embedImage;
  final String? caption;

  const _QrPanel({required this.data, this.embedImage, this.caption});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final qrBackground = colorScheme.surfaceContainerLowest;
    final qrForeground = colorScheme.onSurface;

    return Center(
      child: Container(
        padding: const EdgeInsets.fromLTRB(
          SolSpace.xl,
          SolSpace.xl,
          SolSpace.xl,
          SolSpace.lg,
        ),
        decoration: BoxDecoration(
          color: qrBackground,
          borderRadius: BorderRadius.circular(SolRadius.xl),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            QrImageView(
              data: data,
              version: QrVersions.auto,
              size: 224,
              embeddedImage: embedImage,
              embeddedImageStyle: const QrEmbeddedImageStyle(
                size: Size(40, 40),
              ),
              errorCorrectionLevel: QrErrorCorrectLevel.H,
              eyeStyle: QrEyeStyle(
                eyeShape: QrEyeShape.circle,
                color: qrForeground,
              ),
              dataModuleStyle: QrDataModuleStyle(
                dataModuleShape: QrDataModuleShape.circle,
                color: qrForeground,
              ),
              backgroundColor: qrBackground,
            ),
            if (caption != null && caption!.isNotEmpty) ...[
              const Gap(SolSpace.sm),
              Text(
                caption!,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.labelMedium?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                  fontFamily: 'monospace',
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

enum _QrSectionId { profile, transfer, deviceAuth }

class _TransferUnavailableCard extends StatelessWidget {
  final VoidCallback onOpenWallet;
  final VoidCallback? onEnableWalletId;
  final String messageKey;

  const _TransferUnavailableCard({
    required this.onOpenWallet,
    required this.messageKey,
    this.onEnableWalletId,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.all(SolSpace.lg),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainer,
        borderRadius: BorderRadius.circular(SolRadius.md),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 40,
            height: 40,
            decoration: BoxDecoration(
              color: colorScheme.secondaryContainer,
              borderRadius: BorderRadius.circular(SolRadius.sm),
            ),
            alignment: Alignment.center,
            child: Icon(
              Symbols.account_balance_wallet,
              size: 20,
              color: colorScheme.onSecondaryContainer,
            ),
          ),
          const Gap(SolSpace.md),
          Text(
            messageKey.tr(),
            style: theme.textTheme.bodyMedium?.copyWith(
              color: colorScheme.onSurfaceVariant,
              height: 1.45,
            ),
          ),
          const Gap(SolSpace.lg),
          Wrap(
            spacing: SolSpace.md,
            runSpacing: SolSpace.sm,
            children: [
              if (onEnableWalletId != null)
                FilledButton.icon(
                  onPressed: onEnableWalletId,
                  icon: const Icon(Symbols.credit_card_heart),
                  label: Text('accountQrEnableWalletId').tr(),
                ),
              FilledButton.tonalIcon(
                onPressed: onOpenWallet,
                icon: const Icon(Symbols.account_balance_wallet),
                label: Text('accountQrOpenWallet').tr(),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _TransferRequestDraft {
  final double amount;
  final String currency;
  final String? remark;
  final int expirationHours;
  final bool freeze;
  final bool requireConfirmation;

  const _TransferRequestDraft({
    required this.amount,
    required this.currency,
    required this.expirationHours,
    required this.freeze,
    required this.requireConfirmation,
    this.remark,
  });
}

class _TransferRequestSheet extends StatefulWidget {
  final String walletId;
  final String walletPublicId;

  const _TransferRequestSheet({
    required this.walletId,
    required this.walletPublicId,
  });

  @override
  State<_TransferRequestSheet> createState() => _TransferRequestSheetState();
}

class _TransferRequestSheetState extends State<_TransferRequestSheet> {
  final amountController = TextEditingController();
  final remarkController = TextEditingController();
  String selectedCurrency = 'golds';
  int expirationHours = 24;
  bool freeze = false;
  bool requireConfirmation = false;

  String _formatExpiryLabel(int hours) {
    return hours == 1 ? '1 hour' : '$hours hours';
  }

  @override
  void dispose() {
    amountController.dispose();
    remarkController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final inputBorder = OutlineInputBorder(
      borderRadius: SolRadius.inputRadius,
      borderSide: BorderSide.none,
    );

    InputDecoration tonalInput({
      required String labelText,
      String? hintText,
      String? suffixText,
      bool alignLabelWithHint = false,
    }) {
      return InputDecoration(
        labelText: labelText,
        hintText: hintText,
        suffixText: suffixText,
        alignLabelWithHint: alignLabelWithHint,
        filled: true,
        fillColor: colorScheme.surfaceContainerLowest,
        contentPadding: SolInsets.input,
        border: inputBorder,
        enabledBorder: inputBorder,
        focusedBorder: inputBorder,
        disabledBorder: inputBorder,
      );
    }

    return SheetScaffold(
      titleText: 'accountQrRequestCreate'.tr(),
      child: Column(
        children: [
          Expanded(
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(
                SolSpace.xl,
                SolSpace.xs,
                SolSpace.xl,
                SolSpace.xl,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                spacing: SolSpace.lg,
                children: [
                  Text(
                    'accountQrRequestSheetHint'.tr(),
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                      height: 1.4,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.all(SolSpace.lg),
                    decoration: BoxDecoration(
                      color: colorScheme.surfaceContainer,
                      borderRadius: SolRadius.cardRadius,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        TextField(
                          controller: amountController,
                          keyboardType: const TextInputType.numberWithOptions(
                            decimal: true,
                          ),
                          inputFormatters: [
                            FilteringTextInputFormatter.allow(
                              RegExp(r'^\d+\.?\d{0,2}'),
                            ),
                          ],
                          style: theme.textTheme.headlineSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                          decoration: tonalInput(
                            labelText: 'transferAmount'.tr(),
                            hintText: '0.00',
                            suffixText: walletCurrencyShort(selectedCurrency),
                          ),
                          onTapOutside: (_) =>
                              FocusManager.instance.primaryFocus?.unfocus(),
                        ),
                        const Gap(SolSpace.md),
                        Container(
                          padding: const EdgeInsets.all(SolSpace.xs),
                          decoration: BoxDecoration(
                            color: colorScheme.surfaceContainerLowest,
                            borderRadius: SolRadius.menuRadius,
                          ),
                          child: Row(
                            children: [
                              for (
                                var i = 0;
                                i < kCurrencyIconData.length;
                                i++
                              ) ...[
                                if (i > 0) const Gap(SolSpace.xs),
                                Expanded(
                                  child: Builder(
                                    builder: (context) {
                                      final entry = kCurrencyIconData.entries
                                          .elementAt(i);
                                      final isSelected =
                                          entry.key == selectedCurrency;
                                      final fg = isSelected
                                          ? colorScheme.onPrimaryContainer
                                          : colorScheme.onSurfaceVariant;
                                      return Material(
                                        color: Colors.transparent,
                                        borderRadius: BorderRadius.circular(
                                          SolRadius.md,
                                        ),
                                        clipBehavior: Clip.antiAlias,
                                        child: InkWell(
                                          onTap: () => setState(
                                            () => selectedCurrency = entry.key,
                                          ),
                                          child: AnimatedContainer(
                                            duration: const Duration(
                                              milliseconds: 180,
                                            ),
                                            curve: Curves.easeOutCubic,
                                            padding: const EdgeInsets.symmetric(
                                              horizontal: SolSpace.sm,
                                              vertical: 10,
                                            ),
                                            decoration: BoxDecoration(
                                              color: isSelected
                                                  ? colorScheme.primaryContainer
                                                  : Colors.transparent,
                                              borderRadius:
                                                  BorderRadius.circular(
                                                    SolRadius.md,
                                                  ),
                                            ),
                                            child: Row(
                                              mainAxisAlignment:
                                                  MainAxisAlignment.center,
                                              mainAxisSize: MainAxisSize.min,
                                              children: [
                                                Icon(
                                                  entry.value,
                                                  size: 16,
                                                  color: fg,
                                                ),
                                                const Gap(SolSpace.xs + 2),
                                                Flexible(
                                                  child: Text(
                                                    walletCurrencyShort(
                                                      entry.key,
                                                    ),
                                                    maxLines: 1,
                                                    overflow:
                                                        TextOverflow.ellipsis,
                                                    style: theme
                                                        .textTheme
                                                        .labelLarge
                                                        ?.copyWith(
                                                          color: fg,
                                                          fontWeight: isSelected
                                                              ? FontWeight.w700
                                                              : FontWeight.w500,
                                                        ),
                                                  ),
                                                ),
                                              ],
                                            ),
                                          ),
                                        ),
                                      );
                                    },
                                  ),
                                ),
                              ],
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.all(SolSpace.lg),
                    decoration: BoxDecoration(
                      color: colorScheme.surfaceContainer,
                      borderRadius: SolRadius.cardRadius,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        TextField(
                          controller: remarkController,
                          maxLines: 3,
                          decoration: tonalInput(
                            alignLabelWithHint: true,
                            labelText: 'transferRemark'.tr(),
                            hintText: 'addRemarkForTransfer'.tr(),
                          ),
                          onTapOutside: (_) =>
                              FocusManager.instance.primaryFocus?.unfocus(),
                        ),
                        const Gap(SolSpace.lg),
                        Text(
                          'accountQrRequestExpiry'.tr(),
                          style: theme.textTheme.labelLarge?.copyWith(
                            color: colorScheme.onSurfaceVariant,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const Gap(SolSpace.sm),
                        Wrap(
                          spacing: SolSpace.sm,
                          runSpacing: SolSpace.sm,
                          children: [
                            for (final hours in const [1, 6, 24, 72, 168])
                              ChoiceChip(
                                label: Text(_formatExpiryLabel(hours)),
                                selected: expirationHours == hours,
                                onSelected: (selected) {
                                  if (selected) {
                                    setState(() => expirationHours = hours);
                                  }
                                },
                              ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.symmetric(vertical: SolSpace.xs),
                    decoration: BoxDecoration(
                      color: colorScheme.surfaceContainer,
                      borderRadius: SolRadius.cardRadius,
                    ),
                    child: Column(
                      children: [
                        SwitchListTile(
                          title: Text('freezeTransfer'.tr()),
                          subtitle: Text('freezeTransferHint'.tr()),
                          value: freeze,
                          onChanged: (value) {
                            setState(() => freeze = value);
                          },
                        ),
                        SwitchListTile(
                          title: Text('requireConfirmation'.tr()),
                          subtitle: Text('requireConfirmationHint'.tr()),
                          value: requireConfirmation,
                          onChanged: (value) {
                            setState(() => requireConfirmation = value);
                          },
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
          ColoredBox(
            color: colorScheme.surfaceContainerLow,
            child: Padding(
              padding: EdgeInsets.fromLTRB(
                SolSpace.xl,
                SolSpace.md,
                SolSpace.xl,
                SolSpace.md + MediaQuery.viewPaddingOf(context).bottom,
              ),
              child: Row(
                children: [
                  Expanded(
                    child: FilledButton.tonal(
                      onPressed: () => Navigator.of(context).pop(),
                      child: Text('cancel'.tr()),
                    ),
                  ),
                  const Gap(SolSpace.md),
                  Expanded(
                    flex: 2,
                    child: FilledButton(
                      onPressed: () {
                        final amount = double.tryParse(amountController.text);
                        if (amount == null || amount <= 0) {
                          showErrorAlert('invalidAmount'.tr());
                          return;
                        }

                        Navigator.of(context).pop(
                          _TransferRequestDraft(
                            amount: amount,
                            currency: selectedCurrency,
                            remark: remarkController.text.trim().isEmpty
                                ? null
                                : remarkController.text.trim(),
                            expirationHours: expirationHours,
                            freeze: freeze,
                            requireConfirmation: requireConfirmation,
                          ),
                        );
                      },
                      child: Text('accountQrRequestCreate').tr(),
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

class _AccountQrScannerSheet extends StatefulWidget {
  const _AccountQrScannerSheet();

  @override
  State<_AccountQrScannerSheet> createState() => _AccountQrScannerSheetState();
}

class _AccountQrScannerSheetState extends State<_AccountQrScannerSheet> {
  final MobileScannerController _controller = MobileScannerController(
    detectionSpeed: DetectionSpeed.normal,
    facing: CameraFacing.back,
    torchEnabled: false,
  );
  bool _hasScanned = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _onDetect(BarcodeCapture capture) async {
    if (_hasScanned) return;

    for (final barcode in capture.barcodes) {
      final code = barcode.rawValue;
      if (code != null && code.isNotEmpty) {
        setState(() => _hasScanned = true);
        await _controller.stop();
        if (!mounted) return;
        Navigator.of(context).pop(code);
        break;
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return SheetScaffold(
      titleText: 'accountQrScannerTitle'.tr(),
      heightFactor: 0.88,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(
              SolSpace.xl,
              0,
              SolSpace.xl,
              SolSpace.md,
            ),
            child: Text(
              'accountQrScannerSheetHint'.tr(),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: SolSpace.xl),
              child: ClipRRect(
                borderRadius: SolRadius.cardRadius,
                child: Stack(
                  alignment: Alignment.center,
                  children: [
                    MobileScanner(controller: _controller, onDetect: _onDetect),
                    Container(
                      width: 248,
                      height: 248,
                      decoration: BoxDecoration(
                        border: Border.all(
                          color: Colors.white.withValues(alpha: 0.9),
                          width: 2.5,
                        ),
                        borderRadius: BorderRadius.circular(SolRadius.xl),
                      ),
                    ),
                    Positioned(
                      bottom: SolSpace.lg,
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: SolSpace.sm,
                          vertical: SolSpace.xs,
                        ),
                        decoration: BoxDecoration(
                          color: Colors.black.withValues(alpha: 0.54),
                          borderRadius: SolRadius.pillRadius,
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            IconButton(
                              onPressed: () => _controller.toggleTorch(),
                              color: Colors.white,
                              icon: ValueListenableBuilder(
                                valueListenable: _controller,
                                builder: (context, state, child) {
                                  return Icon(
                                    state.torchState == TorchState.on
                                        ? Symbols.flashlight_on
                                        : Symbols.flashlight_off,
                                  );
                                },
                              ),
                            ),
                            const Gap(SolSpace.xs),
                            IconButton(
                              onPressed: () => _controller.switchCamera(),
                              color: Colors.white,
                              icon: const Icon(Symbols.cameraswitch),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          Gap(SolSpace.xxl + MediaQuery.viewPaddingOf(context).bottom),
        ],
      ),
    );
  }
}

String? _parseDeviceAuthUserCode(String rawValue) {
  final value = rawValue.trim();
  if (value.isEmpty) return null;

  // Direct user code: XXXX-XXXX
  final codePattern = RegExp(r'^[A-Z]{4}-[A-Z]{4}$');
  if (codePattern.hasMatch(value.toUpperCase())) {
    return value.toUpperCase();
  }

  // Verification URI with code param: /auth/device?code=XXXX-XXXX
  final uri = Uri.tryParse(value);
  if (uri != null) {
    final code = uri.queryParameters['code'];
    if (code != null && codePattern.hasMatch(code.toUpperCase())) {
      return code.toUpperCase();
    }
  }

  return null;
}

String? _resolveScannedAccountName(String rawValue) {
  final value = rawValue.trim();
  if (value.isEmpty) return null;

  final uri = Uri.tryParse(value);
  if (uri != null) {
    final segments = uri.pathSegments;
    final isSolianHost =
        uri.host == 'solian.app' || uri.host.endsWith('.solian.app');
    if (isSolianHost && segments.length >= 2 && segments.first == 'accounts') {
      final name = segments[1].trim();
      return name.isEmpty ? null : name;
    }
  }

  if (!value.contains(' ') && !value.contains('/') && !value.contains('@')) {
    return value;
  }

  return null;
}

String _qrLoginStatusName(int status) {
  return switch (status) {
    1 => 'loginQrCodeStatusScanned'.tr(),
    2 => 'loginQrCodeStatusApproved'.tr(),
    3 => 'loginQrCodeStatusDeclined'.tr(),
    4 => 'expired'.tr(),
    _ => 'loginQrCodeStatusPending'.tr(),
  };
}

/// Terminal state for a QR login challenge, or null while it is still open.
AuthConsentOutcome? _qrLoginOutcome(int status, bool expiredByClock) {
  return switch (status) {
    2 => AuthConsentOutcome.approved,
    3 => AuthConsentOutcome.declined,
    4 => AuthConsentOutcome.expired,
    _ => expiredByClock ? AuthConsentOutcome.expired : null,
  };
}

class _QrLoginChallengeSnapshot {
  final String qrChallengeId;
  final String authChallengeId;
  final int status;
  final DateTime? expiresAt;
  final String? deviceName;
  final int? platform;

  const _QrLoginChallengeSnapshot({
    required this.qrChallengeId,
    required this.authChallengeId,
    required this.status,
    this.expiresAt,
    this.deviceName,
    this.platform,
  });

  factory _QrLoginChallengeSnapshot.fromJson(Map<String, dynamic> json) {
    final rawExpiry = json['expires_at'];
    return _QrLoginChallengeSnapshot(
      qrChallengeId: json['qr_challenge_id'] as String,
      authChallengeId: json['auth_challenge_id'] as String,
      status: switch (json['status']) {
        num value => value.toInt(),
        String value => switch (value.toLowerCase()) {
          'scanned' => 1,
          'approved' => 2,
          'declined' => 3,
          'expired' => 4,
          _ => 0,
        },
        _ => 0,
      },
      expiresAt: rawExpiry is String ? DateTime.tryParse(rawExpiry) : null,
      deviceName: json['device_name'] as String?,
      platform: (json['platform'] as num?)?.toInt(),
    );
  }
}

Future<void> handleQrLoginChallengeScan({
  required BuildContext context,
  required WidgetRef ref,
  required String qrChallengeId,
}) async {
  try {
    showLoadingModal(context);
    final client = ref.read(solarNetworkClientProvider);

    try {
      await client.dio.post('/stargate/auth/qr/$qrChallengeId/scan');
    } on DioException catch (err) {
      if (!{400, 409}.contains(err.response?.statusCode)) rethrow;
    }

    final snapshotResp = await client.dio.get(
      '/stargate/auth/qr/$qrChallengeId',
    );
    final snapshot = _QrLoginChallengeSnapshot.fromJson(
      Map<String, dynamic>.from(snapshotResp.data as Map),
    );

    SnAuthChallenge? challenge;
    try {
      final challengeResp = await client.dio.get(
        '/stargate/auth/challenge/${snapshot.authChallengeId}',
      );
      challenge = SnAuthChallenge.fromJson(
        Map<String, dynamic>.from(challengeResp.data as Map),
      );
    } on DioException {
      challenge = null;
    }

    if (!context.mounted) return;
    hideLoadingModal(context);
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => _QrLoginApprovalSheet(
        qrChallengeId: qrChallengeId,
        snapshot: snapshot,
        challenge: challenge,
      ),
    );
  } catch (err) {
    if (context.mounted) hideLoadingModal(context);
    showErrorAlert(err);
  }
}

/// Consent sheet for a QR login challenge scanned from another device.
///
/// The QR flow has no OAuth client, so the evidence shown is the requesting
/// device (name, platform, IP, location) plus the scopes carried on the linked
/// auth challenge. Polls while open so the sheet reflects a decision made
/// elsewhere, and ends on an explicit terminal screen instead of stale buttons.
class _QrLoginApprovalSheet extends HookConsumerWidget {
  final String qrChallengeId;
  final _QrLoginChallengeSnapshot snapshot;
  final SnAuthChallenge? challenge;

  const _QrLoginApprovalSheet({
    required this.qrChallengeId,
    required this.snapshot,
    required this.challenge,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final account = ref.watch(userInfoProvider).value;

    final isBusy = useState(false);
    final remaining = useState<int?>(null);
    final status = useState(snapshot.status);
    final error = useState<String?>(null);
    final decidedElsewhere = useState(false);
    final settled = useRef(false);

    useEffect(() {
      final expiry = snapshot.expiresAt;
      if (expiry == null) return null;
      void syncRemaining() {
        final diff = expiry.difference(DateTime.now()).inSeconds;
        remaining.value = diff > 0 ? diff : 0;
      }

      syncRemaining();
      final timer = Timer.periodic(const Duration(seconds: 1), (_) {
        syncRemaining();
      });
      return timer.cancel;
    }, [snapshot.qrChallengeId]);

    final expiredByClock = remaining.value != null && remaining.value! <= 0;
    final outcome = _qrLoginOutcome(status.value, expiredByClock);

    useEffect(() {
      if (outcome != null) return null;

      Future<void> poll() async {
        if (settled.value) return;
        final current = status.value;
        if (current == 2 || current == 3 || current == 4) return;
        try {
          final client = ref.read(solarNetworkClientProvider);
          final resp = await client.dio.get('/stargate/auth/qr/$qrChallengeId');
          if (settled.value) return;
          final latest = _QrLoginChallengeSnapshot.fromJson(
            Map<String, dynamic>.from(resp.data as Map),
          );
          if (latest.status != status.value) {
            if (latest.status != 0 && latest.status != 1) {
              decidedElsewhere.value = true;
            }
            status.value = latest.status;
          }
        } on DioException catch (err) {
          // A vanished challenge is equivalent to expiry.
          if (err.response?.statusCode == 404 && !settled.value) {
            decidedElsewhere.value = true;
            status.value = 4;
          }
        } catch (_) {
          // Best effort; the next tick retries.
        }
      }

      final timer = Timer.periodic(const Duration(seconds: 2), (_) => poll());
      return timer.cancel;
    }, [qrChallengeId, outcome]);

    final deviceName =
        challenge?.deviceName ?? snapshot.deviceName ?? 'unknownDevice'.tr();
    final platform = challenge?.platform ?? snapshot.platform;
    final location = [
      challenge?.city,
      challenge?.country,
    ].whereType<String>().where((s) => s.isNotEmpty).join(', ');
    final scopes =
        challenge?.scopes.map((scope) => scope.toString()).toList() ??
        const <String>[];

    Future<void> resolveQrLogin(bool approve) async {
      if (isBusy.value || outcome != null) return;
      isBusy.value = true;
      error.value = null;
      try {
        final client = ref.read(solarNetworkClientProvider);
        // Approving someone else's sign-in is a gated action: the session
        // approving *from* must hold a live elevation first. The shared flow
        // raises that prompt on AUTH_SUDO_REQUIRED and replays the request
        // once; the approval itself grants no elevation.
        await withSudoRetry(
          context,
          ref,
          () => client.dio.post(
            '/stargate/auth/qr/$qrChallengeId/${approve ? 'approve' : 'decline'}',
          ),
          onBeforePrompt: () => isBusy.value = false,
        );
        settled.value = true;
        decidedElsewhere.value = false;
        status.value = approve ? 2 : 3;
        if (!context.mounted) return;
        showSnackBar(
          approve
              ? 'qrLoginApprovedByYou'.tr(args: [deviceName])
              : 'qrLoginDeclinedByYou'.tr(args: [deviceName]),
        );
      } catch (err) {
        error.value = _deviceAuthErrorMessage(err);
      } finally {
        isBusy.value = false;
      }
    }

    final title = 'qrLoginApprovalTitle'.tr();

    if (outcome != null) {
      return SheetScaffold(
        titleText: title,
        heightFactor: 0.7,
        child: SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
            child: AuthResolvedPanel(
              outcome: outcome,
              remoteNote: decidedElsewhere.value
                  ? 'authConsentResolvedElsewhere'.tr()
                  : null,
            ),
          ),
        ),
      );
    }

    return SheetScaffold(
      titleText: title,
      heightFactor: 0.88,
      child: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                child: SingleChildScrollView(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      AuthRequestingAppCard(
                        appName: deviceName,
                        fallbackIcon: authPlatformIcon(platform),
                        subtitle: Text(
                          authPlatformName(platform),
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                      const Gap(18),
                      Container(
                        decoration: BoxDecoration(
                          color: scheme.surfaceContainer,
                          borderRadius: SolRadius.cardRadius,
                        ),
                        child: Column(
                          children: [
                            AuthFactRow(
                              label: 'loginQrCodeStatusLabel'.tr(),
                              value: _qrLoginStatusName(status.value),
                            ),
                            AuthFactRow(
                              label: 'challengeIpAddress'.tr(),
                              value: challenge?.ipAddress,
                            ),
                            AuthFactRow(
                              label: 'challengeLocation'.tr(),
                              value: location.isNotEmpty
                                  ? location
                                  : 'unknown'.tr(),
                            ),
                            if (challenge != null)
                              AuthFactRow(
                                label: 'challengeRequested'.tr(),
                                value: RelativeTime(
                                  context,
                                ).format(challenge!.createdAt),
                              ),
                            if (remaining.value != null)
                              AuthFactRow(
                                label: 'challengeExpiresIn'.tr(),
                                value: 'challengeSeconds'.tr(
                                  args: ['${remaining.value}'],
                                ),
                                valueColor: remaining.value! < 60
                                    ? scheme.error
                                    : null,
                              ),
                          ],
                        ),
                      ),
                      const Gap(SolSpace.xl),
                      Row(
                        children: [
                          Icon(Symbols.shield, size: 16, color: scheme.primary),
                          const Gap(SolSpace.sm),
                          Text(
                            'authorizeAppRequestedPermissions'.tr(),
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ],
                      ),
                      const Gap(SolSpace.md),
                      AuthScopeList(scopes: scopes, dense: true),
                      const Gap(SolSpace.md),
                      if (account != null)
                        AuthAuthorityCard(
                          label: 'authConsentApprovingAs'.tr(),
                          accountName: account.nick.isNotEmpty
                              ? account.nick
                              : account.name,
                          accountHandle: account.name,
                          picture: account.profile.picture,
                        ),
                      const Gap(SolSpace.md),
                      Container(
                        padding: const EdgeInsets.all(SolSpace.lg),
                        decoration: BoxDecoration(
                          color: scheme.surfaceContainer,
                          borderRadius: BorderRadius.circular(SolRadius.md),
                        ),
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Icon(
                              Symbols.verified_user,
                              size: 18,
                              color: scheme.onSurfaceVariant,
                            ),
                            const Gap(SolSpace.md),
                            Expanded(
                              child: Text(
                                'qrLoginApprovalDescription'.tr(),
                                style: theme.textTheme.bodySmall?.copyWith(
                                  color: scheme.onSurfaceVariant,
                                  height: 1.4,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),
                      if (error.value != null) ...[
                        const Gap(SolSpace.md),
                        AuthInlineError(message: error.value),
                      ],
                    ],
                  ),
                ),
              ),
              const Gap(SolSpace.lg),
              Row(
                children: [
                  Expanded(
                    child: FilledButton.tonal(
                      onPressed: isBusy.value
                          ? null
                          : () => resolveQrLogin(false),
                      child: Text('decline'.tr()),
                    ),
                  ),
                  const Gap(SolSpace.md),
                  Expanded(
                    child: FilledButton(
                      onPressed: isBusy.value
                          ? null
                          : () => resolveQrLogin(true),
                      child: isBusy.value
                          ? const SizedBox(
                              width: 20,
                              height: 20,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Text('approve'.tr()),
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
}

Future<void> handleWalletTransferRequestDeepLink({
  required BuildContext context,
  required WidgetRef ref,
  required String requestId,
}) async {
  final request = await getWalletTransferRequest(ref, requestId);
  if (!context.mounted) return;

  final result = await showModalBottomSheet<Map<String, dynamic>>(
    context: context,
    useRootNavigator: true,
    isScrollControlled: true,
    builder: (context) => CreateTransferSheet(
      initialTransferRequestId: request.id,
      initialPayeePublicId: request.payeePublicId,
      initialCurrency: request.currency,
      initialAmount: request.amount,
      initialRemark: request.remark,
      initialFreezeTransfer: request.freeze,
      initialRequireConfirmation: request.requireConfirmation,
      lockPayee: true,
      lockAmount: true,
      lockCurrency: true,
      lockRemark: request.remark != null,
      hideTransferOptions: true,
    ),
  );

  if (result != null && context.mounted) {
    await submitWalletTransfer(context, ref, result);
  }
}

/// A device-code authorization request — the payload backing the verification
/// page at `/auth/device`.
class _DeviceAuthRequest {
  final String userCode;
  final String status;
  final DateTime? expiresAt;

  /// Server-suggested polling interval for the status endpoint.
  final int pollIntervalSeconds;
  final AuthorizeClientInfo clientInfo;

  const _DeviceAuthRequest({
    required this.userCode,
    required this.status,
    required this.clientInfo,
    this.expiresAt,
    this.pollIntervalSeconds = 3,
  });

  bool get isPending => status == 'pending';

  factory _DeviceAuthRequest.fromJson(
    String userCode,
    Map<String, dynamic> json,
  ) {
    final reported = (json['user_code'] as String?)?.trim();
    return _DeviceAuthRequest(
      userCode: reported != null && reported.isNotEmpty ? reported : userCode,
      status: (json['status'] as String?)?.trim().toLowerCase() ?? 'pending',
      expiresAt: _readExpiry(json),
      pollIntervalSeconds: ((json['interval'] as num?)?.toInt() ?? 3).clamp(
        2,
        10,
      ),
      clientInfo: AuthorizeClientInfo.fromJson(json),
    );
  }

  /// Prefer the server-relative `expires_in` over `expires_at` so a device with
  /// a skewed clock cannot make a live request look expired.
  static DateTime? _readExpiry(Map<String, dynamic> json) {
    final expiresIn = json['expires_in'];
    if (expiresIn is num && expiresIn > 0) {
      return DateTime.now().add(Duration(seconds: expiresIn.toInt()));
    }
    final raw = json['expires_at'];
    if (raw is String) return DateTime.tryParse(raw);
    return null;
  }
}

Future<_DeviceAuthRequest> _fetchDeviceAuthRequest(
  WidgetRef ref,
  String userCode,
) async {
  final client = ref.read(solarNetworkClientProvider);
  final response = await client.dio.get(
    '/stargate/auth/open/device/code/${Uri.encodeComponent(userCode)}',
  );
  return _DeviceAuthRequest.fromJson(
    userCode,
    Map<String, dynamic>.from(response.data as Map),
  );
}

/// The terminal state of a device-code request, or null while it can still be
/// decided. [expiredByClock] covers the gap between the local countdown hitting
/// zero and the next status poll landing.
AuthConsentOutcome? _deviceAuthOutcome(String status, bool expiredByClock) {
  switch (status) {
    case 'approved':
      return AuthConsentOutcome.approved;
    case 'declined':
      return AuthConsentOutcome.declined;
    case 'expired':
      return AuthConsentOutcome.expired;
  }
  return expiredByClock ? AuthConsentOutcome.expired : null;
}

String _deviceAuthErrorMessage(Object err) {
  if (err is DioException) {
    // A declined elevation is surfaced as "not completed", never as the raw
    // 403 the server still reports for the un-elevated retry.
    if (isSudoRequired(err)) return 'sudoNotCompleted'.tr();
    final statusCode = err.response?.statusCode;
    if (statusCode == 404) return 'accountQrDeviceAuthInvalidCode'.tr();
    if (statusCode == 400) return 'accountQrDeviceAuthNoLongerPending'.tr();
    final apiError = ApiError.tryParse(err);
    final message = apiError?.displayMessage.trim();
    if (message != null && message.isNotEmpty) return message;
    return err.message ?? 'unknownError'.tr();
  }
  return err.toString();
}

Future<void> _openDeviceAuthFlow(BuildContext context, WidgetRef ref) async {
  final userCode = await showModalBottomSheet<String>(
    context: context,
    isScrollControlled: true,
    useRootNavigator: true,
    builder: (context) => const _DeviceAuthUserCodeSheet(),
  );
  if (userCode == null || !context.mounted) return;
  await _checkAndShowDeviceApproval(context, ref, userCode);
}

/// Device-code entry. Mirrors the web page's "check that the code matches"
/// framing: one box per character, grouped `XXXX-XXXX`, and the action stays
/// disabled until the code is complete.
class _DeviceAuthUserCodeSheet extends HookWidget {
  const _DeviceAuthUserCodeSheet();

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final code = useState('');

    final isComplete = code.value.length == kAuthUserCodeLength;

    void submit() {
      if (!isComplete) return;
      Navigator.of(context).pop(formatAuthUserCode(code.value));
    }

    return SheetScaffold(
      titleText: 'accountQrDeviceAuthEnterCode'.tr(),
      heightFactor: 0.55,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              'accountQrDeviceAuthEnterCodeHint'.tr(),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
                height: 1.4,
              ),
            ),
            const Gap(20),
            AuthUserCodeInput(
              autofocus: true,
              onChanged: (value) => code.value = value,
              onSubmitted: (_) => submit(),
            ),
            const Spacer(),
            FilledButton(
              onPressed: isComplete ? submit : null,
              style: FilledButton.styleFrom(
                minimumSize: const Size.fromHeight(48),
              ),
              child: Text('accountQrDeviceAuthCheck'.tr()),
            ),
          ],
        ),
      ),
    );
  }
}

Future<void> _checkAndShowDeviceApproval(
  BuildContext context,
  WidgetRef ref,
  String userCode,
) async {
  try {
    showLoadingModal(context);
    final request = await _fetchDeviceAuthRequest(ref, userCode);
    if (context.mounted) hideLoadingModal(context);
    if (!context.mounted) return;
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useRootNavigator: true,
      builder: (context) => _DeviceAuthApprovalSheet(request: request),
    );
  } on DioException catch (err) {
    if (context.mounted) hideLoadingModal(context);
    if (err.response?.statusCode == 404) {
      showErrorAlert('accountQrDeviceAuthInvalidCode'.tr());
    } else {
      showErrorAlert(err);
    }
  } catch (err) {
    if (context.mounted) hideLoadingModal(context);
    showErrorAlert(err);
  }
}

class _DeviceAuthSection extends HookConsumerWidget {
  const _DeviceAuthSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'accountQrDeviceAuthDescription'.tr(),
          style: theme.textTheme.bodyMedium?.copyWith(
            color: scheme.onSurfaceVariant,
            height: 1.45,
          ),
        ),
        const Gap(SolSpace.lg),
        Container(
          padding: const EdgeInsets.all(SolSpace.lg),
          decoration: BoxDecoration(
            color: scheme.surfaceContainer,
            borderRadius: BorderRadius.circular(SolRadius.md),
          ),
          child: Column(
            children: [
              _DeviceAuthStep(
                index: 1,
                text: 'accountQrDeviceAuthStepOpen'.tr(),
              ),
              const Gap(SolSpace.md),
              _DeviceAuthStep(
                index: 2,
                text: 'accountQrDeviceAuthStepEnter'.tr(),
              ),
            ],
          ),
        ),
        const Gap(SolSpace.lg),
        FilledButton.icon(
          onPressed: () => _openDeviceAuthFlow(context, ref),
          icon: const Icon(Symbols.vpn_key),
          label: Text('accountQrDeviceAuthEnterCode'.tr()),
        ),
      ],
    );
  }
}

class _DeviceAuthStep extends StatelessWidget {
  final int index;
  final String text;

  const _DeviceAuthStep({required this.index, required this.text});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          width: 24,
          height: 24,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: scheme.primaryContainer,
            shape: BoxShape.circle,
          ),
          child: Text(
            '$index',
            style: theme.textTheme.labelSmall?.copyWith(
              fontWeight: FontWeight.w700,
              color: scheme.onPrimaryContainer,
            ),
          ),
        ),
        const Gap(SolSpace.md),
        Expanded(
          child: Padding(
            padding: const EdgeInsets.only(top: SolSpace.xxs),
            child: Text(
              text,
              style: theme.textTheme.bodyMedium?.copyWith(height: 1.4),
            ),
          ),
        ),
      ],
    );
  }
}

/// The device-code consent sheet.
///
/// Mirrors `auth/device` on the web: the requesting application with its
/// publisher and verification mark, the user code to compare against the
/// requesting device, the requested permissions in plain language, who is
/// approving, and a terminal screen once the request can no longer be decided.
class _DeviceAuthApprovalSheet extends HookConsumerWidget {
  final _DeviceAuthRequest request;

  const _DeviceAuthApprovalSheet({required this.request});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final account = ref.watch(userInfoProvider).value;

    final isBusy = useState(false);
    final status = useState(request.status);
    final remaining = useState<int?>(null);
    final error = useState<String?>(null);

    /// Set when we learn the outcome from a poll rather than from our own tap,
    /// so the end state can say the decision was made elsewhere.
    final decidedElsewhere = useState(false);
    final settled = useRef(false);

    final clientId = request.clientInfo.clientId;
    final profile = clientId == null
        ? null
        : ref.watch(publicAppProvider(clientId)).value;

    useEffect(() {
      final expiry = request.expiresAt;
      if (expiry == null) return null;
      void sync() {
        final diff = expiry.difference(DateTime.now()).inSeconds;
        remaining.value = diff > 0 ? diff : 0;
      }

      sync();
      final timer = Timer.periodic(const Duration(seconds: 1), (_) => sync());
      return timer.cancel;
    }, [request.userCode]);

    final expiredByClock = remaining.value != null && remaining.value! <= 0;
    final outcome = _deviceAuthOutcome(status.value, expiredByClock);

    // Poll while the request is still decidable so a decision made on the web
    // verification page closes the loop here instead of leaving stale buttons.
    // The status endpoint is unauthenticated and cheap; failures are transient
    // and retried on the next tick.
    useEffect(() {
      if (outcome != null) return null;

      Future<void> poll() async {
        if (settled.value || status.value != 'pending') return;
        try {
          final latest = await _fetchDeviceAuthRequest(ref, request.userCode);
          if (settled.value) return;
          if (latest.expiresAt != null) {
            final diff = latest.expiresAt!.difference(DateTime.now()).inSeconds;
            remaining.value = diff > 0 ? diff : 0;
          }
          if (!latest.isPending) {
            decidedElsewhere.value = true;
            status.value = latest.status;
          }
        } catch (_) {
          // Best effort; the next tick retries.
        }
      }

      final timer = Timer.periodic(
        Duration(seconds: request.pollIntervalSeconds),
        (_) => poll(),
      );
      return timer.cancel;
    }, [request.userCode, outcome]);

    Future<void> resolve(bool approve) async {
      if (isBusy.value || outcome != null) return;
      isBusy.value = true;
      error.value = null;
      try {
        final client = ref.read(solarNetworkClientProvider);
        // Binding a device code to this session is elevation-gated like any
        // other approval; the shared flow prompts and replays once.
        await withSudoRetry(
          context,
          ref,
          () => client.dio.post(
            '/stargate/auth/open/device/code/${Uri.encodeComponent(request.userCode)}'
            '/${approve ? 'approve' : 'decline'}',
          ),
          onBeforePrompt: () => isBusy.value = false,
        );
        settled.value = true;
        decidedElsewhere.value = false;
        status.value = approve ? 'approved' : 'declined';
        if (!context.mounted) return;
        showSnackBar(
          approve
              ? 'accountQrDeviceAuthApproved'.tr()
              : 'accountQrDeviceAuthDeclined'.tr(),
        );
      } catch (err) {
        error.value = _deviceAuthErrorMessage(err);
      } finally {
        isBusy.value = false;
      }
    }

    final title = 'accountQrDeviceAuthApprovalTitle'.tr();

    if (outcome != null) {
      return SheetScaffold(
        titleText: title,
        heightFactor: 0.7,
        child: SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
            child: AuthResolvedPanel(
              outcome: outcome,
              remoteNote: decidedElsewhere.value
                  ? 'authConsentResolvedElsewhere'.tr()
                  : null,
            ),
          ),
        ),
      );
    }

    final appName = request.clientInfo.clientName;
    final scopes = request.clientInfo.scopes;

    return SheetScaffold(
      titleText: title,
      heightFactor: 0.88,
      child: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                child: SingleChildScrollView(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      AuthRequestingAppCard.fromClient(
                        clientName: appName,
                        clientPicture: request.clientInfo.picture,
                        clientDescription: request.clientInfo.description,
                        clientHomeUri: request.clientInfo.homeUri,
                        profile: profile,
                      ),
                      const Gap(20),
                      AuthUserCodeCard(userCode: request.userCode),
                      const Gap(20),
                      Row(
                        children: [
                          Icon(Symbols.shield, size: 16, color: scheme.primary),
                          const Gap(8),
                          Text(
                            'authorizeAppRequestedPermissions'.tr(),
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ],
                      ),
                      const Gap(12),
                      AuthScopeList(scopes: scopes, dense: true),
                      const Gap(12),
                      if (account != null)
                        AuthAuthorityCard(
                          label: 'authConsentApprovingAs'.tr(),
                          accountName: account.nick.isNotEmpty
                              ? account.nick
                              : account.name,
                          accountHandle: account.name,
                          picture: account.profile.picture,
                        ),
                      const Gap(12),
                      if (remaining.value != null)
                        AuthFactRow(
                          dense: true,
                          icon: Symbols.timer,
                          label: 'challengeExpiresIn'.tr(),
                          value: 'challengeSeconds'.tr(
                            args: ['${remaining.value}'],
                          ),
                          valueColor: remaining.value! < 60
                              ? scheme.error
                              : null,
                        ),
                      if (error.value != null) ...[
                        const Gap(8),
                        AuthInlineError(message: error.value),
                      ],
                    ],
                  ),
                ),
              ),
              const Gap(SolSpace.lg),
              Row(
                children: [
                  Expanded(
                    child: FilledButton.tonal(
                      onPressed: isBusy.value ? null : () => resolve(false),
                      child: Text('decline'.tr()),
                    ),
                  ),
                  const Gap(SolSpace.md),
                  Expanded(
                    child: FilledButton(
                      onPressed: isBusy.value ? null : () => resolve(true),
                      child: isBusy.value
                          ? const SizedBox(
                              width: 20,
                              height: 20,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Text('approve'.tr()),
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
}

Future<void> handleWalletTransferPayloadDeepLink({
  required BuildContext context,
  required WidgetRef ref,
  required WalletTransferQrPayload payload,
}) async {
  final result = await showModalBottomSheet<Map<String, dynamic>>(
    context: context,
    useRootNavigator: true,
    isScrollControlled: true,
    builder: (context) => CreateTransferSheet(
      initialPayeePublicId: payload.publicId,
      initialPayeeName: payload.displayName,
      initialCurrency: payload.currency,
      initialAmount: payload.amount,
      initialRemark: payload.remark,
      lockPayee: true,
    ),
  );

  if (result != null && context.mounted) {
    await submitWalletTransfer(context, ref, result);
  }
}

class _PhysicalPassportScanSheet extends ConsumerStatefulWidget {
  const _PhysicalPassportScanSheet();

  @override
  ConsumerState<_PhysicalPassportScanSheet> createState() =>
      _PhysicalPassportScanSheetState();
}

class _PhysicalPassportScanSheetState
    extends ConsumerState<_PhysicalPassportScanSheet> {
  bool _isScanning = false;
  SnScanResult? _scanResult;
  String? _error;
  String? _scannedUid; // For claim flow
  bool _isClaiming = false;

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return SheetScaffold(
      heightFactor: 0.5,
      titleText: 'scanPhysicalPassport'.tr(),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (_scanResult == null)
              ...([
                Text(
                  'scanPhysicalPassportDescription'.tr(),
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
                const Gap(24),
              ]),
            if (_scanResult == null) ...[
              FilledButton.tonalIcon(
                onPressed: _isScanning ? null : _scanPassport,
                icon: _isScanning
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Symbols.nfc),
                label: Text(
                  _isScanning
                      ? 'scanning'.tr()
                      : 'scanPhysicalPassportButton'.tr(),
                ),
              ),
              if (_error != null) ...[
                const Gap(16),
                Card(
                  elevation: 0,
                  color: colorScheme.errorContainer,
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Row(
                      children: [
                        Icon(
                          Symbols.error,
                          color: colorScheme.onErrorContainer,
                          size: 20,
                        ),
                        const Gap(8),
                        Expanded(
                          child: Text(
                            _error!,
                            style: TextStyle(
                              color: colorScheme.onErrorContainer,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ] else ...[
              _PhysicalPassportScanResultCard(
                passport: _scanResult!,
                onScanAgain: () {
                  setState(() {
                    _scanResult = null;
                    _error = null;
                    _scannedUid = null;
                  });
                },
              ),
              if (_scanResult!.actions.contains("claim_tag") &&
                  _scannedUid != null) ...[
                const Gap(8),
                FilledButton.icon(
                  onPressed: (_isScanning || _isClaiming)
                      ? null
                      : () => _claimTag(_scanResult!.id),
                  icon: _isClaiming
                      ? const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Symbols.card_membership),
                  label: Text('claimTag').tr(),
                ),
              ],
            ],
            const Gap(16),
          ],
        ),
      ),
    );
  }

  Future<void> _scanPassport() async {
    setState(() {
      _isScanning = true;
      _error = null;
    });

    try {
      final availability = await NfcScanService().checkAvailability();
      if (availability != NFCAvailability.available) {
        setState(() {
          _error = 'nfcNotAvailable'.tr();
          _isScanning = false;
        });
        return;
      }

      final tag = await NfcScanService().scanTag();

      if (tag.ndefAvailable != true) {
        setState(() {
          _error = 'nfcTagNotNdef'.tr();
          _isScanning = false;
        });
        return;
      }

      final records = await NfcScanService().readNdefRecords(tag);
      if (records.isEmpty) {
        setState(() {
          _error = 'nfcTagEmpty'.tr();
          _isScanning = false;
        });
        return;
      }

      final firstRecord = records.first;
      if (firstRecord is! UriRecord || firstRecord.uri == null) {
        setState(() {
          _error = 'nfcTagInvalid'.tr();
          _isScanning = false;
        });
        return;
      }
      final uri = firstRecord.uri!;

      final client = ref.read(solarNetworkClientProvider);
      SnScanResult? result;

      // Check if URI has a path segment (unencrypted tag with entry ID)
      // e.g., solian://phpass/{tag_id}
      if (uri.host == 'phpass' && uri.pathSegments.isNotEmpty) {
        final tagId = uri.pathSegments.first;
        final response = await client.dio.get('/stargate/nfc/tags/$tagId');
        result = SnScanResult.fromJson(response.data);
      } else {
        // Forward all query parameters directly to /stargate/nfc
        // This handles both encrypted (e, c, mac) and unencrypted (uid) tags
        final queryParams = uri.queryParameters;
        if (queryParams.isEmpty) {
          setState(() {
            _error = 'nfcTagInvalid'.tr();
            _isScanning = false;
          });
          return;
        }
        final response = await client.dio.get(
          '/stargate/nfc',
          queryParameters: {...queryParams, 'tag': tag.id},
        );
        result = SnScanResult.fromJson(response.data);
      }

      setState(() {
        _scanResult = result;
        _isScanning = false;
        _scannedUid = tag.id;
      });
    } catch (e) {
      setState(() {
        _error = e.toString();
        _isScanning = false;
      });
    } finally {
      // Always finish NFC session to prevent iOS session leak
      await NfcScanService().finish();
    }
  }

  Future<void> _claimTag(String recordId) async {
    setState(() => _isClaiming = true);

    try {
      final client = ref.read(solarNetworkClientProvider);
      await client.dio.post(
        '/stargate/nfc/tags/claim',
        data: {'record_id': recordId},
      );

      // Refresh the scan result to show claimed status
      final response = await client.dio.get('/stargate/nfc/tags/$recordId');
      final result = SnScanResult.fromJson(response.data);

      setState(() {
        _scanResult = result;
        _isClaiming = false;
      });

      if (mounted) {
        showSnackBar('tagClaimed'.tr());
      }
    } catch (e) {
      setState(() => _isClaiming = false);
      if (mounted) {
        showErrorAlert(e);
      }
    }
  }
}

class _PhysicalPassportScanResultCard extends StatelessWidget {
  final SnScanResult passport;
  final VoidCallback onScanAgain;

  const _PhysicalPassportScanResultCard({
    required this.passport,
    required this.onScanAgain,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (passport.account != null)
          Card(
            margin: EdgeInsets.zero,
            color: colorScheme.surfaceContainer,
            child: InkWell(
              child: AccountNameplate(
                name: passport.account!.name,
                isOutlined: false,
              ),
              onTap: () {
                context.router.push(
                  AccountProfileRoute(name: passport.account!.name),
                );
              },
            ),
          )
        else
          Container(
            padding: const EdgeInsets.all(SolSpace.lg),
            decoration: BoxDecoration(
              color: colorScheme.surfaceContainer,
              borderRadius: SolRadius.cardRadius,
            ),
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
                    const Gap(SolSpace.sm),
                    Text(
                      'physicalPassportScanned'.tr(),
                      style: theme.textTheme.titleSmall?.copyWith(
                        color: colorScheme.onSurface,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ],
                ),
                const Gap(SolSpace.md),
                Text(
                  'ID: ${passport.id}',
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontFamily: 'monospace',
                  ),
                ),
                const Gap(SolSpace.sm),
                Text(
                  'tagNotClaimed',
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ).tr(),
              ],
            ),
          ),
        const Gap(SolSpace.xl),
        FilledButton.tonalIcon(
          onPressed: onScanAgain,
          icon: const Icon(Symbols.nfc),
          label: Text('scanAnother').tr(),
        ),
      ],
    );
  }
}

final scanPhysicalPassportProvider = FutureProvider.autoDispose
    .family<SnScanResult, String>((ref, id) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.dio.get('/stargate/nfc/tags/$id');
      return SnScanResult.fromJson(response.data);
    });

final scanPhysicalPassportByParamsProvider = FutureProvider.autoDispose
    .family<SnScanResult, Map<String, String>>((ref, params) async {
      final client = ref.watch(solarNetworkClientProvider);
      final response = await client.dio.get(
        '/stargate/nfc',
        queryParameters: params,
      );
      return SnScanResult.fromJson(response.data);
    });
