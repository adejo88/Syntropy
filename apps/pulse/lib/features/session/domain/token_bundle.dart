class TokenBundle {
  const TokenBundle({
    required this.accessToken,
    required this.refreshToken,
    required this.expiresIn,
    required this.userId,
    required this.orgId,
    required this.email,
    required this.roleRaw,
  });

  final String accessToken;
  final String refreshToken;
  final int expiresIn;
  final String userId;
  final String orgId;
  final String email;
  final String roleRaw;
}

class MemberProfile {
  const MemberProfile({
    required this.userId,
    required this.orgId,
    required this.email,
    required this.roleRaw,
    required this.orgName,
  });

  final String userId;
  final String orgId;
  final String email;
  final String roleRaw;
  final String orgName;
}
