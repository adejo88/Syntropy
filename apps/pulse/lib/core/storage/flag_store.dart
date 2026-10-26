import 'package:shared_preferences/shared_preferences.dart';

/// Local booleans that are not secrets. The biometric gate lives here.
abstract class FlagStore {
  Future<bool> read(String key);

  Future<void> write(String key, {required bool value});

  Future<String?> readString(String key);

  Future<void> writeString(String key, {required String value});
}

class MemoryFlagStore implements FlagStore {
  final Map<String, bool> values = {};
  final Map<String, String> stringValues = {};

  @override
  Future<bool> read(String key) async => values[key] ?? false;

  @override
  Future<void> write(String key, {required bool value}) async {
    values[key] = value;
  }

  @override
  Future<String?> readString(String key) async => stringValues[key];

  @override
  Future<void> writeString(String key, {required String value}) async {
    stringValues[key] = value;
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

  @override
  Future<String?> readString(String key) async {
    final prefs = await SharedPreferences.getInstance();
    return prefs.getString(key);
  }

  @override
  Future<void> writeString(String key, {required String value}) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(key, value);
  }
}

const biometricFlagKey = 'biometric_unlock';
const themeModeFlagKey = 'theme_mode';

/// Shared preferences are removed on uninstall. The iOS keychain is not.
/// A missing marker means this install must not reuse a leftover refresh token.
const installMarkerKey = 'install_marker';
