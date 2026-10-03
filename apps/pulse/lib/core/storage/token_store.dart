import 'package:flutter_secure_storage/flutter_secure_storage.dart';

abstract class TokenStore {
  Future<String?> read();
  Future<void> write(String token);
  Future<void> delete();
}

class SecureTokenStore implements TokenStore {
  SecureTokenStore([FlutterSecureStorage? storage]) : _storage = storage ?? const FlutterSecureStorage();

  static const refreshKey = 'refresh_token';
  final FlutterSecureStorage _storage;

  @override
  Future<void> delete() => _storage.delete(key: refreshKey);

  @override
  Future<String?> read() => _storage.read(key: refreshKey);

  @override
  Future<void> write(String token) => _storage.write(key: refreshKey, value: token);
}

class MemoryTokenStore implements TokenStore {
  String? value;

  @override
  Future<void> delete() async => value = null;

  @override
  Future<String?> read() async => value;

  @override
  Future<void> write(String token) async => value = token;
}
