import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/features/expenses/domain/expense_category.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';

final expensesProvider = FutureProvider<List<ExpenseRecord>>((ref) {
  return ref.watch(operateRepositoryProvider).expenses();
});

class ExpenseCategoryFilterNotifier extends Notifier<String?> {
  @override
  String? build() => null;

  void select(String? category) {
    if (state != category) {
      state = category;
    }
  }
}

final expenseFilterCategoryProvider =
    NotifierProvider<ExpenseCategoryFilterNotifier, String?>(ExpenseCategoryFilterNotifier.new);

class ExpenseSearchNotifier extends Notifier<String> {
  @override
  String build() => '';

  void setQuery(String query) {
    if (state != query) {
      state = query;
    }
  }
}

final expenseSearchQueryProvider =
    NotifierProvider<ExpenseSearchNotifier, String>(ExpenseSearchNotifier.new);

final filteredExpensesProvider = Provider<AsyncValue<List<ExpenseRecord>>>((ref) {
  final expenses = ref.watch(expensesProvider);
  final category = ref.watch(expenseFilterCategoryProvider);
  final query = ref.watch(expenseSearchQueryProvider).trim().toLowerCase();

  return expenses.whenData((list) {
    return list.where((item) {
      if (category != null && item.category != category) return false;
      if (query.isNotEmpty) {
        final titleMatch = item.title.toLowerCase().contains(query);
        final notesMatch = item.notes?.toLowerCase().contains(query) ?? false;
        final catLabelMatch = ExpenseCategory.fromValue(item.category).label.toLowerCase().contains(query);
        if (!titleMatch && !notesMatch && !catLabelMatch) return false;
      }
      return true;
    }).toList();
  });
});

/// The ledger returns the 500 most recent expenses, so these totals describe
/// that window, not the whole period. `/v1/finance/summary` is authoritative.
final expenseTotalsProvider = Provider<ExpenseTotals>((ref) {
  final list = ref.watch(expensesProvider).maybeWhen(
        data: (rows) => rows,
        orElse: () => const <ExpenseRecord>[],
      );
  var accrued = 0;
  var paid = 0;
  for (final item in list) {
    if (item.voided) continue;
    accrued += item.amountKobo;
    paid += item.paidKobo;
  }
  return ExpenseTotals(
    accruedKobo: accrued,
    paidKobo: paid,
    payableKobo: accrued > paid ? accrued - paid : 0,
    truncated: list.length >= expensePageLimit,
    count: list.length,
  );
});

/// `ListExpenses` caps the feed at 500 rows.
const int expensePageLimit = 500;

class ExpenseTotals {
  const ExpenseTotals({
    required this.accruedKobo,
    required this.paidKobo,
    required this.payableKobo,
    required this.truncated,
    required this.count,
  });

  final int accruedKobo;
  final int paidKobo;
  final int payableKobo;
  final bool truncated;
  final int count;
}
