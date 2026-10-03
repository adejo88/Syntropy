class DownRouter {
  const DownRouter({required this.siteName, required this.routerName});

  final String siteName;
  final String routerName;

  Map<String, Object?> toJson() => {'siteName': siteName, 'routerName': routerName};

  static DownRouter fromJson(Map<String, Object?> json) {
    return DownRouter(
      siteName: json['siteName']! as String,
      routerName: json['routerName']! as String,
    );
  }
}

class HomeSnapshot {
  const HomeSnapshot({
    required this.revenueKobo,
    required this.onlineSessions,
    required this.sitesUp,
    required this.sitesTotal,
    required this.downRouters,
    required this.fetchedAt,
  });

  final int revenueKobo;
  final int onlineSessions;
  final int sitesUp;
  final int sitesTotal;
  final List<DownRouter> downRouters;
  final DateTime fetchedAt;

  Map<String, Object?> toJson() => {
        'revenueKobo': revenueKobo,
        'onlineSessions': onlineSessions,
        'sitesUp': sitesUp,
        'sitesTotal': sitesTotal,
        'downRouters': downRouters.map((row) => row.toJson()).toList(),
        'fetchedAt': fetchedAt.toUtc().toIso8601String(),
      };

  static HomeSnapshot fromJson(Map<String, Object?> json) {
    final rows = json['downRouters'] as List<dynamic>? ?? const [];
    return HomeSnapshot(
      revenueKobo: json['revenueKobo']! as int,
      onlineSessions: json['onlineSessions']! as int,
      sitesUp: json['sitesUp']! as int,
      sitesTotal: json['sitesTotal']! as int,
      downRouters: rows.map((row) => DownRouter.fromJson(Map<String, Object?>.from(row as Map))).toList(),
      fetchedAt: DateTime.parse(json['fetchedAt']! as String).toUtc(),
    );
  }
}
