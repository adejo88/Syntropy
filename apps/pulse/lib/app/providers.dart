import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/core/clock/app_clock.dart';
import 'package:syntropy_pulse/core/http/access_memory.dart';
import 'package:syntropy_pulse/core/http/auth_interceptor.dart';
import 'package:syntropy_pulse/core/security/biometric_gateway.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/core/storage/home_cache_store.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/push/push_gateway.dart';
import 'package:syntropy_pulse/features/session/data/core_api.dart';
import 'package:syntropy_pulse/features/session/domain/session_repository.dart';

final clockProvider = Provider<AppClock>((ref) => SystemClock());

final tokenStoreProvider = Provider<TokenStore>((ref) => SecureTokenStore());

final flagStoreProvider = Provider<FlagStore>((ref) => MemoryFlagStore());

final biometricGatewayProvider = Provider<BiometricGateway>((ref) => LocalAuthGateway());

final themeModeProvider = NotifierProvider<ThemeModeNotifier, ThemeMode>(ThemeModeNotifier.new);

class ThemeModeNotifier extends Notifier<ThemeMode> {
  @override
  ThemeMode build() => ThemeMode.dark;

  Future<void> init(FlagStore store) async {
    final raw = await store.readString(themeModeFlagKey);
    if (raw == 'light') {
      state = ThemeMode.light;
    } else if (raw == 'system') {
      state = ThemeMode.system;
    } else if (raw == 'dark') {
      state = ThemeMode.dark;
    }
  }

  Future<void> setMode(ThemeMode mode, FlagStore store) async {
    state = mode;
    final val = mode == ThemeMode.light
        ? 'light'
        : mode == ThemeMode.system
            ? 'system'
            : 'dark';
    await store.writeString(themeModeFlagKey, value: val);
  }

  Future<void> toggle(FlagStore store) async {
    final next = state == ThemeMode.dark ? ThemeMode.light : ThemeMode.dark;
    await setMode(next, store);
  }
}

final pushGatewayProvider = Provider<PushGateway>((ref) => const UnavailablePush());

final homeCacheProvider = Provider<HomeCacheStore>((ref) => FileHomeCacheStore());

final accessMemoryProvider = Provider<AccessMemory>((ref) => AccessMemory());

final apiOriginProvider = Provider<String>((ref) {
  const origin = String.fromEnvironment('API_ORIGIN', defaultValue: 'http://127.0.0.1:8088');
  return origin;
});

final onlineProvider = NotifierProvider<OnlineFlag, bool>(OnlineFlag.new);

final biometricEnabledProvider = NotifierProvider<OffFlag, bool>(OffFlag.new);

final unlockedProvider = NotifierProvider<OffFlag, bool>(OffFlag.new);

final pendingLocationProvider = NotifierProvider<TextFlag, String?>(TextFlag.new);

final alertsEnabledProvider = NotifierProvider<OffFlag, bool>(OffFlag.new);

final alertsDeniedProvider = NotifierProvider<OffFlag, bool>(OffFlag.new);

final deviceIdProvider = NotifierProvider<TextFlag, String?>(TextFlag.new);

final signedOutTickProvider = NotifierProvider<Tick, int>(Tick.new);

class OnlineFlag extends Notifier<bool> {
  @override
  bool build() => true;

  bool get enabled => state;

  set enabled(bool value) => state = value;
}

class OffFlag extends Notifier<bool> {
  @override
  bool build() => false;

  bool get enabled => state;

  set enabled(bool value) => state = value;
}

class Tick extends Notifier<int> {
  @override
  int build() => 0;

  void bump() => state++;
}

class TextFlag extends Notifier<String?> {
  @override
  String? build() => null;

  String? get text => state;

  set text(String? value) => state = value;
}

final dioProvider = Provider<Dio>((ref) {
  final origin = ref.watch(apiOriginProvider);
  final dio = Dio(BaseOptions(baseUrl: origin, connectTimeout: const Duration(seconds: 15)));
  final refresh = Dio(BaseOptions(baseUrl: origin, connectTimeout: const Duration(seconds: 15)));
  dio.interceptors.add(
    AuthInterceptor(
      dio: dio,
      refreshDio: refresh,
      memory: ref.watch(accessMemoryProvider),
      tokens: ref.watch(tokenStoreProvider),
      clock: ref.watch(clockProvider),
      onCleared: () {
        ref.read(accessMemoryProvider).clear();
        ref.read(signedOutTickProvider.notifier).bump();
      },
    ),
  );
  ref.onDispose(dio.close);
  ref.onDispose(refresh.close);
  return dio;
});

final coreApiProvider = Provider<CoreApi>((ref) => CoreApi(ref.watch(dioProvider)));

final sessionRepositoryProvider = Provider<SessionRepository>((ref) => ref.watch(coreApiProvider));

final operateRepositoryProvider = Provider<OperateRepository>((ref) => ref.watch(coreApiProvider));
