import 'package:shared_preferences/shared_preferences.dart';

/// Local booleans that are not secrets. The biometric gate lives here.
abstract class FlagStore {
  Future<bool> read(String key);

  Future<void> write(String key, {required bool value});
}

class MemoryFlagStore implements FlagStore {
  final Map<String, bool> values = {};

  @override
  Future<bool> read(String key) async => values[key] ?? false;

  @override
  Future<void> write(String key, {required bool value}) async {
    values[key] = value;
  }
}

class PreferencesFlagStore implements FlagStore {
  @override
  Future<bool> read(String key) async {
    final prefs = await SharedPreferences.getInstance();
    return prefs.getBool(key) ?? false;
  }

  @override
  Future<void> write(String key, {required bool value}) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setBool(key, value);
  }
}

const biometricFlagKey = 'biometric_unlock';
