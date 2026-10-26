import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';
import 'package:syntropy_pulse/domain/role.dart';
import 'package:syntropy_pulse/features/push/push_gateway.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/session/domain/token_bundle.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';

final loginErrorProvider = NotifierProvider<TextFlag, String?>(TextFlag.new);

final sessionProvider = NotifierProvider<SessionController, AuthView>(SessionController.new);

class SessionController extends Notifier<AuthView> {
  Future<void>? _flight;
  Future<void>? _refreshFlight;

  @override
  AuthView build() {
    ref.listen(signedOutTickProvider, (previous, next) {
      if (next == 0) return;
      ref.read(accessMemoryProvider).clear();
      state = const AuthSignedOut();
    });
    ref.listen(onlineProvider, (previous, next) {
      if (previous == false && next && state is AuthOffline) {
        retry();
      }
    });
    Future<void>.microtask(restore);
    return const AuthRestoring();
  }

  Future<void> restore() {
    final existing = _flight;
    if (existing != null) return existing;
    final future = _restore();
    _flight = future;
    return future.whenComplete(() {
      if (identical(_flight, future)) _flight = null;
    });
  }

  /// Biometric success. A session that is already live only drops the UI lock.
  Future<void> continueAfterUnlock() async {
    ref.read(unlockedProvider.notifier).enabled = true;
    if (state is AuthReady) return;
    final stored = await _readToken();
    if (stored == null) {
      state = const AuthSignedOut();
      return;
    }
    await _refreshStored(stored);
  }

  Future<void> retry() async {
    final stored = await _readToken();
    if (stored == null) {
      state = const AuthSignedOut();
      return;
    }
    await _refreshStored(stored);
  }

  Future<void> _restore() async {
    await _dropKeychainLeftByReinstall();
    final biometric = await ref.read(flagStoreProvider).read(biometricFlagKey);
    ref.read(biometricEnabledProvider.notifier).enabled = biometric;
    final stored = await _readToken();
    if (stored == null) {
      state = const AuthSignedOut();
      return;
    }
    if (biometric && !ref.read(unlockedProvider)) {
      state = const AuthLocked();
      return;
    }
    await _refreshStored(stored);
  }

  Future<void> _dropKeychainLeftByReinstall() async {
    final flags = ref.read(flagStoreProvider);
    final marker = await flags.readString(installMarkerKey);
    if (marker != null) return;
    try {
      await ref.read(tokenStoreProvider).delete();
    } on Object {
      // The marker below still records this install.
    }
    await flags.writeString(installMarkerKey, value: '1');
  }

  Future<String?> _readToken() async {
    try {
      final stored = await ref.read(tokenStoreProvider).read();
      if (stored == null || stored.isEmpty) return null;
      return stored;
    } on Object {
      return null;
    }
  }

  Future<void> _refreshStored(String stored) {
    final existing = _refreshFlight;
    if (existing != null) return existing;
    final future = _refreshBody(stored);
    _refreshFlight = future;
    return future.whenComplete(() {
      if (identical(_refreshFlight, future)) _refreshFlight = null;
    });
  }

  Future<void> _refreshBody(String stored) async {
    try {
      final bundle = await ref.read(sessionRepositoryProvider).refresh(stored);
      if (bundle.refreshToken.isEmpty || bundle.accessToken.isEmpty) {
        state = AuthOffline(email: await _cachedEmail());
        return;
      }
      await _accept(bundle);
    } on ApiUnauthorized {
      await _wipe();
      state = const AuthSignedOut();
    } on ApiFailure {
      state = AuthOffline(email: await _cachedEmail());
    } on Object {
      state = AuthOffline(email: await _cachedEmail());
    }
  }

  Future<String> _cachedEmail() async {
    try {
      return (await ref.read(tokenStoreProvider).readProfile())?.email ?? '';
    } on Object {
      return '';
    }
  }

  Future<void> _wipe() async {
    try {
      await ref.read(tokenStoreProvider).delete();
    } on Object {
      // The in-memory session is still cleared.
    }
    ref.read(accessMemoryProvider).clear();
  }

  Future<void> login(String email, String password) async {
    ref.read(loginErrorProvider.notifier).text = null;
    try {
      final bundle = await ref.read(sessionRepositoryProvider).login(email.trim(), password);
      await _accept(bundle);
    } on ApiFailure catch (error) {
      ref.read(loginErrorProvider.notifier).text = error.message;
    }
  }

  Future<void> _accept(TokenBundle bundle) async {
    final role = parseRole(bundle.roleRaw);
    if (role == null) {
      ref.read(pulseLogProvider).event('role_rejected');
      try {
        await ref.read(sessionRepositoryProvider).logout(bundle.refreshToken);
      } on ApiFailure {
        // The refresh token is still dropped locally.
      }
      await _wipe();
      state = const AuthRejected('This app is for owners, admins, and viewers. Use the agent desk on the web.');
      return;
    }
    final now = ref.read(clockProvider).now();
    ref.read(accessMemoryProvider).apply(
      access: bundle.accessToken,
      refresh: bundle.refreshToken,
      expiresIn: bundle.expiresIn,
      now: now,
    );
    await ref.read(tokenStoreProvider).write(bundle.refreshToken);
    var org = '';
    try {
      org = await ref.read(operateRepositoryProvider).orgName();
    } on ApiFailure {
      org = '';
    }
    try {
      await ref.read(tokenStoreProvider).writeProfile(
        SessionProfile(
          email: bundle.email,
          roleRaw: bundle.roleRaw,
          userId: bundle.userId,
          orgId: bundle.orgId,
          orgName: org,
        ),
      );
    } on Object {
      // The profile only labels the reconnect screen.
    }
    state = AuthReady(
      email: bundle.email,
      role: role,
      userId: bundle.userId,
      orgId: bundle.orgId,
      orgName: org,
      accessToken: bundle.accessToken,
    );
    await _registerPush();
  }

  Future<void> _registerPush() async {
    final gateway = ref.read(pushGatewayProvider);
    final permit = await gateway.permit();
    if (permit == PushPermit.denied) {
      ref.read(alertsDeniedProvider.notifier).enabled = true;
      return;
    }
    if (permit != PushPermit.granted) return;
    final token = await gateway.token();
    if (token == null || token.isEmpty) return;
    try {
      final id = await ref.read(operateRepositoryProvider).registerDevice(
        platform: Platform.isIOS ? 'ios' : 'android',
        token: token,
        appVersion: await gateway.appVersion(),
      );
      ref.read(deviceIdProvider.notifier).text = id;
    } on ApiFailure {
      // Alerts can fail without blocking the home screen.
    }
  }

  Future<void> logout() async {
    final refresh = ref.read(accessMemoryProvider).refreshToken;
    final device = ref.read(deviceIdProvider);
    if (device != null && device.isNotEmpty) {
      try {
        await ref.read(operateRepositoryProvider).deleteDevice(device);
      } on ApiFailure {
        // Local sign-out still finishes.
      }
    }
    if (refresh != null && refresh.isNotEmpty) {
      try {
        await ref.read(sessionRepositoryProvider).logout(refresh);
      } on ApiFailure {
        // Local sign-out still finishes.
      }
    }
    await _wipe();
    await ref.read(homeCacheProvider).clear();
    ref.read(unlockedProvider.notifier).enabled = false;
    ref.read(deviceIdProvider.notifier).text = null;
    state = const AuthSignedOut();
  }

  void forceSignedOut() {
    ref.read(accessMemoryProvider).clear();
    state = const AuthSignedOut();
  }
}
