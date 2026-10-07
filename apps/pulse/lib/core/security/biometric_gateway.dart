import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:local_auth/local_auth.dart';
import 'package:syntropy_pulse/app/providers.dart';

export 'package:local_auth/local_auth.dart' show BiometricType;

final biometricCapabilityProvider = FutureProvider<BiometricCapability>((ref) {
  return ref.watch(biometricGatewayProvider).checkCapability();
});

enum BiometricCapability {
  available,
  noHardware,
  notEnrolled,
  passcodeNotSet,
  unsupported,
}

abstract class BiometricGateway {
  Future<bool> isDeviceSupported();
  Future<bool> canCheckBiometrics();
  Future<List<BiometricType>> getAvailableBiometrics();
  Future<BiometricCapability> checkCapability();
  Future<bool> authenticate({
    required String localizedReason,
    bool biometricOnly = false,
  });
  Future<bool> stopAuthentication();
}

class LocalAuthGateway implements BiometricGateway {
  LocalAuthGateway({LocalAuthentication? auth}) : _auth = auth ?? LocalAuthentication();

  final LocalAuthentication _auth;

  @override
  Future<bool> isDeviceSupported() async {
    try {
      return await _auth.isDeviceSupported();
    } on PlatformException {
      return false;
    }
  }

  @override
  Future<bool> canCheckBiometrics() async {
    try {
      return await _auth.canCheckBiometrics;
    } on PlatformException {
      return false;
    }
  }

  @override
  Future<List<BiometricType>> getAvailableBiometrics() async {
    try {
      return await _auth.getAvailableBiometrics();
    } on PlatformException {
      return const [];
    }
  }

  @override
  Future<BiometricCapability> checkCapability() async {
    try {
      final supported = await _auth.isDeviceSupported();
      if (!supported) return BiometricCapability.unsupported;

      final canCheck = await _auth.canCheckBiometrics;
      if (!canCheck) return BiometricCapability.noHardware;

      final biometrics = await _auth.getAvailableBiometrics();
      if (biometrics.isEmpty) return BiometricCapability.notEnrolled;

      return BiometricCapability.available;
    } on PlatformException catch (e) {
      if (e.code == 'PasscodeNotSet') return BiometricCapability.passcodeNotSet;
      if (e.code == 'NotEnrolled') return BiometricCapability.notEnrolled;
      if (e.code == 'NotAvailable') return BiometricCapability.noHardware;
      return BiometricCapability.unsupported;
    }
  }

  @override
  Future<bool> authenticate({
    required String localizedReason,
    bool biometricOnly = false,
  }) async {
    try {
      return await _auth.authenticate(
        localizedReason: localizedReason,
        options: AuthenticationOptions(
          stickyAuth: true,
          biometricOnly: biometricOnly,
          useErrorDialogs: true,
        ),
      );
    } on PlatformException {
      return false;
    }
  }

  @override
  Future<bool> stopAuthentication() async {
    try {
      return await _auth.stopAuthentication();
    } on PlatformException {
      return false;
    }
  }
}
