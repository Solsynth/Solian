import 'package:dio/dio.dart';
import 'package:shared_preferences/shared_preferences.dart';

const String kAIAuthorizationRequiredCode = 'AI_AUTHORIZATION_REQUIRED';
const String kAIAuthorizationPromptDismissedKey =
    'app_ai_authorization_prompt_dismissed';
const String kDefaultAITermsUrl = 'https://solsynth.dev/terms/user-agreement';

/// Version 2 asks Stargate for the AI-written check-in fortune report.
const int kCheckInVersionWithAI = 2;

/// Version 1 omits the AI report, so Stargate does not call Persona at all.
const int kCheckInVersionWithoutAI = 1;

bool _aiStatusAllowsAI(Object? data) {
  if (data is! Map) return false;
  if (data['connected'] != true ||
      data['needs_reauth'] == true ||
      data['terms_accepted'] != true) {
    return false;
  }
  final scopes = data['scopes'];
  if (scopes is! List) return false;
  for (final raw in scopes) {
    final scope = raw.toString().trim().toLowerCase();
    if (scope == '*' || scope == 'wallet.invoices') return true;
    if (scope.endsWith('.*') &&
        'wallet.invoices'.startsWith(scope.substring(0, scope.length - 1))) {
      return true;
    }
  }
  return false;
}

/// Picks the check-in report version for the current account.
///
/// A user who dismissed the AI authorization prompt stays on the no-AI
/// version unless the OAuth status shows a complete authorization (including
/// accepted terms and the wallet invoice scope).
Future<int> resolveCheckInVersion({
  required SharedPreferences preferences,
  required Dio api,
}) async {
  if (preferences.getBool(kAIAuthorizationPromptDismissedKey) != true) {
    return kCheckInVersionWithAI;
  }
  try {
    final response = await api.get<Object?>(
      '/persona/auth/oauth/status',
    );
    if (_aiStatusAllowsAI(response.data)) {
      return kCheckInVersionWithAI;
    }
  } catch (_) {
    // Offline or expired status falls back to the no-AI check-in version.
  }
  return kCheckInVersionWithoutAI;
}
