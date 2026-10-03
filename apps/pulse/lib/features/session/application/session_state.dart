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
