import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

/// Family provider for on-demand live router hardware status and telemetry.
// ignore: specify_nonobvious_property_types
final routerStatusProvider = FutureProvider.family<RouterStatusRecord, String>((ref, routerId) {
  return ref.watch(operateRepositoryProvider).routerStatus(routerId);
});

class RouterMetricCard extends ConsumerStatefulWidget {
  const RouterMetricCard({
    required this.router,
    super.key,
  });

  final RouterNode router;

  @override
  ConsumerState<RouterMetricCard> createState() => _RouterMetricCardState();
}

class _RouterMetricCardState extends ConsumerState<RouterMetricCard> {
  var _refreshing = false;

  Future<void> _refresh() async {
    if (_refreshing) return;
    setState(() => _refreshing = true);
    await HapticFeedback.selectionClick();
    ref.invalidate(routerStatusProvider(widget.router.id));
    // Brief animation delay so user sees the refresh action
    await Future<void>.delayed(const Duration(milliseconds: 400));
    if (mounted) setState(() => _refreshing = false);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final now = ref.watch(clockProvider).now();
    final statusAsync = ref.watch(routerStatusProvider(widget.router.id));

    final st = statusAsync.value;
    final online = st?.online ??
        (presence(
              status: widget.router.status,
              lastHandshake: widget.router.lastHandshake,
              now: now,
            ) ==
            RouterPresence.online);

    final rawIp = st?.wgAllowedIp ?? widget.router.wgAllowedIp ?? '';
    final cleanIp = rawIp.replaceAll('/32', '');
    final lastHandshake = st?.lastHandshakeAt ?? widget.router.lastHandshake;
    final live = st?.isLive ?? false;

    final borderColor = online
        ? colors.mint.withValues(alpha: 0.35)
        : colors.danger.withValues(alpha: 0.25);

    return PulseCard(
      padding: const EdgeInsets.all(16),
      borderColor: borderColor,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header: Name, IP, Status badge & refresh
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: (online ? colors.mint : colors.danger).withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Icon(
                  Icons.router,
                  color: online ? colors.mint : colors.danger,
                  size: 22,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      widget.router.name,
                      style: Theme.of(context).textTheme.titleMedium?.copyWith(
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                          ),
                    ),
                    const SizedBox(height: 3),
                    Text(
                      [
                        if (cleanIp.isNotEmpty) cleanIp,
                        handshakeAge(lastHandshake, now),
                      ].join(' · '),
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                            fontFamily: 'monospace',
                            color: colors.silver,
                            fontSize: 12,
                          ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              _StatusBadge(
                online: online,
                live: live,
                colors: colors,
                l10n: l10n,
              ),
              const SizedBox(width: 4),
              IconButton(
                iconSize: 18,
                padding: EdgeInsets.zero,
                constraints: const BoxConstraints(minWidth: 32, minHeight: 32),
                tooltip: 'Refresh metrics',
                onPressed: _refresh,
                icon: _refreshing
                    ? SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: colors.cyan,
                        ),
                      )
                    : Icon(Icons.refresh, color: colors.silver),
              ),
            ],
          ),

          const SizedBox(height: 16),
          Divider(height: 1, color: colors.borderSubtle.withValues(alpha: 0.5)),
          const SizedBox(height: 16),

          // Center: CPU Circular Gauge
          Center(
            child: _CpuRing(
              cpuPct: st?.cpuLoadPct,
              online: online,
              colors: colors,
            ),
          ),

          const SizedBox(height: 16),

          // 4-Grid Mini Stats: RAM, DISK, TEMP, UPTIME
          Row(
            children: [
              Expanded(
                child: _MiniStatTile(
                  icon: Icons.memory_outlined,
                  label: l10n.memoryUsed,
                  value: online && st?.memoryUsedPct != null
                      ? '${st!.memoryUsedPct!.round()}%'
                      : '—',
                  colors: colors,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: _MiniStatTile(
                  icon: Icons.storage_outlined,
                  label: l10n.diskUsed,
                  value: online && st?.diskUsedPct != null
                      ? '${st!.diskUsedPct!.round()}%'
                      : '—',
                  colors: colors,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: _MiniStatTile(
                  icon: Icons.thermostat_outlined,
                  label: l10n.temperature,
                  value: online && st?.temperatureC != null
                      ? '${st!.temperatureC!.round()}°'
                      : '—',
                  colors: colors,
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: _MiniStatTile(
                  icon: Icons.timer_outlined,
                  label: l10n.uptime,
                  value: online && st?.uptimeSec != null
                      ? formatUptimeSec(st!.uptimeSec)
                      : '—',
                  colors: colors,
                ),
              ),
            ],
          ),

          // Live Bandwidth Throughput Bar (if available)
          if (online && (st?.rxBps != null || st?.txBps != null)) ...[
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: BoxDecoration(
                color: colors.voidBlack.withValues(alpha: 0.35),
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: colors.borderSubtle.withValues(alpha: 0.4)),
              ),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Icon(Icons.arrow_downward, size: 14, color: colors.cyan),
                  const SizedBox(width: 4),
                  Text(
                    formatBitrate(st?.rxBps),
                    style: TextStyle(
                      fontFamily: 'monospace',
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      color: colors.cyan,
                    ),
                  ),
                  const SizedBox(width: 14),
                  Container(
                    height: 12,
                    width: 1,
                    color: colors.borderSubtle,
                  ),
                  const SizedBox(width: 14),
                  Icon(Icons.arrow_upward, size: 14, color: colors.mint),
                  const SizedBox(width: 4),
                  Text(
                    formatBitrate(st?.txBps),
                    style: TextStyle(
                      fontFamily: 'monospace',
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      color: colors.mint,
                    ),
                  ),
                ],
              ),
            ),
          ],

          // Hardware & RouterOS Metadata Footer
          Builder(
            builder: (context) {
              final board = st?.boardName;
              final os = st?.osVersion;
              final hasBoard = board != null && board.isNotEmpty;
              final hasOs = os != null && os.isNotEmpty;
              if (!hasBoard && !hasOs) return const SizedBox.shrink();
              return Padding(
                padding: const EdgeInsets.only(top: 12),
                child: Row(
                  children: [
                    if (hasBoard) ...[
                      Icon(Icons.developer_board, size: 13, color: colors.silver),
                      const SizedBox(width: 4),
                      Text(
                        board,
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                              fontSize: 11,
                              color: colors.silver,
                            ),
                      ),
                    ],
                    if (hasBoard && hasOs)
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 6),
                        child: Text('·', style: TextStyle(color: colors.silver)),
                      ),
                    if (hasOs) ...[
                      Text(
                        'ROS v$os',
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                              fontSize: 11,
                              fontFamily: 'monospace',
                              color: colors.silver,
                            ),
                      ),
                    ],
                  ],
                ),
              );
            },
          ),

          // Offline Notice
          if (!online) ...[
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              decoration: BoxDecoration(
                color: colors.danger.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: colors.danger.withValues(alpha: 0.2)),
              ),
              child: Row(
                children: [
                  Icon(Icons.cloud_off, size: 14, color: colors.danger),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      l10n.tunnelOffline,
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                            color: colors.danger,
                            fontSize: 11,
                          ),
                    ),
                  ),
                ],
              ),
            ),
          ] else if (st != null && !st.hasMetrics) ...[
            const SizedBox(height: 12),
            Center(
              child: Text(
                l10n.noMetricsReported,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      fontSize: 11,
                      color: colors.silver,
                    ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _StatusBadge extends StatelessWidget {
  const _StatusBadge({
    required this.online,
    required this.live,
    required this.colors,
    required this.l10n,
  });

  final bool online;
  final bool live;
  final PulseColors colors;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final label = !online
        ? l10n.offlineStatus.toUpperCase()
        : live
            ? l10n.liveStatus.toUpperCase()
            : l10n.onlineStatus.toUpperCase();

    final badgeColor = !online ? colors.danger : colors.mint;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: badgeColor.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: badgeColor.withValues(alpha: 0.3)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 6,
            height: 6,
            decoration: BoxDecoration(
              color: badgeColor,
              shape: BoxShape.circle,
            ),
          ),
          const SizedBox(width: 5),
          Text(
            label,
            style: TextStyle(
              fontSize: 10,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.8,
              color: badgeColor,
            ),
          ),
        ],
      ),
    );
  }
}

class _CpuRing extends StatelessWidget {
  const _CpuRing({
    required this.cpuPct,
    required this.online,
    required this.colors,
  });

  final double? cpuPct;
  final bool online;
  final PulseColors colors;

  @override
  Widget build(BuildContext context) {
    final has = online && cpuPct != null && !cpuPct!.isNaN;
    final pct = has ? cpuPct!.clamp(0.0, 100.0) : 0.0;

    final ringColor = !online
        ? colors.silver.withValues(alpha: 0.4)
        : !has
            ? colors.silver.withValues(alpha: 0.3)
            : pct >= 85
                ? colors.danger
                : pct >= 65
                    ? colors.warning
                    : colors.mint;

    return SizedBox(
      width: 104,
      height: 104,
      child: Stack(
        alignment: Alignment.center,
        children: [
          CustomPaint(
            size: const Size(104, 104),
            painter: _CpuRingPainter(
              percentage: pct,
              color: ringColor,
              trackColor: colors.surfaceHighlight.withValues(alpha: 0.6),
            ),
          ),
          Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                has ? '${pct.round()}%' : '—',
                style: TextStyle(
                  fontFamily: 'monospace',
                  fontSize: 22,
                  fontWeight: FontWeight.w800,
                  color: online ? Colors.white : colors.silver,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                'CPU %',
                style: TextStyle(
                  fontSize: 9,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 1.1,
                  color: colors.silver,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _CpuRingPainter extends CustomPainter {
  const _CpuRingPainter({
    required this.percentage,
    required this.color,
    required this.trackColor,
  });

  final double percentage;
  final Color color;
  final Color trackColor;

  @override
  void paint(Canvas canvas, Size size) {
    final center = Offset(size.width / 2, size.height / 2);
    final radius = (size.width - 12) / 2;

    // Track Circle
    final trackPaint = Paint()
      ..color = trackColor
      ..style = PaintingStyle.stroke
      ..strokeWidth = 7.0;
    canvas.drawCircle(center, radius, trackPaint);

    if (percentage > 0) {
      // Progress Arc
      final progressPaint = Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeWidth = 7.0;

      final sweepAngle = (percentage / 100.0) * 2 * math.pi;
      canvas.drawArc(
        Rect.fromCircle(center: center, radius: radius),
        -math.pi / 2,
        sweepAngle,
        false,
        progressPaint,
      );
    }
  }

  @override
  bool shouldRepaint(_CpuRingPainter oldDelegate) {
    return oldDelegate.percentage != percentage ||
        oldDelegate.color != color ||
        oldDelegate.trackColor != trackColor;
  }
}

class _MiniStatTile extends StatelessWidget {
  const _MiniStatTile({
    required this.icon,
    required this.label,
    required this.value,
    required this.colors,
  });

  final IconData icon;
  final String label;
  final String value;
  final PulseColors colors;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
      decoration: BoxDecoration(
        color: colors.surfaceHighlight.withValues(alpha: 0.35),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: colors.borderSubtle.withValues(alpha: 0.3)),
      ),
      child: Column(
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(icon, size: 11, color: colors.silver),
              const SizedBox(width: 3),
              Text(
                label.toUpperCase(),
                style: TextStyle(
                  fontSize: 9,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 0.8,
                  color: colors.silver,
                ),
              ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            value,
            style: const TextStyle(
              fontFamily: 'monospace',
              fontSize: 13,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}
