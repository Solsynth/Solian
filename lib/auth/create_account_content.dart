import 'dart:convert';

import 'package:animations/animations.dart';
import 'package:auto_route/auto_route.dart';
import 'package:easy_localization/easy_localization.dart';
import 'package:email_validator/email_validator.dart';
import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:gap/gap.dart';
import 'package:island/core/config.dart';
import 'package:island/core/network.dart';
import 'package:island/accounts/account_pod.dart';
import 'package:island/core/websocket.dart';
import 'package:island/core/services/event_bus.dart';
import 'package:island/core/services/notify.dart';
import 'package:island/core/services/udid.dart';
import 'package:island/route.gr.dart';
import 'package:solar_network_foundation/solar_network_foundation.dart';
import 'package:island/shared/widgets/alert.dart';
import 'package:material_symbols_icons/symbols.dart';
import 'package:url_launcher/url_launcher_string.dart';
import 'package:flutter_svg/flutter_svg.dart';

import 'captcha.dart';

const kServerSupportedLanguages = {'en-US': 'en-us', 'zh-CN': 'zh-hans'};

const _createAccountProviders = {
  'github': 'GitHub',
  'google': 'Google',
  'apple': 'Apple',
};

String _suggestUsername(String email) {
  final prefix = email.trim().split('@').first;
  final cleaned = prefix.replaceAll(RegExp(r'[^A-Za-z0-9_-]'), '');
  if (cleaned.length < 2) return '';
  return cleaned.length > 32 ? cleaned.substring(0, 32) : cleaned;
}

int _passwordStrength(String value) {
  if (value.isEmpty) return 0;
  if (value.length < 8) return 1;
  var score = 1;
  if (value.length >= 12) score++;
  final classes = [
    RegExp(r'[a-z]'),
    RegExp(r'[A-Z]'),
    RegExp(r'\d'),
    RegExp(r'[^A-Za-z0-9]'),
  ].where((pattern) => pattern.hasMatch(value)).length;
  if (classes >= 2) score++;
  return score > 3 ? 3 : score;
}

Widget getProviderIcon(String provider, {double size = 24, Color? color}) {
  final providerLower = provider.toLowerCase();

  // Check if we have an SVG for this provider
  switch (providerLower) {
    case 'apple':
    case 'microsoft':
    case 'google':
    case 'github':
    case 'discord':
    case 'afdian':
    case 'steam':
      return SvgPicture.asset(
        'assets/images/oidc/$providerLower.svg',
        width: size,
        height: size,
        colorFilter: color != null
            ? ColorFilter.mode(color, BlendMode.srcIn)
            : null,
      );
    case 'spotify':
      return Image.asset(
        'assets/images/oidc/spotify.webp',
        width: size,
        height: size,
        color: color,
      );
    default:
      return Icon(Symbols.link, size: size);
  }
}

// Helper widget for bullet list items
class _BulletPoint extends StatelessWidget {
  final List<Widget> children;

  const _BulletPoint({required this.children});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Icon(
              Symbols.circle,
              size: 8,
              fill: 1,
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: DefaultTextStyle.merge(
              style: Theme.of(
                context,
              ).textTheme.bodyMedium?.copyWith(color: scheme.onSurfaceVariant),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: children,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

// Stage 1: Email Entry
class _CreateAccountEmailScreen extends HookConsumerWidget {
  final TextEditingController emailController;
  final TextEditingController affiliationSpellController;
  final VoidCallback onNext;
  final Function(bool) onBusy;
  final Function(String) onOidc;

  const _CreateAccountEmailScreen({
    super.key,
    required this.emailController,
    required this.affiliationSpellController,
    required this.onNext,
    required this.onBusy,
    required this.onOidc,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isBusy = useState(false);
    final showInviteCode = useState(false);
    useListenable(emailController);
    useListenable(affiliationSpellController);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    final email = emailController.text.trim();
    final spell = affiliationSpellController.text.trim();
    final hasEmail = email.isNotEmpty;
    final hasAffiliationSpell = spell.isNotEmpty;
    final emailProblem = !hasEmail
        ? null
        : email.contains('+')
        ? 'createAccountEmailPlusProblem'.tr()
        : !EmailValidator.validate(email)
        ? 'fieldEmailAddressMustBeValid'.tr()
        : null;
    final emailValid = hasEmail ? emailProblem == null : hasAffiliationSpell;

    useEffect(() {
      onBusy.call(isBusy.value);
      return null;
    }, [isBusy]);

    Future<void> performNext() async {
      if (!emailValid) return;

      // Validate email and/or affiliation spell with API
      isBusy.value = true;
      try {
        final client = ref.watch(apiClientProvider);
        await client.post(
          '/stargate/accounts/validate',
          data: {
            if (hasEmail) 'email': email,
            if (hasAffiliationSpell) 'affiliation_spell': spell,
          },
        );
        onNext();
      } catch (err) {
        showErrorAlert(err);
      } finally {
        isBusy.value = false;
      }
    }

    return AuthFormColumn(
      columnKey: const ValueKey<int>(0),
      children: [
        AuthFormHeader(
          icon: Symbols.mail,
          title: 'createAccount'.tr(),
          subtitle: 'createAccountDescription'.tr(),
        ),
        if (!kIsWeb) ...[
          for (final entry in _createAccountProviders.entries)
            OutlinedButton.icon(
              onPressed: isBusy.value ? null : () => onOidc(entry.key),
              icon: getProviderIcon(entry.key, size: 18),
              label: Text('createAccountContinueWith'.tr(args: [entry.value])),
            ),
          Row(
            children: [
              const Expanded(child: Divider()),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 12),
                child: Text(
                  'createAccountOrWithEmail'.tr(),
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
              const Expanded(child: Divider()),
            ],
          ),
        ],
        TextField(
          controller: emailController,
          autocorrect: false,
          enableSuggestions: false,
          keyboardType: TextInputType.emailAddress,
          textInputAction: TextInputAction.next,
          autofillHints: const [AutofillHints.email],
          decoration: InputDecoration(
            labelText: hasAffiliationSpell
                ? '${'email'.tr()} (${'optional'.tr()})'
                : 'email'.tr(),
            errorText: emailProblem,
          ),
          onTapOutside: (_) => FocusManager.instance.primaryFocus?.unfocus(),
          onSubmitted: isBusy.value || !emailValid
              ? null
              : (_) => performNext(),
        ),
        if (showInviteCode.value || hasAffiliationSpell)
          TextField(
            controller: affiliationSpellController,
            autocorrect: false,
            textInputAction: TextInputAction.done,
            decoration: InputDecoration(
              labelText: 'affiliationSpell'.tr(),
              helperText: 'affiliationSpellHint'.tr(),
            ),
            onTapOutside: (_) => FocusManager.instance.primaryFocus?.unfocus(),
            onSubmitted: isBusy.value || !emailValid
                ? null
                : (_) => performNext(),
          )
        else
          Align(
            alignment: Alignment.centerRight,
            child: TextButton(
              onPressed: isBusy.value
                  ? null
                  : () => showInviteCode.value = true,
              child: Text('createAccountHaveInviteCode'.tr()),
            ),
          ),
        AuthFormActions(
          isBusy: isBusy.value || !emailValid,
          onNext: performNext,
        ),
      ],
    );
  }
}

// Stage 2: Password Entry
class _CreateAccountPasswordScreen extends HookConsumerWidget {
  final TextEditingController passwordController;
  final VoidCallback onNext;
  final VoidCallback onBack;
  final Function(bool) onBusy;

  const _CreateAccountPasswordScreen({
    super.key,
    required this.passwordController,
    required this.onNext,
    required this.onBack,
    required this.onBusy,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isBusy = useState(false);
    final showPassword = useState(false);
    useListenable(passwordController);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    final password = passwordController.text;
    final passwordProblem = password.isEmpty
        ? null
        : password.length < 4
        ? 'createAccountPasswordTooShort'.tr()
        : password.length > 128
        ? 'createAccountPasswordTooLong'.tr()
        : null;
    final passwordValid = password.isNotEmpty && passwordProblem == null;
    final strength = _passwordStrength(password);
    final strengthLabel = switch (strength) {
      1 => 'createAccountPasswordWeak'.tr(),
      2 => 'createAccountPasswordFair'.tr(),
      3 => 'createAccountPasswordStrong'.tr(),
      _ => '',
    };
    final strengthColor = switch (strength) {
      1 => scheme.error,
      2 => scheme.tertiary,
      _ => scheme.primary,
    };

    useEffect(() {
      onBusy.call(isBusy.value);
      return null;
    }, [isBusy]);

    void performNext() {
      if (!passwordValid) {
        if (password.isEmpty) {
          showErrorAlert('fieldCannotBeEmpty'.tr());
        }
        return;
      }
      onNext();
    }

    return AuthFormColumn(
      columnKey: const ValueKey<int>(1),
      children: [
        AuthFormHeader(
          icon: Symbols.password,
          title: 'password'.tr(),
          subtitle: 'authFactorPasswordDescription'.tr(),
        ),
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: kAuthGapSm,
          children: [
            TextField(
              controller: passwordController,
              obscureText: !showPassword.value,
              autocorrect: false,
              enableSuggestions: false,
              textInputAction: TextInputAction.done,
              autofillHints: const [AutofillHints.newPassword],
              decoration: InputDecoration(
                labelText: 'password'.tr(),
                errorText: passwordProblem,
                suffixIcon: IconButton(
                  onPressed: () => showPassword.value = !showPassword.value,
                  tooltip: showPassword.value
                      ? 'createAccountHidePassword'.tr()
                      : 'createAccountShowPassword'.tr(),
                  icon: Icon(
                    showPassword.value
                        ? Symbols.visibility_off
                        : Symbols.visibility,
                    size: 20,
                  ),
                ),
              ),
              onTapOutside: (_) =>
                  FocusManager.instance.primaryFocus?.unfocus(),
              onSubmitted: isBusy.value ? null : (_) => performNext(),
            ),
            if (password.isNotEmpty && passwordProblem == null) ...[
              Row(
                spacing: 4,
                children: [
                  for (var bar = 1; bar <= 3; bar++)
                    Expanded(
                      child: Container(
                        height: 4,
                        decoration: BoxDecoration(
                          color: bar <= strength
                              ? strengthColor
                              : scheme.outlineVariant,
                          borderRadius: BorderRadius.circular(2),
                        ),
                      ),
                    ),
                ],
              ),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  strengthLabel,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
            ],
          ],
        ),
        AuthFormActions(
          showBack: true,
          isBusy: isBusy.value || !passwordValid,
          onBack: onBack,
          onNext: performNext,
        ),
      ],
    );
  }
}

// Stage 3: Username and Nickname Entry
class _CreateAccountProfileScreen extends HookConsumerWidget {
  final TextEditingController usernameController;
  final TextEditingController nicknameController;
  final bool isOidcFlow;
  final VoidCallback onNext;
  final VoidCallback onBack;
  final Function(bool) onBusy;

  const _CreateAccountProfileScreen({
    super.key,
    required this.usernameController,
    required this.nicknameController,
    required this.isOidcFlow,
    required this.onNext,
    required this.onBack,
    required this.onBusy,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isBusy = useState(false);
    useListenable(usernameController);
    useListenable(nicknameController);

    final username = usernameController.text.trim();
    final nickname = nicknameController.text.trim();
    final usernameProblem = username.isEmpty
        ? null
        : !RegExp(r'^[A-Za-z0-9_-]{2,256}$').hasMatch(username)
        ? 'createAccountUsernameProblem'.tr()
        : null;
    final usernamePreview =
        username.isNotEmpty && usernameProblem == null && username.length >= 2
        ? 'createAccountUsernamePreview'.tr(args: [username])
        : null;
    final canContinue =
        username.isNotEmpty && nickname.isNotEmpty && usernameProblem == null;

    useEffect(() {
      onBusy.call(isBusy.value);
      return null;
    }, [isBusy]);

    Future<void> performNext() async {
      if (username.isEmpty || nickname.isEmpty) {
        showErrorAlert('fieldCannotBeEmpty'.tr());
        return;
      }
      if (usernameProblem != null) return;

      // Validate username availability with API
      isBusy.value = true;
      try {
        final client = ref.watch(apiClientProvider);
        await client.post(
          '/stargate/accounts/validate',
          data: {'name': username},
        );
        onNext();
      } catch (err) {
        showErrorAlert(err);
      } finally {
        isBusy.value = false;
      }
    }

    return AuthFormColumn(
      columnKey: const ValueKey<int>(2),
      children: [
        AuthFormHeader(
          icon: Symbols.person,
          title: 'createAccountProfile'.tr(),
          subtitle: 'updateYourProfileDescription'.tr(),
        ),
        TextField(
          controller: usernameController,
          autocorrect: false,
          enableSuggestions: false,
          textInputAction: TextInputAction.next,
          autofillHints: const [
            AutofillHints.username,
            AutofillHints.newUsername,
          ],
          decoration: InputDecoration(
            labelText: 'username'.tr(),
            helperText: usernamePreview ?? 'usernameCannotChangeHint'.tr(),
            errorText: usernameProblem,
          ),
          onTapOutside: (_) => FocusManager.instance.primaryFocus?.unfocus(),
          onSubmitted: isBusy.value ? null : (_) => performNext(),
        ),
        TextField(
          controller: nicknameController,
          autocorrect: false,
          textInputAction: TextInputAction.done,
          autofillHints: const [AutofillHints.nickname, AutofillHints.name],
          decoration: InputDecoration(labelText: 'nickname'.tr()),
          onTapOutside: (_) => FocusManager.instance.primaryFocus?.unfocus(),
          onSubmitted: isBusy.value ? null : (_) => performNext(),
        ),
        AuthFormActions(
          showBack: true,
          isBusy: isBusy.value || !canContinue,
          onBack: onBack,
          onNext: performNext,
        ),
      ],
    );
  }
}

// Stage 4: Terms Review
class _CreateAccountTermsScreen extends HookConsumerWidget {
  final bool hasEmail;
  final VoidCallback onNext;
  final VoidCallback onBack;
  final Function(bool) onBusy;

  const _CreateAccountTermsScreen({
    super.key,
    required this.hasEmail,
    required this.onNext,
    required this.onBack,
    required this.onBusy,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isBusy = useState(false);
    final termsAccepted = useState(false);

    useEffect(() {
      onBusy.call(isBusy.value);
      return null;
    }, [isBusy]);

    void performNext() {
      if (!termsAccepted.value) {
        showErrorAlert('createAccountAgreeTermsRequired'.tr());
        return;
      }
      onNext();
    }

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return AuthFormColumn(
      columnKey: const ValueKey<int>(3),
      children: [
        AuthFormHeader(
          icon: Symbols.description,
          title: 'createAccountToS'.tr(),
          subtitle: 'createAccountNotice'.tr(),
        ),
        AuthSectionCard(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
          children: [
            Text(
              'createAccountNotice'.tr(),
              style: theme.textTheme.titleSmall?.copyWith(
                color: scheme.onSurface,
                fontWeight: FontWeight.w600,
              ),
            ),
            const Gap(kAuthGapSm),
            _BulletPoint(
              children: [
                Text('termAcceptNextWithAgree'.tr()),
                TextButton.icon(
                  onPressed: () {
                    launchUrlString('https://solsynth.dev/terms');
                  },
                  icon: const Icon(Symbols.launch, size: 16),
                  label: Text('termAcceptLink'.tr()),
                  iconAlignment: IconAlignment.end,
                  style: TextButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding: EdgeInsets.zero,
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  ),
                ),
              ],
            ),
            if (hasEmail)
              _BulletPoint(children: [Text('createAccountConfirmEmail'.tr())]),
            _BulletPoint(children: [Text('createAccountNoAltAccounts'.tr())]),
          ],
        ),
        AuthSectionCard(
          children: [
            CheckboxListTile(
              value: termsAccepted.value,
              onChanged: (value) {
                termsAccepted.value = value ?? false;
              },
              title: Text('createAccountAgreeTerms'.tr()),
              controlAffinity: ListTileControlAffinity.leading,
            ),
          ],
        ),
        AuthFormActions(
          showBack: true,
          isBusy: isBusy.value || !termsAccepted.value,
          onBack: onBack,
          onNext: performNext,
        ),
      ],
    );
  }
}

// Stage 5: Captcha and Complete
class _CreateAccountCompleteScreen extends HookConsumerWidget {
  final TextEditingController emailController;
  final TextEditingController passwordController;
  final TextEditingController usernameController;
  final TextEditingController nicknameController;
  final TextEditingController affiliationSpellController;
  final String? onboardingToken;
  final VoidCallback onBack;
  final Function(bool) onBusy;

  const _CreateAccountCompleteScreen({
    super.key,
    required this.emailController,
    required this.passwordController,
    required this.usernameController,
    required this.nicknameController,
    required this.affiliationSpellController,
    required this.onboardingToken,
    required this.onBack,
    required this.onBusy,
  });

  Map<String, dynamic> decodeJwt(String token) {
    final parts = token.split('.');
    if (parts.length != 3) throw FormatException('Invalid JWT');
    final payload = parts[1];
    final normalized = base64Url.normalize(payload);
    final decoded = utf8.decode(base64Url.decode(normalized));
    return json.decode(decoded);
  }

  void showPostCreateModal(BuildContext context, {required bool hasEmail}) {
    showModalBottomSheet(
      isScrollControlled: true,
      context: context,
      builder: (context) => _PostCreateModal(hasEmail: hasEmail),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isBusy = useState(false);

    useEffect(() {
      onBusy.call(isBusy.value);
      return null;
    }, [isBusy]);

    Future<void> performAction() async {
      String endpoint = '/stargate/accounts';
      Map<String, dynamic> data = {};

      if (onboardingToken != null) {
        // OIDC onboarding
        endpoint = '/stargate/account/onboard';
        data['onboarding_token'] = onboardingToken;
        data['name'] = usernameController.text;
        data['nick'] = nicknameController.text;
      } else {
        // Manual account creation
        final captchaTk = await CaptchaScreen.show(context);
        if (captchaTk == null) return;
        if (!context.mounted) return;
        data['captcha_token'] = captchaTk;
        data['name'] = usernameController.text;
        data['nick'] = nicknameController.text;
        final email = emailController.text.trim();
        final spell = affiliationSpellController.text.trim();
        if (spell.isNotEmpty) {
          data['affiliation_spell'] = spell;
        }
        if (email.isNotEmpty) {
          data['email'] = email;
        }
        data['password'] = passwordController.text;
        data['language'] =
            kServerSupportedLanguages[EasyLocalization.of(
              context,
            )!.currentLocale.toString()] ??
            'en-us';
      }

      if (!context.mounted) return;

      try {
        isBusy.value = true;
        showLoadingModal(context);
        final client = ref.watch(apiClientProvider);
        final resp = await client.post(endpoint, data: data);
        if (endpoint == '/stargate/account/onboard') {
          // Onboard responses must retain the refresh pair just like login.
          final token = resp.data['token'] as String;
          await setToken(
            ref.watch(sharedPreferencesProvider),
            token,
            refreshToken: resp.data['refresh_token'] as String?,
            expiresIn: (resp.data['expires_in'] as num?)?.toInt(),
            refreshExpiresIn: (resp.data['refresh_expires_in'] as num?)
                ?.toInt(),
          );
          ref.invalidate(tokenProvider);
          final userNotifier = ref.read(userInfoProvider.notifier);
          await userNotifier.fetchUser();
          if (!context.mounted) return;
          final apiClient = ref.read(apiClientProvider);
          await subscribePushNotification(apiClient, context: context);
          final wsNotifier = ref.read(websocketStateProvider.notifier);
          wsNotifier.connect();
          if (context.mounted) Navigator.pop(context, true);
        } else {
          if (!context.mounted) return;
          hideLoadingModal(context);
          showPostCreateModal(
            context,
            hasEmail: emailController.text.trim().isNotEmpty,
          );
        }
      } catch (err) {
        if (context.mounted) hideLoadingModal(context);
        showErrorAlert(err);
      } finally {
        isBusy.value = false;
      }
    }

    return AuthFormColumn(
      columnKey: const ValueKey<int>(4),
      children: [
        AuthFormHeader(
          icon: Symbols.check_circle,
          title: 'createAccountAlmostThere'.tr(),
          subtitle: 'createAccountAlmostThereHint'.tr(),
        ),
        AuthFormActions(
          showBack: true,
          isBusy: isBusy.value,
          onBack: onBack,
          onNext: performAction,
          nextLabel: 'createAccount'.tr(),
          nextIcon: Symbols.person_add,
          nextIconAlignment: IconAlignment.start,
        ),
      ],
    );
  }
}

class CreateAccountContent extends HookConsumerWidget {
  const CreateAccountContent({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isBusy = useState(false);
    final period = useState(0);
    final onboardingToken = useState<String?>(null);
    final waitingForOidc = useState(false);

    final emailController = useTextEditingController();
    final passwordController = useTextEditingController();
    final usernameController = useTextEditingController();
    final nicknameController = useTextEditingController();
    final affiliationSpellController = useTextEditingController();

    Map<String, dynamic> decodeJwt(String token) {
      final parts = token.split('.');
      if (parts.length != 3) throw FormatException('Invalid JWT');
      final payload = parts[1];
      final normalized = base64Url.normalize(payload);
      final decoded = utf8.decode(base64Url.decode(normalized));
      return json.decode(decoded);
    }

    useEffect(() {
      final subscription = eventBus.on<OidcAuthCallbackEvent>().listen((
        event,
      ) async {
        if (!waitingForOidc.value || !context.mounted) return;
        waitingForOidc.value = false;
        final client = ref.watch(apiClientProvider);
        try {
          // Exchange code for tokens
          final resp = await client.post(
            '/stargate/auth/token',
            data: {
              'grant_type': 'authorization_code',
              'code': event.challengeId,
            },
          );
          final data = resp.data;
          if (data.containsKey('onboarding_token')) {
            // New user onboarding
            final token = data['onboarding_token'] as String;
            final decoded = decodeJwt(token);
            final name = decoded['name'] as String?;
            final email = decoded['email'] as String?;
            final provider = decoded['provider'] as String?;
            // Pre-fill form and jump to stage 2 (username/nickname)
            usernameController.text = '';
            nicknameController.text = name ?? '';
            emailController.text = email ?? '';
            passwordController.clear();
            onboardingToken.value = token;
            period.value = 2; // Jump to profile screen
            showSnackBar('Pre-filled from ${provider ?? 'provider'}');
          } else {
            // Existing user, switch to login
            showSnackBar('Account already exists. Redirecting to login.');
            if (context.mounted) context.router.push(LoginRoute());
          }
        } catch (err) {
          showErrorAlert(err);
        }
      });
      return subscription.cancel;
    }, [waitingForOidc.value, context.mounted]);

    Future<void> withOidc(String provider) async {
      waitingForOidc.value = true;
      final serverUrl = ref.watch(serverUrlProvider);
      final deviceId = await getUdid();
      final url =
          Uri.parse('$serverUrl/stargate/auth/login/${provider.toLowerCase()}')
              .replace(
                queryParameters: {
                  'returnUrl': 'solian://auth/callback',
                  'deviceId': deviceId,
                  'flow': 'login',
                },
              )
              .toString();
      final isLaunched = await launchUrlString(
        url,
        mode: kIsWeb
            ? LaunchMode.platformDefault
            : LaunchMode.externalApplication,
      );
      if (!isLaunched) {
        waitingForOidc.value = false;
        showErrorAlert('failedToLaunchBrowser'.tr());
      }
    }

    return Column(
      children: [
        if (isBusy.value)
          const LinearProgressIndicator(minHeight: 4)
        else
          LinearProgressIndicator(minHeight: 4, value: period.value / 5),
        Expanded(
          child: AuthFormShell(
            child: PageTransitionSwitcher(
              transitionBuilder:
                  (
                    Widget child,
                    Animation<double> primaryAnimation,
                    Animation<double> secondaryAnimation,
                  ) {
                    return SharedAxisTransition(
                      animation: primaryAnimation,
                      secondaryAnimation: secondaryAnimation,
                      transitionType: SharedAxisTransitionType.horizontal,
                      fillColor: Colors.transparent,
                      child: child,
                    );
                  },
              child: switch (period.value % 5) {
                1 => _CreateAccountPasswordScreen(
                  key: const ValueKey(1),
                  passwordController: passwordController,
                  onNext: () => period.value++,
                  onBack: () => period.value--,
                  onBusy: (value) => isBusy.value = value,
                ),
                2 => _CreateAccountProfileScreen(
                  key: const ValueKey(2),
                  usernameController: usernameController,
                  nicknameController: nicknameController,
                  isOidcFlow: onboardingToken.value != null,
                  onNext: () => period.value++,
                  onBack: () => period.value--,
                  onBusy: (value) => isBusy.value = value,
                ),
                3 => _CreateAccountTermsScreen(
                  key: const ValueKey(3),
                  hasEmail: emailController.text.trim().isNotEmpty,
                  onNext: () => period.value++,
                  onBack: () => period.value--,
                  onBusy: (value) => isBusy.value = value,
                ),
                4 => _CreateAccountCompleteScreen(
                  key: const ValueKey(4),
                  emailController: emailController,
                  passwordController: passwordController,
                  usernameController: usernameController,
                  nicknameController: nicknameController,
                  affiliationSpellController: affiliationSpellController,
                  onboardingToken: onboardingToken.value,
                  onBack: () => period.value--,
                  onBusy: (value) => isBusy.value = value,
                ),
                _ => _CreateAccountEmailScreen(
                  key: const ValueKey(0),
                  emailController: emailController,
                  affiliationSpellController: affiliationSpellController,
                  onNext: () {
                    if (usernameController.text.trim().isEmpty) {
                      final suggested = _suggestUsername(emailController.text);
                      if (suggested.isNotEmpty) {
                        usernameController.text = suggested;
                      }
                    }
                    period.value++;
                  },
                  onBusy: (value) => isBusy.value = value,
                  onOidc: withOidc,
                ),
              },
            ),
          ),
        ),
      ],
    );
  }
}

class _PostCreateModal extends HookConsumerWidget {
  final bool hasEmail;

  const _PostCreateModal({required this.hasEmail});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 360),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Icon(Symbols.celebration, size: 48, color: scheme.primary),
                const Gap(16),
                Text(
                  'postCreateAccountTitle'.tr(),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.headlineSmall?.copyWith(
                    color: scheme.onSurface,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const Gap(20),
                Text(
                  'postCreateAccountNext'.tr(),
                  style: theme.textTheme.titleMedium?.copyWith(
                    color: scheme.onSurface,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const Gap(8),
                if (hasEmail)
                  _BulletPoint(children: [Text('postCreateAccountNext1'.tr())]),
                _BulletPoint(children: [Text('postCreateAccountNext2'.tr())]),
                const Gap(24),
                FilledButton.icon(
                  onPressed: () {
                    Navigator.pop(context);
                    context.router.replace(LoginRoute());
                  },
                  icon: const Icon(Symbols.login),
                  label: Text('login'.tr()),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
