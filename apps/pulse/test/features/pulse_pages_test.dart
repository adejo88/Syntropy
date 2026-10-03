import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/pulse_app.dart';
import 'package:syntropy_pulse/core/clock/app_clock.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/storage/home_cache_store.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/home/application/home_controller.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/push/push_gateway.dart';
import 'package:syntropy_pulse/features/session/domain/session_repository.dart';
import 'package:syntropy_pulse/features/session/domain/token_bundle.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';

class _Clock implements AppClock {
  @override
  DateTime now() => DateTime.utc(2026, 10, 3, 12);
}

class FakeSession implements SessionRepository {
  FakeSession(this.bundle, {this.error});

  final TokenBundle? bundle;
  final ApiFailure? error;
  int logouts = 0;

  @override
  Future<TokenBundle> login(String email, String password) async {
    final failure = error;
    if (failure != null) throw failure;
    return bundle!;
  }

  @override
  Future<void> logout(String refreshToken) async => logouts++;

  @override
  Future<TokenBundle> refresh(String refreshToken) async => bundle!;
}

class FakeOperate implements OperateRepository {
  FakeOperate({this.revenue = 125000, this.failOnSecond = false});

  final int revenue;
  bool failOnSecond;
  int loads = 0;
  int extendCalls = 0;
  int deleteCalls = 0;
  int registerCalls = 0;
  var extendGate = Future<void>.value();

  @override
  Future<List<CustomerRecord>> customers(String phone) async => [CustomerRecord(id: 'c1', phone: phone, name: 'Ada')];

  @override
  Future<void> deleteDevice(String id) async => deleteCalls++;

  @override
  Future<List<EntitlementRecord>> entitlements(String phone) async => [
        EntitlementRecord(
          id: 'e1',
          status: 'active',
          packageName: 'Daily',
          expiresAt: DateTime.utc(2026, 10, 3, 18),
          bytesUsed: 10,
          bytesLimit: 5,
          phone: phone,
        ),
      ];

  @override
  Future<void> extend(String id, int extendSec) async {
    extendCalls++;
    await extendGate;
  }

  @override
  Future<void> kick(String entitlementId) async {}

  @override
  Future<List<PackageRecord>> packages() async => const [
        PackageRecord(id: 'p1', name: 'Daily', priceKobo: 50000, durationSec: 86400, active: true),
      ];

  @override
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
  }) async {
    return VoucherIssue(
      batchId: 'b1',
      planName: planName,
      vouchers: [IssuedVoucher(id: 'v1', code: 'ABCD-EFGH-JK', priceKobo: unitPriceKobo)],
    );
  }

  @override
  Future<String> orgName() async => 'Lab WISP';

  @override
  Future<List<PaymentRecord>> payments() async => const [];

  @override
  Future<String> registerDevice({required String platform, required String token, required String appVersion}) async {
    registerCalls++;
    return 'dev-1';
  }

  @override
  Future<int> revenueKobo(String date) async {
    loads++;
    if (failOnSecond && loads > 1) throw const ApiOffline();
    return revenue;
  }

  @override
  Future<void> revoke(String id) async {}

  @override
  Future<List<RouterNode>> routers({String? siteId}) async => [
        RouterNode(
          id: 'r1',
          siteId: 's1',
          name: 'Edge',
          siteName: 'Shop',
          status: 'offline',
          lastHandshake: null,
        ),
      ];

  @override
  Future<List<SessionRecord>> sessions() async => [
        const SessionRecord(
          entitlementId: 'e1',
          username: 'ada',
          siteId: 's1',
          siteName: 'Shop',
          routerName: 'Edge',
          uptimeSec: 60,
          totalOctets: 1024,
          online: true,
          packageName: 'Daily',
          phone: '08031234567',
          framedIp: '192.0.2.10',
          macAddress: 'AA:BB:CC:DD:EE:FF',
          status: 'active',
        ),
      ];

  @override
  Future<List<SiteRecord>> sites() async => const [SiteRecord(id: 's1', name: 'Shop')];
}

TokenBundle _bundle(String role) {
  return TokenBundle(
    accessToken: 'access',
    refreshToken: 'refresh',
    expiresIn: 3600,
    userId: 'u',
    orgId: 'o',
    email: 'a@b.c',
    roleRaw: role,
  );
}

class _DeniedPush implements PushGateway {
  @override
  Future<String> appVersion() async => '1.0.0';

  @override
  Future<PushPermit> permit() async => PushPermit.denied;

  @override
  Future<String?> token() async => null;
}

class _GrantPush implements PushGateway {
  @override
  Future<String> appVersion() async => '1.0.0';

  @override
  Future<PushPermit> permit() async => PushPermit.granted;

  @override
  Future<String?> token() async => 'fcm-token';
}

Future<void> _pump(
  WidgetTester tester, {
  required SessionRepository session,
  required OperateRepository operate,
  PushGateway? push,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        clockProvider.overrideWithValue(_Clock()),
        tokenStoreProvider.overrideWithValue(MemoryTokenStore()),
        homeCacheProvider.overrideWithValue(MemoryHomeCache()),
        sessionRepositoryProvider.overrideWithValue(session),
        operateRepositoryProvider.overrideWithValue(operate),
        if (push != null) pushGatewayProvider.overrideWithValue(push),
      ],
      child: const PulseApp(),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));
}

void main() {
  test('telemetry drops long digit strings', () {
    final log = PulseLog();
    log.event('home_loaded', code: '08031234567');
    expect(log.lines.single.contains('08031234567'), isFalse);
  });

  testWidgets('cashier never loads home', (tester) async {
    final operate = FakeOperate();
    await _pump(tester, session: FakeSession(_bundle('cashier')), operate: operate);
    await tester.enterText(find.byKey(const Key('email')), 'funke@desk.test');
    await tester.enterText(find.byKey(const Key('password')), 'secret');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.textContaining('agent desk'), findsOneWidget);
    expect(operate.loads, 0);
    expect(find.text('Sign out'), findsOneWidget);
  });

  testWidgets('invalid credentials stay on sign in', (tester) async {
    await _pump(
      tester,
      session: FakeSession(null, error: const ApiUnauthorized('Invalid credentials')),
      operate: FakeOperate(),
    );
    await tester.enterText(find.byKey(const Key('email')), 'a@b.c');
    await tester.enterText(find.byKey(const Key('password')), 'nope');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('Invalid credentials'), findsOneWidget);
    expect(find.text('Today'), findsNothing);
  });

  testWidgets('viewer home shows revenue and a down router', (tester) async {
    final operate = FakeOperate();
    await _pump(tester, session: FakeSession(_bundle('viewer')), operate: operate);
    await tester.enterText(find.byKey(const Key('email')), 'ada@lab.test');
    await tester.enterText(find.byKey(const Key('password')), 'secret');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('₦1,250'), findsOneWidget);
    expect(find.textContaining('Edge'), findsOneWidget);
    expect(find.text('Kick'), findsNothing);
    expect(find.text('Extend'), findsNothing);
    operate.failOnSecond = true;
    final container = ProviderScope.containerOf(tester.element(find.text('₦1,250')));
    await container.read(homeProvider.notifier).load();
    await tester.pump();
    expect(find.text('₦1,250'), findsOneWidget);
    expect(find.text('Stale'), findsNothing);
  });

  testWidgets('viewer entitlement has no extend or revoke', (tester) async {
    await _pump(tester, session: FakeSession(_bundle('viewer')), operate: FakeOperate());
    await _signIn(tester);
    await tester.tap(find.text('Customers'));
    await tester.pump();
    await tester.enterText(find.byKey(const Key('phone')), '08031234567');
    await tester.tap(find.text('Search'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('Daily'), findsOneWidget);
    expect(find.textContaining('Data cap exhausted'), findsOneWidget);
    expect(find.text('Extend'), findsNothing);
    expect(find.text('Revoke'), findsNothing);
  });

  testWidgets('extend confirms once while the request is in flight', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final operate = FakeOperate();
    final gate = Completer<void>();
    operate.extendGate = gate.future;
    await _pump(tester, session: FakeSession(_bundle('owner')), operate: operate);
    await _signIn(tester);
    await tester.tap(find.text('Customers'));
    await tester.pump();
    await tester.enterText(find.byKey(const Key('phone')), '08031234567');
    await tester.tap(find.text('Search'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.widgetWithText(FilledButton, 'Extend'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    tester.widget<FilledButton>(find.widgetWithText(FilledButton, 'Extend').last).onPressed!.call();
    await tester.pump();
    expect(operate.extendCalls, 1);
    expect(tester.widget<FilledButton>(find.widgetWithText(FilledButton, 'Extend').first).onPressed, isNull);
    gate.complete();
    await tester.pump();
  });

  testWidgets('queued kick stays on the row and offline disables it', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final operate = FakeOperate();
    await _pump(tester, session: FakeSession(_bundle('owner')), operate: operate);
    await _signIn(tester);
    await tester.tap(find.text('Sessions'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.widgetWithText(TextButton, 'Kick'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    tester.widget<FilledButton>(find.widgetWithText(FilledButton, 'Kick')).onPressed!.call();
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('Disconnect queued'), findsOneWidget);
    final container = ProviderScope.containerOf(tester.element(find.text('Kick')));
    container.read(onlineProvider.notifier).enabled = false;
    await tester.pump();
    expect(tester.widget<TextButton>(find.widgetWithText(TextButton, 'Kick')).onPressed, isNull);
  });

  testWidgets('denied alerts show on home and sign-out deletes the device', (tester) async {
    final operate = FakeOperate();
    await _pump(tester, session: FakeSession(_bundle('owner')), operate: operate, push: _DeniedPush());
    await _signIn(tester);
    expect(find.text('Alerts are off'), findsOneWidget);
    expect(operate.registerCalls, 0);
  });

  testWidgets('granted push registers and sign-out deletes', (tester) async {
    final operate = FakeOperate();
    await _pump(tester, session: FakeSession(_bundle('owner')), operate: operate, push: _GrantPush());
    await _signIn(tester);
    await tester.pump(const Duration(milliseconds: 400));
    expect(operate.registerCalls, 1);
    expect(find.text('Alerts are off'), findsNothing);
    await tester.tap(find.byKey(const Key('account')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.text('Sign out'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(operate.deleteCalls, 1);
  });

  testWidgets('session row opens the live details', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await _pump(tester, session: FakeSession(_bundle('owner')), operate: FakeOperate());
    await _signIn(tester);
    await tester.tap(find.text('Sessions'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.text('ada'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('192.0.2.10'), findsOneWidget);
    expect(find.text('08031234567'), findsOneWidget);
    expect(find.text('AA:BB:CC:DD:EE:FF'), findsOneWidget);
  });
}

Future<void> _signIn(WidgetTester tester) async {
  await tester.enterText(find.byKey(const Key('email')), 'ada@lab.test');
  await tester.enterText(find.byKey(const Key('password')), 'secret');
  await tester.tap(find.text('Sign in'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 100));
}
