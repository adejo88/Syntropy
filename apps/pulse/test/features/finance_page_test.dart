import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/features/finance/presentation/finance_page.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class _FakeFinanceRepository implements OperateRepository {
  int summaryCalls = 0;
  String? lastFrom;
  String? lastTo;

  @override
  Future<FinanceSnapshot> financeSummary({required String from, required String to}) async {
    summaryCalls++;
    lastFrom = from;
    lastTo = to;
    return FinanceSnapshot.fromJson(
      {
        'revenue_policy': 'straight_line_over_service_validity_v1',
        'revenue_kobo': 123400,
        'earned_revenue_kobo': 200000,
        'sales_returns_kobo': 76600,
        'collections_kobo': 500000,
        'expenses_kobo': 250000,
        'fees_kobo': 5000,
        'profit_kobo': 97900,
        'deferred_revenue_kobo': 900000,
        'agent_credit_kobo': 40000,
        'voucher_cash_kobo': 30000,
        'unallocated_kobo': 100000,
        'expense_payable_kobo': 250000,
        'bank_kobo': 1000000,
        'balanced': false,
        'closed_through': '2026-09-30',
        'legacy_entries': 7,
        'unscheduled_legacy_grants': 2,
        'last_recognition_at': '2026-10-13T09:55:00Z',
        'generated_at': '2026-10-13T10:00:00Z',
      },
      from: from,
      to: to,
    );
  }

  @override
  Future<FinanceExceptionFeed> financeExceptions() async => const FinanceExceptionFeed(
        items: [
          FinanceExceptionRow(
            kind: 'receipt_unsettled',
            subjectId: 'p1',
            amountKobo: 400000,
            since: null,
            detail: 'Receipt has no provider settlement evidence',
          ),
          FinanceExceptionRow(
            kind: 'receipt_unsettled',
            subjectId: 'p2',
            amountKobo: 200000,
            since: null,
            detail: 'Receipt has no provider settlement evidence',
          ),
          FinanceExceptionRow(
            kind: 'recognition_overdue',
            subjectId: 'c1',
            amountKobo: 50000,
            since: null,
            detail: 'Revenue recognition is more than five minutes behind service delivery',
          ),
        ],
        truncated: false,
      );

  @override
  dynamic noSuchMethod(Invocation invocation) => throw UnimplementedError();
}

Widget _wrap(Widget child, OperateRepository repo) {
  return ProviderScope(
    overrides: [operateRepositoryProvider.overrideWithValue(repo)],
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
  testWidgets('finance page renders ledger figures, standing balances and grouped exceptions', (tester) async {
    await tester.binding.setSurfaceSize(const Size(900, 2200));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final repo = _FakeFinanceRepository();
    await tester.pumpWidget(_wrap(const FinancePage(), repo));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('NET REVENUE EARNED'), findsOneWidget);
    expect(find.text('₦1,234'), findsOneWidget);
    expect(find.textContaining('Straight line over service validity'), findsOneWidget);
    expect(find.text('Out of balance'), findsOneWidget);

    // Standing balances come straight from the ledger accounts.
    expect(find.text('Deferred revenue'), findsOneWidget);
    expect(find.text('₦9,000'), findsOneWidget);
    expect(find.text('Expense payable'), findsOneWidget);
    expect(find.text('Period closed through 2026-09-30'), findsOneWidget);
    expect(find.textContaining('7 legacy entries counted as-is'), findsOneWidget);

    // Exceptions collapse by kind and sum their exposure.
    expect(find.text('Receipt not settled ×2'), findsOneWidget);
    expect(find.text('₦6,000'), findsOneWidget);
    expect(find.text('Revenue recognition behind'), findsOneWidget);

    // Open items sit with the headline, and exceptions come before the balance list.
    expect(find.text('OPEN ITEMS'), findsOneWidget);
    expect(find.text('3'), findsWidgets);
    expect(
      tester.getTopLeft(find.text('RECONCILIATION EXCEPTIONS')).dy,
      lessThan(tester.getTopLeft(find.text('WHERE THE MONEY STANDS')).dy),
    );

    // Ordinary costs stay neutral. Red is reserved for a loss or a broken book.
    final returns = tester.widget<Text>(find.text('-₦766'));
    expect(returns.style?.color, isNot(pulseColorsOf(tester.element(find.text('-₦766'))).danger));

    // Default period is month to date.
    expect(repo.lastFrom, '${repo.lastTo!.substring(0, 7)}-01');
  });

  testWidgets('switching the period refetches the summary for a single day', (tester) async {
    await tester.binding.setSurfaceSize(const Size(900, 2200));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final repo = _FakeFinanceRepository();
    await tester.pumpWidget(_wrap(const FinancePage(), repo));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    await tester.tap(find.text('TODAY'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(repo.summaryCalls, 2);
    expect(repo.lastFrom, repo.lastTo);
    expect(find.text('Read-only view. Settlements, bank matches and expense payments are recorded from the dashboard.'), findsOneWidget);
  });
}
