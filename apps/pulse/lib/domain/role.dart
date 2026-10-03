enum PulseRole { owner, admin, viewer }

PulseRole? parseRole(String raw) {
  return switch (raw) {
    'owner' => PulseRole.owner,
    'admin' => PulseRole.admin,
    'viewer' => PulseRole.viewer,
    _ => null,
  };
}

bool canOperate(PulseRole role) {
  return role == PulseRole.owner || role == PulseRole.admin;
}
