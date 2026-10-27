import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/features/expenses/domain/expense_category.dart';
import 'package:syntropy_pulse/features/expenses/presentation/expenses_providers.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class ExpensesPage extends ConsumerStatefulWidget {
  const ExpensesPage({super.key});

  @override
  ConsumerState<ExpensesPage> createState() => _ExpensesPageState();
}

class _ExpensesPageState extends ConsumerState<ExpensesPage> {
  bool _searchOpen = false;
  final _searchController = TextEditingController();

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _confirmVoid(BuildContext context, ExpenseRecord expense) async {
    final reasonController = TextEditingController();
    final reasonForm = GlobalKey<FormState>();
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: colors.surfaceCard,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.zero,
      ),
      builder: (sheetContext) {
        return SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(8),
                      decoration: BoxDecoration(
                        color: colors.danger.withValues(alpha: 0.15),
                        shape: BoxShape.circle,
                      ),
                      child: Icon(Icons.delete_outline, color: colors.danger, size: 22),
                    ),
                    const SizedBox(width: 12),
                    Text(
                      l10n.voidExpense,
                      style: Theme.of(context).textTheme.titleMedium?.copyWith(
                            fontWeight: FontWeight.bold,
                          ),
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                Text(
                  'Reverse "${expense.title}" (${formatNaira(expense.amountKobo)})? The original remains in the journal and a correction is posted today.',
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.mutedForeground),
                ),
                const SizedBox(height: 12),
                Form(key: reasonForm, child: TextFormField(
                  key: const Key('expense_reversal_reason'),
                  controller: reasonController,
                  decoration: const InputDecoration(labelText: 'Reason for reversal'),
                  maxLength: 1000,
                  validator: (value) => value == null || value.trim().length < 5 ? 'Enter a reason (at least 5 characters)' : null,
                )),
                const SizedBox(height: 20),
                Row(
                  children: [
                    Expanded(
                      child: OutlinedButton(
                        onPressed: () => Navigator.of(sheetContext).pop(),
                        child: const Text('CANCEL'),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: ElevatedButton(
                        style: ElevatedButton.styleFrom(
                          backgroundColor: colors.danger,
                          foregroundColor: colors.voidBlack,
                        ),
                        onPressed: () async {
                          if (!reasonForm.currentState!.validate()) return;
                          final reason = reasonController.text.trim();
                          Navigator.of(sheetContext).pop();
                          await HapticFeedback.heavyImpact();
                          try {
                            await ref.read(operateRepositoryProvider).voidExpense(expense.id, reason: reason);
                            ref.invalidate(expensesProvider);
                            if (context.mounted) {
                              ScaffoldMessenger.of(context).showSnackBar(
                                SnackBar(
                                  content: Text('Expense voided successfully', style: TextStyle(color: colors.voidBlack)),
                                  backgroundColor: colors.danger,
                                ),
                              );
                            }
                          } on Object catch (e) {
                            if (context.mounted) {
                              ScaffoldMessenger.of(context).showSnackBar(
                                SnackBar(
                                  content: Text(
                                    e is ApiFailure ? e.message : 'Could not void expense',
                                    style: TextStyle(color: colors.voidBlack),
                                  ),
                                  backgroundColor: colors.danger,
                                ),
                              );
                            }
                          }
                        },
                        child: const Text('VOID EXPENSE'),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        );
      },
    );
    reasonController.dispose();
  }

  void _showExpenseDetails(BuildContext context, ExpenseRecord expense, bool canOperate) {
    final colors = pulseColorsOf(context);
    final category = ExpenseCategory.fromValue(expense.category);

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: colors.surfaceCard,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.zero,
      ),
      builder: (sheetContext) {
        return SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Center(
                  child: Container(
                    width: 36,
                    height: 4,
                    decoration: BoxDecoration(
                      color: colors.borderSubtle,
                      borderRadius: BorderRadius.zero,
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(10),
                      decoration: BoxDecoration(
                        color: category.accentColor.withValues(alpha: 0.15),
                        borderRadius: BorderRadius.zero,
                      ),
                      child: Icon(category.icon, color: category.accentColor, size: 24),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            category.label.toUpperCase(),
                            style: TextStyle(
                              color: category.accentColor,
                              fontSize: 11,
                              fontWeight: FontWeight.w700,
                              letterSpacing: 1.1,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            expense.title,
                            style: Theme.of(context).textTheme.titleMedium?.copyWith(
                                  fontWeight: FontWeight.bold,
                                ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 18),
                Divider(color: colors.borderSubtle, height: 1),
                const SizedBox(height: 16),

                _DetailRow(label: 'Amount', value: formatNaira(expense.amountKobo), valueColor: colors.danger, isBold: true),
                const SizedBox(height: 10),
                if (!expense.voided && expense.paidKobo > 0) ...[
                  _DetailRow(label: 'Paid out', value: formatNaira(expense.paidKobo), valueColor: colors.mint),
                  const SizedBox(height: 10),
                ],
                if (!expense.voided && expense.payableKobo > 0) ...[
                  _DetailRow(label: 'Still payable', value: formatNaira(expense.payableKobo), valueColor: colors.warning),
                  const SizedBox(height: 10),
                ],
                _DetailRow(label: 'Transaction Date', value: expense.expenseDate),
                if (expense.evidenceReference.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  _DetailRow(label: 'Evidence', value: expense.evidenceReference),
                ],
                if (expense.notes != null && expense.notes!.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  _DetailRow(label: 'Notes / Reference', value: expense.notes!),
                ],
                if (expense.createdAt != null) ...[
                  const SizedBox(height: 10),
                  _DetailRow(
                    label: 'Logged At',
                    value: DateFormat('MMM d, yyyy · HH:mm').format(expense.createdAt!.toLocal()),
                  ),
                ],

                if (canOperate && expense.voidedAt == null) ...[
                  const SizedBox(height: 24),
                  SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: colors.danger,
                        side: BorderSide(color: colors.danger.withValues(alpha: 0.5)),
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
                      ),
                      onPressed: () {
                        Navigator.of(sheetContext).pop();
                        _confirmVoid(context, expense);
                      },
                      icon: const Icon(Icons.delete_outline, size: 18),
                      label: const Text('VOID THIS EXPENSE', style: TextStyle(fontWeight: FontWeight.w700, letterSpacing: 1.1)),
                    ),
                  ),
                ],
              ],
            ),
          ),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;

    final expensesAsync = ref.watch(filteredExpensesProvider);
    final totals = ref.watch(expenseTotalsProvider);
    final selectedCategory = ref.watch(expenseFilterCategoryProvider);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.expenses),
        actions: [
          IconButton(
            tooltip: 'Search',
            icon: Icon(_searchOpen ? Icons.close : Icons.search),
            onPressed: () {
              setState(() {
                _searchOpen = !_searchOpen;
                if (!_searchOpen) {
                  _searchController.clear();
                  ref.read(expenseSearchQueryProvider.notifier).setQuery('');
                }
              });
            },
          ),
          if (canOperate)
            IconButton(
              key: const Key('add_expense_appbar'),
              tooltip: l10n.logExpense,
              icon: const Icon(Icons.add_circle_outline),
              onPressed: () => context.push('/expenses/create'),
            ),
        ],
      ),
      floatingActionButton: canOperate
          ? FloatingActionButton.extended(
              key: const Key('log_expense_fab'),
              onPressed: () => context.push('/expenses/create'),
              backgroundColor: colors.danger,
              foregroundColor: colors.voidBlack,
              icon: const Icon(Icons.add),
              label: Text(
                l10n.logExpense.toUpperCase(),
                style: const TextStyle(fontWeight: FontWeight.bold, letterSpacing: 1.1),
              ),
            )
          : null,
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(expensesProvider);
        },
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 80),
          children: [
            // Search Input if toggled
            if (_searchOpen) ...[
              TextField(
                controller: _searchController,
                autofocus: true,
                decoration: InputDecoration(
                  hintText: 'Search by title, category, or note…',
                  prefixIcon: const Icon(Icons.search, size: 20),
                  filled: true,
                  fillColor: colors.surfaceCard,
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.zero,
                    borderSide: BorderSide(color: colors.borderSubtle),
                  ),
                ),
                onChanged: (val) {
                  ref.read(expenseSearchQueryProvider.notifier).setQuery(val);
                },
              ),
              const SizedBox(height: 12),
            ],

            // Total Expenses Executive Banner
            PulseCard(
              padding: const EdgeInsets.all(18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      Text(
                        'ACCRUED OPEX',
                        style: Theme.of(context).textTheme.labelSmall?.copyWith(
                              letterSpacing: 1.2,
                              fontWeight: FontWeight.w700,
                              color: colors.silver,
                            ),
                      ),
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                        decoration: BoxDecoration(
                          color: colors.danger.withValues(alpha: 0.12),
                          borderRadius: BorderRadius.zero,
                          border: Border.all(color: colors.danger.withValues(alpha: 0.3)),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(Icons.trending_down, size: 14, color: colors.danger),
                            const SizedBox(width: 4),
                            Text(
                              'Outflow',
                              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                    fontWeight: FontWeight.w700,
                                    color: colors.danger,
                                  ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Text(
                    formatNaira(totals.accruedKobo),
                    key: const Key('total_expenses_text'),
                    style: Theme.of(context).textTheme.displaySmall?.copyWith(
                          color: colors.danger,
                          fontWeight: FontWeight.bold,
                        ),
                  ),
                  const SizedBox(height: 6),
                  Text(
                    'Expenses recognised when incurred, whether or not the cash has left the till.',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: colors.silver,
                          fontSize: 12,
                        ),
                  ),
                  const SizedBox(height: 14),
                  Row(
                    children: [
                      Expanded(
                        child: _OpexFigure(
                          label: 'Paid out',
                          value: formatNaira(totals.paidKobo),
                          valueColor: colors.mint,
                        ),
                      ),
                      Container(width: 1, height: 34, color: colors.borderSubtle),
                      const SizedBox(width: 14),
                      Expanded(
                        child: _OpexFigure(
                          label: 'Still payable',
                          value: formatNaira(totals.payableKobo),
                          valueColor: colors.warning,
                        ),
                      ),
                    ],
                  ),
                  if (totals.truncated) ...[
                    const SizedBox(height: 10),
                    Row(
                      children: [
                        Icon(Icons.info_outline, size: 13, color: colors.silver),
                        const SizedBox(width: 6),
                        Expanded(
                          child: Text(
                            'Totals cover the ${totals.count} most recent entries only. Use Finance for the period figure.',
                            style: Theme.of(context).textTheme.bodySmall?.copyWith(
                                  color: colors.silver,
                                  fontSize: 11,
                                ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
            const SizedBox(height: 14),

            // Horizontal Category Filter Chips
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  FilterChip(
                    label: const Text('All Categories'),
                    selected: selectedCategory == null,
                    onSelected: (_) {
                      ref.read(expenseFilterCategoryProvider.notifier).select(null);
                    },
                  ),
                  const SizedBox(width: 8),
                  for (final cat in ExpenseCategory.values) ...[
                    FilterChip(
                      avatar: Icon(cat.icon, size: 14, color: cat.accentColor),
                      label: Text(cat.label),
                      selected: selectedCategory == cat.value,
                      onSelected: (selected) {
                        ref.read(expenseFilterCategoryProvider.notifier).select(selected ? cat.value : null);
                      },
                    ),
                    const SizedBox(width: 8),
                  ],
                ],
              ),
            ),
            const SizedBox(height: 16),

            // Expenses List
            expensesAsync.when(
              loading: () => const Padding(
                padding: EdgeInsets.all(40),
                child: Center(child: CircularProgressIndicator()),
              ),
              error: (err, _) => Padding(
                padding: const EdgeInsets.all(24),
                child: Center(
                  child: Text(err is ApiFailure ? err.message : l10n.unexpected),
                ),
              ),
              data: (rows) {
                if (rows.isEmpty) {
                  return Padding(
                    padding: const EdgeInsets.only(top: 24),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        EmptyPane(
                          message: l10n.noExpenses,
                          icon: Icons.receipt_long_outlined,
                        ),
                        if (canOperate) ...[
                          const SizedBox(height: 16),
                          ElevatedButton.icon(
                            key: const Key('empty_log_expense_button'),
                            onPressed: () => context.push('/expenses/create'),
                            icon: const Icon(Icons.add),
                            label: Text(l10n.logExpense),
                          ),
                        ],
                      ],
                    ),
                  );
                }

                return Column(
                  children: [
                    for (final item in rows)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: _ExpenseTile(
                          expense: item,
                          onTap: () => _showExpenseDetails(context, item, canOperate),
                        ),
                      ),
                  ],
                );
              },
            ),
          ],
        ),
      ),
    );
  }
}

class _ExpenseTile extends StatelessWidget {
  const _ExpenseTile({required this.expense, required this.onTap});

  final ExpenseRecord expense;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final cat = ExpenseCategory.fromValue(expense.category);

    return PulseCard(
      padding: const EdgeInsets.all(14),
      onTap: onTap,
      child: Row(
        children: [
          Container(
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: cat.accentColor.withValues(alpha: 0.12),
              borderRadius: BorderRadius.zero,
              border: Border.all(color: cat.accentColor.withValues(alpha: 0.2)),
            ),
            child: Icon(cat.icon, size: 20, color: cat.accentColor),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Text(
                      cat.label.toUpperCase(),
                      style: TextStyle(
                        color: cat.accentColor,
                        fontSize: 10,
                        fontWeight: FontWeight.w700,
                        letterSpacing: 0.8,
                      ),
                    ),
                    const SizedBox(width: 6),
                    Text('•', style: TextStyle(color: colors.silver, fontSize: 10)),
                    const SizedBox(width: 6),
                    Text(
                      expense.expenseDate,
                      style: TextStyle(color: colors.silver, fontSize: 11),
                    ),
                  ],
                ),
                const SizedBox(height: 3),
                Text(
                  expense.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w600,
                        fontSize: 14,
                      ),
                ),
                if (expense.notes != null && expense.notes!.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    expense.notes!,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(fontSize: 11, color: colors.mutedForeground),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 8),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(
                expense.voided ? formatNaira(expense.amountKobo) : '-${formatNaira(expense.amountKobo)}',
                style: Theme.of(context).textTheme.titleSmall?.copyWith(
                      color: expense.voided ? colors.silver : colors.danger,
                      fontWeight: FontWeight.bold,
                      fontSize: 14,
                      decoration: expense.voided ? TextDecoration.lineThrough : null,
                    ),
              ),
              const SizedBox(height: 2),
              Text(
                _settlementLabel(expense),
                style: TextStyle(
                  fontSize: 10,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 0.6,
                  color: expense.voided
                      ? colors.silver
                      : expense.fullyPaid
                          ? colors.mint
                          : expense.paidKobo > 0
                              ? colors.warning
                              : colors.silver,
                ),
              ),
              const SizedBox(height: 2),
              Icon(Icons.chevron_right, size: 16, color: colors.silver),
            ],
          ),
        ],
      ),
    );
  }

  static String _settlementLabel(ExpenseRecord expense) {
    if (expense.voided) return 'VOIDED';
    if (expense.fullyPaid) return 'PAID';
    return expense.paidKobo > 0 ? 'PART-PAID' : 'UNPAID';
  }
}

class _OpexFigure extends StatelessWidget {
  const _OpexFigure({required this.label, required this.value, required this.valueColor});

  final String label;
  final String value;
  final Color valueColor;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label.toUpperCase(),
          style: Theme.of(context).textTheme.labelSmall?.copyWith(
                letterSpacing: 0.8,
                fontWeight: FontWeight.w700,
                color: colors.silver,
              ),
        ),
        const SizedBox(height: 3),
        Text(
          value,
          style: Theme.of(context).textTheme.titleMedium?.copyWith(
                fontWeight: FontWeight.w700,
                color: valueColor,
              ),
        ),
      ],
    );
  }
}

class _DetailRow extends StatelessWidget {
  const _DetailRow({
    required this.label,
    required this.value,
    this.valueColor,
    this.isBold = false,
  });

  final String label;
  final String value;
  final Color? valueColor;
  final bool isBold;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Text(
          label,
          style: Theme.of(context).textTheme.bodySmall?.copyWith(color: colors.silver),
        ),
        Text(
          value,
          style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: valueColor ?? colors.foreground,
                fontWeight: isBold ? FontWeight.bold : FontWeight.w600,
              ),
        ),
      ],
    );
  }
}
