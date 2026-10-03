enum RouterPresence { online, offline }

class RouterNode {
  const RouterNode({
    required this.id,
    required this.siteId,
    required this.name,
    required this.siteName,
    required this.status,
    required this.lastHandshake,
  });

  final String id;
  final String siteId;
  final String name;
  final String siteName;
  final String status;
  final DateTime? lastHandshake;
}

RouterPresence presence({
  required String status,
  required DateTime? lastHandshake,
  required DateTime now,
}) {
  if (status != 'online' || lastHandshake == null) return RouterPresence.offline;
  if (now.difference(lastHandshake) < const Duration(minutes: 3)) {
    return RouterPresence.online;
  }
  return RouterPresence.offline;
}

bool siteIsUp(Iterable<RouterNode> routers, String siteId, DateTime now) {
  for (final router in routers) {
    if (router.siteId != siteId) continue;
    if (presence(status: router.status, lastHandshake: router.lastHandshake, now: now) ==
        RouterPresence.online) {
      return true;
    }
  }
  return false;
}

List<RouterNode> downRouters(Iterable<RouterNode> routers, DateTime now) {
  final down = routers
      .where(
        (router) =>
            presence(status: router.status, lastHandshake: router.lastHandshake, now: now) ==
            RouterPresence.offline,
      )
      .toList();
  down.sort((a, b) => a.name.compareTo(b.name));
  return down;
}

String handshakeAge(DateTime? at, DateTime now) {
  if (at == null) return 'no handshake';
  final delta = now.difference(at);
  if (delta.inSeconds < 45) return 'just now';
  if (delta.inMinutes < 60) return '${delta.inMinutes}m ago';
  if (delta.inHours < 48) return '${delta.inHours}h ago';
  return '${delta.inDays}d ago';
}

DateTime? newestHandshake(Iterable<RouterNode> routers, String siteId) {
  DateTime? newest;
  for (final router in routers) {
    if (router.siteId != siteId || router.lastHandshake == null) continue;
    if (newest == null || router.lastHandshake!.isAfter(newest)) {
      newest = router.lastHandshake;
    }
  }
  return newest;
}
