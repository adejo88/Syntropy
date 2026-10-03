import 'package:timezone/data/latest.dart' as tzdata;
import 'package:timezone/timezone.dart' as tz;

class LagosDay {
  const LagosDay({required this.date, required this.startUtc, required this.endUtc});

  final String date;
  final DateTime startUtc;
  final DateTime endUtc;

  static bool _ready = false;

  static void ensureInit() {
    if (_ready) return;
    tzdata.initializeTimeZones();
    _ready = true;
  }

  static LagosDay bounds(DateTime instant) {
    ensureInit();
    final loc = tz.getLocation('Africa/Lagos');
    final zoned = tz.TZDateTime.from(instant.toUtc(), loc);
    final start = tz.TZDateTime(loc, zoned.year, zoned.month, zoned.day);
    final end = start.add(const Duration(days: 1));
    final month = start.month.toString().padLeft(2, '0');
    final day = start.day.toString().padLeft(2, '0');
    return LagosDay(
      date: '${start.year}-$month-$day',
      startUtc: start.toUtc(),
      endUtc: end.toUtc(),
    );
  }
}

bool cacheIsStale(DateTime fetchedAt, DateTime now) {
  return now.difference(fetchedAt) > const Duration(minutes: 15);
}
