import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:local_auth/local_auth.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/domain/extend_minutes.dart';
import 'package:syntropy_pulse/domain/lagos_day.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/domain/phone.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/home/application/home_controller.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/presentation/confirm_sheet.dart';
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
          NavigationDestination(icon: const Icon(Icons.home_outlined), selectedIcon: const Icon(Icons.home), label: l10n.home),
          NavigationDestination(icon: const Icon(Icons.cell_tower_outlined), selectedIcon: const Icon(Icons.cell_tower), label: l10n.sites),
          NavigationDestination(icon: const Icon(Icons.wifi_tethering), selectedIcon: const Icon(Icons.wifi_tethering), label: l10n.sessions),
          NavigationDestination(icon: const Icon(Icons.person_search_outlined), selectedIcon: const Icon(Icons.person_search), label: l10n.customers),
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
    final colors = pulseColorsOf(context);
    final snapshot = home.snapshot;
    final now = ref.watch(clockProvider).now();
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.home),
        actions: [
          IconButton(
            key: const Key('account'),
            tooltip: l10n.account,
            onPressed: () => context.push('/account'),
            icon: const Icon(Icons.person_outline),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () => ref.read(homeProvider.notifier).load(),
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
          children: [
            if (!ref.watch(onlineProvider))
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Text(l10n.offline, style: _tone(context, colors.warning)),
              ),
            if (ref.watch(alertsDeniedProvider))
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: Icon(Icons.notifications_off_outlined, color: colors.warning),
                title: Text(l10n.alertsOff),
                trailing: TextButton(onPressed: () {}, child: Text(l10n.openSettings)),
              ),
            if (snapshot == null)
              const Center(child: Padding(padding: EdgeInsets.all(32), child: CircularProgressIndicator()))
            else ...[
              Text(l10n.revenueToday, style: Theme.of(context).textTheme.labelLarge?.copyWith(color: colors.cyan)),
              const SizedBox(height: 4),
              Text(formatNaira(snapshot.revenueKobo), key: const Key('revenue'), style: Theme.of(context).textTheme.displaySmall),
              const SizedBox(height: 6),
              Text(l10n.loadedAt(_clock(snapshot.fetchedAt)), style: Theme.of(context).textTheme.bodyMedium),
              if (cacheIsStale(snapshot.fetchedAt, now)) Text(l10n.stale, style: _tone(context, colors.warning)),
              const SizedBox(height: 20),
              Row(
                children: [
                  MetricTile(label: l10n.onlineSessions, value: '${snapshot.onlineSessions}'),
                  const SizedBox(width: 8),
                  MetricTile(label: l10n.sitesUp, value: '${snapshot.sitesUp}/${snapshot.sitesTotal}'),
                  const SizedBox(width: 8),
                  MetricTile(label: l10n.downRouters, value: '${snapshot.downRouters.length}'),
                ],
              ),
              if (home.failure != null) ...[
                const SizedBox(height: 12),
                Text(home.failure!.message, style: _tone(context, colors.danger)),
              ],
              if (snapshot.sitesTotal == 0) ...[const SizedBox(height: 16), Text(l10n.noSites)],
              if (snapshot.downRouters.isNotEmpty) ...[
                const SizedBox(height: 28),
                Text(l10n.downRouters, style: Theme.of(context).textTheme.titleMedium),
                for (final router in snapshot.downRouters)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text('${router.siteName}: ${router.routerName}'),
                    trailing: Text(l10n.offlineStatus, style: _tone(context, colors.warning)),
                  ),
              ],
            ],
            const Divider(),
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.confirmation_number_outlined),
              title: Text(l10n.vouchers),
              trailing: Icon(Icons.chevron_right, color: colors.silver),
              onTap: () => context.push('/vouchers'),
            ),
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.payments_outlined),
              title: Text(l10n.payments),
              trailing: Icon(Icons.chevron_right, color: colors.silver),
              onTap: () => context.push('/payments'),
            ),
          ],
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
          return ListView(
            children: [
              for (final site in data.sites)
                ListTile(
                  title: Text(site.name),
                  subtitle: Text(handshakeAge(newestHandshake(data.routers, site.id), now)),
                  trailing: Text(
                    siteIsUp(data.routers, site.id, now) ? l10n.onlineStatus : l10n.offlineStatus,
                    style: _tone(context, siteIsUp(data.routers, site.id, now) ? colors.mint : colors.warning),
                  ),
                  onTap: () => context.push('/sites/${site.id}'),
                ),
            ],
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
    final now = ref.watch(clockProvider).now();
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
          return ListView(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 8, 20, 8),
                child: Text(site.name, style: Theme.of(context).textTheme.headlineMedium),
              ),
              for (final router in routers)
                ListTile(
                  title: Text(router.name),
                  subtitle: Text(handshakeAge(router.lastHandshake, now)),
                  trailing: Text(
                    presence(status: router.status, lastHandshake: router.lastHandshake, now: now) == RouterPresence.online ? l10n.onlineStatus : l10n.offlineStatus,
                    style: _tone(
                      context,
                      presence(status: router.status, lastHandshake: router.lastHandshake, now: now) == RouterPresence.online ? colors.mint : colors.warning,
                    ),
                  ),
                ),
              ListTile(
                title: Text(l10n.sessions),
                trailing: Icon(Icons.chevron_right, color: colors.silver),
                onTap: () => context.go('/sessions?site=$siteId'),
              ),
            ],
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
          return ListView(
            children: [
              for (final row in visible)
                ListTile(
                  title: Text(row.username),
                  subtitle: Text(_sessionLine(row)),
                  trailing: canOperate
                      ? TextButton(
                          onPressed: operate ? () => _kick(context, ref, row) : null,
                          child: Text(l10n.kick),
                        )
                      : null,
                  onTap: () => context.push('/sessions/${row.entitlementId}', extra: row),
                ),
            ],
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
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 32),
        children: [
          Text(row.online ? l10n.onlineStatus : l10n.offlineStatus, style: _tone(context, row.online ? colors.mint : colors.warning)),
          const SizedBox(height: 8),
          for (final field in fields)
            if (field.$2.isNotEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 10),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(width: 112, child: Text(field.$1, style: Theme.of(context).textTheme.labelMedium)),
                    Expanded(child: Text(field.$2, style: Theme.of(context).textTheme.titleMedium)),
                  ],
                ),
              ),
          if (canOperate) ...[
            const SizedBox(height: 16),
            TextButton(
              onPressed: operate ? () => _kick(context, ref, row) : null,
              child: Text(l10n.kick),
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
          if (_error != null) Text(_error!, style: _tone(context, pulseColorsOf(context).danger)),
          for (final row in _rows) ...[
            Text(row.packageName, style: Theme.of(context).textTheme.titleLarge),
            const SizedBox(height: 4),
            Text(row.status, style: Theme.of(context).textTheme.labelMedium),
            Text(row.expiresAt == null ? '' : DateFormat.yMMMd().add_Hm().format(row.expiresAt!.toLocal())),
            Text(_remaining(row.expiresAt, now), style: Theme.of(context).textTheme.titleMedium),
            Text(_cap(l10n, row), style: Theme.of(context).textTheme.bodyMedium),
            if (canOperate) ...[
              const SizedBox(height: 16),
              TextField(controller: _minutes, decoration: InputDecoration(labelText: l10n.minutes), keyboardType: TextInputType.number),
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
            const SizedBox(height: 24),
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
    return Scaffold(
      appBar: AppBar(title: Text(l10n.payments)),
      body: payments.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (rows) {
          if (rows.isEmpty) return EmptyPane(message: l10n.noPayments, icon: Icons.payments_outlined);
          return ListView(
            children: [
              for (final row in rows)
                ListTile(
                  title: Text(formatNaira(row.amountKobo)),
                  subtitle: Text('${row.status} · ${row.packageName} ${row.phone ?? ''}'.trim()),
                  trailing: Text(DateFormat.Hm().format(row.createdAt.toLocal())),
                ),
            ],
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
      appBar: AppBar(title: Text(l10n.account)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 8, 4, 16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(ready?.orgName ?? '', style: Theme.of(context).textTheme.headlineMedium),
                const SizedBox(height: 6),
                Text(ready?.email ?? '', style: Theme.of(context).textTheme.titleMedium),
                Text(ready?.role.name ?? '', style: Theme.of(context).textTheme.bodyMedium),
              ],
            ),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.biometric),
            value: ref.watch(biometricEnabledProvider),
            activeThumbColor: colors.cyan,
            onChanged: (value) async {
                if (!value) {
                  ref.read(biometricEnabledProvider.notifier).enabled = false;
                  await ref.read(flagStoreProvider).write(biometricFlagKey, value: false);
                  return;
                }
                try {
                  final ok = await LocalAuthentication().authenticate(localizedReason: l10n.unlockReason);
                  if (!ok) return;
                  ref.read(biometricEnabledProvider.notifier).enabled = true;
                  await ref.read(flagStoreProvider).write(biometricFlagKey, value: true);
                } on Object {
                  ref.read(biometricEnabledProvider.notifier).enabled = false;
                }
              },
          ),
          const SizedBox(height: 12),
          FutureBuilder<PackageInfo>(
            future: PackageInfo.fromPlatform(),
            builder: (context, snap) => Text(l10n.versionLabel(snap.data?.version ?? ''), style: Theme.of(context).textTheme.bodyMedium),
          ),
          const SizedBox(height: 24),
          SizedBox(
            height: 52,
            child: TextButton(
              onPressed: () => ref.read(sessionProvider.notifier).logout(),
              style: TextButton.styleFrom(foregroundColor: colors.danger),
              child: Text(l10n.signOut),
            ),
          ),
        ],
      ),
    );
  }
}
