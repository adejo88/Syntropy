import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/domain/role.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_pages.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class _FakeSessionController extends SessionController {
  @override
  AuthView build() => const AuthReady(
    email: 'owner@syntropy.io',
    role: PulseRole.owner,
    userId: 'u1',
    orgId: 'o1',
    orgName: 'Syntropy Org',
    accessToken: 'token',
  );
}

class _FakeOperateRepository implements OperateRepository {
  final List<PackageRecord> fakePlans = [
    const PackageRecord(
      id: 'p1',
      name: '1 Hour Fast Surf',
      priceKobo: 10000,
      durationSec: 3600,
      active: true,
      rateLimit: '5M/2M',
    ),
    const PackageRecord(
      id: 'p2',
      name: 'Day Pass (5 GB)',
      priceKobo: 40000,
      durationSec: 86400,
      active: true,
      dataBytes: 5368709120,
      rateLimit: '10M/5M',
    ),
    const PackageRecord(
      id: 'p3',
      name: 'Weekend Binge (48 Hours)',
      priceKobo: 120000,
      durationSec: 172800,
      active: true,
    ),
    const PackageRecord(
      id: 'p4',
      name: 'Weekly Flex (20 GB)',
      priceKobo: 180000,
      durationSec: 604800,
      active: true,
    ),
    const PackageRecord(
      id: 'p5',
      name: 'Monthly Starter (50 GB)',
      priceKobo: 500000,
      durationSec: 2592000,
      active: true,
    ),
  ];

  int issueVoucherCalls = 0;
  int lastQuantity = 0;
  int lastMaxRedemptions = 0;

  @override
  Future<List<PackageRecord>> packages() async => fakePlans;

  @override
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
    int maxRedemptions = 1,
  }) async {
    issueVoucherCalls++;
    lastQuantity = quantity;
    lastMaxRedemptions = maxRedemptions;
    return VoucherIssue(
      batchId: 'batch-test-1',
      planName: planName,
      vouchers: List.generate(
        quantity,
        (i) => IssuedVoucher(
          id: 'v-$i',
          code: 'TESTCODE$i',
          priceKobo: unitPriceKobo,
        ),
      ),
    );
  }

  @override
  Future<PackageRecord> createPackage({
    required String name,
    required int priceKobo,
    required int durationSec,
    String serviceType = 'hotspot',
    String rateLimit = '5M/2M',
    int? dataBytes,
    int sharedUsers = 1,
    String? framedPool,
  }) async => throw UnimplementedError();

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
  }) async => throw UnimplementedError();

  @override
  Future<void> voidExpense(String id, {required String reason}) async =>
      throw UnimplementedError();

  @override
  Future<void> extend(String id, int extendSec) async =>
      throw UnimplementedError();

  @override
  Future<void> kick(String entitlementId) async => throw UnimplementedError();

  @override
  Future<RouterStatusRecord> routerStatus(String routerId) async =>
      throw UnimplementedError();

  @override
  Future<String> orgName() async => 'Test ISP';

  @override
  Future<List<PaymentRecord>> payments() async => const [];

  @override
  Future<String> registerDevice({
    required String platform,
    required String token,
    required String appVersion,
  }) async => 'd1';

  @override
  Future<FinanceSnapshot> financeSummary({
    required String from,
    required String to,
  }) async =>
      FinanceSnapshot.fromJson(const {'revenue_kobo': 0}, from: from, to: to);

  @override
  Future<FinanceExceptionFeed> financeExceptions() async =>
      const FinanceExceptionFeed(items: [], truncated: false);

  @override
  Future<void> revoke(String id) async => throw UnimplementedError();

  @override
  Future<List<RouterNode>> routers({String? siteId}) async => const [];

  @override
  Future<List<SessionRecord>> sessions() async => const [];

  @override
  Future<List<SiteRecord>> sites() async => const [];
}

Widget _buildVouchersTestApp(OperateRepository repo) {
  return ProviderScope(
    overrides: [
      operateRepositoryProvider.overrideWithValue(repo),
      sessionProvider.overrideWith(_FakeSessionController.new),
    ],
    child: const MaterialApp(
      localizationsDelegates: [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: [Locale('en')],
      home: VouchersPage(),
    ),
  );
}

void main() {
  group('VouchersPage Redesign & Print Workflow Modal', () {
    testWidgets('renders plans with categories, search bar and plan cards', (
      tester,
    ) async {
      final repo = _FakeOperateRepository();
      await tester.pumpWidget(_buildVouchersTestApp(repo));
      await tester.pumpAndSettle();

      // Check header and category pills
      expect(find.text('Vouchers'), findsOneWidget);
      expect(find.text('ALL'), findsOneWidget);
      expect(find.text('HOURLY'), findsWidgets);
      expect(find.text('DAILY'), findsWidgets);
      expect(find.text('WEEKLY'), findsWidgets);
      expect(find.text('MONTHLY'), findsWidgets);

      // Check plans rendered with price & badges
      expect(find.text('1 Hour Fast Surf'), findsOneWidget);
      expect(find.text('₦100'), findsOneWidget);
      expect(find.text('Day Pass (5 GB)'), findsOneWidget);
      expect(find.text('₦400'), findsOneWidget);
      expect(find.text('5 GB'), findsOneWidget);
      expect(find.text('ISSUE'), findsWidgets);

      // Test category filter: tap HOURLY
      await tester.tap(find.byKey(const Key('voucher-cat-hourly')));
      await tester.pumpAndSettle();

      expect(find.text('1 Hour Fast Surf'), findsOneWidget);
      expect(find.text('Day Pass (5 GB)'), findsNothing);

      // Tap ALL to restore
      await tester.tap(find.byKey(const Key('voucher-cat-all')));
      await tester.pumpAndSettle();
      expect(find.text('Day Pass (5 GB)'), findsOneWidget);
    });

    testWidgets(
      'tapping plan card opens comprehensive modal with printing options',
      (tester) async {
        final repo = _FakeOperateRepository();
        await tester.pumpWidget(_buildVouchersTestApp(repo));
        await tester.pumpAndSettle();

        // Tap 1 Hour Fast Surf card to open modal
        await tester.tap(find.text('1 Hour Fast Surf'));
        await tester.pumpAndSettle();

        // Verify modal opened
        expect(find.text('ISSUE VOUCHER'), findsOneWidget);
        expect(find.text('1 HOUR FAST SURF'), findsOneWidget);
        expect(find.text('BATCH QUANTITY'), findsOneWidget);
        expect(find.text('DEVICES THAT CAN USE THIS CODE'), findsOneWidget);
        expect(
          find.text('Each device redeems the code once. Used count is redemptions_used.'),
          findsOneWidget,
        );
        expect(find.text('TOTAL AMOUNT DUE'), findsOneWidget);

        expect(find.text('Thermal Roll (58mm / 80mm POS)'), findsOneWidget);
        expect(find.text('A4 Voucher Sheet (24-up Grid)'), findsOneWidget);
        expect(find.text('FILE DETAILS'), findsNothing);
        expect(find.textContaining('Share it, or save it'), findsNothing);

        await tester.tap(find.text('A4 Voucher Sheet (24-up Grid)'));
        await tester.pumpAndSettle();

        // Switch quantity to 5 via preset chip
        await tester.tap(find.byKey(const Key('voucher-qty-5')));
        await tester.pumpAndSettle();

        // 5 x 100 = 500
        expect(find.text('₦500'), findsWidgets);

        // Scroll inside modal to reveal Digital Pass
        await tester.drag(
          find.byType(SingleChildScrollView).last,
          const Offset(0, -250),
        );
        await tester.pumpAndSettle();

        // Switch to Digital Pass
        final digitalPassTile = find.text('Digital Pass (No Print)');
        expect(digitalPassTile, findsOneWidget);
        await tester.tap(digitalPassTile);
        await tester.pumpAndSettle();

        expect(find.text('Generate Digital Pass (₦500)'), findsOneWidget);
      },
    );

    testWidgets('issue form sends max_redemptions for devices that can use the code', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(800, 1400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final repo = _FakeOperateRepository();
      await tester.pumpWidget(_buildVouchersTestApp(repo));
      await tester.pumpAndSettle();

      await tester.tap(find.text('1 Hour Fast Surf'));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('voucher-max-redemptions-3')));
      await tester.pumpAndSettle();

      expect(find.byKey(const Key('voucher-max-redemptions-3')), findsOneWidget);

      await tester.ensureVisible(find.text('Issue & Share Thermal (₦100)'));
      await tester.pump();
      await tester.tap(find.text('Issue & Share Thermal (₦100)'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(repo.issueVoucherCalls, 1);
      expect(repo.lastQuantity, 1);
      expect(repo.lastMaxRedemptions, 3);
    });
  });
}
