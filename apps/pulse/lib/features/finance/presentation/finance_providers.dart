import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/domain/lagos_day.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';

enum FinancePeriod { today, monthToDate }

class FinancePeriodNotifier extends Notifier<FinancePeriod> {
  @override
  FinancePeriod build() => FinancePeriod.monthToDate;

  void select(FinancePeriod period) {
    if (state != period) state = period;
  }
}

final financePeriodProvider = NotifierProvider<FinancePeriodNotifier, FinancePeriod>(FinancePeriodNotifier.new);

/// Period bounds in Africa/Lagos, which is the only timezone the ledger accepts.
({String from, String to}) financeBounds(FinancePeriod period, DateTime now) {
  final day = LagosDay.bounds(now);
  return (
    from: period == FinancePeriod.today ? day.date : '${day.date.substring(0, 7)}-01',
    to: day.date,
  );
}

final financeSummaryProvider = FutureProvider<FinanceSnapshot>((ref) async {
  final period = ref.watch(financePeriodProvider);
  final bounds = financeBounds(period, ref.watch(clockProvider).now());
  return ref.watch(operateRepositoryProvider).financeSummary(from: bounds.from, to: bounds.to);
});

final financeExceptionsProvider = FutureProvider<FinanceExceptionFeed>((ref) {
  return ref.watch(operateRepositoryProvider).financeExceptions();
});
