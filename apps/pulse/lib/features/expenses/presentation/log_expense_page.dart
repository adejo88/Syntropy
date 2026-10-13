import 'dart:convert';
import 'dart:math';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/features/expenses/domain/expense_category.dart';
import 'package:syntropy_pulse/features/expenses/presentation/expenses_providers.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

class LogExpensePage extends ConsumerStatefulWidget {
  const LogExpensePage({super.key});

  @override
  ConsumerState<LogExpensePage> createState() => _LogExpensePageState();
}

class _LogExpensePageState extends ConsumerState<LogExpensePage> {
  final _formKey = GlobalKey<FormState>();
  final _titleController = TextEditingController();
  final _amountController = TextEditingController();
  final _notesController = TextEditingController();
  final _evidenceController = TextEditingController();
  late String _requestKey;
  String? _requestPayload;

  ExpenseCategory _category = ExpenseCategory.bandwidthTransit;
  late DateTime _selectedDate = DateTime.now();
  bool _busy = false;
  String? _error;

  static const List<int> _quickAmounts = [5000, 10000, 20000, 50000, 100000, 250000];

  static const List<({String title, ExpenseCategory category})> _suggestions = [
    (title: 'Diesel Fuel (100L)', category: ExpenseCategory.electricityFuel),
    (title: 'Main Fiber Transit', category: ExpenseCategory.bandwidthTransit),
    (title: 'Site Mast Co-location Rent', category: ExpenseCategory.towerRent),
    (title: 'MikroTik Cloud Router Spares', category: ExpenseCategory.hardware),
    (title: 'Field Technician Wages', category: ExpenseCategory.staffSalary),
  ];

  @override
  void dispose() {
    _titleController.dispose();
    _amountController.dispose();
    _notesController.dispose();
    _evidenceController.dispose();
    super.dispose();
  }

  void _addQuickAmount(int naira) {
    HapticFeedback.selectionClick();
    final input = _amountController.text.replaceAll(',', '').trim();
    if (input.isNotEmpty && !RegExp(r'^\d+(\.\d{1,2})?$').hasMatch(input)) return;
    final parts = (input.isEmpty ? '0' : input).split('.');
    final whole = BigInt.parse(parts[0]) + BigInt.from(naira);
    _amountController.text = '$whole${parts.length > 1 ? '.${parts[1]}' : ''}';
  }

  void _applySuggestion(String title, ExpenseCategory category) {
    HapticFeedback.selectionClick();
    _titleController.text = title;
    setState(() => _category = category);
  }

  Future<void> _pickDate() async {
    await HapticFeedback.selectionClick();
    if (!mounted) return;
    final picked = await showDatePicker(
      context: context,
      initialDate: _selectedDate,
      firstDate: DateTime(2024),
      lastDate: DateTime.now().add(const Duration(days: 30)),
    );
    if (picked != null) {
      setState(() => _selectedDate = picked);
    }
  }

  Future<void> _submit() async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    if (!_formKey.currentState!.validate()) {
      setState(() => _error = l10n.fillRequiredFields);
      return;
    }

    final input = _amountController.text.replaceAll(',', '').trim();
    if (!RegExp(r'^\d+(\.\d{1,2})?$').hasMatch(input)) {
      setState(() => _error = 'Enter an amount with at most two decimal places');
      return;
    }
    final parts = input.split('.');
    final value = BigInt.parse(parts[0]) * BigInt.from(100) +
        BigInt.parse((parts.length > 1 ? parts[1] : '').padRight(2, '0'));
    if (value <= BigInt.zero || value > BigInt.from(9000000000000)) {
      setState(() => _error = 'Amount must be positive and no more than ₦90 billion');
      return;
    }
    final amountKobo = value.toInt();
    final dateString = DateFormat('yyyy-MM-dd').format(_selectedDate);

    final payload = jsonEncode([_category.value, _titleController.text.trim(), amountKobo,
      dateString, _notesController.text.trim(), _evidenceController.text.trim()]);
    if (_requestPayload != payload) {
      _requestPayload = payload;
      final random = Random.secure();
      _requestKey = List.generate(24, (_) => random.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
    }
    setState(() {
      _busy = true;
      _error = null;
    });

    try {
      await ref.read(operateRepositoryProvider).createExpense(
            category: _category.value,
            title: _titleController.text.trim(),
            amountKobo: amountKobo,
            expenseDate: dateString,
            evidenceReference: _evidenceController.text.trim(),
            idempotencyKey: _requestKey,
            notes: _notesController.text.trim().isEmpty ? null : _notesController.text.trim(),
          );

      await HapticFeedback.heavyImpact();
      ref.invalidate(expensesProvider);

      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Row(
              children: [
                const Icon(Icons.check_circle_outline, color: Colors.white, size: 20),
                const SizedBox(width: 8),
                Expanded(child: Text(l10n.expenseRecorded)),
              ],
            ),
            backgroundColor: pulseColorsOf(context).mint,
          ),
        );
        context.pop();
      }
    } on Object catch (e) {
      setState(() {
        _error = e is ApiFailure ? e.message : l10n.unexpected;
      });
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.logExpense),
      ),
      body: SafeArea(
        child: Column(
          children: [
            Expanded(
              child: Form(
                key: _formKey,
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
                  children: [
                    // Header card
                    PulseCard(
                      padding: const EdgeInsets.all(16),
                      child: Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(10),
                            decoration: BoxDecoration(
                              color: colors.danger.withValues(alpha: 0.12),
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: Icon(Icons.receipt_long_outlined, size: 24, color: colors.danger),
                          ),
                          const SizedBox(width: 14),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  'OPERATIONAL EXPENDITURE',
                                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                        color: colors.silver,
                                        letterSpacing: 1.1,
                                        fontWeight: FontWeight.w700,
                                      ),
                                ),
                                const SizedBox(height: 2),
                                Text(
                                  'Record OPEX to track accurate net P&L',
                                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                                        color: colors.mutedForeground,
                                        fontSize: 12,
                                      ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 18),

                    if (_error != null) ...[
                      Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: colors.danger.withValues(alpha: 0.12),
                          borderRadius: BorderRadius.circular(8),
                          border: Border.all(color: colors.danger.withValues(alpha: 0.4)),
                        ),
                        child: Row(
                          children: [
                            Icon(Icons.error_outline, size: 18, color: colors.danger),
                            const SizedBox(width: 8),
                            Expanded(child: Text(_error!, style: TextStyle(color: colors.danger, fontSize: 13))),
                          ],
                        ),
                      ),
                      const SizedBox(height: 16),
                    ],

                    // Category Selector
                    Text(
                      'EXPENSE CATEGORY',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            color: colors.silver,
                            letterSpacing: 1.1,
                            fontWeight: FontWeight.w700,
                          ),
                    ),
                    const SizedBox(height: 8),
                    GridView.count(
                      crossAxisCount: 2,
                      mainAxisSpacing: 8,
                      crossAxisSpacing: 8,
                      childAspectRatio: 2.1,
                      shrinkWrap: true,
                      physics: const NeverScrollableScrollPhysics(),
                      children: ExpenseCategory.values.map((cat) {
                        final selected = _category == cat;
                        return InkWell(
                          onTap: () {
                            HapticFeedback.selectionClick();
                            setState(() => _category = cat);
                          },
                          borderRadius: BorderRadius.circular(8),
                          child: Container(
                            padding: const EdgeInsets.all(10),
                            decoration: BoxDecoration(
                              color: selected
                                  ? cat.accentColor.withValues(alpha: 0.12)
                                  : colors.surfaceCard,
                              borderRadius: BorderRadius.circular(8),
                              border: Border.all(
                                color: selected ? cat.accentColor : colors.borderSubtle,
                                width: selected ? 1.5 : 1.0,
                              ),
                            ),
                            child: Row(
                              children: [
                                Container(
                                  padding: const EdgeInsets.all(6),
                                  decoration: BoxDecoration(
                                    color: cat.accentColor.withValues(alpha: 0.15),
                                    shape: BoxShape.circle,
                                  ),
                                  child: Icon(cat.icon, size: 16, color: cat.accentColor),
                                ),
                                const SizedBox(width: 8),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    mainAxisAlignment: MainAxisAlignment.center,
                                    children: [
                                      Text(
                                        cat.label,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: Theme.of(context).textTheme.titleSmall?.copyWith(
                                              fontSize: 12,
                                              fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
                                              color: selected ? colors.foreground : colors.mutedForeground,
                                            ),
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                            ),
                          ),
                        );
                      }).toList(),
                    ),
                    const SizedBox(height: 20),

                    // Title / Description
                    Text(
                      'TITLE / DESCRIPTION',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            color: colors.silver,
                            letterSpacing: 1.1,
                            fontWeight: FontWeight.w700,
                          ),
                    ),
                    const SizedBox(height: 6),
                    TextFormField(
                      key: const Key('expense_title'),
                      controller: _titleController,
                      decoration: InputDecoration(
                        hintText: 'e.g. Main Fiber Transit, Diesel for Generator',
                        prefixIcon: const Icon(Icons.description_outlined, size: 20),
                        filled: true,
                        fillColor: colors.surfaceCard,
                        border: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(8),
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                        enabledBorder: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(8),
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                      ),
                      validator: (value) {
                        if (value == null || value.trim().length < 2) {
                          return 'Description must be at least 2 characters';
                        }
                        return null;
                      },
                    ),
                    const SizedBox(height: 8),

                    // Suggestions row
                    SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: Row(
                        children: _suggestions.map((s) {
                          return Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ActionChip(
                              label: Text(s.title, style: const TextStyle(fontSize: 11)),
                              avatar: Icon(s.category.icon, size: 13, color: s.category.accentColor),
                              backgroundColor: colors.surfaceHighlight,
                              side: BorderSide(color: colors.borderSubtle),
                              padding: const EdgeInsets.symmetric(horizontal: 4),
                              onPressed: () => _applySuggestion(s.title, s.category),
                            ),
                          );
                        }).toList(),
                      ),
                    ),
                    const SizedBox(height: 18),

                    // Amount input
                    Text(
                      'AMOUNT (NGN ₦)',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            color: colors.silver,
                            letterSpacing: 1.1,
                            fontWeight: FontWeight.w700,
                          ),
                    ),
                    const SizedBox(height: 6),
                    TextFormField(
                      key: const Key('expense_amount'),
                      controller: _amountController,
                      keyboardType: const TextInputType.numberWithOptions(decimal: true),
                      inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'^\d*\.?\d{0,2}'))],
                      style: Theme.of(context).textTheme.titleLarge?.copyWith(fontWeight: FontWeight.w700),
                      decoration: InputDecoration(
                        prefixIcon: const Padding(
                          padding: EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                          child: Text(
                            '₦',
                            style: TextStyle(fontSize: 22, fontWeight: FontWeight.bold),
                          ),
                        ),
                        prefixIconConstraints: const BoxConstraints(minWidth: 0, minHeight: 0),
                        hintText: '0.00',
                        filled: true,
                        fillColor: colors.surfaceCard,
                        border: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(8),
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                        enabledBorder: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(8),
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                      ),
                      validator: (value) {
                        if (value == null || value.trim().isEmpty) return 'Please enter an amount';
                        final num = double.tryParse(value.replaceAll(',', '').trim());
                        if (num == null || num <= 0) return 'Enter a valid amount';
                        return null;
                      },
                    ),
                    const SizedBox(height: 8),

                    // Quick Amounts
                    SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: Row(
                        children: _quickAmounts.map((amt) {
                          final label = amt >= 1000 ? '+₦${amt ~/ 1000}k' : '+₦$amt';
                          return Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ActionChip(
                              label: Text(label, style: const TextStyle(fontSize: 11, fontWeight: FontWeight.w600)),
                              backgroundColor: colors.surfaceHighlight,
                              side: BorderSide(color: colors.borderSubtle),
                              padding: const EdgeInsets.symmetric(horizontal: 6),
                              onPressed: () => _addQuickAmount(amt),
                            ),
                          );
                        }).toList(),
                      ),
                    ),
                    const SizedBox(height: 18),

                    // Date & Notes in a 2-part grid
                    Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                'TRANSACTION DATE',
                                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                                      color: colors.silver,
                                      letterSpacing: 1.1,
                                      fontWeight: FontWeight.w700,
                                    ),
                              ),
                              const SizedBox(height: 6),
                              InkWell(
                                onTap: _pickDate,
                                borderRadius: BorderRadius.circular(8),
                                child: Container(
                                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 14),
                                  decoration: BoxDecoration(
                                    color: colors.surfaceCard,
                                    borderRadius: BorderRadius.circular(8),
                                    border: Border.all(color: colors.borderSubtle),
                                  ),
                                  child: Row(
                                    children: [
                                      Icon(Icons.calendar_today_outlined, size: 16, color: colors.cyan),
                                      const SizedBox(width: 8),
                                      Expanded(
                                        child: Text(
                                          DateFormat('MMM d, yyyy').format(_selectedDate),
                                          style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                                                fontWeight: FontWeight.w600,
                                              ),
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 18),

                    TextFormField(
                      key: const Key('expense_evidence'),
                      controller: _evidenceController,
                      decoration: const InputDecoration(labelText: 'Invoice or receipt reference'),
                      maxLength: 1000,
                      validator: (value) => value == null || value.trim().length < 3
                          ? 'Enter an invoice or receipt reference' : null,
                    ),
                    const SizedBox(height: 18),
                    // Notes
                    Text(
                      'NOTES (OPTIONAL)',
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                            color: colors.silver,
                            letterSpacing: 1.1,
                            fontWeight: FontWeight.w700,
                          ),
                    ),
                    const SizedBox(height: 6),
                    TextFormField(
                      key: const Key('expense_notes'),
                      controller: _notesController,
                      decoration: InputDecoration(
                        hintText: 'Vendor, invoice reference, payment voucher #',
                        prefixIcon: const Icon(Icons.sticky_note_2_outlined, size: 20),
                        filled: true,
                        fillColor: colors.surfaceCard,
                        border: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(8),
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                        enabledBorder: OutlineInputBorder(
                          borderRadius: BorderRadius.circular(8),
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),

            // Bottom Sticky Dock
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
              decoration: BoxDecoration(
                color: colors.surfaceCard,
                border: Border(top: BorderSide(color: colors.borderSubtle)),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: _busy ? null : () => context.pop(),
                      style: OutlinedButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 14),
                        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
                        side: BorderSide(color: colors.borderSubtle),
                      ),
                      child: Text(
                        'DISCARD',
                        style: TextStyle(color: colors.silver, fontWeight: FontWeight.w700, letterSpacing: 1.1),
                      ),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    flex: 2,
                    child: ElevatedButton(
                      key: const Key('save_expense_button'),
                      onPressed: _busy ? null : _submit,
                      style: ElevatedButton.styleFrom(
                        backgroundColor: colors.danger,
                        foregroundColor: Colors.white,
                        padding: const EdgeInsets.symmetric(vertical: 14),
                        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
                      ),
                      child: _busy
                          ? const SizedBox(
                              width: 20,
                              height: 20,
                              child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white),
                            )
                          : const Row(
                              mainAxisAlignment: MainAxisAlignment.center,
                              children: [
                                Icon(Icons.save_outlined, size: 18),
                                SizedBox(width: 8),
                                Text(
                                  'SAVE EXPENSE',
                                  style: TextStyle(fontWeight: FontWeight.bold, letterSpacing: 1.1),
                                ),
                              ],
                            ),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
