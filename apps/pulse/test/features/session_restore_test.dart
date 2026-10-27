import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/core/storage/home_cache_store.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/session/domain/session_repository.dart';
import 'package:syntropy_pulse/features/session/domain/token_bundle.dart';

class _Operate extends Mock implements OperateRepository {}

class _Session implements SessionRepository {
  _Session(this.bundle);

  TokenBundle bundle;
  ApiFailure? refreshFailure;
  int refreshCalls = 0;

  @override
  Future<TokenBundle> login(String email, String password) async => bundle;

  @override
  Future<void> logout(String refreshToken) async {}

  @override
  Future<TokenBundle> refresh(String refreshToken) async {
    refreshCalls++;
    final failure = refreshFailure;
    if (failure != null) throw failure;
    return bundle;
  }
}

TokenBundle _bundle() {
  return const TokenBundle(
    accessToken: 'access-2',
    refreshToken: 'refresh-2',
    expiresIn: 3600,
    userId: 'user-1',
    orgId: 'org-1',
    email: 'ada@lab.test',
    roleRaw: 'owner',
  );
}

Future<AuthView> _restore({
  required MemoryTokenStore tokens,
  required MemoryFlagStore flags,
  required _Session session,
  required _Operate operate,
}) async {
  final container = ProviderContainer(
    overrides: [
      tokenStoreProvider.overrideWithValue(tokens),
      flagStoreProvider.overrideWithValue(flags),
      sessionRepositoryProvider.overrideWithValue(session),
      operateRepositoryProvider.overrideWithValue(operate),
      homeCacheProvider.overrideWithValue(MemoryHomeCache()),
    ],
  );
  addTearDown(container.dispose);
  await container.read(sessionProvider.notifier).restore();
  return container.read(sessionProvider);
}

void main() {
  test('secure storage keeps the refresh token on this device only', () {
    expect(iosSessionOptions.accessibility, KeychainAccessibility.first_unlock_this_device);
    expect(iosSessionOptions.synchronizable, isFalse);
    expect(iosSessionOptions.accessControlFlags, isEmpty);
    expect(macSessionOptions.accessibility, KeychainAccessibility.first_unlock_this_device);
    expect(macSessionOptions.synchronizable, isFalse);
    final android = androidSessionOptions.toMap();
    expect(android['enforceBiometrics'], 'false');
    expect(android['resetOnError'], 'true');
  });

  test('a new install drops a keychain token left behind by uninstall', () async {
    final tokens = MemoryTokenStore()..value = 'leftover';
    final flags = MemoryFlagStore();
    final session = _Session(_bundle());
    final operate = _Operate();

    final view = await _restore(tokens: tokens, flags: flags, session: session, operate: operate);

    expect(view, isA<AuthSignedOut>());
    expect(await tokens.read(), isNull);
    expect(await flags.readString(installMarkerKey), '1');
    expect(session.refreshCalls, 0);
  });

  test('a stored refresh token restores the session without a password', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    final session = _Session(_bundle());
    final operate = _Operate();
    when(operate.orgName).thenAnswer((_) async => 'Lab WISP');

    final view = await _restore(tokens: tokens, flags: flags, session: session, operate: operate);

    expect(view, isA<AuthReady>());
    final ready = view as AuthReady;
    expect(ready.email, 'ada@lab.test');
    expect(ready.orgName, 'Lab WISP');
    expect(session.refreshCalls, 1);
    expect(await tokens.read(), 'refresh-2');
    expect((await tokens.readProfile())?.email, 'ada@lab.test');
  });

  test('an invalid refresh token is deleted', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    final session = _Session(_bundle())..refreshFailure = const ApiUnauthorized();

    final view = await _restore(tokens: tokens, flags: flags, session: session, operate: _Operate());

    expect(view, isA<AuthSignedOut>());
    expect(await tokens.read(), isNull);
    expect(await tokens.readProfile(), isNull);
  });

  test('a network failure keeps the refresh token', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    await tokens.writeProfile(const SessionProfile(email: 'ada@lab.test'));
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    final session = _Session(_bundle())..refreshFailure = const ApiOffline();

    final view = await _restore(tokens: tokens, flags: flags, session: session, operate: _Operate());

    expect(view, isA<AuthOffline>());
    expect((view as AuthOffline).email, 'ada@lab.test');
    expect(await tokens.read(), 'refresh-1');
  });

  test('biometric lock holds the refresh token until unlock', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    await flags.write(biometricFlagKey, value: true);
    final session = _Session(_bundle());
    final operate = _Operate();
    when(operate.orgName).thenAnswer((_) async => 'Lab WISP');
    final container = ProviderContainer(
      overrides: [
        tokenStoreProvider.overrideWithValue(tokens),
        flagStoreProvider.overrideWithValue(flags),
        sessionRepositoryProvider.overrideWithValue(session),
        operateRepositoryProvider.overrideWithValue(operate),
        homeCacheProvider.overrideWithValue(MemoryHomeCache()),
      ],
    );
    addTearDown(container.dispose);

    await container.read(sessionProvider.notifier).restore();
    expect(container.read(sessionProvider), isA<AuthLocked>());
    expect(session.refreshCalls, 0);

    await container.read(sessionProvider.notifier).continueAfterUnlock();
    expect(container.read(sessionProvider), isA<AuthReady>());
    expect(session.refreshCalls, 1);
    expect(container.read(unlockedProvider), isTrue);
  });
}
