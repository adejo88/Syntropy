import 'package:syntropy_pulse/features/session/domain/token_bundle.dart';

abstract class SessionRepository {
  Future<TokenBundle> login(String email, String password);
  Future<TokenBundle> refresh(String refreshToken);
  Future<void> logout(String refreshToken);
}
