import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/pulse_app.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/domain/lagos_day.dart';

Future<void> bootstrap({required String flavor}) async {
  WidgetsFlutterBinding.ensureInitialized();
  LagosDay.ensureInit();
  const origin = String.fromEnvironment('API_ORIGIN');
  if (kReleaseMode && !origin.startsWith('https://')) {
    throw StateError('Release builds require an HTTPS API_ORIGIN');
  }
  await SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp]);
  debugPrint('Syntropy Pulse $flavor');
  runApp(
    ProviderScope(
      overrides: [flagStoreProvider.overrideWithValue(PreferencesFlagStore())],
      child: const PulseApp(),
    ),
  );
}
