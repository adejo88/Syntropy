class AccessMemory {
  String? accessToken;
  DateTime? expiresAt;
  String? refreshToken;

  void clear() {
    accessToken = null;
    expiresAt = null;
    refreshToken = null;
  }

  void apply({required String access, required String refresh, required int expiresIn, required DateTime now}) {
    accessToken = access;
    refreshToken = refresh;
    expiresAt = now.add(Duration(seconds: expiresIn));
  }
}
