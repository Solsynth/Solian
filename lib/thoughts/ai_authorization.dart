import 'dart:async';

import 'package:dio/dio.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:gap/gap.dart';
import 'package:island/core/network/api_error.dart';
import 'package:island/main.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:url_launcher/url_launcher_string.dart';

const String kAIAuthorizationRequiredCode = 'AI_AUTHORIZATION_REQUIRED';
const String kAIAuthorizationPromptDismissedKey =
    'app_ai_authorization_prompt_dismissed';
const String kDefaultAITermsUrl = 'https://solsynth.dev/terms/user-agreement';

@immutable
class AIAuthorizationRequest {
  const AIAuthorizationRequest({
    this.reason = '',
    this.termsUrl = kDefaultAITermsUrl,
    this.termsVersion = '',
    this.message = '',
  });

  final String reason;
  final String termsUrl;
  final String termsVersion;
  final String message;
}

/// Recognizes the AI authorization error from any API path.
AIAuthorizationRequest? aiAuthorizationRequestFromError(Object error) {
  if (error is! DioException) return null;
  final apiError = ApiError.tryParse(error);
  if (apiError == null || apiError.code != kAIAuthorizationRequiredCode) {
    return null;
  }
  final meta = apiError.meta ?? const <String, dynamic>{};
  final termsUrl = (meta['terms_url']?.toString() ?? '').trim();
  return AIAuthorizationRequest(
    reason: (meta['reason']?.toString() ?? '').trim(),
    termsUrl: termsUrl.isEmpty ? kDefaultAITermsUrl : termsUrl,
    termsVersion: (meta['terms_version']?.toString() ?? '').trim(),
    message: apiError.displayMessage,
  );
}

bool _aiAuthorizationPromptOpen = false;

/// Shows the Solar Network AI authorization request once and, when the user
/// accepts the terms, records acceptance and opens Persona's OAuth page.
///
/// The user's "Not now" choice is remembered on the client so background or
/// repeated API errors do not keep interrupting them. [force] is used by the
/// manual authorization action in the AI console.
Future<void> maybePromptAIAuthorization({
  required SharedPreferences prefs,
  required Dio dio,
  required AIAuthorizationRequest request,
  bool force = false,
}) async {
  if (_aiAuthorizationPromptOpen) return;
  if (!force && (prefs.getBool(kAIAuthorizationPromptDismissedKey) ?? false)) {
    return;
  }
  if (globalOverlay.currentState == null) return;

  _aiAuthorizationPromptOpen = true;
  String? decision;
  try {
    decision = await showOverlayDialog<String>(
      builder: (context, close) =>
          _AIAuthorizationDialog(request: request, onClose: close),
    );
  } finally {
    _aiAuthorizationPromptOpen = false;
  }

  if (decision == 'dismiss') {
    await prefs.setBool(kAIAuthorizationPromptDismissedKey, true);
    return;
  }
  if (decision != 'authorize') return;

  await prefs.setBool(kAIAuthorizationPromptDismissedKey, false);
  await authorizeSolarNetworkAI(dio: dio);
}

/// Accepts the current usage terms and opens Persona's OAuth authorization
/// page in the browser. The terms POST runs first so acceptance is recorded
/// only when the user explicitly chose Authorize.
Future<bool> authorizeSolarNetworkAI({required Dio dio}) async {
  try {
    await dio.post('/persona/auth/oauth/terms');
    final response = await dio.post('/persona/auth/oauth/start');
    final data = response.data;
    final authorizationUrl = data is Map
        ? (data['authorization_url']?.toString() ?? '').trim()
        : '';
    if (authorizationUrl.isEmpty) {
      showErrorAlert('aiAuthorizationMissingUrl'.tr());
      return false;
    }
    final launched = await launchUrlString(
      authorizationUrl,
      mode: LaunchMode.externalApplication,
    );
    if (!launched) {
      showErrorAlert('aiAuthorizationLaunchFailed'.tr());
      return false;
    }
    showSnackBar('aiAuthorizationBrowserOpened'.tr());
    return true;
  } catch (error) {
    showErrorAlert(error);
    return false;
  }
}

class _AIAuthorizationDialog extends StatefulWidget {
  const _AIAuthorizationDialog({
    required this.request,
    required this.onClose,
  });

  final AIAuthorizationRequest request;
  final void Function(String? result) onClose;

  @override
  State<_AIAuthorizationDialog> createState() => _AIAuthorizationDialogState();
}

class _AIAuthorizationDialogState extends State<_AIAuthorizationDialog> {
  bool _accepted = false;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final termsUrl = widget.request.termsUrl.isEmpty
        ? kDefaultAITermsUrl
        : widget.request.termsUrl;
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: kDialogMaxWidth),
      child: AlertDialog(
        titlePadding: EdgeInsets.zero,
        contentPadding: const EdgeInsets.fromLTRB(24, 24, 24, 0),
        content: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Symbols.auto_awesome_rounded,
                size: 48,
                color: scheme.primary,
              ),
              const Gap(16),
              Text(
                'aiAuthorizationTitle'.tr(),
                style: theme.textTheme.titleLarge,
              ),
              const Gap(8),
              Text(
                'aiAuthorizationMessage'.tr(),
                style: theme.textTheme.bodyMedium?.copyWith(height: 1.45),
              ),
              const Gap(12),
              TextButton.icon(
                onPressed: () => launchUrlString(
                  termsUrl,
                  mode: LaunchMode.externalApplication,
                ),
                icon: const Icon(Symbols.open_in_new_rounded, size: 18),
                label: Text('aiAuthorizationOpenTerms'.tr()),
              ),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
                value: _accepted,
                onChanged: (value) =>
                    setState(() => _accepted = value ?? false),
                title: Text(
                  'aiAuthorizationAcceptTerms'.tr(),
                  style: theme.textTheme.bodyMedium,
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => widget.onClose('dismiss'),
            child: Text('aiAuthorizationNotNow'.tr()),
          ),
          FilledButton(
            onPressed: _accepted ? () => widget.onClose('authorize') : null,
            child: Text('aiAuthorizationAuthorize'.tr()),
          ),
        ],
      ),
    );
  }
}
