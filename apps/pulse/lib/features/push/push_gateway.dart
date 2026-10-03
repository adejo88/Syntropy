/// Whether the OS will deliver outage alerts for this install.
enum PushPermit { granted, denied, unavailable }

/// Token source for `POST /v1/me/devices`. The default install has no Firebase
/// config, so it reports [PushPermit.unavailable] and the rest of the app runs.
abstract class PushGateway {
  Future<PushPermit> permit();

  Future<String?> token();

  Future<String> appVersion();
}

class UnavailablePush implements PushGateway {
  const UnavailablePush();

  @override
  Future<String> appVersion() async => '';

  @override
  Future<PushPermit> permit() async => PushPermit.unavailable;

  @override
  Future<String?> token() async => null;
}
