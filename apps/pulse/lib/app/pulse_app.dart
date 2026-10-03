import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/router.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class PulseApp extends ConsumerStatefulWidget {
  const PulseApp({super.key});

  @override
  ConsumerState<PulseApp> createState() => _PulseAppState();
}

class _PulseAppState extends ConsumerState<PulseApp> {
  @override
  void initState() {
    super.initState();
    Future<void>.microtask(() {
      ref.read(pulseLogProvider).event('app_open');
      _bindOnline();
    });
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
    return MaterialApp.router(
      title: 'Syntropy Pulse',
      theme: pulseTheme(),
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
    );
  }
}
