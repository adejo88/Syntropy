import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/router.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class PulseApp extends ConsumerStatefulWidget {
  const PulseApp({super.key});

  @override
  ConsumerState<PulseApp> createState() => _PulseAppState();
}

class _PulseAppState extends ConsumerState<PulseApp> with WidgetsBindingObserver {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    Future<void>.microtask(() {
      ref.read(pulseLogProvider).event('app_open');
      ref.read(themeModeProvider.notifier).init(ref.read(flagStoreProvider));
      _bindOnline();
    });
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused || state == AppLifecycleState.hidden) {
      final auth = ref.read(sessionProvider);
      if (auth is AuthSignedOut || auth is AuthRejected || auth is AuthRestoring) return;
      if (!ref.read(biometricEnabledProvider)) return;
      ref.read(unlockedProvider.notifier).enabled = false;
      final router = ref.read(routerProvider);
      final loc = router.routeInformationProvider.value.uri.path;
      if (loc != '/unlock' && loc != '/sign-in' && loc != '/splash' && loc != '/reconnect') {
        ref.read(pendingLocationProvider.notifier).text = loc;
      }
      router.go('/unlock');
    }
  }

  Future<void> _bindOnline() async {
    final connectivity = Connectivity();
    try {
      final current = await connectivity.checkConnectivity();
      ref.read(onlineProvider.notifier).enabled = _online(current);
      connectivity.onConnectivityChanged.listen((event) {
        ref.read(onlineProvider.notifier).enabled = _online(event);
      });
    } on Object {
      ref.read(onlineProvider.notifier).enabled = true;
    }
  }

  bool _online(List<ConnectivityResult> results) {
    return results.any((result) => result != ConnectivityResult.none);
  }

  @override
  Widget build(BuildContext context) {
    final router = ref.watch(routerProvider);
    final themeMode = ref.watch(themeModeProvider);
    return MaterialApp.router(
      title: 'Syntropy Pulse',
      theme: pulseTheme(brightness: Brightness.light),
      darkTheme: pulseTheme(brightness: Brightness.dark),
      themeMode: themeMode,
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
    );
  }
}
