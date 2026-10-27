import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/brand_logo.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class SplashPage extends StatelessWidget {
  const SplashPage({super.key});

  @override
  Widget build(BuildContext context) {
    return const Scaffold(
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            SyntropyPulseLogo(height: 52),
            SizedBox(height: 32),
            CircularProgressIndicator(),
          ],
        ),
      ),
    );
  }
}

class SignInPage extends ConsumerStatefulWidget {
  const SignInPage({super.key});

  @override
  ConsumerState<SignInPage> createState() => _SignInPageState();
}

class _SignInPageState extends ConsumerState<SignInPage> {
  final _email = TextEditingController(text: const String.fromEnvironment('SEED_EMAIL'));
  final _password = TextEditingController(text: const String.fromEnvironment('SEED_PASSWORD'));
  var _busy = false;
  var _showPassword = false;

  Future<void> _submit() async {
    setState(() => _busy = true);
    await ref.read(sessionProvider.notifier).login(_email.text, _password.text);
    if (mounted) setState(() => _busy = false);
  }

  static bool _initialAutoSignInAttempted = false;

  @override
  void initState() {
    super.initState();
    const autoSignIn = bool.fromEnvironment('AUTO_SIGN_IN', defaultValue: false);
    if (autoSignIn && !_initialAutoSignInAttempted && _email.text.isNotEmpty && _password.text.isNotEmpty) {
      _initialAutoSignInAttempted = true;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _submit();
      });
    }
  }

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final error = ref.watch(loginErrorProvider);
    return Scaffold(
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(24, 48, 24, 24),
          children: [
            const Align(
              alignment: Alignment.centerLeft,
              child: SyntropyPulseLogo(height: 48),
            ),
            const SizedBox(height: 20),
            Text(l10n.appTitle, style: Theme.of(context).textTheme.headlineMedium),
            const SizedBox(height: 8),
            Text('Site health, today’s revenue, and the access a customer is waiting for.', style: Theme.of(context).textTheme.bodyMedium),
            const SizedBox(height: 32),
            TextField(
              key: const Key('email'),
              controller: _email,
              decoration: InputDecoration(labelText: l10n.email),
              keyboardType: TextInputType.emailAddress,
              autofillHints: const [AutofillHints.username],
              textInputAction: TextInputAction.next,
            ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('password'),
              controller: _password,
              style: Theme.of(context).textTheme.bodyLarge?.copyWith(color: colors.foreground),
              cursorColor: colors.cyan,
              decoration: InputDecoration(
                labelText: l10n.password,
                suffixIcon: IconButton(
                  key: const Key('password_visibility'),
                  tooltip: _showPassword ? l10n.hidePassword : l10n.showPassword,
                  onPressed: () => setState(() => _showPassword = !_showPassword),
                  icon: Icon(_showPassword ? Icons.visibility_off_outlined : Icons.visibility_outlined),
                ),
              ),
              obscureText: !_showPassword,
              enableSuggestions: false,
              autocorrect: false,
              keyboardType: TextInputType.visiblePassword,
              autofillHints: const [AutofillHints.password],
              onSubmitted: (_) => _submit(),
            ),
            if (error != null) ...[
              const SizedBox(height: 12),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(error, style: Theme.of(context).textTheme.labelLarge?.copyWith(color: colors.danger)),
              ),
            ],
            const SizedBox(height: 20),
            SizedBox(
              width: double.infinity,
              child: FilledButton(
                onPressed: _busy ? null : _submit,
                child: _busy
                    ? SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: colors.onBrand))
                    : Text(l10n.signIn),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class RejectedPage extends ConsumerWidget {
  const RejectedPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final auth = ref.watch(sessionProvider);
    final message = auth is AuthRejected ? auth.message : l10n.roleRejected;
    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Spacer(),
              Text(message, style: Theme.of(context).textTheme.titleLarge),
              const Spacer(),
              FilledButton(
                onPressed: () => ref.read(sessionProvider.notifier).logout(),
                child: Text(l10n.signOut),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class UnlockPage extends ConsumerStatefulWidget {
  const UnlockPage({super.key});

  @override
  ConsumerState<UnlockPage> createState() => _UnlockPageState();
}

class _UnlockPageState extends ConsumerState<UnlockPage> {
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        _authenticate();
      }
    });
  }

  Future<void> _authenticate() async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    setState(() {
      _busy = true;
      _error = null;
    });

    try {
      final gateway = ref.read(biometricGatewayProvider);
      final ok = await gateway.authenticate(
        localizedReason: l10n.unlockReason,
      );
      if (ok) {
        unawaited(HapticFeedback.heavyImpact());
        await ref.read(sessionProvider.notifier).continueAfterUnlock();
      } else {
        unawaited(HapticFeedback.mediumImpact());
        if (mounted) {
          setState(() {
            _error = 'Authentication cancelled or not recognized';
          });
        }
      }
    } on Object catch (e) {
      if (mounted) {
        setState(() {
          _error = 'Could not authenticate: $e';
        });
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);

    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 28, vertical: 24),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              const Spacer(),
              const SyntropyPulseLogo(height: 38),
              const SizedBox(height: 36),
              Container(
                width: 88,
                height: 88,
                decoration: BoxDecoration(
                  color: colors.cyan.withValues(alpha: 0.12),
                  shape: BoxShape.circle,
                  border: Border.all(color: colors.cyan.withValues(alpha: 0.35), width: 2),
                ),
                child: Icon(Icons.fingerprint, size: 48, color: colors.cyan),
              ),
              const SizedBox(height: 24),
              Text(
                'Syntropy Pulse',
                style: Theme.of(context).textTheme.headlineSmall?.copyWith(
                      fontWeight: FontWeight.bold,
                      letterSpacing: 0.5,
                    ),
              ),
              const SizedBox(height: 6),
              Text(
                'Security Lock Active',
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: colors.silver,
                      fontWeight: FontWeight.w600,
                    ),
              ),
              const SizedBox(height: 12),
              Text(
                'Biometric verification is required to resume network operations.',
                textAlign: TextAlign.center,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: colors.mutedForeground,
                      fontSize: 13,
                    ),
              ),
              if (_error != null) ...[
                const SizedBox(height: 20),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                  decoration: BoxDecoration(
                    color: colors.danger.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.zero,
                    border: Border.all(color: colors.danger.withValues(alpha: 0.3)),
                  ),
                  child: Row(
                    children: [
                      Icon(Icons.info_outline, size: 16, color: colors.danger),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          _error!,
                          style: TextStyle(color: colors.danger, fontSize: 12),
                        ),
                      ),
                    ],
                  ),
                ),
              ],
              const Spacer(),
              SizedBox(
                width: double.infinity,
                height: 50,
                child: ElevatedButton.icon(
                  key: const Key('unlock_button'),
                  onPressed: _busy ? null : _authenticate,
                  style: ElevatedButton.styleFrom(
                    backgroundColor: colors.brandCobalt,
                    foregroundColor: colors.onBrand,
                    shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
                  ),
                  icon: _busy
                      ? SizedBox(
                          width: 20,
                          height: 20,
                          child: CircularProgressIndicator(strokeWidth: 2, color: colors.onBrand),
                        )
                      : const Icon(Icons.lock_open, size: 20),
                  label: Text(
                    _busy ? 'VERIFYING...' : l10n.unlock.toUpperCase(),
                    style: const TextStyle(fontWeight: FontWeight.bold, letterSpacing: 1.1),
                  ),
                ),
              ),
              const SizedBox(height: 12),
              TextButton(
                onPressed: () => ref.read(sessionProvider.notifier).logout(),
                child: Text(
                  l10n.signOut,
                  style: TextStyle(color: colors.silver, fontSize: 13),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class ReconnectPage extends ConsumerStatefulWidget {
  const ReconnectPage({super.key});

  @override
  ConsumerState<ReconnectPage> createState() => _ReconnectPageState();
}

class _ReconnectPageState extends ConsumerState<ReconnectPage> {
  var _busy = false;

  Future<void> _retry() async {
    setState(() => _busy = true);
    await ref.read(sessionProvider.notifier).retry();
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final auth = ref.watch(sessionProvider);
    final email = auth is AuthOffline ? auth.email : '';
    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(24, 48, 24, 24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Align(
                alignment: Alignment.centerLeft,
                child: SyntropyPulseLogo(height: 48),
              ),
              const SizedBox(height: 28),
              Text(l10n.stillSignedIn, style: Theme.of(context).textTheme.headlineMedium),
              if (email.isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(email, style: Theme.of(context).textTheme.titleMedium),
              ],
              const SizedBox(height: 12),
              Text(l10n.sessionKept, style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.silver)),
              const Spacer(),
              FilledButton(
                key: const Key('try_again'),
                onPressed: _busy ? null : _retry,
                child: _busy
                    ? SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2, color: colors.onBrand),
                      )
                    : Text(l10n.tryAgain),
              ),
              const SizedBox(height: 8),
              TextButton(
                onPressed: () => ref.read(sessionProvider.notifier).logout(),
                child: Text(l10n.signOut),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
