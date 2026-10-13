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

final totalExpensesKoboProvider = Provider<int>((ref) {
  final expenses = ref.watch(expensesProvider);
  return expenses.maybeWhen(
    data: (list) => list.where((item) => item.voidedAt == null).fold<int>(0, (acc, item) => acc + item.amountKobo),
    orElse: () => 0,
  );
});
