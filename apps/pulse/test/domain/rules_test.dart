import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/domain/extend_minutes.dart';
import 'package:syntropy_pulse/domain/lagos_day.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/domain/phone.dart';
import 'package:syntropy_pulse/domain/push_copy.dart';
import 'package:syntropy_pulse/domain/role.dart';
import 'package:syntropy_pulse/domain/router_health.dart';

void main() {
  test('domain sources do not import Flutter', () {
    final dir = Directory('lib/domain');
    for (final file in dir.listSync().whereType<File>()) {
      final text = file.readAsStringSync();
      expect(text.contains('package:flutter'), isFalse, reason: file.path);
    }
  });

  test('role gate accepts owner admin viewer only', () {
    expect(parseRole('owner'), PulseRole.owner);
    expect(parseRole('admin'), PulseRole.admin);
    expect(parseRole('viewer'), PulseRole.viewer);
    expect(parseRole('cashier'), isNull);
    expect(parseRole('agent'), isNull);
    expect(parseRole(''), isNull);
    expect(canOperate(PulseRole.owner), isTrue);
    expect(canOperate(PulseRole.admin), isTrue);
    expect(canOperate(PulseRole.viewer), isFalse);
  });

  test('formatNaira matches en-NG grouping', () {
    expect(formatNaira(0), '₦0');
    expect(formatNaira(125000), '₦1,250');
    expect(formatNaira(125000).contains('.00'), isFalse);
    expect(formatNaira(50), '₦0.50');
  });

  test('Lagos civil day crosses UTC midnight', () {
    final still = LagosDay.bounds(DateTime.utc(2026, 10, 3, 22, 30));
    final next = LagosDay.bounds(DateTime.utc(2026, 10, 3, 23, 30));
    expect(still.date, '2026-10-03');
    expect(next.date, '2026-10-04');
    expect(still.endUtc.isAfter(still.startUtc), isTrue);
  });

  test('phone normalization matches Core', () {
    expect(normalizePhone('08031234567'), '08031234567');
    expect(normalizePhone('2348031234567'), '08031234567');
    expect(normalizePhone('+2348031234567'), '08031234567');
    expect(normalizePhone('8031234567'), '08031234567');
    expect(normalizePhone(''), '');
    expect(normalizePhone('bad'), '');
    expect(normalizePhone('0803'), '');
  });

  test('extend minutes are 1 to 1440', () {
    expect(extendSeconds(1), 60);
    expect(extendSeconds(1440), 1440 * 60);
    expect(() => extendSeconds(0), throwsRangeError);
    expect(() => extendSeconds(1441), throwsRangeError);
    expect(() => extendSeconds(-1), throwsRangeError);
  });

  test('router is online only with a fresh handshake', () {
    final now = DateTime.utc(2026, 10, 3, 12);
    expect(
      presence(status: 'online', lastHandshake: now.subtract(const Duration(minutes: 2)), now: now),
      RouterPresence.online,
    );
    expect(
      presence(status: 'online', lastHandshake: now.subtract(const Duration(minutes: 3)), now: now),
      RouterPresence.offline,
    );
    expect(presence(status: 'online', lastHandshake: null, now: now), RouterPresence.offline);
    expect(
      presence(status: 'offline', lastHandshake: now, now: now),
      RouterPresence.offline,
    );
  });

  test('down routers sort by name and a site is up if any router is fresh', () {
    final now = DateTime.utc(2026, 10, 3, 12);
    final fresh = now.subtract(const Duration(minutes: 1));
    final routers = [
      RouterNode(id: 'b', siteId: 's', name: 'Beta', siteName: 'Shop', status: 'offline', lastHandshake: null),
      RouterNode(id: 'a', siteId: 's', name: 'Alpha', siteName: 'Shop', status: 'online', lastHandshake: fresh),
      RouterNode(id: 'c', siteId: 't', name: 'Cabin', siteName: 'Tower', status: 'online', lastHandshake: null),
    ];
    expect(siteIsUp(routers, 's', now), isTrue);
    expect(siteIsUp(routers, 't', now), isFalse);
    expect(downRouters(routers, now).map((r) => r.name), ['Beta', 'Cabin']);
  });

  test('push copy names the site and router only', () {
    expect(downCopy('Shop', 'Edge'), 'Shop: Edge is offline.');
    expect(backCopy('Shop', 'Edge'), 'Shop: Edge is back online.');
  });

  test('cache older than 15 minutes is stale', () {
    final now = DateTime.utc(2026, 10, 3, 12);
    expect(cacheIsStale(now.subtract(const Duration(minutes: 15)), now), isFalse);
    expect(cacheIsStale(now.subtract(const Duration(minutes: 16)), now), isTrue);
  });
}
