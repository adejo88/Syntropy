import 'package:syntropy_pulse/domain/role.dart';

sealed class AuthView {
  const AuthView();
}

class AuthRestoring extends AuthView {
  const AuthRestoring();
}

class AuthSignedOut extends AuthView {
  const AuthSignedOut();
}

/// A refresh token is on the device, and biometric unlock is required
/// before that token is sent to Core.
class AuthLocked extends AuthView {
  const AuthLocked();
}

/// Core could not be reached. The refresh token stays on the device.
class AuthOffline extends AuthView {
  const AuthOffline({this.email = ''});

  final String email;
}

class AuthRejected extends AuthView {
  const AuthRejected(this.message);
  final String message;
}

class AuthReady extends AuthView {
  const AuthReady({
    required this.email,
    required this.role,
    required this.userId,
    required this.orgId,
    required this.orgName,
    required this.accessToken,
  });

  final String email;
  final PulseRole role;
  final String userId;
  final String orgId;
  final String orgName;
  final String accessToken;

  bool get operate => canOperate(role);
}
