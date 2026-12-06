import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/domain/role.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/packages/presentation/create_package_page.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class _FakeSessionController extends SessionController {
  @override
  AuthView build() => const AuthReady(
        email: 'owner@syntropy.io',
        role: PulseRole.owner,
        userId: 'u1',
        orgId: 'o1',
        orgName: 'Syntropy Test Org',
        accessToken: 'token',
      );
}

class _RecordingOperateRepository implements OperateRepository {
  int createCalls = 0;
  String? lastName;
  String? lastServiceType;
  int? lastPriceKobo;
  int? lastDurationSec;
  String? lastRateLimit;
  int? lastDataBytes;
  int? lastSharedUsers;
  String? lastFramedPool;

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
    createCalls++;
    lastName = name;
    lastServiceType = serviceType;
    lastPriceKobo = priceKobo;
    lastDurationSec = durationSec;
    lastRateLimit = rateLimit;
    lastDataBytes = dataBytes;
    lastSharedUsers = sharedUsers;
    lastFramedPool = framedPool;

    return PackageRecord(
      id: 'pkg-new',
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
  }

  @override
  Future<List<PackageRecord>> packages() async => const [];

  @override
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
    int maxRedemptions = 1,
  }) async =>
      throw UnimplementedError();

  @override
  Future<List<CustomerRecord>> customers(String phone) async => const [];

  @override
  Future<void> deleteDevice(String id) async {}

  @override
  Future<List<EntitlementRecord>> entitlements(String phone) async => const [];

  @override
  Future<List<ExpenseRecord>> expenses() async => const [];

  @override
  Future<ExpenseRecord> createExpense({
    required String category,
    required String title,
    required int amountKobo,
    required String expenseDate,
    required String evidenceReference,
    required String idempotencyKey,
    String? notes,
  }) async =>
      throw UnimplementedError();

  @override
  Future<void> voidExpense(String id, {required String reason}) async => throw UnimplementedError();

  @override
  Future<void> extend(String id, int extendSec) async => throw UnimplementedError();

  @override
  Future<void> kick(String entitlementId) async => throw UnimplementedError();

  @override
  Future<RouterStatusRecord> routerStatus(String routerId) async => throw UnimplementedError();

  @override
  Future<String> orgName() async => 'Syntropy Test Org';

  @override
  Future<List<PaymentRecord>> payments() async => const [];

  @override
  Future<String> registerDevice({
    required String platform,
    required String token,
    required String appVersion,
  }) async =>
      'dev-1';

  @override
  Future<FinanceSnapshot> financeSummary({required String from, required String to}) async =>
      FinanceSnapshot.fromJson(const {'revenue_kobo': 0}, from: from, to: to);

  @override
  Future<FinanceExceptionFeed> financeExceptions() async => const FinanceExceptionFeed(items: [], truncated: false);

  @override
  Future<void> revoke(String id) async => throw UnimplementedError();

  @override
  Future<List<RouterNode>> routers({String? siteId}) async => const [];

  @override
  Future<List<SessionRecord>> sessions() async => const [];

  @override
  Future<List<SiteRecord>> sites() async => const [];
}

Widget _wrap(Widget child, _RecordingOperateRepository repo) {
  return ProviderScope(
    overrides: [
      operateRepositoryProvider.overrideWithValue(repo),
      sessionProvider.overrideWith(_FakeSessionController.new),
    ],
    child: MaterialApp(
      theme: pulseTheme(brightness: Brightness.dark),
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      home: child,
    ),
  );
}

void main() {
  testWidgets('CreatePackagePage displays flat form, configures plan with presets, and submits directly', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final repo = _RecordingOperateRepository();
    await tester.pumpWidget(_wrap(const CreatePackagePage(), repo));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // 1. Verify all sections are visible on the flat form
    expect(find.text('Service & Plan Identity'), findsOneWidget);
    expect(find.text('Pricing & Session Duration'), findsOneWidget);
    expect(find.text('Bandwidth Speeds & MikroTik Rate'), findsOneWidget);
    expect(find.text('RADIUS ENFORCEMENT SUMMARY'), findsOneWidget);
    expect(find.text('CATALOG CARD PREVIEW'), findsOneWidget);
    expect(find.text('SIMULTANEOUS DEVICES'), findsOneWidget);
    expect(
      find.text(
        '1 = this login cannot be shared. Raise only if several devices may stay online on the same grant.',
      ),
      findsOneWidget,
    );
    expect(find.text('MAX CONCURRENT DEVICES (SHARED-USERS)'), findsNothing);
    expect(
      find.text('Simultaneous devices that can be logged in with a single voucher code'),
      findsNothing,
    );

    // 2. Verify Hero Package Name input and tap '2GB Daily' popular template
    expect(find.text('POPULAR TEMPLATES'), findsOneWidget);
    final templateDaily = find.text('2GB Daily');
    expect(templateDaily, findsWidgets);
    await tester.tap(templateDaily.first);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // 3. Verify template applied: Name is '2GB Daily'
    final nameField = find.byKey(const Key('package-name'));
    expect(nameField, findsOneWidget);
    expect(find.text('2GB Daily'), findsWidgets);

    // 4. Select ₦1000 quick chip
    final chip1000 = find.text('₦1000');
    expect(chip1000, findsWidgets);
    await tester.tap(chip1000.first);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // 5. Submit package via the direct flat submit button
    final submitButton = find.byKey(const Key('create-package-submit'));
    expect(submitButton, findsOneWidget);
    await tester.tap(submitButton);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // 6. Assert repo received call with exact parameters
    expect(repo.createCalls, 1);
    expect(repo.lastName, '2GB Daily');
    expect(repo.lastServiceType, 'hotspot');
    expect(repo.lastPriceKobo, 100000); // ₦1,000 = 100,000 kobo
    expect(repo.lastDurationSec, 86400); // 24 hours
    expect(repo.lastRateLimit, '5M/2M');
    expect(repo.lastDataBytes, 2048 * 1024 * 1024); // 2048 MB in bytes
    expect(repo.lastSharedUsers, 1);
  });

  testWidgets('CreatePackagePage validates required fields on submission', (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final repo = _RecordingOperateRepository();
    await tester.pumpWidget(_wrap(const CreatePackagePage(), repo));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    final submitButton = find.byKey(const Key('create-package-submit'));

    // Leave name empty and tap submit -> should show error
    await tester.tap(submitButton);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('Package name must be at least 2 characters'), findsOneWidget);
    expect(repo.createCalls, 0);

    // Enter valid plan name
    await tester.enterText(find.byKey(const Key('package-name')), 'Ultra Plan');
    await tester.pump();

    // Enter invalid price: 20 Naira (< 50) using the exact key
    final priceInput = find.byKey(const Key('package-price'));
    await tester.enterText(priceInput, '20');
    await tester.pump();

    // Tap submit -> should show error
    await tester.tap(submitButton);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('Minimum price is ₦50'), findsOneWidget);
    expect(repo.createCalls, 0);

    // Fix price to 500 Naira
    await tester.enterText(priceInput, '500');
    await tester.pump();

    // Tap submit -> succeeds
    await tester.tap(submitButton);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(repo.createCalls, 1);
    expect(repo.lastName, 'Ultra Plan');
    expect(repo.lastPriceKobo, 50000);
  });
}
