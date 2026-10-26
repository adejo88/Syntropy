import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Refresh-token storage. The password is never written.
///
/// iOS keeps the token in the keychain after the first unlock, on this device
/// only, and out of iCloud. Android wraps it with the hardware keystore.
/// Biometric unlock is an app gate over this store. The keystore item itself
/// does not require biometrics, so a token rotation does not raise a second prompt.
const iosSessionOptions = IOSOptions(
  accessibility: KeychainAccessibility.first_unlock_this_device,
  synchronizable: false,
);

const macSessionOptions = MacOsOptions(
  accessibility: KeychainAccessibility.first_unlock_this_device,
  synchronizable: false,
);

const androidSessionOptions = AndroidOptions(
  resetOnError: true,
  migrateOnAlgorithmChange: true,
  migrateWithBackup: true,
);

/// Who the stored refresh token belongs to. Not a credential.
class SessionProfile {
  const SessionProfile({
    this.email = '',
    this.roleRaw = '',
    this.userId = '',
    this.orgId = '',
    this.orgName = '',
  });

  final String email;
  final String roleRaw;
  final String userId;
  final String orgId;
  final String orgName;

  String encode() {
    return jsonEncode({
      'email': email,
      'role': roleRaw,
      'user_id': userId,
      'org_id': orgId,
      'org_name': orgName,
    });
  }

  static SessionProfile? decode(String? raw) {
    if (raw == null || raw.isEmpty) return null;
    try {
      final json = jsonDecode(raw);
      if (json is! Map) return null;
      String field(String key) {
        final value = json[key];
        return value is String ? value : '';
      }

      return SessionProfile(
        email: field('email'),
        roleRaw: field('role'),
        userId: field('user_id'),
        orgId: field('org_id'),
        orgName: field('org_name'),
      );
    } on Object {
      return null;
    }
  }
}

abstract class TokenStore {
  Future<String?> read();
  Future<void> write(String token);
  Future<SessionProfile?> readProfile();
  Future<void> writeProfile(SessionProfile profile);
  Future<void> delete();
}

class SecureTokenStore implements TokenStore {
  SecureTokenStore([FlutterSecureStorage? storage])
    : _storage =
          storage ??
          const FlutterSecureStorage(
            iOptions: iosSessionOptions,
            mOptions: macSessionOptions,
            aOptions: androidSessionOptions,
          );

  static const refreshKey = 'refresh_token';
  static const profileKey = 'session_profile';
  final FlutterSecureStorage _storage;

  @override
  Future<void> delete() async {
    await _storage.delete(key: refreshKey);
    await _storage.delete(key: profileKey);
  }

  @override
  Future<String?> read() => _storage.read(key: refreshKey);

  @override
  Future<SessionProfile?> readProfile() async {
    return SessionProfile.decode(await _storage.read(key: profileKey));
  }

  @override
  Future<void> write(String token) => _storage.write(key: refreshKey, value: token);

  @override
  Future<void> writeProfile(SessionProfile profile) {
    return _storage.write(key: profileKey, value: profile.encode());
  }
}

class MemoryTokenStore implements TokenStore {
  String? value;
  SessionProfile? profile;

  @override
  Future<void> delete() async {
    value = null;
    profile = null;
  }

  @override
  Future<String?> read() async => value;

  @override
  Future<SessionProfile?> readProfile() async => profile;

  @override
  Future<void> write(String token) async => value = token;

  @override
  Future<void> writeProfile(SessionProfile profile) async => this.profile = profile;
}
