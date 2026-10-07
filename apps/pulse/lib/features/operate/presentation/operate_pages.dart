import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/security/biometric_gateway.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/domain/extend_minutes.dart';
import 'package:syntropy_pulse/domain/lagos_day.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/domain/phone.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/home/application/home_controller.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/presentation/confirm_sheet.dart';
import 'package:syntropy_pulse/features/operate/presentation/router_metric_card.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class PulseShell extends StatelessWidget {
  const PulseShell({required this.shell, super.key});

  final StatefulNavigationShell shell;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    return Scaffold(
      body: shell,
      bottomNavigationBar: NavigationBar(
        selectedIndex: shell.currentIndex,
        onDestinationSelected: shell.goBranch,
        destinations: [
          NavigationDestination(
            icon: const Icon(Icons.dashboard_outlined),
            selectedIcon: const Icon(Icons.dashboard),
            label: l10n.home,
          ),
          NavigationDestination(
            icon: const Icon(Icons.cell_tower_outlined),
            selectedIcon: const Icon(Icons.cell_tower),
            label: l10n.sites,
          ),
          NavigationDestination(
            icon: const Icon(Icons.wifi_tethering),
            selectedIcon: const Icon(Icons.wifi_tethering_outlined),
            label: l10n.sessions,
          ),
          NavigationDestination(
            icon: const Icon(Icons.person_search_outlined),
            selectedIcon: const Icon(Icons.person_search),
            label: l10n.customers,
          ),
        ],
      ),
    );
  }
}

class HomePage extends ConsumerStatefulWidget {
  const HomePage({super.key});

  @override
  ConsumerState<HomePage> createState() => _HomePageState();
}

class _HomePageState extends ConsumerState<HomePage> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    Future<void>.microtask(() => ref.read(homeProvider.notifier).load());
    _timer = Timer.periodic(const Duration(seconds: 30), (_) {
      ref.read(homeProvider.notifier).load();
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final home = ref.watch(homeProvider);
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;
    final colors = pulseColorsOf(context);
    final snapshot = home.snapshot;
    final now = ref.watch(clockProvider).now();
    final paymentsAsync = ref.watch(paymentsProvider);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.home),
        actions: [
          IconButton(
            key: const Key('theme_toggle'),
            tooltip: ref.watch(themeModeProvider) == ThemeMode.dark
                ? 'Switch to Light Theme'
                : 'Switch to Dark Theme',
            onPressed: () {
              HapticFeedback.lightImpact();
              ref.read(themeModeProvider.notifier).toggle(ref.read(flagStoreProvider));
            },
            icon: Icon(
              ref.watch(themeModeProvider) == ThemeMode.dark
                  ? Icons.light_mode_outlined
                  : Icons.dark_mode_outlined,
              size: 20,
            ),
          ),
          IconButton(
            key: const Key('account'),
            tooltip: l10n.account,
            onPressed: () => context.go('/account'),
            icon: const Icon(Icons.person_outline),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          await ref.read(homeProvider.notifier).load();
          ref.invalidate(paymentsProvider);
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
          children: [
            if (!ref.watch(onlineProvider))
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                  decoration: BoxDecoration(
                    color: colors.warning.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: colors.warning.withValues(alpha: 0.3)),
                  ),
                  child: Row(
                    children: [
                      Icon(Icons.wifi_off, size: 16, color: colors.warning),
                      const SizedBox(width: 8),
                      Text(l10n.offline, style: _tone(context, colors.warning)),
                    ],
                  ),
                ),
              ),
            if (ref.watch(alertsDeniedProvider))
              Padding(
                padding: const EdgeInsets.only(bottom: 14),
                child: Material(
                  color: colors.surfaceCard,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(8),
                    side: BorderSide(color: colors.warning.withValues(alpha: 0.35)),
                  ),
                  child: ListTile(
                    contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 2),
                    leading: Icon(Icons.notifications_off_outlined, color: colors.warning),
                    title: Text(l10n.alertsOff),
                    trailing: TextButton(onPressed: () {}, child: Text(l10n.openSettings)),
                  ),
                ),
              ),
            if (snapshot == null)
              const Center(child: Padding(padding: EdgeInsets.all(48), child: CircularProgressIndicator()))
            else ...[
              // ── 1. NETWORK PULSE STATUS BAR (Glanceable Heartbeat) ──
              if (snapshot.downRouters.isEmpty)
                InkWell(
                  onTap: () => context.push('/sites'),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                    decoration: BoxDecoration(
                      color: colors.surfaceCard,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: colors.mint.withValues(alpha: 0.3)),
                    ),
                    child: Row(
                      children: [
                        Container(
                          width: 8,
                          height: 8,
                          decoration: BoxDecoration(
                            color: colors.mint,
                            shape: BoxShape.circle,
                            boxShadow: [
                              BoxShadow(
                                color: colors.mint.withValues(alpha: 0.5),
                                blurRadius: 6,
                                spreadRadius: 1,
                              ),
                            ],
                          ),
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Text(
                            'All Systems Operational',
                            style: Theme.of(context).textTheme.titleSmall?.copyWith(
                                  fontWeight: FontWeight.w600,
                                  fontSize: 13,
                                  color: colors.foreground,
                                ),
                          ),
                        ),
                        Text(
                          '${snapshot.sitesUp}/${snapshot.sitesTotal} Sites Online',
                          style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                color: colors.mint,
                                fontWeight: FontWeight.w600,
                              ),
                        ),
                        const SizedBox(width: 4),
                        Icon(Icons.chevron_right, size: 16, color: colors.silver),
                      ],
                    ),
                  ),
                )
              else
                InkWell(
                  onTap: () => context.push('/sites'),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                    decoration: BoxDecoration(
                      color: colors.danger.withValues(alpha: 0.08),
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: colors.danger.withValues(alpha: 0.4)),
                    ),
                    child: Row(
                      children: [
                        Icon(Icons.warning_amber_rounded, size: 20, color: colors.danger),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                '${snapshot.downRouters.length} Gateway Offline',
                                style: Theme.of(context).textTheme.titleSmall?.copyWith(
                                      color: colors.danger,
                                      fontWeight: FontWeight.w700,
                                      fontSize: 13,
                                    ),
                              ),
                              Text(
                                'Tap to inspect affected routers',
                                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                                      color: colors.silver,
                                      fontSize: 11,
                                    ),
                              ),
                            ],
                          ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                          decoration: BoxDecoration(
                            color: colors.danger.withValues(alpha: 0.15),
                            borderRadius: BorderRadius.circular(4),
                          ),
                          child: Text(
                            'Inspect',
                            style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                  color: colors.danger,
                                  fontWeight: FontWeight.w700,
                                ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              const SizedBox(height: 12),

              // ── 2. HERO REVENUE & BUSINESS MOMENTUM CARD (Sera Style) ──
              PulseCard(
                padding: const EdgeInsets.all(18),
                borderColor: colors.borderSubtle,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Text(
                          'GROSS REVENUE TODAY',
                          style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                letterSpacing: 1.2,
                                fontWeight: FontWeight.w700,
                                color: colors.silver,
                              ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                          decoration: BoxDecoration(
                            color: colors.surfaceHighlight,
                            borderRadius: BorderRadius.circular(4),
                            border: Border.all(color: colors.borderSubtle),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Container(
                                width: 6,
                                height: 6,
                                decoration: BoxDecoration(
                                  color: colors.mint,
                                  shape: BoxShape.circle,
                                ),
                              ),
                              const SizedBox(width: 5),
                              Text(
                                _clock(snapshot.fetchedAt),
                                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                      fontWeight: FontWeight.w600,
                                      color: colors.foreground,
                                    ),
                              ),
                            ],
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    Text(
                      formatNaira(snapshot.revenueKobo),
                      key: const Key('revenue'),
                      style: Theme.of(context).textTheme.displaySmall,
                    ),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Icon(Icons.trending_up, size: 14, color: colors.mint),
                        const SizedBox(width: 4),
                        Text(
                          'All gateways · Live RADIUS accounting',
                          style: Theme.of(context).textTheme.bodySmall?.copyWith(
                                color: colors.silver,
                                fontSize: 12,
                              ),
                        ),
                        const Spacer(),
                        if (cacheIsStale(snapshot.fetchedAt, now))
                          Text(l10n.stale, style: _tone(context, colors.warning)),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 12),

              // ── 3. 3-STAT METRIC GRID ──
              Row(
                children: [
                  MetricTile(
                    label: l10n.onlineSessions,
                    value: '${snapshot.onlineSessions}',
                    icon: Icons.wifi_tethering,
                    valueColor: colors.brandSky,
                    onTap: () => context.push('/sessions'),
                  ),
                  const SizedBox(width: 8),
                  MetricTile(
                    label: l10n.sitesUp,
                    value: '${snapshot.sitesUp}/${snapshot.sitesTotal}',
                    icon: Icons.cell_tower,
                    valueColor: colors.mint,
                    onTap: () => context.push('/sites'),
                  ),
                  const SizedBox(width: 8),
                  MetricTile(
                    label: l10n.downRouters,
                    value: '${snapshot.downRouters.length}',
                    icon: Icons.warning_amber_rounded,
                    valueColor: snapshot.downRouters.isNotEmpty ? colors.danger : colors.silver,
                    onTap: () => context.push('/sites'),
                  ),
                ],
              ),

              if (home.failure != null) ...[
                const SizedBox(height: 12),
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: colors.danger.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: colors.danger.withValues(alpha: 0.3)),
                  ),
                  child: Row(
                    children: [
                      Icon(Icons.error_outline, size: 16, color: colors.danger),
                      const SizedBox(width: 8),
                      Expanded(child: Text(home.failure!.message, style: _tone(context, colors.danger))),
                    ],
                  ),
                ),
              ],
              if (snapshot.sitesTotal == 0) ...[const SizedBox(height: 16), Text(l10n.noSites)],

              // ── 4. OFFLINE INCIDENT LIST (if any) ──
              if (snapshot.downRouters.isNotEmpty) ...[
                const SizedBox(height: 20),
                Row(
                  children: [
                    Icon(Icons.error_outline, size: 16, color: colors.danger),
                    const SizedBox(width: 6),
                    Text(
                      'OFFLINE GATEWAYS',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            color: colors.danger,
                            letterSpacing: 1.2,
                            fontWeight: FontWeight.w700,
                          ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                for (final router in snapshot.downRouters)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: PulseCard(
                      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                      borderColor: colors.danger.withValues(alpha: 0.35),
                      onTap: () => context.push('/sites'),
                      child: Row(
                        children: [
                          Icon(Icons.router_outlined, size: 18, color: colors.danger),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Text(
                              '${router.siteName}: ${router.routerName}',
                              style: Theme.of(context).textTheme.titleSmall?.copyWith(fontSize: 14),
                            ),
                          ),
                          StatusBadge(label: l10n.offlineStatus, color: colors.warning),
                        ],
                      ),
                    ),
                  ),
              ],
            ],

            const SizedBox(height: 20),

            // ── 5. QUICK ACTIONS DOCK (Fitts's Law / 1-Tap Thumb Reach) ──
            Text(
              'QUICK ACTIONS',
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: colors.silver,
                    letterSpacing: 1.2,
                    fontWeight: FontWeight.w700,
                  ),
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(
                  child: _QuickActionCard(
                    icon: Icons.confirmation_number_outlined,
                    iconColor: colors.brandSky,
                    title: 'Issue Voucher',
                    subtitle: 'Sell guest codes',
                    onTap: () => context.push('/vouchers'),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: canOperate
                      ? _QuickActionCard(
                          icon: Icons.add_box_outlined,
                          iconColor: colors.mint,
                          title: l10n.createPackage,
                          subtitle: 'Create plan tier',
                          onTap: () => context.push('/packages/create'),
                        )
                      : _QuickActionCard(
                          icon: Icons.payments_outlined,
                          iconColor: colors.mint,
                          title: 'Recent Sales',
                          subtitle: 'Transactions',
                          onTap: () => context.push('/payments'),
                        ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(
                  child: _QuickActionCard(
                    icon: Icons.speed_outlined,
                    iconColor: colors.warning,
                    title: 'Router Fleet',
                    subtitle: 'Fleet & metrics',
                    onTap: () => context.push('/sites'),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: _QuickActionCard(
                    icon: Icons.people_alt_outlined,
                    iconColor: const Color(0xFF818CF8),
                    title: 'Active Users',
                    subtitle: 'Live devices',
                    onTap: () => context.push('/sessions'),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(
                  child: _QuickActionCard(
                    icon: Icons.receipt_long_outlined,
                    iconColor: colors.danger,
                    title: 'Log Expense',
                    subtitle: 'Record OPEX & costs',
                    onTap: () => context.push('/expenses/create'),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: _QuickActionCard(
                    icon: Icons.account_balance_wallet_outlined,
                    iconColor: colors.brandCobalt,
                    title: 'Expenses Ledger',
                    subtitle: 'All cost entries',
                    onTap: () => context.push('/expenses'),
                  ),
                ),
              ],
            ),

            const SizedBox(height: 22),

            // ── 6. RECENT TRANSACTIONS STREAM (Live Activity Feed) ──
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  'RECENT ACTIVITY',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                        color: colors.silver,
                        letterSpacing: 1.2,
                        fontWeight: FontWeight.w700,
                      ),
                ),
                InkWell(
                  onTap: () => context.push('/payments'),
                  borderRadius: BorderRadius.circular(4),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          'View all',
                          style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                color: colors.brandSky,
                                fontWeight: FontWeight.w600,
                              ),
                        ),
                        const SizedBox(width: 2),
                        Icon(Icons.chevron_right, size: 14, color: colors.brandSky),
                      ],
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            paymentsAsync.when(
              loading: () => const Center(
                child: Padding(
                  padding: EdgeInsets.all(20),
                  child: SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2)),
                ),
              ),
              error: (_, _) => PulseCard(
                padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                child: Row(
                  children: [
                    Icon(Icons.payments_outlined, size: 16, color: colors.silver),
                    const SizedBox(width: 8),
                    Text(l10n.payments, style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver)),
                  ],
                ),
              ),
              data: (payments) {
                if (payments.isEmpty) {
                  return PulseCard(
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                    child: Row(
                      children: [
                        Icon(Icons.receipt_long_outlined, size: 18, color: colors.silver),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Text(
                            'No recent transactions today',
                            style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
                          ),
                        ),
                      ],
                    ),
                  );
                }
                final recent = payments.take(3).toList();
                return Column(
                  children: [
                    for (final p in recent)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: PulseCard(
                          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                          onTap: () => context.push('/payments'),
                          child: Row(
                            children: [
                              Container(
                                padding: const EdgeInsets.all(8),
                                decoration: BoxDecoration(
                                  color: colors.mint.withValues(alpha: 0.12),
                                  borderRadius: BorderRadius.circular(6),
                                ),
                                child: Icon(Icons.arrow_downward, color: colors.mint, size: 16),
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      p.packageName.isNotEmpty ? p.packageName : 'Plan purchase',
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: Theme.of(context).textTheme.titleSmall?.copyWith(
                                            fontSize: 13,
                                            fontWeight: FontWeight.w600,
                                          ),
                                    ),
                                    const SizedBox(height: 2),
                                    Text(
                                      '${p.status} · ${p.phone ?? DateFormat.jm().format(p.createdAt.toLocal())}',
                                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                                            fontSize: 11,
                                            color: colors.silver,
                                          ),
                                    ),
                                  ],
                                ),
                              ),
                              Text(
                                formatNaira(p.amountKobo),
                                style: Theme.of(context).textTheme.titleSmall?.copyWith(
                                      fontWeight: FontWeight.w700,
                                      fontFeatures: const [FontFeature.tabularFigures()],
                                    ),
                              ),
                            ],
                          ),
                        ),
                      ),
                  ],
                );
              },
            ),
          ],
        ),
      ),
    );
  }
}

class _QuickActionCard extends StatelessWidget {
  const _QuickActionCard({
    required this.icon,
    required this.iconColor,
    required this.title,
    required this.subtitle,
    required this.onTap,
  });

  final IconData icon;
  final Color iconColor;
  final String title;
  final String subtitle;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Material(
      color: colors.surfaceCard,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(8),
        side: BorderSide(color: colors.borderSubtle),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
          child: Row(
            children: [
              Container(
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(
                  color: iconColor.withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(6),
                ),
                child: Icon(icon, color: iconColor, size: 18),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.titleSmall?.copyWith(
                            fontSize: 13,
                            fontWeight: FontWeight.w600,
                            color: colors.foreground,
                          ),
                    ),
                    const SizedBox(height: 1),
                    Text(
                      subtitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                            fontSize: 11,
                            color: colors.silver,
                          ),
                    ),
                  ],
                ),
              ),
              Icon(Icons.chevron_right, size: 14, color: colors.silver.withValues(alpha: 0.5)),
            ],
          ),
        ),
      ),
    );
  }
}

String _clock(DateTime time) => DateFormat.Hm().format(time.toLocal());

String _sessionLine(SessionRecord row) {
  final parts = <String>[
    if (row.packageName.isNotEmpty) row.packageName,
    if ((row.siteName ?? '').isNotEmpty) row.siteName!,
    if ((row.routerName ?? '').isNotEmpty) row.routerName!,
    if (row.uptimeSec != null) clockSpan(row.uptimeSec!),
    formatBytes(row.totalOctets),
  ];
  return parts.join(' · ');
}

TextStyle _tone(BuildContext context, Color color) {
  return Theme.of(context).textTheme.labelLarge!.copyWith(color: color);
}

final fleetProvider = FutureProvider<({List<SiteRecord> sites, List<RouterNode> routers})>((ref) async {
  final repo = ref.watch(operateRepositoryProvider);
  final sites = await repo.sites();
  final routers = await repo.routers();
  return (
    sites: sites,
    routers: [
      for (final router in routers)
        RouterNode(
          id: router.id,
          siteId: router.siteId,
          name: router.name,
          siteName: sites.where((site) => site.id == router.siteId).map((site) => site.name).firstOrNull ?? '',
          status: router.status,
          lastHandshake: router.lastHandshake,
          wgAllowedIp: router.wgAllowedIp,
        ),
    ],
  );
});

class SitesPage extends ConsumerWidget {
  const SitesPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final fleet = ref.watch(fleetProvider);
    final now = ref.watch(clockProvider).now();
    final colors = pulseColorsOf(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.sites)),
      body: fleet.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (data) {
          if (data.sites.isEmpty) return EmptyPane(message: l10n.noSites, icon: Icons.cell_tower_outlined);
          return RefreshIndicator(
            onRefresh: () async => ref.invalidate(fleetProvider),
            child: ListView.separated(
              padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
              itemCount: data.sites.length,
              separatorBuilder: (_, _) => const SizedBox(height: 10),
              itemBuilder: (context, index) {
                final site = data.sites[index];
                final siteRouters = data.routers.where((r) => r.siteId == site.id).toList();
                final siteOnline = siteRouters
                    .where(
                      (r) =>
                          presence(
                            status: r.status,
                            lastHandshake: r.lastHandshake,
                            now: now,
                          ) ==
                          RouterPresence.online,
                    )
                    .length;
                final isUp = siteOnline > 0;
                return PulseCard(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                  onTap: () => context.push('/sites/${site.id}'),
                  child: Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.all(10),
                        decoration: BoxDecoration(
                          color: (isUp ? colors.mint : colors.warning).withValues(alpha: 0.12),
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Icon(
                          Icons.cell_tower,
                          color: isUp ? colors.mint : colors.warning,
                          size: 20,
                        ),
                      ),
                      const SizedBox(width: 14),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(site.name, style: Theme.of(context).textTheme.titleMedium),
                            const SizedBox(height: 3),
                            Row(
                              children: [
                                Text(
                                  '$siteOnline/${siteRouters.length} online',
                                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                                        color: isUp ? colors.mint : colors.silver,
                                        fontSize: 12,
                                        fontWeight: FontWeight.w600,
                                      ),
                                ),
                                const SizedBox(width: 6),
                                Text('·', style: TextStyle(color: colors.silver)),
                                const SizedBox(width: 6),
                                Icon(Icons.access_time, size: 12, color: colors.silver),
                                const SizedBox(width: 4),
                                Text(
                                  handshakeAge(newestHandshake(data.routers, site.id), now),
                                  style: Theme.of(context).textTheme.bodySmall?.copyWith(fontSize: 12),
                                ),
                              ],
                            ),
                          ],
                        ),
                      ),
                      Text(
                        isUp ? l10n.onlineStatus : l10n.offlineStatus,
                        style: _tone(context, isUp ? colors.mint : colors.warning),
                      ),
                      const SizedBox(width: 6),
                      Icon(Icons.chevron_right, size: 18, color: colors.silver),
                    ],
                  ),
                );
              },
            ),
          );
        },
      ),
    );
  }
}

class SitePage extends ConsumerWidget {
  const SitePage({required this.siteId, super.key});

  final String siteId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final fleet = ref.watch(fleetProvider);
    final colors = pulseColorsOf(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.sites)),
      body: fleet.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (data) {
          final site = data.sites.where((row) => row.id == siteId).firstOrNull;
          if (site == null) return Center(child: Text(l10n.unknownSite));
          final routers = data.routers.where((row) => row.siteId == siteId).toList();
          return RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(fleetProvider);
              for (final router in routers) {
                ref.invalidate(routerStatusProvider(router.id));
              }
            },
            child: ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
              children: [
                PulseCard(
                  padding: const EdgeInsets.all(18),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(site.name, style: Theme.of(context).textTheme.headlineMedium),
                      const SizedBox(height: 4),
                      Text(
                        '${routers.length} ${routers.length == 1 ? 'Router Node' : 'Router Nodes'} Configured',
                        style: Theme.of(context).textTheme.bodyMedium,
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 20),
                Text(
                  'ROUTERS & LIVE METRICS',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                        color: colors.silver,
                        letterSpacing: 1.1,
                        fontWeight: FontWeight.w700,
                      ),
                ),
                const SizedBox(height: 10),
                if (routers.isEmpty)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 24),
                    child: Center(
                      child: Text(
                        'No routers at this site yet.',
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.silver),
                      ),
                    ),
                  )
                else
                  for (final router in routers)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 12),
                      child: RouterMetricCard(router: router),
                    ),
                const SizedBox(height: 4),
                PulseCard(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                  onTap: () => context.go('/sessions?site=$siteId'),
                  child: Row(
                    children: [
                      Icon(Icons.wifi_tethering, color: colors.cyan, size: 20),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(l10n.sessions, style: Theme.of(context).textTheme.titleMedium),
                      ),
                      Icon(Icons.chevron_right, color: colors.silver),
                    ],
                  ),
                ),
              ],
            ),
          );
        },
      ),
    );
  }
}

final sessionsProvider = FutureProvider<List<SessionRecord>>((ref) {
  return ref.watch(operateRepositoryProvider).sessions();
});

class SessionsPage extends ConsumerWidget {
  const SessionsPage({required this.siteId, super.key});

  final String? siteId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final sessions = ref.watch(sessionsProvider);
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;
    final operate = canOperate && ref.watch(onlineProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.sessions)),
      body: sessions.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (rows) {
          final visible = siteId == null || siteId!.isEmpty ? rows : rows.where((row) => row.siteId == siteId).toList();
          if (visible.isEmpty) return EmptyPane(message: l10n.noSessions, icon: Icons.wifi_tethering);
          return ListView.separated(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
            itemCount: visible.length,
            separatorBuilder: (_, _) => const SizedBox(height: 10),
            itemBuilder: (context, index) {
              final row = visible[index];
              return PulseCard(
                padding: const EdgeInsets.fromLTRB(16, 12, 8, 12),
                onTap: () => context.push('/sessions/${row.entitlementId}', extra: row),
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(row.username, style: Theme.of(context).textTheme.titleMedium),
                          const SizedBox(height: 3),
                          Text(_sessionLine(row), style: Theme.of(context).textTheme.bodyMedium?.copyWith(fontSize: 12)),
                        ],
                      ),
                    ),
                    if (canOperate)
                      TextButton(
                        onPressed: operate ? () => _kick(context, ref, row) : null,
                        child: Text(l10n.kick),
                      ),
                  ],
                ),
              );
            },
          );
        },
      ),
    );
  }
}

Future<void> _kick(BuildContext context, WidgetRef ref, SessionRecord row) async {
  final l10n = AppLocalizations.of(context)!;
  final ok = await showConfirmSheet(
    context,
    title: l10n.kick,
    body: l10n.confirmKick(row.username),
    action: l10n.kick,
    semanticsLabel: l10n.kickAccess,
    destructive: true,
  );
  if (!ok) return;
  try {
    await ref.read(operateRepositoryProvider).kick(row.entitlementId);
    ref.read(pulseLogProvider).event('kick_confirmed', code: 'ok');
    ref.invalidate(sessionsProvider);
    final next = await ref.read(sessionsProvider.future);
    if (!context.mounted) return;
    if (next.any((item) => item.entitlementId == row.entitlementId)) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(l10n.disconnectQueued)));
    }
  } on ApiFailure catch (error) {
    ref.read(pulseLogProvider).event('kick_confirmed', code: error.message);
    if (context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(error.message)));
    }
  }
}

class SessionDetailPage extends ConsumerWidget {
  const SessionDetailPage({required this.entitlementId, this.initial, super.key});

  final String entitlementId;
  final SessionRecord? initial;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final listed = ref.watch(sessionsProvider).asData?.value.where((row) => row.entitlementId == entitlementId).firstOrNull;
    final row = listed ?? initial;
    if (row == null) {
      return Scaffold(appBar: AppBar(title: Text(l10n.sessionDetail)), body: const Center(child: CircularProgressIndicator()));
    }
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;
    final operate = canOperate && ref.watch(onlineProvider);
    final colors = pulseColorsOf(context);
    final cap = row.bytesLimit == null ? formatBytes(row.totalOctets) : '${formatBytes(row.totalOctets)} / ${formatBytes(row.bytesLimit)}';
    final fields = <(String, String)>[
      (l10n.plan, row.packageName),
      (l10n.status, row.status),
      (l10n.phoneLabel, row.phone ?? ''),
      (l10n.sites, row.siteName ?? ''),
      ('Router', row.routerName ?? ''),
      (l10n.ipAddress, row.framedIp ?? ''),
      (l10n.macAddress, row.macAddress ?? ''),
      (l10n.started, row.startedAt == null ? '' : DateFormat.MMMd().add_Hm().format(row.startedAt!.toLocal())),
      (l10n.uptime, row.uptimeSec == null ? '' : clockSpan(row.uptimeSec!)),
      (l10n.expires, row.expiresAt == null ? '' : DateFormat.MMMd().add_Hm().format(row.expiresAt!.toLocal())),
      (l10n.dataUsed, cap),
      (l10n.download, row.inputOctets == null ? '' : formatBytes(row.inputOctets)),
      (l10n.upload, row.outputOctets == null ? '' : formatBytes(row.outputOctets)),
    ];
    return Scaffold(
      appBar: AppBar(title: Text(row.username.isEmpty ? l10n.sessionDetail : row.username)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        children: [
          PulseCard(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(l10n.status, style: Theme.of(context).textTheme.labelMedium),
                Text(
                  row.online ? l10n.onlineStatus : l10n.offlineStatus,
                  style: _tone(context, row.online ? colors.mint : colors.warning),
                ),
              ],
            ),
          ),
          const SizedBox(height: 14),
          PulseCard(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Column(
              children: [
                for (var i = 0; i < fields.length; i++)
                  if (fields[i].$2.isNotEmpty) ...[
                    if (i > 0) Divider(height: 1, color: colors.borderSubtle.withValues(alpha: 0.5)),
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 12),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          SizedBox(width: 112, child: Text(fields[i].$1, style: Theme.of(context).textTheme.labelMedium)),
                          Expanded(
                            child: Text(
                              fields[i].$2,
                              style: Theme.of(context).textTheme.titleMedium?.copyWith(
                                    fontSize: 14,
                                    fontFamily: fields[i].$1 == l10n.ipAddress || fields[i].$1 == l10n.macAddress ? 'monospace' : null,
                                  ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
              ],
            ),
          ),
          if (canOperate) ...[
            const SizedBox(height: 24),
            SizedBox(
              height: 52,
              child: FilledButton.tonal(
                onPressed: operate ? () => _kick(context, ref, row) : null,
                style: FilledButton.styleFrom(
                  backgroundColor: colors.danger.withValues(alpha: 0.15),
                  foregroundColor: colors.danger,
                ),
                child: Text(l10n.kick, style: const TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class CustomersPage extends ConsumerStatefulWidget {
  const CustomersPage({super.key});

  @override
  ConsumerState<CustomersPage> createState() => _CustomersPageState();
}

class _CustomersPageState extends ConsumerState<CustomersPage> {
  final _phone = TextEditingController();
  var _message = '';
  var _searched = false;

  @override
  void dispose() {
    _phone.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.customers)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          Text('Find a customer by the phone they paid with.', style: Theme.of(context).textTheme.bodyMedium),
          const SizedBox(height: 16),
          TextField(
            key: const Key('phone'),
            controller: _phone,
            decoration: InputDecoration(labelText: l10n.searchPhone, prefixIcon: const Icon(Icons.phone_outlined)),
            keyboardType: TextInputType.phone,
            textInputAction: TextInputAction.search,
          ),
          const SizedBox(height: 12),
          SizedBox(
            height: 52,
            child: FilledButton(
              onPressed: () async {
                final phone = normalizePhone(_phone.text);
                if (phone.isEmpty) {
                  setState(() {
                    _searched = true;
                    _message = l10n.noCustomer;
                  });
                  return;
                }
                try {
                  final rows = await ref.read(operateRepositoryProvider).customers(phone);
                  if (!mounted) return;
                  if (rows.isEmpty) {
                    setState(() => _message = l10n.noCustomer);
                  } else if (context.mounted) {
                    await context.push('/customers/${rows.first.id}?phone=$phone');
                  }
                } on ApiFailure catch (error) {
                  if (mounted) setState(() => _message = error.message);
                }
              },
              child: Text(l10n.search),
            ),
          ),
          if (_searched || _message.isNotEmpty) ...[
            const SizedBox(height: 16),
            Text(_message, style: Theme.of(context).textTheme.titleMedium),
          ],
        ],
      ),
    );
  }
}

class CustomerPage extends ConsumerStatefulWidget {
  const CustomerPage({required this.customerId, required this.phone, super.key});

  final String customerId;
  final String phone;

  @override
  ConsumerState<CustomerPage> createState() => _CustomerPageState();
}

class _CustomerPageState extends ConsumerState<CustomerPage> {
  final _minutes = TextEditingController(text: '30');
  var _busy = false;
  List<EntitlementRecord> _rows = const [];
  String? _error;

  @override
  void initState() {
    super.initState();
    Future<void>.microtask(_load);
  }

  Future<void> _load() async {
    try {
      final rows = await ref.read(operateRepositoryProvider).entitlements(widget.phone);
      if (mounted) setState(() => _rows = rows);
    } on ApiFailure catch (error) {
      if (mounted) setState(() => _error = error.message);
    }
  }

  @override
  void dispose() {
    _minutes.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;
    final operate = canOperate && ref.watch(onlineProvider);
    final now = ref.watch(clockProvider).now();
    return Scaffold(
      appBar: AppBar(title: Text(widget.phone)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 12),
              child: Text(_error!, style: _tone(context, pulseColorsOf(context).danger)),
            ),
          for (final row in _rows) ...[
            PulseCard(
              padding: const EdgeInsets.all(18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      Expanded(
                        child: Text(row.packageName, style: Theme.of(context).textTheme.titleLarge),
                      ),
                      Text(row.status, style: Theme.of(context).textTheme.labelMedium),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    row.expiresAt == null ? '' : DateFormat.yMMMd().add_Hm().format(row.expiresAt!.toLocal()),
                    style: Theme.of(context).textTheme.bodyMedium,
                  ),
                  const SizedBox(height: 4),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      Text(_remaining(row.expiresAt, now), style: Theme.of(context).textTheme.titleMedium),
                      Text(_cap(l10n, row), style: Theme.of(context).textTheme.bodyMedium),
                    ],
                  ),
                  if (canOperate) ...[
                    const SizedBox(height: 18),
                    TextField(
                      controller: _minutes,
                      decoration: InputDecoration(
                        labelText: l10n.minutes,
                        suffixText: 'mins',
                      ),
                      keyboardType: TextInputType.number,
                    ),
                    const SizedBox(height: 12),
                    FilledButton(
                      onPressed: _busy || !operate ? null : () => _extend(row),
                      child: Text(l10n.extend),
                    ),
                    const SizedBox(height: 8),
                    OutlinedButton(
                      onPressed: _busy || !operate ? null : () => _revoke(row),
                      child: Text(l10n.revoke),
                    ),
                  ],
                ],
              ),
            ),
            const SizedBox(height: 16),
          ],
        ],
      ),
    );
  }

  String _remaining(DateTime? expires, DateTime now) {
    if (expires == null) return '';
    final minutes = expires.difference(now).inMinutes;
    if (minutes <= 0) return '0m';
    return '${minutes}m';
  }

  String _cap(AppLocalizations l10n, EntitlementRecord row) {
    if (row.bytesLimit == null) return formatBytes(row.bytesUsed);
    final exhausted = row.bytesUsed >= row.bytesLimit!;
    final label = '${formatBytes(row.bytesUsed)} / ${formatBytes(row.bytesLimit)}';
    return exhausted ? '$label ${l10n.dataCapExhausted}' : label;
  }

  Future<void> _extend(EntitlementRecord row) async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    final minutes = int.tryParse(_minutes.text) ?? 0;
    if (minutes < 1 || minutes > 1440) {
      setState(() => _error = l10n.unexpected);
      return;
    }
    final seconds = extendSeconds(minutes);
    final ok = await showConfirmSheet(
      context,
      title: l10n.extend,
      body: l10n.confirmExtend(minutes, widget.phone),
      action: l10n.extend,
      semanticsLabel: l10n.extendAccess,
      destructive: false,
    );
    if (!ok) return;
    setState(() => _busy = true);
    try {
      await ref.read(operateRepositoryProvider).extend(row.id, seconds);
      ref.read(pulseLogProvider).event('extend_confirmed', code: 'ok');
      await _load();
    } on ApiFailure catch (error) {
      ref.read(pulseLogProvider).event('extend_confirmed', code: error.message);
      if (mounted) setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _revoke(EntitlementRecord row) async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    final ok = await showConfirmSheet(
      context,
      title: l10n.revoke,
      body: l10n.confirmRevoke(widget.phone),
      action: l10n.revoke,
      semanticsLabel: l10n.revokeAccess,
      destructive: true,
    );
    if (!ok) return;
    setState(() => _busy = true);
    try {
      await ref.read(operateRepositoryProvider).revoke(row.id);
      ref.read(pulseLogProvider).event('revoke_confirmed', code: 'ok');
      await _load();
    } on ApiFailure catch (error) {
      if (mounted) setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }
}

final paymentsProvider = FutureProvider<List<PaymentRecord>>((ref) {
  return ref.watch(operateRepositoryProvider).payments();
});

class PaymentsPage extends ConsumerWidget {
  const PaymentsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final payments = ref.watch(paymentsProvider);
    final colors = pulseColorsOf(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.payments)),
      body: payments.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (rows) {
          if (rows.isEmpty) return EmptyPane(message: l10n.noPayments, icon: Icons.payments_outlined);
          return ListView.separated(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
            itemCount: rows.length,
            separatorBuilder: (_, _) => const SizedBox(height: 10),
            itemBuilder: (context, index) {
              final row = rows[index];
              return PulseCard(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                child: Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: colors.mint.withValues(alpha: 0.12),
                        borderRadius: BorderRadius.circular(10),
                      ),
                      child: Icon(Icons.arrow_downward, color: colors.mint, size: 18),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(formatNaira(row.amountKobo), style: Theme.of(context).textTheme.titleMedium),
                          const SizedBox(height: 2),
                          Text('${row.status} · ${row.packageName} ${row.phone ?? ''}'.trim(),
                              style: Theme.of(context).textTheme.bodyMedium?.copyWith(fontSize: 12)),
                        ],
                      ),
                    ),
                    Text(
                      DateFormat.Hm().format(row.createdAt.toLocal()),
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(color: colors.silver),
                    ),
                  ],
                ),
              );
            },
          );
        },
      ),
    );
  }
}

class AccountPage extends ConsumerWidget {
  const AccountPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;
    final auth = ref.watch(sessionProvider);
    final ready = auth is AuthReady ? auth : null;
    final colors = pulseColorsOf(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.account),
        leading: IconButton(
          icon: const Icon(Icons.arrow_back),
          onPressed: () {
            if (context.canPop()) {
              context.pop();
            } else {
              context.go('/home');
            }
          },
        ),
      ),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          PulseCard(
            padding: const EdgeInsets.all(20),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: colors.cyan.withValues(alpha: 0.12),
                        shape: BoxShape.circle,
                      ),
                      child: Icon(Icons.person, color: colors.cyan, size: 24),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(ready?.orgName ?? '', style: Theme.of(context).textTheme.titleLarge),
                          const SizedBox(height: 2),
                          Text(ready?.email ?? '', style: Theme.of(context).textTheme.bodyMedium),
                        ],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                  decoration: BoxDecoration(
                    color: colors.deepSpace,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: colors.borderSubtle.withValues(alpha: 0.5)),
                  ),
                  child: Text(
                    (ready?.role.name ?? '').toUpperCase(),
                    style: Theme.of(context).textTheme.labelSmall?.copyWith(
                          color: colors.cyan,
                          fontWeight: FontWeight.w700,
                          letterSpacing: 0.8,
                        ),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          PulseCard(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.palette_outlined, size: 18, color: colors.cyan),
                    const SizedBox(width: 8),
                    Text(
                      'THEME / APPEARANCE',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            letterSpacing: 1.1,
                            color: colors.silver,
                          ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Expanded(
                      child: _ThemeOptionButton(
                        label: 'Dark',
                        icon: Icons.dark_mode_outlined,
                        selected: ref.watch(themeModeProvider) == ThemeMode.dark,
                        onTap: () {
                          HapticFeedback.selectionClick();
                          ref.read(themeModeProvider.notifier).setMode(ThemeMode.dark, ref.read(flagStoreProvider));
                        },
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _ThemeOptionButton(
                        label: 'Light',
                        icon: Icons.light_mode_outlined,
                        selected: ref.watch(themeModeProvider) == ThemeMode.light,
                        onTap: () {
                          HapticFeedback.selectionClick();
                          ref.read(themeModeProvider.notifier).setMode(ThemeMode.light, ref.read(flagStoreProvider));
                        },
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _ThemeOptionButton(
                        label: 'System',
                        icon: Icons.brightness_auto_outlined,
                        selected: ref.watch(themeModeProvider) == ThemeMode.system,
                        onTap: () {
                          HapticFeedback.selectionClick();
                          ref.read(themeModeProvider.notifier).setMode(ThemeMode.system, ref.read(flagStoreProvider));
                        },
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          PulseCard(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.security_outlined, size: 18, color: colors.cyan),
                    const SizedBox(width: 8),
                    Text(
                      'SECURITY & ACCESS',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            letterSpacing: 1.1,
                            color: colors.silver,
                          ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Consumer(
                  builder: (context, ref, _) {
                    final biometricEnabled = ref.watch(biometricEnabledProvider);
                    final capabilityAsync = ref.watch(biometricCapabilityProvider);

                    final subtitle = capabilityAsync.when(
                      data: (cap) => switch (cap) {
                        BiometricCapability.available => biometricEnabled
                            ? 'App auto-locks when minimized or hidden'
                            : 'Enable fingerprint or face lock for quick access',
                        BiometricCapability.noHardware => 'Biometric hardware unavailable on this device',
                        BiometricCapability.notEnrolled => 'No biometrics enrolled. Setup in device settings first.',
                        BiometricCapability.passcodeNotSet => 'Device passcode / screen lock is not set',
                        BiometricCapability.unsupported => 'Biometrics not supported on this platform',
                      },
                      loading: () => 'Checking biometric hardware...',
                      error: (_, _) => 'Biometrics status unavailable',
                    );

                    final canToggle = capabilityAsync.maybeWhen(
                      data: (cap) => cap == BiometricCapability.available || biometricEnabled,
                      orElse: () => false,
                    );

                    return SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(
                        l10n.biometric,
                        style: Theme.of(context).textTheme.titleMedium?.copyWith(fontSize: 15, fontWeight: FontWeight.w600),
                      ),
                      subtitle: Text(
                        subtitle,
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                              fontSize: 12,
                              color: colors.mutedForeground,
                            ),
                      ),
                      value: biometricEnabled,
                      activeThumbColor: colors.cyan,
                      onChanged: !canToggle
                          ? null
                          : (value) async {
                              final gateway = ref.read(biometricGatewayProvider);
                              if (!value) {
                                final ok = await gateway.authenticate(
                                  localizedReason: 'Confirm identity to disable biometrics',
                                );
                                if (!ok) return;
                                ref.read(biometricEnabledProvider.notifier).enabled = false;
                                await ref.read(flagStoreProvider).write(biometricFlagKey, value: false);
                                await HapticFeedback.selectionClick();
                                return;
                              }

                              final cap = await gateway.checkCapability();
                              if (cap != BiometricCapability.available) {
                                if (context.mounted) {
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(content: Text(subtitle)),
                                  );
                                }
                                return;
                              }

                              final ok = await gateway.authenticate(
                                localizedReason: l10n.unlockReason,
                              );
                              if (!ok) return;
                              ref.read(unlockedProvider.notifier).enabled = true;
                              ref.read(biometricEnabledProvider.notifier).enabled = true;
                              await ref.read(flagStoreProvider).write(biometricFlagKey, value: true);
                              await HapticFeedback.heavyImpact();
                            },
                    );
                  },
                ),
              ],
            ),
          ),
          const SizedBox(height: 20),
          Center(
            child: FutureBuilder<PackageInfo>(
              future: PackageInfo.fromPlatform(),
              builder: (context, snap) => Text(
                l10n.versionLabel(snap.data?.version ?? ''),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(fontSize: 12),
              ),
            ),
          ),
          const SizedBox(height: 24),
          SizedBox(
            height: 52,
            child: OutlinedButton(
              onPressed: () => ref.read(sessionProvider.notifier).logout(),
              style: OutlinedButton.styleFrom(
                foregroundColor: colors.danger,
                side: BorderSide(color: colors.danger.withValues(alpha: 0.5)),
              ),
              child: Text(l10n.signOut),
            ),
          ),
        ],
      ),
    );
  }
}

class _ThemeOptionButton extends StatelessWidget {
  const _ThemeOptionButton({
    required this.label,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 10),
        decoration: BoxDecoration(
          color: selected ? colors.cyan.withValues(alpha: 0.15) : colors.surfaceHighlight,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: selected ? colors.cyan : colors.borderSubtle,
            width: selected ? 1.5 : 1.0,
          ),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 18, color: selected ? colors.cyan : colors.silver),
            const SizedBox(height: 4),
            Text(
              label,
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: selected ? colors.cyan : colors.silver,
                    fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
                  ),
            ),
          ],
        ),
      ),
    );
  }
}
