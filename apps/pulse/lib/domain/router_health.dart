enum RouterPresence { online, offline }

class RouterNode {
  const RouterNode({
    required this.id,
    required this.siteId,
    required this.name,
    required this.siteName,
    required this.status,
    required this.lastHandshake,
    this.wgAllowedIp,
  });

  final String id;
  final String siteId;
  final String name;
  final String siteName;
  final String status;
  final DateTime? lastHandshake;
  final String? wgAllowedIp;
}

class RouterStatusRecord {
  const RouterStatusRecord({
    required this.routerId,
    required this.status,
    required this.online,
    this.lastHandshakeAt,
    this.wgAllowedIp,
    this.cpuLoadPct,
    this.memoryUsedPct,
    this.diskUsedPct,
    this.temperatureC,
    this.uptimeSec,
    this.txBps,
    this.rxBps,
    this.osVersion,
    this.boardName,
    this.firmware,
    this.telemetryAt,
  });

  final String routerId;
  final String status;
  final bool online;
  final DateTime? lastHandshakeAt;
  final String? wgAllowedIp;
  final double? cpuLoadPct;
  final double? memoryUsedPct;
  final double? diskUsedPct;
  final double? temperatureC;
  final int? uptimeSec;
  final int? txBps;
  final int? rxBps;
  final String? osVersion;
  final String? boardName;
  final String? firmware;
  final DateTime? telemetryAt;

  bool get hasMetrics =>
      cpuLoadPct != null || memoryUsedPct != null || diskUsedPct != null || temperatureC != null;

  bool get isLive {
    if (!online || telemetryAt == null) return false;
    final delta = DateTime.now().toUtc().difference(telemetryAt!);
    return delta.inMinutes < 5;
  }
}

String formatUptimeSec(int? sec) {
  if (sec == null || sec <= 0) return '—';
  if (sec < 3600) return '${sec ~/ 60}m';
  if (sec < 86400) return '${sec ~/ 3600}h';
  return '${sec ~/ 86400}d';
}

String formatBitrate(int? bps) {
  if (bps == null || bps <= 0) return '0 bps';
  if (bps >= 1000000000) return '${(bps / 1000000000).toStringAsFixed(1)} Gbps';
  if (bps >= 1000000) return '${(bps / 1000000).toStringAsFixed(1)} Mbps';
  if (bps >= 1000) return '${(bps / 1000).toStringAsFixed(0)} Kbps';
  return '$bps bps';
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
