import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/domain/lagos_day.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/home/domain/home_snapshot.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';

class HomeUi {
  const HomeUi({this.snapshot, this.failure, this.refreshing = false});

  final HomeSnapshot? snapshot;
  final ApiFailure? failure;
  final bool refreshing;
}

final homeProvider = NotifierProvider<HomeController, HomeUi>(HomeController.new);

class HomeController extends Notifier<HomeUi> {
  @override
  HomeUi build() => const HomeUi();

  Future<void> load() async {
    final cache = state.snapshot ?? await ref.read(homeCacheProvider).read();
    if (cache != null) {
      state = HomeUi(snapshot: cache, refreshing: true);
    }
    final started = DateTime.now();
    try {
      final fresh = await _fetch();
      await ref.read(homeCacheProvider).write(fresh);
      state = HomeUi(snapshot: fresh);
      ref.read(pulseLogProvider).event('home_loaded', code: '${DateTime.now().difference(started).inMilliseconds}');
    } on ApiFailure catch (error) {
      state = HomeUi(snapshot: cache, failure: error);
    }
  }

  Future<HomeSnapshot> _fetch() async {
    final repo = ref.read(operateRepositoryProvider);
    final now = ref.read(clockProvider).now();
    final date = LagosDay.bounds(now).date;
    final financeFuture = repo.financeSummary(from: date, to: date);
    final sessionsFuture = repo.sessions();
    final sitesFuture = repo.sites();
    final routersFuture = repo.routers();
    final finance = await financeFuture;
    final sessions = await sessionsFuture;
    final sites = await sitesFuture;
    final routers = await routersFuture;
    final named = [
      for (final router in routers)
        RouterNode(
          id: router.id,
          siteId: router.siteId,
          name: router.name,
          siteName: _siteName(sites, router.siteId),
          status: router.status,
          lastHandshake: router.lastHandshake,
        ),
    ];
    final up = sites.where((site) => siteIsUp(named, site.id, now)).length;
    return HomeSnapshot(
      revenueKobo: finance.revenueKobo,
      onlineSessions: sessions.where((row) => row.online).length,
      sitesUp: up,
      sitesTotal: sites.length,
      downRouters: [
        for (final router in downRouters(named, now))
          DownRouter(siteName: router.siteName, routerName: router.name),
      ],
      fetchedAt: now,
      collectionsKobo: finance.collectionsKobo,
      deferredKobo: finance.deferredKobo,
      policy: finance.policy,
    );
  }
}

String _siteName(List<SiteRecord> sites, String id) {
  for (final site in sites) {
    if (site.id == id) return site.name;
  }
  return '';
}
