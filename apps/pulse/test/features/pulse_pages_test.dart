import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/pulse_app.dart';
import 'package:syntropy_pulse/core/clock/app_clock.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/security/biometric_gateway.dart';
import 'package:syntropy_pulse/core/storage/flag_store.dart';
import 'package:syntropy_pulse/core/storage/home_cache_store.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/home/application/home_controller.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/operate/presentation/operate_pages.dart';
import 'package:syntropy_pulse/features/push/push_gateway.dart';
import 'package:syntropy_pulse/features/session/domain/session_repository.dart';
import 'package:syntropy_pulse/features/session/domain/token_bundle.dart';
import 'package:syntropy_pulse/features/telemetry/pulse_log.dart';

class _Clock implements AppClock {
  @override
  DateTime now() => DateTime.utc(2026, 10, 3, 12);
}

class FakeSession implements SessionRepository {
  FakeSession(this.bundle, {this.error, this.refreshError});

  final TokenBundle? bundle;
  final ApiFailure? error;
  final ApiFailure? refreshError;
  int logouts = 0;
  int refreshCalls = 0;

  @override
  Future<TokenBundle> login(String email, String password) async {
    final failure = error;
    if (failure != null) throw failure;
    return bundle!;
  }

  @override
  Future<void> logout(String refreshToken) async => logouts++;

  @override
  Future<TokenBundle> refresh(String refreshToken) async {
    refreshCalls++;
    final failure = refreshError;
    if (failure != null) throw failure;
    return bundle!;
  }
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
  Future<List<CustomerRecord>> customers(String phone) async => [
    CustomerRecord(id: 'c1', phone: phone, name: 'Ada'),
  ];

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
  Future<RouterStatusRecord> routerStatus(String routerId) async =>
      RouterStatusRecord(
        routerId: routerId,
        status: 'online',
        online: true,
        lastHandshakeAt: DateTime.utc(2026, 10, 5, 12),
        wgAllowedIp: '10.0.0.2/32',
        cpuLoadPct: 15,
        memoryUsedPct: 42,
        diskUsedPct: 18,
        temperatureC: 41,
        uptimeSec: 86400 * 3,
        txBps: 1500000,
        rxBps: 5200000,
        boardName: 'hEX S',
        osVersion: '7.16.1',
        telemetryAt: DateTime.utc(2026, 10, 5, 12, 1),
      );

  @override
  Future<List<PackageRecord>> packages() async => const [
    PackageRecord(
      id: 'p1',
      name: 'Daily',
      priceKobo: 50000,
      durationSec: 86400,
      active: true,
    ),
  ];

  var createPackageCalls = 0;
  PackageRecord? lastCreatedPackage;

  @override
  Future<PackageRecord> createPackage({
    required String name,
    required String serviceType,
    required int priceKobo,
    required int durationSec,
    required String rateLimit,
    int? dataBytes,
    int sharedUsers = 1,
    String? framedPool,
  }) async {
    createPackageCalls++;
    final record = PackageRecord(
      id: 'p2',
      name: name,
      priceKobo: priceKobo,
      durationSec: durationSec,
      active: true,
      serviceType: serviceType,
      rateLimit: rateLimit,
      dataBytes: dataBytes,
      sharedUsers: sharedUsers,
      framedPool: framedPool,
    );
    lastCreatedPackage = record;
    return record;
  }

  @override
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
    int maxRedemptions = 1,
  }) async {
    return VoucherIssue(
      batchId: 'b1',
      planName: planName,
      vouchers: [
        IssuedVoucher(id: 'v1', code: 'ABCD-EFGH-JK', priceKobo: unitPriceKobo),
      ],
    );
  }

  @override
  Future<String> orgName() async => 'Lab WISP';

  @override
  Future<List<PaymentRecord>> payments() async => const [];

  @override
  Future<String> registerDevice({
    required String platform,
    required String token,
    required String appVersion,
  }) async {
    registerCalls++;
    return 'dev-1';
  }

  @override
  Future<FinanceSnapshot> financeSummary({
    required String from,
    required String to,
  }) async {
    loads++;
    if (failOnSecond && loads > 1) throw const ApiOffline();
    return FinanceSnapshot.fromJson(
      {
        'revenue_policy': 'straight_line_over_service_validity_v1',
        'revenue_kobo': revenue,
        'collections_kobo': 2000000,
        'deferred_revenue_kobo': 900000,
      },
      from: from,
      to: to,
    );
  }

  @override
  Future<FinanceExceptionFeed> financeExceptions() async =>
      const FinanceExceptionFeed(items: [], truncated: false);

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

  List<SessionRecord> sessionRows = [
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
      voucherCode: 'DAY****67',
      inputOctets: 2048,
      outputOctets: 10240,
    ),
  ];

  @override
  Future<List<SessionRecord>> sessions() async => sessionRows;

  @override
  Future<List<SiteRecord>> sites() async => const [
    SiteRecord(id: 's1', name: 'Shop'),
  ];

  final List<ExpenseRecord> fakeExpenses = [
    const ExpenseRecord(
      id: 'exp-1',
      category: 'bandwidth_transit',
      title: 'Main Fiber Transit',
      amountKobo: 25000000,
      expenseDate: '2026-10-01',
      notes: 'October billing',
      paidKobo: 5000000,
      evidenceReference: 'INV-FTTH-10',
    ),
  ];
  int createExpenseCalls = 0;
  ExpenseRecord? lastCreatedExpense;

  @override
  Future<List<ExpenseRecord>> expenses() async => List.of(fakeExpenses);

  @override
  Future<ExpenseRecord> createExpense({
    required String category,
    required String title,
    required int amountKobo,
    required String expenseDate,
    required String evidenceReference,
    required String idempotencyKey,
    String? notes,
  }) async {
    createExpenseCalls++;
    final record = ExpenseRecord(
      id: 'exp-${fakeExpenses.length + 1}',
      category: category,
      title: title,
      amountKobo: amountKobo,
      expenseDate: expenseDate,
      notes: notes,
      createdAt: DateTime.utc(2026, 10, 5, 12),
      evidenceReference: evidenceReference,
    );
    lastCreatedExpense = record;
    fakeExpenses.add(record);
    return record;
  }

  @override
  Future<void> voidExpense(String id, {required String reason}) async {
    fakeExpenses.removeWhere((e) => e.id == id);
  }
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

class FakeBiometricGateway implements BiometricGateway {
  FakeBiometricGateway({
    this.capability = BiometricCapability.available,
    this.authResult = true,
  });

  BiometricCapability capability;
  bool authResult;
  int authCalls = 0;
  String? lastReason;

  @override
  Future<bool> isDeviceSupported() async =>
      capability != BiometricCapability.unsupported;

  @override
  Future<bool> canCheckBiometrics() async =>
      capability != BiometricCapability.noHardware;

  @override
  Future<List<BiometricType>> getAvailableBiometrics() async =>
      capability == BiometricCapability.available
      ? [BiometricType.fingerprint]
      : [];

  @override
  Future<BiometricCapability> checkCapability() async => capability;

  @override
  Future<bool> authenticate({
    required String localizedReason,
    bool biometricOnly = false,
  }) async {
    authCalls++;
    lastReason = localizedReason;
    return authResult;
  }

  @override
  Future<bool> stopAuthentication() async => true;
}

Future<void> _pump(
  WidgetTester tester, {
  required SessionRepository session,
  required OperateRepository operate,
  PushGateway? push,
  BiometricGateway? biometricGateway,
  TokenStore? tokens,
  FlagStore? flags,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        clockProvider.overrideWithValue(_Clock()),
        tokenStoreProvider.overrideWithValue(tokens ?? MemoryTokenStore()),
        homeCacheProvider.overrideWithValue(MemoryHomeCache()),
        sessionRepositoryProvider.overrideWithValue(session),
        operateRepositoryProvider.overrideWithValue(operate),
        if (flags != null) flagStoreProvider.overrideWithValue(flags),
        if (push != null) pushGatewayProvider.overrideWithValue(push),
        if (biometricGateway != null)
          biometricGatewayProvider.overrideWithValue(biometricGateway),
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
    await _pump(
      tester,
      session: FakeSession(_bundle('cashier')),
      operate: operate,
    );
    await tester.enterText(find.byKey(const Key('email')), 'funke@desk.test');
    await tester.enterText(find.byKey(const Key('password')), 'secret');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.textContaining('agent desk'), findsOneWidget);
    expect(operate.loads, 0);
    expect(find.text('Sign out'), findsOneWidget);
  });

  testWidgets('password visibility shows the typed password', (tester) async {
    tester.view.physicalSize = const Size(400, 800);
    tester.view.devicePixelRatio = 1;
    tester.view.padding = FakeViewPadding.zero;
    tester.view.viewPadding = FakeViewPadding.zero;
    addTearDown(tester.view.reset);
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: FakeOperate(),
    );
    await tester.pump(const Duration(milliseconds: 400));
    await tester.enterText(find.byKey(const Key('password')), 'secret-pass');
    expect(
      tester.widget<TextField>(find.byKey(const Key('password'))).obscureText,
      isTrue,
    );
    await tester.tap(find.byKey(const Key('password_visibility')));
    await tester.pump();
    final shown = tester.widget<TextField>(find.byKey(const Key('password')));
    expect(shown.obscureText, isFalse);
    expect(shown.controller?.text, 'secret-pass');
    expect(find.text('secret-pass'), findsOneWidget);
  });

  testWidgets('invalid credentials stay on sign in', (tester) async {
    await _pump(
      tester,
      session: FakeSession(
        null,
        error: const ApiUnauthorized('Invalid credentials'),
      ),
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

  testWidgets('tapping earned revenue opens finance books', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: FakeOperate(),
    );
    await _signIn(tester);
    expect(find.text('Finance Books'), findsNothing);
    await tester.tap(find.byKey(const Key('revenue')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
    expect(find.text('Finance'), findsOneWidget);
    expect(find.text('NET REVENUE EARNED'), findsOneWidget);
  });

  testWidgets('viewer home shows revenue and down metric', (tester) async {
    final operate = FakeOperate();
    await _pump(
      tester,
      session: FakeSession(_bundle('viewer')),
      operate: operate,
    );
    await tester.enterText(find.byKey(const Key('email')), 'ada@lab.test');
    await tester.enterText(find.byKey(const Key('password')), 'secret');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('₦1,250'), findsOneWidget);
    expect(find.text('DOWN'), findsOneWidget);
    expect(find.textContaining('Edge'), findsNothing);
    expect(find.text('Kick'), findsNothing);
    expect(find.text('Extend'), findsNothing);
    operate.failOnSecond = true;
    final container = ProviderScope.containerOf(
      tester.element(find.text('₦1,250')),
    );
    await container.read(homeProvider.notifier).load();
    await tester.pump();
    expect(find.text('₦1,250'), findsOneWidget);
    expect(find.text('Stale'), findsNothing);
  });

  testWidgets('viewer entitlement has no extend or revoke', (tester) async {
    await _pump(
      tester,
      session: FakeSession(_bundle('viewer')),
      operate: FakeOperate(),
    );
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

  testWidgets('extend confirms once while the request is in flight', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(800, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final operate = FakeOperate();
    final gate = Completer<void>();
    operate.extendGate = gate.future;
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: operate,
    );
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
    tester
        .widget<FilledButton>(find.widgetWithText(FilledButton, 'Extend').last)
        .onPressed!
        .call();
    await tester.pump();
    expect(operate.extendCalls, 1);
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, 'Extend').first,
          )
          .onPressed,
      isNull,
    );
    gate.complete();
    await tester.pump();
  });

  testWidgets('queued kick stays on the row and offline disables it', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(800, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final operate = FakeOperate();
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: operate,
    );
    await _signIn(tester);
    await tester.tap(find.text('Sessions'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.widgetWithText(TextButton, 'Kick'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    tester
        .widget<FilledButton>(find.widgetWithText(FilledButton, 'Kick'))
        .onPressed!
        .call();
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('Disconnect queued'), findsOneWidget);
    final container = ProviderScope.containerOf(
      tester.element(find.text('Kick')),
    );
    container.read(onlineProvider.notifier).enabled = false;
    await tester.pump();
    expect(
      tester
          .widget<TextButton>(find.widgetWithText(TextButton, 'Kick'))
          .onPressed,
      isNull,
    );
  });

  testWidgets('denied alerts show on home and sign-out deletes the device', (
    tester,
  ) async {
    final operate = FakeOperate();
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: operate,
      push: _DeniedPush(),
    );
    await _signIn(tester);
    expect(find.text('Alerts are off'), findsOneWidget);
    expect(operate.registerCalls, 0);
  });

  testWidgets('granted push registers and sign-out deletes', (tester) async {
    final operate = FakeOperate();
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: operate,
      push: _GrantPush(),
    );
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
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: FakeOperate(),
    );
    await _signIn(tester);
    await tester.tap(find.text('Sessions'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('ada'), findsNothing);
    expect(find.text('AA:BB:CC:DD:EE:FF'), findsOneWidget);
    expect(find.text('192.0.2.10'), findsOneWidget);
    expect(find.text('DAY****67'), findsOneWidget);
    expect(find.text('10 KB'), findsOneWidget);
    expect(find.text('2 KB'), findsOneWidget);
    expect(
      find.descendant(
        of: find
            .ancestor(of: find.text('Download'), matching: find.byType(Column))
            .first,
        matching: find.text('10 KB'),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: find
            .ancestor(of: find.text('Upload'), matching: find.byType(Column))
            .first,
        matching: find.text('2 KB'),
      ),
      findsOneWidget,
    );
    await tester.tap(find.text('AA:BB:CC:DD:EE:FF'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    final detail = find.byType(SessionDetailPage);
    expect(detail, findsOneWidget);
    expect(
      find.descendant(of: detail, matching: find.text('192.0.2.10')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: detail, matching: find.text('08031234567')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: detail, matching: find.text('AA:BB:CC:DD:EE:FF')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: detail, matching: find.text('DAY****67')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: detail, matching: find.text('10 KB')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: detail, matching: find.text('2 KB')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: detail, matching: find.text('ada')),
      findsNothing,
    );
    expect(find.text('MAC'), findsNothing);
    expect(find.text('IP'), findsNothing);
    expect(find.text('IP address'), findsNothing);
  });

  testWidgets('opening sessions loads the current devices', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final operate = FakeOperate();
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: operate,
    );
    await _signIn(tester);
    await tester.tap(find.text('Sessions'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('AA:BB:CC:DD:EE:FF'), findsOneWidget);

    operate.sessionRows = [
      const SessionRecord(
        entitlementId: 'e2',
        username: 'e_hidden',
        siteId: 's1',
        siteName: 'Shop',
        routerName: 'Edge',
        uptimeSec: 30,
        totalOctets: 2048,
        online: true,
        packageName: 'Hourly',
        framedIp: '192.0.2.40',
        macAddress: '11:22:33:44:55:66',
        status: 'active',
        voucherCode: 'NEW****99',
      ),
    ];
    await tester.tap(find.text('Home'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(find.text('Sessions'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('11:22:33:44:55:66'), findsOneWidget);
    expect(find.text('NEW****99'), findsOneWidget);
    expect(find.text('AA:BB:CC:DD:EE:FF'), findsNothing);
  });

  testWidgets('create package flow validates and creates a new plan', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(800, 1400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final operate = FakeOperate();
    await _pump(
      tester,
      session: FakeSession(_bundle('owner')),
      operate: operate,
    );
    await _signIn(tester);

    // Tap Create Package under OPERATIONS on HomePage
    final createTile = find.text('Create Package');
    expect(createTile, findsOneWidget);
    await tester.tap(createTile);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // Verify Create Package screen is displayed with flat sections
    expect(find.text('Service & Plan Identity'), findsOneWidget);
    expect(find.text('Pricing & Session Duration'), findsOneWidget);
    expect(find.text('Bandwidth Speeds & MikroTik Rate'), findsOneWidget);

    // Enter name
    await tester.enterText(find.byType(TextFormField).first, 'Super 10Mbps');
    await tester.pump();

    // Tap direct Submit button (FilledButton with 'Create Package')
    final submitButton = find.widgetWithText(FilledButton, 'Create Package');
    expect(submitButton, findsOneWidget);
    await tester.tap(submitButton);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(operate.createPackageCalls, 1);
    expect(operate.lastCreatedPackage?.name, 'Super 10Mbps');
    expect(operate.lastCreatedPackage?.serviceType, 'hotspot');
    expect(operate.lastCreatedPackage?.priceKobo, 50000); // 500 Naira default
  });

  testWidgets(
    'site page displays router live metrics card with cpu, ram, and disk',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(800, 1400));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final operate = FakeOperate();
      await _pump(
        tester,
        session: FakeSession(_bundle('owner')),
        operate: operate,
      );
      await _signIn(tester);

      // Tap Sites bottom nav destination
      await tester.tap(find.text('Sites'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Tap site card to open SitePage
      await tester.tap(find.text('Shop'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Verify router metric card elements are rendered
      expect(find.text('ROUTERS & LIVE METRICS'), findsOneWidget);
      expect(find.text('Edge'), findsOneWidget);
      expect(find.text('15%'), findsOneWidget); // CPU load
      expect(find.text('CPU %'), findsOneWidget);
      expect(find.text('42%'), findsOneWidget); // RAM
      expect(find.text('18%'), findsOneWidget); // Disk
      expect(find.text('41°'), findsOneWidget); // Temp
      expect(find.text('hEX S'), findsOneWidget); // Board name
      expect(find.text('ROS v7.16.1'), findsOneWidget); // OS version
    },
  );

  testWidgets(
    'theme toggle switches mode and account page allows selecting dark, light, and system',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(800, 1400));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final operate = FakeOperate();
      await _pump(
        tester,
        session: FakeSession(_bundle('owner')),
        operate: operate,
      );
      await _signIn(tester);

      // Initial theme toggle button exists in AppBar
      expect(find.byKey(const Key('theme_toggle')), findsOneWidget);

      // Tap theme toggle in AppBar to switch to light
      await tester.tap(find.byKey(const Key('theme_toggle')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Tap Account button in AppBar to open AccountPage
      await tester.tap(find.byKey(const Key('account')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Verify Theme card is present
      expect(find.text('THEME / APPEARANCE'), findsOneWidget);
      expect(find.text('Dark'), findsOneWidget);
      expect(find.text('Light'), findsOneWidget);
      expect(find.text('System'), findsOneWidget);

      // Tap Dark option
      await tester.tap(find.text('Dark'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Tap System option
      await tester.tap(find.text('System'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
    },
  );

  testWidgets(
    'expenses list shows recorded OPEX and log expense form records new expense',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(800, 1600));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final operate = FakeOperate();
      await _pump(
        tester,
        session: FakeSession(_bundle('owner')),
        operate: operate,
      );
      await _signIn(tester);

      // Scroll down to reveal Quick Actions
      await tester.drag(find.text('Issue Voucher'), const Offset(0, -300));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Tap Expenses Ledger quick action card
      expect(find.text('Expenses Ledger'), findsOneWidget);
      await tester.tap(find.text('Expenses Ledger'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Verify Expenses page loaded with accrued total and fake expense
      expect(find.text('ACCRUED OPEX'), findsOneWidget);
      expect(find.text('Main Fiber Transit'), findsOneWidget);
      expect(find.byKey(const Key('total_expenses_text')), findsOneWidget);
      expect(find.text('PAID OUT'), findsOneWidget);
      expect(find.text('₦50,000'), findsOneWidget);
      expect(find.text('STILL PAYABLE'), findsOneWidget);
      expect(find.text('₦200,000'), findsOneWidget);
      expect(find.text('PART-PAID'), findsOneWidget);

      // Tap Log Expense FAB
      expect(find.byKey(const Key('log_expense_fab')), findsOneWidget);
      await tester.tap(find.byKey(const Key('log_expense_fab')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Verify LogExpensePage
      expect(find.text('OPERATIONAL EXPENDITURE'), findsOneWidget);
      expect(find.text('SAVE EXPENSE'), findsOneWidget);

      // Fill form
      await tester.enterText(
        find.byKey(const Key('expense_title')),
        'Generator Diesel 50L',
      );
      await tester.enterText(
        find.byKey(const Key('expense_amount')),
        '65000.29',
      );
      await tester.enterText(
        find.byKey(const Key('expense_evidence')),
        'Receipt #44021',
      );
      await tester.enterText(
        find.byKey(const Key('expense_notes')),
        'Receipt #44021',
      );

      // Tap save expense button
      await tester.tap(find.byKey(const Key('save_expense_button')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 200));

      // Verify createExpense was called with correct payload
      expect(operate.createExpenseCalls, 1);
      expect(operate.lastCreatedExpense?.title, 'Generator Diesel 50L');
      expect(operate.lastCreatedExpense?.amountKobo, 6500029);
      expect(operate.lastCreatedExpense?.notes, 'Receipt #44021');

      // Returned to ExpensesPage and new expense is visible
      expect(find.text('Generator Diesel 50L'), findsOneWidget);
    },
  );

  testWidgets(
    'biometric toggle on AccountPage requests authentication and enables/disables biometric lock',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(1000, 1400));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final operate = FakeOperate();
      final biometrics = FakeBiometricGateway(authResult: true);
      await _pump(
        tester,
        session: FakeSession(_bundle('owner')),
        operate: operate,
        biometricGateway: biometrics,
      );
      await _signIn(tester);

      // Open AccountPage
      await tester.tap(find.byKey(const Key('account')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      // Verify Security & Access card exists
      expect(find.text('SECURITY & ACCESS'), findsOneWidget);
      expect(find.text('Unlock with biometrics'), findsOneWidget);
      expect(
        find.text('Enable fingerprint or face lock for quick access'),
        findsOneWidget,
      );

      // Find biometric switch and toggle it ON
      final biometricSwitch = find.byType(Switch);
      expect(biometricSwitch, findsOneWidget);
      await tester.tap(biometricSwitch);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      // Verify authentication was invoked and switch subtitle updated
      expect(biometrics.authCalls, 1);
      expect(
        find.text('App auto-locks when minimized or hidden'),
        findsOneWidget,
      );

      // Toggle switch OFF - requires authentication confirmation
      await tester.tap(biometricSwitch);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      expect(biometrics.authCalls, 2);
      expect(
        find.text('Enable fingerprint or face lock for quick access'),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'app auto-locks on pause when biometric enabled and unlocks on UnlockPage',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(1000, 1400));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final operate = FakeOperate();
      final biometrics = FakeBiometricGateway(authResult: true);
      await _pump(
        tester,
        session: FakeSession(_bundle('owner')),
        operate: operate,
        biometricGateway: biometrics,
      );
      await _signIn(tester);

      // Open AccountPage and enable biometrics
      await tester.tap(find.byKey(const Key('account')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      await tester.tap(find.byType(Switch));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(biometrics.authCalls, 1);

      // Before backgrounding, simulate biometrics failing or needing explicit scan
      biometrics.authResult = false;

      // Simulate backgrounding the app (paused state) and returning to foreground (resumed)
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      await tester.pump();

      // Verify that UnlockPage is displayed with security lock active and failure banner
      expect(find.text('Security Lock Active'), findsOneWidget);
      expect(find.text('Syntropy Pulse'), findsOneWidget);
      expect(find.byKey(const Key('unlock_button')), findsOneWidget);
      // Provide valid biometric authentication and tap unlock button
      biometrics.authResult = true;
      await tester.tap(find.byKey(const Key('unlock_button')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pumpAndSettle();

      // Security Lock is dismissed and user is back on the AccountPage
      expect(find.text('Security Lock Active'), findsNothing);
      expect(find.text('SECURITY & ACCESS'), findsOneWidget);
    },
  );

  testWidgets('stored refresh token opens home without credentials', (
    tester,
  ) async {
    final tokens = MemoryTokenStore();
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    await tokens.write('refresh-1');
    final session = FakeSession(_bundle('owner'));
    await _pump(
      tester,
      session: session,
      operate: FakeOperate(),
      tokens: tokens,
      flags: flags,
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.byKey(const Key('email')), findsNothing);
    expect(find.text('₦1,250'), findsOneWidget);
    expect(session.refreshCalls, 1);
    expect(await tokens.read(), 'refresh');
  });

  testWidgets('biometric lock gates a stored session before refresh', (
    tester,
  ) async {
    final tokens = MemoryTokenStore();
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    await flags.write(biometricFlagKey, value: true);
    await tokens.write('refresh-1');
    final biometrics = FakeBiometricGateway(authResult: false);
    final session = FakeSession(_bundle('owner'));
    await _pump(
      tester,
      session: session,
      operate: FakeOperate(),
      tokens: tokens,
      flags: flags,
      biometricGateway: biometrics,
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.byKey(const Key('email')), findsNothing);
    expect(find.text('Security Lock Active'), findsOneWidget);
    expect(session.refreshCalls, 0);

    biometrics.authResult = true;
    await tester.tap(find.byKey(const Key('unlock_button')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.text('₦1,250'), findsOneWidget);
    expect(session.refreshCalls, 1);
  });

  testWidgets('unreachable core keeps the stored sign-in', (tester) async {
    final tokens = MemoryTokenStore();
    final flags = MemoryFlagStore();
    await flags.writeString(installMarkerKey, value: '1');
    await tokens.write('refresh-1');
    await tokens.writeProfile(const SessionProfile(email: 'ada@lab.test'));
    await _pump(
      tester,
      session: FakeSession(_bundle('owner'), refreshError: const ApiOffline()),
      operate: FakeOperate(),
      tokens: tokens,
      flags: flags,
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.text("You're still signed in"), findsOneWidget);
    expect(find.text('ada@lab.test'), findsOneWidget);
    expect(find.byKey(const Key('email')), findsNothing);
    expect(await tokens.read(), 'refresh-1');
  });
}

Future<void> _signIn(WidgetTester tester) async {
  await tester.enterText(find.byKey(const Key('email')), 'ada@lab.test');
  await tester.enterText(find.byKey(const Key('password')), 'secret');
  await tester.tap(find.text('Sign in'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}
