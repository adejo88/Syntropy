import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/domain/ledger_policy.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/features/finance/presentation/finance_providers.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';

final GlobalKey _exceptionsAnchor = GlobalKey();

class FinancePage extends ConsumerStatefulWidget {
  const FinancePage({super.key});

  @override
  ConsumerState<FinancePage> createState() => _FinancePageState();
}

class _FinancePageState extends ConsumerState<FinancePage> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || GoRouter.maybeOf(context) == null) return;
      final requested = GoRouterState.of(context).uri.queryParameters['period'];
      if (requested == 'today') {
        ref.read(financePeriodProvider.notifier).select(FinancePeriod.today);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final summary = ref.watch(financeSummaryProvider);
    final exceptions = ref.watch(financeExceptionsProvider);
    final period = ref.watch(financePeriodProvider);
    final bounds = financeBounds(period, ref.watch(clockProvider).now());
    final openItems = exceptions.maybeWhen(data: (feed) => feed.items.length, orElse: () => null);

    return Scaffold(
      appBar: AppBar(
        leading: IconButton(
          tooltip: 'Back',
          icon: const Icon(Icons.arrow_back),
          onPressed: () {
            if (context.canPop()) {
              context.pop();
            } else {
              context.go('/home');
            }
          },
        ),
        title: const Text('Finance'),
        actions: [
          IconButton(
            key: const Key('finance_refresh'),
            tooltip: 'Refresh',
            icon: const Icon(Icons.refresh),
            onPressed: () {
              ref.invalidate(financeSummaryProvider);
              ref.invalidate(financeExceptionsProvider);
            },
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(financeSummaryProvider);
          ref.invalidate(financeExceptionsProvider);
          await ref.read(financeSummaryProvider.future);
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
          children: [
            _PeriodBar(period: period),
            const SizedBox(height: 8),
            Text(
              _formatRange(bounds.from, bounds.to),
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.foreground),
            ),
            const SizedBox(height: 14),
            summary.when(
              loading: () => const Padding(
                padding: EdgeInsets.symmetric(vertical: 48),
                child: Center(child: CircularProgressIndicator()),
              ),
              error: (err, _) => PulseCard(
                borderColor: colors.danger.withValues(alpha: 0.3),
                child: Text(err is ApiFailure ? err.message : 'Finance figures are unavailable.'),
              ),
              data: (report) => _Scorecard(report: report, openItems: openItems),
            ),
            const SizedBox(height: 16),
            KeyedSubtree(
              key: _exceptionsAnchor,
              child: exceptions.when(
                loading: () => const SizedBox.shrink(),
                error: (err, _) => PulseCard(
                  borderColor: colors.danger.withValues(alpha: 0.3),
                  child: Row(
                    children: [
                      Icon(Icons.error_outline, size: 18, color: colors.danger),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          err is ApiFailure ? err.message : 'Exceptions could not be loaded.',
                          style: _tone(context, colors.danger),
                        ),
                      ),
                    ],
                  ),
                ),
                data: (feed) => _ExceptionCard(feed: feed),
              ),
            ),
            summary.maybeWhen(
              data: (report) => Padding(
                padding: const EdgeInsets.only(top: 16),
                child: Column(
                  children: [
                    _BridgeCard(report: report),
                    const SizedBox(height: 12),
                    _StandingCard(report: report),
                  ],
                ),
              ),
              orElse: () => const SizedBox.shrink(),
            ),
            const SizedBox(height: 16),
            Text(
              'Read-only view. Settlements, bank matches and expense payments are recorded from the dashboard.',
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.silver),
            ),
          ],
        ),
      ),
    );
  }
}

TextStyle _tone(BuildContext context, Color color) {
  return Theme.of(context).textTheme.labelLarge!.copyWith(color: color);
}

TextStyle? _sectionStyle(BuildContext context) {
  final colors = pulseColorsOf(context);
  return Theme.of(context).textTheme.labelSmall?.copyWith(
        letterSpacing: 1.2,
        fontWeight: FontWeight.w700,
        color: colors.silver,
      );
}

class _Scorecard extends StatelessWidget {
  const _Scorecard({required this.report, required this.openItems});

  final FinanceSnapshot report;
  final int? openItems;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final open = openItems;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        PulseCard(
          padding: const EdgeInsets.all(18),
          borderColor: colors.borderSubtle,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text('NET REVENUE EARNED', style: _sectionStyle(context)),
                  ),
                  const SizedBox(width: 8),
                  StatusBadge(
                    label: report.balanced ? 'Balanced' : 'Out of balance',
                    color: report.balanced ? colors.mint : colors.danger,
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                formatNaira(report.revenueKobo),
                key: const Key('finance_revenue'),
                style: Theme.of(context).textTheme.displaySmall,
              ),
              const SizedBox(height: 6),
              Text(
                report.policy.isEmpty ? 'No recognition policy set' : ledgerPolicyLabel(report.policy),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.silver),
              ),
            ],
          ),
        ),
        const SizedBox(height: 8),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _KpiTile(
              label: 'Collected',
              value: formatNaira(report.collectionsKobo),
              hint: 'Cash in',
              valueColor: colors.mint,
            ),
            const SizedBox(width: 8),
            _KpiTile(
              label: 'Net profit',
              value: formatNaira(report.profitKobo),
              hint: report.profitKobo < 0 ? 'Loss' : 'After costs',
              valueColor: report.profitKobo < 0 ? colors.danger : colors.mint,
            ),
            const SizedBox(width: 8),
            _KpiTile(
              label: 'Open items',
              value: open == null ? '—' : '$open',
              hint: open == null
                  ? 'Checking'
                  : open == 0
                      ? 'All clear'
                      : 'Need a look',
              valueColor: open == null
                  ? colors.silver
                  : open == 0
                      ? colors.mint
                      : colors.warning,
              onTap: open == null ? null : () => _scrollToExceptions(context),
            ),
          ],
        ),
      ],
    );
  }

  void _scrollToExceptions(BuildContext context) {
    final target = _exceptionsAnchor.currentContext;
    if (target == null) return;
    final reduce = MediaQuery.disableAnimationsOf(context);
    Scrollable.ensureVisible(
      target,
      duration: reduce ? Duration.zero : const Duration(milliseconds: 250),
      curve: Curves.easeOutCubic,
      alignment: 0.05,
    );
  }
}

class _KpiTile extends StatelessWidget {
  const _KpiTile({
    required this.label,
    required this.value,
    required this.hint,
    this.valueColor,
    this.onTap,
  });

  final String label;
  final String value;
  final String hint;
  final Color? valueColor;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Expanded(
      child: PulseCard(
        onTap: onTap,
        padding: const EdgeInsets.fromLTRB(12, 12, 12, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              label.toUpperCase(),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: _sectionStyle(context),
            ),
            const SizedBox(height: 8),
            FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerLeft,
              child: Text(
                value,
                style: Theme.of(context).textTheme.titleLarge?.copyWith(color: valueColor),
              ),
            ),
            const SizedBox(height: 4),
            Text(
              hint,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
            ),
          ],
        ),
      ),
    );
  }
}

class _BridgeCard extends StatelessWidget {
  const _BridgeCard({required this.report});

  final FinanceSnapshot report;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return PulseCard(
      padding: const EdgeInsets.all(18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('HOW THIS PERIOD ADDS UP', style: _sectionStyle(context)),
          const SizedBox(height: 4),
          Text(
            'Profit uses earned revenue. Collected cash is separate.',
            style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
          ),
          const SizedBox(height: 12),
          _FigureRow(label: 'Recognised', value: formatNaira(report.earnedKobo)),
          const SizedBox(height: 10),
          _FigureRow(label: 'Sales returns', value: _deduction(report.returnsKobo)),
          if (report.voucherSalesKobo != 0) ...[
            const SizedBox(height: 10),
            _FigureRow(label: 'Voucher sales', value: formatNaira(report.voucherSalesKobo)),
          ],
          if (report.refundsKobo != 0) ...[
            const SizedBox(height: 10),
            _FigureRow(label: 'Refunds paid', value: _deduction(report.refundsKobo)),
          ],
          const SizedBox(height: 10),
          _FigureRow(label: 'Collected in period', value: formatNaira(report.collectionsKobo), valueColor: colors.mint),
          if (report.agentTopupsKobo != 0) ...[
            const SizedBox(height: 10),
            _FigureRow(label: 'Agent top-ups', value: formatNaira(report.agentTopupsKobo)),
          ],
          const SizedBox(height: 10),
          _FigureRow(label: 'Operating expenses', value: _deduction(report.expensesKobo)),
          const SizedBox(height: 10),
          _FigureRow(label: 'Gateway fees', value: _deduction(report.feesKobo)),
          const Divider(height: 26),
          _FigureRow(
            label: 'Net profit',
            value: formatNaira(report.profitKobo),
            valueColor: report.profitKobo < 0 ? colors.danger : colors.mint,
            isBold: true,
          ),
        ],
      ),
    );
  }
}

class _StandingCard extends StatelessWidget {
  const _StandingCard({required this.report});

  final FinanceSnapshot report;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return PulseCard(
      padding: const EdgeInsets.all(18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('WHERE THE MONEY STANDS', style: _sectionStyle(context)),
          const SizedBox(height: 4),
          Text(
            'Balances at the end of the period, not the movement inside it.',
            style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
          ),
          const SizedBox(height: 12),
          _FigureRow(label: 'Deferred revenue', value: formatNaira(report.deferredKobo), hint: 'Paid for, not yet earned'),
          const SizedBox(height: 10),
          _FigureRow(label: 'Bank', value: formatNaira(report.bankKobo)),
          const SizedBox(height: 10),
          _FigureRow(label: 'Expense payable', value: formatNaira(report.expensePayableKobo), hint: 'Recorded, not yet paid'),
          const SizedBox(height: 10),
          _FigureRow(label: 'Voucher cash', value: formatNaira(report.voucherCashKobo), hint: 'Cash from issued codes'),
          const SizedBox(height: 10),
          _FigureRow(label: 'Agent float', value: formatNaira(report.agentCreditKobo), hint: 'Owed to agents'),
          const SizedBox(height: 10),
          _FigureRow(label: 'Customer credit', value: formatNaira(report.customerCreditKobo)),
          const SizedBox(height: 10),
          _FigureRow(
            label: 'Unallocated receipts',
            value: formatNaira(report.unallocatedKobo),
            hint: 'Cash in, no order matched',
            valueColor: report.unallocatedKobo > 0 ? colors.warning : null,
          ),
          const SizedBox(height: 10),
          _FigureRow(
            label: 'Unverified funding',
            value: formatNaira(report.unverifiedFundingKobo),
            hint: 'Top-ups without cash evidence',
            valueColor: report.unverifiedFundingKobo > 0 ? colors.warning : null,
          ),
          const SizedBox(height: 4),
          Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: const EdgeInsets.only(top: 4),
              iconColor: colors.silver,
              collapsedIconColor: colors.silver,
              title: Text('Clearing accounts', style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.foreground)),
              subtitle: Text(
                'Provider clearing and settlement transit',
                style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
              ),
              children: [
                _FigureRow(label: 'Provider clearing', value: formatNaira(report.providerClearingKobo)),
                const SizedBox(height: 10),
                _FigureRow(label: 'In settlement transit', value: formatNaira(report.settlementTransitKobo)),
              ],
            ),
          ),
          const SizedBox(height: 8),
          _LedgerMeta(report: report),
        ],
      ),
    );
  }
}

class _LedgerMeta extends StatelessWidget {
  const _LedgerMeta({required this.report});

  final FinanceSnapshot report;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final recognition = report.lastRecognitionAt;
    final meta = Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Last recognition ${recognition == null ? 'never' : DateFormat('d MMM · HH:mm').format(recognition.toLocal())}',
          style: meta,
        ),
        if (report.closedThrough != null) ...[
          const SizedBox(height: 4),
          Text('Period closed through ${report.closedThrough}', style: meta),
        ],
        if (report.legacyEntries > 0) ...[
          const SizedBox(height: 4),
          Text(
            '${report.legacyEntries} legacy entries counted as-is'
            '${report.unscheduledLegacyGrants > 0 ? ' · ${report.unscheduledLegacyGrants} grants with no recognition schedule' : ''}',
            style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.warning),
          ),
        ],
      ],
    );
  }
}

class _ExceptionCard extends StatelessWidget {
  const _ExceptionCard({required this.feed});

  final FinanceExceptionFeed feed;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final items = feed.items;

    return PulseCard(
      padding: const EdgeInsets.all(18),
      borderColor: items.isEmpty ? colors.borderSubtle : colors.warning.withValues(alpha: 0.35),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(child: Text('RECONCILIATION EXCEPTIONS', style: _sectionStyle(context))),
              if (items.isNotEmpty)
                StatusBadge(label: '${items.length}', color: items.length > 99 ? colors.danger : colors.warning),
            ],
          ),
          const SizedBox(height: 12),
          if (items.isEmpty)
            Text(
              'Nothing outstanding. Every receipt, wallet and schedule agrees with the ledger.',
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.mint),
            )
          else
            for (final group in _group(items)) ...[
              _ExceptionGroupRow(group: group),
              const SizedBox(height: 12),
            ],
          if (feed.truncated)
            Text(
              'List capped at 1,000 items — investigate before working through the rest.',
              style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.warning),
            ),
        ],
      ),
    );
  }

  static List<_ExceptionGroup> _group(List<FinanceExceptionRow> items) {
    final byKind = <String, _ExceptionGroup>{};
    for (final item in items) {
      final existing = byKind[item.kind];
      if (existing == null) {
        byKind[item.kind] = _ExceptionGroup(kind: item.kind, count: 1, amountKobo: item.amountKobo, sample: item.detail);
      } else {
        byKind[item.kind] = _ExceptionGroup(
          kind: item.kind,
          count: existing.count + 1,
          amountKobo: existing.amountKobo + item.amountKobo,
          sample: existing.sample,
        );
      }
    }
    final groups = byKind.values.toList()..sort((a, b) => b.amountKobo.compareTo(a.amountKobo));
    return groups;
  }
}

class _ExceptionGroup {
  const _ExceptionGroup({required this.kind, required this.count, required this.amountKobo, required this.sample});

  final String kind;
  final int count;
  final int amountKobo;
  final String sample;

  String get label => _exceptionLabels[kind] ?? kind;
}

const Map<String, String> _exceptionLabels = {
  'agent_wallet_drift': 'Agent wallet drift',
  'customer_wallet_drift': 'Customer wallet drift',
  'paid_unfulfilled': 'Paid, not fulfilled',
  'underpaid_receipt': 'Underpaid receipt',
  'verification_review': 'Payment awaiting verification',
  'missing_receipt': 'Paid order with no receipt',
  'legacy_refund': 'Legacy refund without evidence',
  'financial_job_failed': 'Failed financial job',
  'provider_event_pending': 'Provider event unprocessed',
  'recognition_overdue': 'Revenue recognition behind',
  'refund_incomplete': 'Refund incomplete',
  'settlement_unmatched': 'Settlement not matched to bank',
  'receipt_unsettled': 'Receipt not settled',
  'unverified_agent_funding': 'Unverified agent funding',
  'unallocated_overpayment': 'Overpayment unallocated',
  'legacy_service_review': 'Legacy service without schedule',
};

class _ExceptionGroupRow extends StatelessWidget {
  const _ExceptionGroupRow({required this.group});

  final _ExceptionGroup group;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.only(top: 2),
          child: Icon(Icons.warning_amber_rounded, size: 18, color: colors.warning),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                group.count > 1 ? '${group.label} ×${group.count}' : group.label,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.foreground, fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 2),
              Text(
                group.sample,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
              ),
            ],
          ),
        ),
        if (group.amountKobo != 0) ...[
          const SizedBox(width: 12),
          Text(
            formatNaira(group.amountKobo),
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.warning, fontWeight: FontWeight.w700),
          ),
        ],
      ],
    );
  }
}

class _FigureRow extends StatelessWidget {
  const _FigureRow({required this.label, required this.value, this.valueColor, this.hint, this.isBold = false});

  final String label;
  final String value;
  final Color? valueColor;
  final String? hint;
  final bool isBold;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(label, style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.foreground)),
              if (hint != null)
                Text(
                  hint!,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
                ),
            ],
          ),
        ),
        const SizedBox(width: 12),
        Text(
          value,
          style: (isBold ? Theme.of(context).textTheme.titleLarge : Theme.of(context).textTheme.titleSmall)?.copyWith(
            fontWeight: FontWeight.w700,
            color: valueColor,
            fontFeatures: const [FontFeature.tabularFigures()],
          ),
        ),
      ],
    );
  }
}

class _PeriodBar extends ConsumerWidget {
  const _PeriodBar({required this.period});

  final FinancePeriod period;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Row(
      children: [
        Expanded(
          child: _PeriodChip(
            label: 'Today',
            selected: period == FinancePeriod.today,
            onTap: () => ref.read(financePeriodProvider.notifier).select(FinancePeriod.today),
          ),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: _PeriodChip(
            label: 'Month to date',
            selected: period == FinancePeriod.monthToDate,
            onTap: () => ref.read(financePeriodProvider.notifier).select(FinancePeriod.monthToDate),
          ),
        ),
      ],
    );
  }
}

class _PeriodChip extends StatelessWidget {
  const _PeriodChip({required this.label, required this.selected, required this.onTap});

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      child: Material(
        color: selected ? colors.brandCobalt.withValues(alpha: 0.16) : colors.surfaceCard,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.zero,
          side: BorderSide(color: selected ? colors.brandCobalt : colors.borderSubtle),
        ),
        child: InkWell(
          onTap: onTap,
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 48),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Icon(
                    selected ? Icons.check_circle : Icons.radio_button_unchecked,
                    size: 16,
                    color: selected ? colors.brandCobalt : colors.silver,
                  ),
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      label.toUpperCase(),
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                            letterSpacing: 0.8,
                            color: selected ? colors.foreground : colors.silver,
                          ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

String _deduction(int kobo) => kobo == 0 ? formatNaira(0) : '-${formatNaira(kobo)}';

String _formatRange(String from, String to) {
  final start = _calendar(from);
  final end = _calendar(to);
  if (start == null || end == null) return '$from → $to';
  if (from == to) return DateFormat('d MMM y').format(start);
  if (start.year == end.year) {
    return '${DateFormat('d MMM').format(start)} – ${DateFormat('d MMM y').format(end)}';
  }
  return '${DateFormat('d MMM y').format(start)} – ${DateFormat('d MMM y').format(end)}';
}

DateTime? _calendar(String raw) {
  final parts = raw.split('-');
  if (parts.length != 3) return null;
  final year = int.tryParse(parts[0]);
  final month = int.tryParse(parts[1]);
  final day = int.tryParse(parts[2]);
  if (year == null || month == null || day == null) return null;
  return DateTime(year, month, day);
}
