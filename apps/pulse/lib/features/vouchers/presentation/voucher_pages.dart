import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/domain/phone.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_delivery.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_tall_card.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

final packagesProvider = FutureProvider<List<PackageRecord>>((ref) {
  return ref.watch(operateRepositoryProvider).packages();
});

enum VoucherPrintMode {
  thermal,
  a4,
  digital,
}

enum PlanCategory { all, hourly, daily, weekly, monthly }

PlanCategory categorizePlan(PackageRecord plan) {
  if (plan.durationSec <= 43200) return PlanCategory.hourly; // <= 12h
  if (plan.durationSec <= 172800) return PlanCategory.daily; // <= 48h
  if (plan.durationSec <= 1209600) return PlanCategory.weekly; // <= 14d
  return PlanCategory.monthly;
}

Color getCategoryColor(PlanCategory category, PulseColors colors) {
  switch (category) {
    case PlanCategory.hourly:
      return colors.brandSky;
    case PlanCategory.daily:
      return colors.brandTeal;
    case PlanCategory.weekly:
      return colors.warning;
    case PlanCategory.monthly:
      return colors.mint;
    case PlanCategory.all:
      return colors.cyan;
  }
}

IconData getCategoryIcon(PlanCategory category, PackageRecord plan) {
  final lower = plan.name.toLowerCase();
  if (lower.contains('weekend')) {
    return Icons.weekend_outlined;
  }
  switch (category) {
    case PlanCategory.hourly:
      return Icons.bolt_rounded;
    case PlanCategory.daily:
      return Icons.wb_sunny_outlined;
    case PlanCategory.weekly:
      return Icons.date_range_outlined;
    case PlanCategory.monthly:
      return Icons.all_inclusive_rounded;
    case PlanCategory.all:
      return Icons.wifi;
  }
}

String getCategoryLabel(PlanCategory category) {
  switch (category) {
    case PlanCategory.hourly:
      return 'HOURLY';
    case PlanCategory.daily:
      return 'DAILY';
    case PlanCategory.weekly:
      return 'WEEKLY';
    case PlanCategory.monthly:
      return 'MONTHLY';
    case PlanCategory.all:
      return 'ALL';
  }
}

String getPlanQuota(PackageRecord plan) {
  if (plan.dataBytes != null && plan.dataBytes! > 0) {
    return formatBytes(plan.dataBytes);
  }
  final match = RegExp(
    r'\(?(\d+\s*GB)\)?',
    caseSensitive: false,
  ).firstMatch(plan.name);
  if (match != null) {
    return match.group(1)!.toUpperCase();
  }
  if (plan.name.toLowerCase().contains('unlimited')) {
    return 'UNLIMITED';
  }
  return 'UNLIMITED';
}

class VouchersPage extends ConsumerStatefulWidget {
  const VouchersPage({super.key});

  @override
  ConsumerState<VouchersPage> createState() => _VouchersPageState();
}

class _VouchersPageState extends ConsumerState<VouchersPage> {
  final _searchController = TextEditingController();
  PlanCategory _selectedCategory = PlanCategory.all;
  String _searchQuery = '';

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _openIssueSheet(PackageRecord plan) async {
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (ctx) => _VoucherIssueSheet(plan: plan),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;
    final plans = ref.watch(packagesProvider);
    final colors = pulseColorsOf(context);

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.vouchers),
        actions: [
          if (canOperate)
            IconButton(
              icon: const Icon(Icons.add),
              tooltip: l10n.createPackage,
              onPressed: () => context.push('/packages/create'),
            ),
        ],
      ),
      body: plans.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: Text(error is ApiFailure ? error.message : l10n.unexpected),
        ),
        data: (rows) {
          if (!canOperate) {
            return EmptyPane(
              message: l10n.voucherRole,
              icon: Icons.confirmation_number_outlined,
            );
          }
          if (rows.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    EmptyPane(
                      message: l10n.noPackages,
                      icon: Icons.confirmation_number_outlined,
                    ),
                    const SizedBox(height: 16),
                    FilledButton.icon(
                      onPressed: () => context.push('/packages/create'),
                      icon: const Icon(Icons.add),
                      label: Text(l10n.createPackage),
                    ),
                  ],
                ),
              ),
            );
          }

          final filteredPlans = rows.where((plan) {
            if (_selectedCategory != PlanCategory.all &&
                categorizePlan(plan) != _selectedCategory) {
              return false;
            }
            if (_searchQuery.isNotEmpty) {
              final q = _searchQuery.toLowerCase();
              final nameMatch = plan.name.toLowerCase().contains(q);
              final quotaMatch = getPlanQuota(plan).toLowerCase().contains(q);
              final priceMatch = '${plan.priceKobo ~/ 100}'.contains(q);
              if (!nameMatch && !quotaMatch && !priceMatch) return false;
            }
            return true;
          }).toList();

          return ListView(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 32),
            children: [
              // ── 1. CONTEXT / HEADER NOTE ──
              Text(
                l10n.issueHelp,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: colors.silver,
                ),
              ),
              const SizedBox(height: 12),

              // ── 2. SEARCH & QUICK FILTER ──
              TextField(
                controller: _searchController,
                onChanged: (val) => setState(() => _searchQuery = val.trim()),
                decoration: InputDecoration(
                  hintText: 'Search plans by name, data, speed or price...',
                  hintStyle: TextStyle(
                    color: colors.silver.withValues(alpha: 0.8),
                    fontSize: 13,
                  ),
                  prefixIcon: Icon(
                    Icons.search,
                    size: 18,
                    color: colors.silver,
                  ),
                  suffixIcon: _searchQuery.isNotEmpty
                      ? IconButton(
                          icon: Icon(
                            Icons.close,
                            size: 16,
                            color: colors.silver,
                          ),
                          onPressed: () {
                            _searchController.clear();
                            setState(() => _searchQuery = '');
                          },
                        )
                      : null,
                  filled: true,
                  fillColor: colors.surfaceCard,
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 14,
                    vertical: 10,
                  ),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.zero,
                    borderSide: BorderSide(color: colors.borderSubtle),
                  ),
                  enabledBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.zero,
                    borderSide: BorderSide(color: colors.borderSubtle),
                  ),
                  focusedBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.zero,
                    borderSide: BorderSide(color: colors.cyan),
                  ),
                ),
              ),
              const SizedBox(height: 12),

              // ── 3. CATEGORY FILTER TABS ──
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    for (final cat in PlanCategory.values) ...[
                      () {
                        final count = cat == PlanCategory.all
                            ? rows.length
                            : rows
                                  .where((r) => categorizePlan(r) == cat)
                                  .length;
                        final isSelected = _selectedCategory == cat;
                        return Padding(
                          padding: const EdgeInsets.only(right: 8),
                          child: InkWell(
                            key: Key('voucher-cat-${cat.name}'),
                            borderRadius: BorderRadius.zero,
                            onTap: () =>
                                setState(() => _selectedCategory = cat),
                            child: Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 12,
                                vertical: 7,
                              ),
                              decoration: BoxDecoration(
                                color: isSelected
                                    ? colors.brandCobalt
                                    : colors.surfaceCard,
                                border: Border.all(
                                  color: isSelected
                                      ? colors.brandCobalt
                                      : colors.borderSubtle,
                                  width: 1,
                                ),
                                borderRadius: BorderRadius.zero,
                              ),
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Text(
                                    getCategoryLabel(cat),
                                    style: TextStyle(
                                      fontSize: 11,
                                      fontWeight: FontWeight.w700,
                                      letterSpacing: 0.8,
                                      color: isSelected
                                          ? colors.onBrand
                                          : colors.foreground,
                                    ),
                                  ),
                                  const SizedBox(width: 6),
                                  Container(
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 5,
                                      vertical: 1,
                                    ),
                                    decoration: BoxDecoration(
                                      color: isSelected
                                          ? colors.onBrand.withValues(
                                              alpha: 0.18,
                                            )
                                          : colors.surfaceHighlight,
                                      borderRadius: BorderRadius.zero,
                                    ),
                                    child: Text(
                                      '$count',
                                      style: TextStyle(
                                        fontSize: 9.5,
                                        fontWeight: FontWeight.w800,
                                        color: isSelected
                                            ? colors.onBrand
                                            : colors.silver,
                                      ),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        );
                      }(),
                    ],
                  ],
                ),
              ),
              const SizedBox(height: 16),

              // ── 4. PLAN CARDS HEADER ──
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'SELECT PLAN (${filteredPlans.length})',
                    style: Theme.of(context).textTheme.labelSmall?.copyWith(
                      color: colors.silver,
                      letterSpacing: 1.1,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                  Text(
                    'TAP TO CONFIGURE & PRINT',
                    style: TextStyle(
                      fontSize: 9.5,
                      fontWeight: FontWeight.w700,
                      letterSpacing: 0.8,
                      color: colors.cyan,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),

              // ── 5. PLAN LIST ──
              if (filteredPlans.isEmpty)
                Container(
                  padding: const EdgeInsets.symmetric(
                    vertical: 36,
                    horizontal: 16,
                  ),
                  decoration: BoxDecoration(
                    color: colors.surfaceCard,
                    borderRadius: BorderRadius.zero,
                    border: Border.all(color: colors.borderSubtle),
                  ),
                  alignment: Alignment.center,
                  child: Column(
                    children: [
                      Icon(Icons.search_off, size: 32, color: colors.silver),
                      const SizedBox(height: 8),
                      Text(
                        'No plans found matching your filter.',
                        style: TextStyle(color: colors.silver, fontSize: 13),
                      ),
                    ],
                  ),
                )
              else
                for (final plan in filteredPlans)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 10),
                    child: _PlanCard(
                      plan: plan,
                      onTap: () => _openIssueSheet(plan),
                    ),
                  ),
            ],
          );
        },
      ),
    );
  }
}

class _PlanCard extends StatelessWidget {
  const _PlanCard({
    required this.plan,
    required this.onTap,
  });

  final PackageRecord plan;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final category = categorizePlan(plan);
    final accent = getCategoryColor(category, colors);
    final icon = getCategoryIcon(category, plan);
    final quota = getPlanQuota(plan);
    final isUnlimited = quota.contains('UNLIMITED');

    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.zero,
        onTap: onTap,
        child: Container(
          decoration: BoxDecoration(
            color: colors.surfaceCard,
            borderRadius: BorderRadius.zero,
            border: Border.all(color: colors.borderSubtle),
          ),
          child: IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                // Left Brand Color Accent Stripe
                Container(
                  width: 4,
                  color: accent,
                ),
                // Card Details
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        // Badges Row
                        Row(
                          children: [
                            // Category Badge
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 2,
                              ),
                              decoration: BoxDecoration(
                                color: accent.withValues(alpha: 0.12),
                                border: Border.all(
                                  color: accent.withValues(alpha: 0.3),
                                ),
                                borderRadius: BorderRadius.zero,
                              ),
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Icon(icon, size: 11, color: accent),
                                  const SizedBox(width: 4),
                                  Text(
                                    getCategoryLabel(category),
                                    style: TextStyle(
                                      fontSize: 9.5,
                                      fontWeight: FontWeight.w800,
                                      letterSpacing: 0.8,
                                      color: accent,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            const SizedBox(width: 6),
                            // Data Quota Badge
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 2,
                              ),
                              decoration: BoxDecoration(
                                color: isUnlimited
                                    ? colors.mint.withValues(alpha: 0.12)
                                    : colors.cyan.withValues(alpha: 0.12),
                                border: Border.all(
                                  color: isUnlimited
                                      ? colors.mint.withValues(alpha: 0.3)
                                      : colors.cyan.withValues(alpha: 0.3),
                                ),
                                borderRadius: BorderRadius.zero,
                              ),
                              child: Text(
                                quota,
                                style: TextStyle(
                                  fontSize: 9.5,
                                  fontWeight: FontWeight.w800,
                                  letterSpacing: 0.6,
                                  color: isUnlimited
                                      ? colors.mint
                                      : colors.cyan,
                                ),
                              ),
                            ),
                            const SizedBox(width: 6),
                            // Speed / Rate limit Badge
                            if (plan.rateLimit.isNotEmpty)
                              Container(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 6,
                                  vertical: 2,
                                ),
                                decoration: BoxDecoration(
                                  color: colors.surfaceHighlight,
                                  borderRadius: BorderRadius.zero,
                                ),
                                child: Text(
                                  plan.rateLimit,
                                  style: TextStyle(
                                    fontSize: 9.5,
                                    fontWeight: FontWeight.w600,
                                    color: colors.silver,
                                  ),
                                ),
                              ),
                          ],
                        ),
                        const SizedBox(height: 8),

                        // Title & Pricing Row
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    plan.name,
                                    style: Theme.of(context)
                                        .textTheme
                                        .titleMedium
                                        ?.copyWith(
                                          fontWeight: FontWeight.w700,
                                          fontSize: 15,
                                        ),
                                  ),
                                  const SizedBox(height: 4),
                                  Row(
                                    children: [
                                      Icon(
                                        Icons.timer_outlined,
                                        size: 13,
                                        color: colors.silver,
                                      ),
                                      const SizedBox(width: 4),
                                      Text(
                                        planLength(plan.durationSec),
                                        style: Theme.of(context)
                                            .textTheme
                                            .bodySmall
                                            ?.copyWith(
                                              color: colors.silver,
                                            ),
                                      ),
                                      const SizedBox(width: 10),
                                      Icon(
                                        Icons.devices_outlined,
                                        size: 13,
                                        color: colors.silver,
                                      ),
                                      const SizedBox(width: 4),
                                      Text(
                                        deviceCountLabel(plan.sharedUsers),
                                        style: Theme.of(context)
                                            .textTheme
                                            .bodySmall
                                            ?.copyWith(
                                              color: colors.silver,
                                            ),
                                      ),
                                    ],
                                  ),
                                ],
                              ),
                            ),
                            const SizedBox(width: 10),
                            // Price & Action Button
                            Column(
                              crossAxisAlignment: CrossAxisAlignment.end,
                              children: [
                                Text(
                                  formatNaira(plan.priceKobo),
                                  style: TextStyle(
                                    fontSize: 17,
                                    fontWeight: FontWeight.w900,
                                    color: colors.foreground,
                                    fontFeatures: const [
                                      ui.FontFeature.tabularFigures(),
                                    ],
                                  ),
                                ),
                                const SizedBox(height: 6),
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 8,
                                    vertical: 4,
                                  ),
                                  decoration: BoxDecoration(
                                    color: colors.cyan.withValues(alpha: 0.12),
                                    border: Border.all(
                                      color: colors.cyan.withValues(alpha: 0.4),
                                    ),
                                    borderRadius: BorderRadius.zero,
                                  ),
                                  child: Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      Text(
                                        'ISSUE',
                                        style: TextStyle(
                                          fontSize: 10.5,
                                          fontWeight: FontWeight.w800,
                                          letterSpacing: 0.8,
                                          color: colors.cyan,
                                        ),
                                      ),
                                      const SizedBox(width: 3),
                                      Icon(
                                        Icons.arrow_forward,
                                        size: 11,
                                        color: colors.cyan,
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// ── COMPLETE MODAL FOR VOUCHER ISSUE & PRINTING WORKFLOW ──
class _VoucherIssueSheet extends ConsumerStatefulWidget {
  const _VoucherIssueSheet({required this.plan});

  final PackageRecord plan;

  @override
  ConsumerState<_VoucherIssueSheet> createState() => _VoucherIssueSheetState();
}

class _VoucherIssueSheetState extends ConsumerState<_VoucherIssueSheet> {
  final _quantityController = TextEditingController(text: '1');
  final _phoneController = TextEditingController();
  VoucherPrintMode _printMode = VoucherPrintMode.thermal;
  int _maxRedemptions = 1;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _quantityController.dispose();
    _phoneController.dispose();
    super.dispose();
  }

  int get _quantity => int.tryParse(_quantityController.text.trim()) ?? 1;
  int get _totalKobo => widget.plan.priceKobo * _quantity;

  void _setQuantity(int q) {
    final clamped = q.clamp(1, 50);
    setState(() {
      _quantityController.text = '$clamped';
      _error = null;
    });
  }

  void _setMaxRedemptions(int n) {
    setState(() {
      _maxRedemptions = n.clamp(1, 10000);
      _error = null;
    });
  }

  Future<void> _submitIssue() async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    final quantity = int.tryParse(_quantityController.text.trim()) ?? 0;
    if (quantity < 1 || quantity > 50) {
      setState(() => _error = l10n.badQuantity);
      return;
    }
    final typedPhone = _phoneController.text.trim();
    final phone = typedPhone.isEmpty ? '' : normalizePhone(typedPhone);
    if (quantity == 1 && typedPhone.isNotEmpty && phone.isEmpty) {
      setState(() => _error = l10n.badPhone);
      return;
    }

    setState(() {
      _busy = true;
      _error = null;
    });

    try {
      final issued = await ref
          .read(operateRepositoryProvider)
          .issueVouchers(
            packageId: widget.plan.id,
            planName: widget.plan.name,
            quantity: quantity,
            unitPriceKobo: widget.plan.priceKobo,
            maxRedemptions: _maxRedemptions,
          );
      final ticket = VoucherIssue(
        batchId: issued.batchId,
        planName: issued.planName,
        vouchers: issued.vouchers,
        phone: phone,
        durationSec: widget.plan.durationSec,
        sharedUsers: widget.plan.sharedUsers,
        maxRedemptions: _maxRedemptions,
      );

      if (!mounted) return;

      // Thermal and A4 hand over a PDF through the share sheet, which can
      // also save the file. Digital waits until the issued card is on screen.
      final orgName = switch (ref.read(sessionProvider)) {
        AuthReady(:final orgName) => orgName,
        _ => '',
      };
      if (_printMode == VoucherPrintMode.thermal) {
        try {
          await shareVoucherPdf(ticket, thermal: true, orgName: orgName);
        } on Object catch (_) {
          // Continue when the share sheet is dismissed or unavailable in tests.
        }
      } else if (_printMode == VoucherPrintMode.a4) {
        try {
          await shareVoucherPdf(ticket, thermal: false, orgName: orgName);
        } on Object catch (_) {
          // Continue when the share sheet is dismissed or unavailable in tests.
        }
      }

      if (!mounted) return;
      Navigator.of(context).pop(); // Dismiss bottom sheet modal

      await context.push(
        '/vouchers/issued',
        extra: ticket,
      );
    } on ApiFailure catch (error) {
      if (mounted) setState(() => _error = error.message);
    } on Object catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    final category = categorizePlan(widget.plan);
    final accent = getCategoryColor(category, colors);
    final quota = getPlanQuota(widget.plan);
    final quantity = _quantity;
    final total = _totalKobo;

    return Container(
      constraints: BoxConstraints(
        maxHeight: MediaQuery.of(context).size.height * 0.92,
      ),
      decoration: BoxDecoration(
        color: colors.voidBlack,
        borderRadius: BorderRadius.zero,
        border: Border.all(color: colors.borderSubtle, width: 1.2),
      ),
      child: SafeArea(
        child: SingleChildScrollView(
          padding: EdgeInsets.fromLTRB(
            20,
            12,
            20,
            MediaQuery.of(context).viewInsets.bottom + 20,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              // Drag Handle
              Center(
                child: Container(
                  width: 38,
                  height: 4,
                  decoration: BoxDecoration(
                    color: colors.silver.withValues(alpha: 0.35),
                    borderRadius: BorderRadius.zero,
                  ),
                ),
              ),
              const SizedBox(height: 12),

              // Title Bar
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Row(
                    children: [
                      Icon(
                        Icons.confirmation_number_outlined,
                        color: colors.cyan,
                        size: 20,
                      ),
                      const SizedBox(width: 8),
                      Text(
                        'ISSUE VOUCHER',
                        style: Theme.of(context).textTheme.titleMedium
                            ?.copyWith(
                              fontWeight: FontWeight.w800,
                              letterSpacing: 1.1,
                              color: colors.foreground,
                            ),
                      ),
                    ],
                  ),
                  IconButton(
                    icon: const Icon(Icons.close, size: 20),
                    tooltip: 'Close',
                    onPressed: () => Navigator.of(context).pop(),
                  ),
                ],
              ),
              const SizedBox(height: 12),

              // ── PLAN HERO SUMMARY CARD ──
              Container(
                decoration: BoxDecoration(
                  color: colors.surfaceCard,
                  borderRadius: BorderRadius.zero,
                  border: Border.all(color: colors.borderSubtle),
                ),
                child: IntrinsicHeight(
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Container(width: 4, color: accent),
                      Expanded(
                        child: Padding(
                          padding: const EdgeInsets.all(12),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Row(
                                mainAxisAlignment:
                                    MainAxisAlignment.spaceBetween,
                                children: [
                                  Text(
                                    widget.plan.name.toUpperCase(),
                                    style: const TextStyle(
                                      fontSize: 15,
                                      fontWeight: FontWeight.w800,
                                      letterSpacing: 0.5,
                                    ),
                                  ),
                                  Text(
                                    '${formatNaira(widget.plan.priceKobo)} / pass',
                                    style: TextStyle(
                                      fontSize: 14,
                                      fontWeight: FontWeight.w800,
                                      color: colors.mint,
                                    ),
                                  ),
                                ],
                              ),
                              const SizedBox(height: 8),
                              Wrap(
                                spacing: 6,
                                runSpacing: 4,
                                children: [
                                  _SpecChip(
                                    label: planLength(widget.plan.durationSec),
                                    icon: Icons.timer_outlined,
                                  ),
                                  _SpecChip(
                                    label: quota,
                                    icon: Icons.data_usage_outlined,
                                  ),
                                  _SpecChip(
                                    label: widget.plan.rateLimit,
                                    icon: Icons.speed_outlined,
                                  ),
                                  _SpecChip(
                                    label: deviceCountLabel(widget.plan.sharedUsers),
                                    icon: Icons.devices_outlined,
                                  ),
                                ],
                              ),
                            ],
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),

              // ── BATCH QUANTITY SELECTOR ──
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'BATCH QUANTITY',
                    style: Theme.of(context).textTheme.labelSmall?.copyWith(
                      color: colors.silver,
                      letterSpacing: 1.1,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                  Text(
                    '1 to 50 passes',
                    style: TextStyle(fontSize: 11, color: colors.silver),
                  ),
                ],
              ),
              const SizedBox(height: 8),

              // Quick Quantity Preset Chips
              Row(
                children: [
                  for (final q in [1, 5, 10, 20, 50]) ...[
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 2.5),
                        child: InkWell(
                          key: Key('voucher-qty-$q'),
                          borderRadius: BorderRadius.zero,
                          onTap: () => _setQuantity(q),
                          child: Container(
                            padding: const EdgeInsets.symmetric(vertical: 8),
                            decoration: BoxDecoration(
                              color: quantity == q
                                  ? colors.brandCobalt
                                  : colors.surfaceCard,
                              borderRadius: BorderRadius.zero,
                              border: Border.all(
                                color: quantity == q
                                    ? colors.brandCobalt
                                    : colors.borderSubtle,
                              ),
                            ),
                            alignment: Alignment.center,
                            child: Text(
                              '$q',
                              style: TextStyle(
                                color: quantity == q
                                    ? colors.onBrand
                                    : colors.foreground,
                                fontWeight: FontWeight.w800,
                                fontSize: 13,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ],
              ),
              const SizedBox(height: 8),

              // Quantity Stepper & Manual Entry
              Row(
                children: [
                  IconButton(
                    icon: Icon(Icons.remove_circle_outline, color: colors.cyan),
                    tooltip: 'Decrease quantity',
                    onPressed: () => _setQuantity(quantity - 1),
                  ),
                  Expanded(
                    child: TextField(
                      key: const Key('voucher-quantity'),
                      controller: _quantityController,
                      textAlign: TextAlign.center,
                      keyboardType: TextInputType.number,
                      style: const TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w800,
                        fontFeatures: [ui.FontFeature.tabularFigures()],
                      ),
                      decoration: InputDecoration(
                        isDense: true,
                        contentPadding: const EdgeInsets.symmetric(
                          vertical: 10,
                        ),
                        border: OutlineInputBorder(
                          borderRadius: BorderRadius.zero,
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                        enabledBorder: OutlineInputBorder(
                          borderRadius: BorderRadius.zero,
                          borderSide: BorderSide(color: colors.borderSubtle),
                        ),
                        focusedBorder: OutlineInputBorder(
                          borderRadius: BorderRadius.zero,
                          borderSide: BorderSide(color: colors.cyan),
                        ),
                      ),
                      onChanged: (_) => setState(() {}),
                    ),
                  ),
                  IconButton(
                    icon: Icon(Icons.add_circle_outline, color: colors.cyan),
                    tooltip: 'Increase quantity',
                    onPressed: () => _setQuantity(quantity + 1),
                  ),
                ],
              ),
              const SizedBox(height: 12),

              Text(
                'DEVICES THAT CAN USE THIS CODE',
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: colors.silver,
                  letterSpacing: 1.1,
                  fontWeight: FontWeight.w800,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Each device redeems the code once. Used count is redemptions_used.',
                style: TextStyle(fontSize: 11.5, color: colors.silver),
              ),
              const SizedBox(height: 8),
              Row(
                children: [
                  for (final n in [1, 2, 3, 5]) ...[
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 2.5),
                        child: InkWell(
                          key: Key('voucher-max-redemptions-$n'),
                          borderRadius: BorderRadius.zero,
                          onTap: () => _setMaxRedemptions(n),
                          child: Container(
                            padding: const EdgeInsets.symmetric(vertical: 8),
                            decoration: BoxDecoration(
                              color: _maxRedemptions == n
                                  ? colors.brandCobalt
                                  : colors.surfaceCard,
                              borderRadius: BorderRadius.zero,
                              border: Border.all(
                                color: _maxRedemptions == n
                                    ? colors.brandCobalt
                                    : colors.borderSubtle,
                              ),
                            ),
                            alignment: Alignment.center,
                            child: Text(
                              '$n',
                              style: TextStyle(
                                color: _maxRedemptions == n
                                    ? colors.onBrand
                                    : colors.foreground,
                                fontWeight: FontWeight.w800,
                                fontSize: 13,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ],
              ),
              const SizedBox(height: 12),

              // Total Calculation Banner
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 14,
                  vertical: 10,
                ),
                decoration: BoxDecoration(
                  color: colors.surfaceHighlight,
                  borderRadius: BorderRadius.zero,
                  border: Border.all(color: colors.mint.withValues(alpha: 0.3)),
                ),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'TOTAL AMOUNT DUE',
                          style: TextStyle(
                            fontSize: 10,
                            fontWeight: FontWeight.w800,
                            letterSpacing: 1.1,
                            color: colors.mint,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          '$quantity ${quantity == 1 ? 'voucher' : 'vouchers'} × ${formatNaira(widget.plan.priceKobo)}',
                          style: TextStyle(
                            fontSize: 11.5,
                            color: colors.silver,
                          ),
                        ),
                      ],
                    ),
                    Text(
                      formatNaira(total),
                      style: TextStyle(
                        fontSize: 20,
                        fontWeight: FontWeight.w900,
                        color: colors.mint,
                        fontFeatures: const [ui.FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 18),

              // ── SHARE & SAVE METHOD SELECTOR ──
              Text(
                'SHARE & SAVE',
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: colors.silver,
                  letterSpacing: 1.1,
                  fontWeight: FontWeight.w800,
                ),
              ),
              const SizedBox(height: 8),

              _PrintOptionTile(
                icon: Icons.receipt_long_outlined,
                title: 'Thermal Roll (58mm / 80mm POS)',
                badge: 'Counter Sales',
                selected: _printMode == VoucherPrintMode.thermal,
                onTap: () =>
                    setState(() => _printMode = VoucherPrintMode.thermal),
              ),
              const SizedBox(height: 6),
              _PrintOptionTile(
                icon: Icons.grid_on_outlined,
                title: 'A4 Voucher Sheet (24-up Grid)',
                badge: 'Office / Laser',
                selected: _printMode == VoucherPrintMode.a4,
                onTap: () => setState(() => _printMode = VoucherPrintMode.a4),
              ),
              const SizedBox(height: 6),
              _PrintOptionTile(
                icon: Icons.send_to_mobile_outlined,
                title: 'Digital Pass (No Print)',
                badge: 'Zero Waste',
                selected: _printMode == VoucherPrintMode.digital,
                onTap: () =>
                    setState(() => _printMode = VoucherPrintMode.digital),
              ),
              const SizedBox(height: 14),

              // ── CUSTOMER PHONE RECIPIENT (When Quantity == 1) ──
              if (quantity == 1) ...[
                Text(
                  'CUSTOMER PHONE (OPTIONAL FOR WHATSAPP)',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: colors.silver,
                    letterSpacing: 1.1,
                    fontWeight: FontWeight.w800,
                  ),
                ),
                const SizedBox(height: 6),
                TextField(
                  key: const Key('voucher-phone'),
                  controller: _phoneController,
                  keyboardType: TextInputType.phone,
                  decoration: InputDecoration(
                    labelText: 'Customer Phone (e.g. 08031234567)',
                    prefixIcon: const Icon(Icons.phone_outlined, size: 18),
                    isDense: true,
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.zero,
                      borderSide: BorderSide(color: colors.borderSubtle),
                    ),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.zero,
                      borderSide: BorderSide(color: colors.borderSubtle),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.zero,
                      borderSide: BorderSide(color: colors.cyan),
                    ),
                  ),
                ),
                const SizedBox(height: 14),
              ],

              // ── ERROR BANNER ──
              if (_error != null) ...[
                Container(
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: colors.danger.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.zero,
                    border: Border.all(
                      color: colors.danger.withValues(alpha: 0.3),
                    ),
                  ),
                  child: Text(
                    _error!,
                    style: TextStyle(
                      color: colors.danger,
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
                const SizedBox(height: 14),
              ],

              // ── ACTION BUTTON ──
              FilledButton.icon(
                onPressed: _busy ? null : _submitIssue,
                style: FilledButton.styleFrom(
                  minimumSize: const Size(double.infinity, 48),
                  shape: const RoundedRectangleBorder(
                    borderRadius: BorderRadius.zero,
                  ),
                ),
                icon: _busy
                    ? const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: Colors.white,
                        ),
                      )
                    : Icon(
                        _printMode == VoucherPrintMode.digital
                            ? Icons.send_rounded
                            : Icons.ios_share_outlined,
                        size: 18,
                      ),
                label: Text(
                  _busy
                      ? 'Generating vouchers...'
                      : _printMode == VoucherPrintMode.thermal
                      ? 'Issue & Share Thermal (${formatNaira(total)})'
                      : _printMode == VoucherPrintMode.a4
                      ? 'Issue & Share A4 (${formatNaira(total)})'
                      : 'Generate Digital Pass (${formatNaira(total)})',
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SpecChip extends StatelessWidget {
  const _SpecChip({required this.label, required this.icon});

  final String label;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: colors.surfaceHighlight,
        borderRadius: BorderRadius.zero,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 11, color: colors.silver),
          const SizedBox(width: 4),
          Text(
            label,
            style: TextStyle(
              fontSize: 10,
              fontWeight: FontWeight.w600,
              color: colors.foreground,
            ),
          ),
        ],
      ),
    );
  }
}

class _PrintOptionTile extends StatelessWidget {
  const _PrintOptionTile({
    required this.icon,
    required this.title,
    required this.badge,
    required this.selected,
    required this.onTap,
  });

  final IconData icon;
  final String title;
  final String badge;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.zero,
        onTap: onTap,
        child: Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: selected
                ? colors.cyan.withValues(alpha: 0.08)
                : colors.surfaceCard,
            borderRadius: BorderRadius.zero,
            border: Border.all(
              color: selected ? colors.cyan : colors.borderSubtle,
              width: selected ? 1.5 : 1,
            ),
          ),
          child: Row(
            children: [
              Container(
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(
                  color: (selected ? colors.cyan : colors.silver).withValues(
                    alpha: 0.12,
                  ),
                  borderRadius: BorderRadius.zero,
                ),
                child: Icon(
                  icon,
                  size: 20,
                  color: selected ? colors.cyan : colors.silver,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            title,
                            style: TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w700,
                              color: selected
                                  ? colors.foreground
                                  : colors.foreground,
                            ),
                          ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 5,
                            vertical: 1.5,
                          ),
                          decoration: BoxDecoration(
                            color: selected
                                ? colors.cyan.withValues(alpha: 0.15)
                                : colors.surfaceHighlight,
                            borderRadius: BorderRadius.zero,
                          ),
                          child: Text(
                            badge,
                            style: TextStyle(
                              fontSize: 9,
                              fontWeight: FontWeight.w700,
                              color: selected ? colors.cyan : colors.silver,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              Icon(
                selected ? Icons.radio_button_checked : Icons.radio_button_off,
                size: 18,
                color: selected
                    ? colors.cyan
                    : colors.silver.withValues(alpha: 0.6),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class VoucherIssuedPage extends ConsumerStatefulWidget {
  const VoucherIssuedPage({required this.issue, super.key});

  final VoucherIssue issue;

  @override
  ConsumerState<VoucherIssuedPage> createState() => _VoucherIssuedPageState();
}

class _VoucherIssuedPageState extends ConsumerState<VoucherIssuedPage> {
  final GlobalKey _cardKey = GlobalKey();
  String? _notice;

  String get _orgName {
    final auth = ref.watch(sessionProvider);
    return auth is AuthReady ? auth.orgName : '';
  }

  Future<void> _run(Future<void> Function() action, {String? done}) async {
    try {
      await action();
      if (mounted && done != null) setState(() => _notice = done);
    } on Object catch (error) {
      if (mounted) setState(() => _notice = error.toString());
    }
  }

  Future<void> _shareCardImage(IssuedVoucher single, String text) async {
    try {
      final bytes = await captureCardPng(_cardKey);
      await _run(() => shareVoucherImage(bytes, text: text));
    } on Object catch (error) {
      if (mounted) setState(() => _notice = 'Card image: $error');
    }
  }

  /// WhatsApp receives the voucher as a PNG. A single pass uses the on-screen
  /// card. A batch has no card, so the sheet is rendered to PNG pages.
  Future<void> _shareWhatsAppImage({String? caption}) async {
    final issue = widget.issue;
    if (issue.vouchers.length == 1) {
      final single = issue.vouchers.first;
      final message =
          caption ??
          formatTicketMessage(
            planName: issue.planName,
            voucher: single,
            durationSec: issue.durationSec,
            sharedUsers: issue.sharedUsers,
            maxRedemptions: issue.maxRedemptions,
            orgName: _orgName,
          );
      await _shareCardImage(single, message);
      return;
    }
    await _run(
      () => shareVoucherSheetImages(
        issue,
        orgName: _orgName,
        text:
            caption ??
            voucherText(planName: issue.planName, vouchers: issue.vouchers),
      ),
    );
  }

  Future<void> _showSendToPhoneSheet(
    BuildContext context,
    IssuedVoucher single,
  ) async {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final phone = widget.issue.phone;
    final ticketText = formatTicketMessage(
      planName: widget.issue.planName,
      voucher: single,
      durationSec: widget.issue.durationSec,
      sharedUsers: widget.issue.sharedUsers,
      maxRedemptions: widget.issue.maxRedemptions,
      orgName: _orgName,
    );

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: colors.surfaceCard,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.zero,
      ),
      builder: (ctx) {
        return Padding(
          padding: EdgeInsets.fromLTRB(
            20,
            20,
            20,
            MediaQuery.of(ctx).viewInsets.bottom + 24,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'SEND TO PHONE NUMBER',
                    style: Theme.of(ctx).textTheme.labelLarge?.copyWith(
                      color: colors.cyan,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 1.1,
                    ),
                  ),
                  IconButton(
                    icon: const Icon(Icons.close, size: 20),
                    onPressed: () => Navigator.of(ctx).pop(),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              Text(
                'WhatsApp sends the card image. Choose WhatsApp and the customer in the share sheet. Telegram stays text.',
                style: Theme.of(
                  ctx,
                ).textTheme.bodySmall?.copyWith(color: colors.silver),
              ),
              if (phone.isNotEmpty) ...[
                const SizedBox(height: 16),
                Text(
                  phone,
                  style: Theme.of(ctx).textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w800,
                  ),
                ),
              ],
              const SizedBox(height: 18),
              FilledButton.icon(
                onPressed: () async {
                  Navigator.of(ctx).pop();
                  await _shareWhatsAppImage(caption: ticketText);
                },
                icon: const Icon(Icons.image_outlined, size: 18),
                label: Text(l10n.whatsapp),
              ),
              const SizedBox(height: 10),
              OutlinedButton.icon(
                onPressed: () async {
                  Navigator.of(ctx).pop();
                  await _shareCardImage(single, ticketText);
                },
                icon: const Icon(Icons.image_outlined, size: 18),
                label: const Text('Share Card Image'),
              ),
              const SizedBox(height: 10),
              OutlinedButton.icon(
                onPressed: () async {
                  Navigator.of(ctx).pop();
                  final uri = telegramUri(ticketText);
                  await _run(() => openVoucherLink(uri));
                },
                icon: const Icon(Icons.send_outlined, size: 18),
                label: Text(l10n.telegram),
              ),
            ],
          ),
        );
      },
    );
  }

  Future<void> _showPrintOptionsSheet(BuildContext context) async {
    final colors = pulseColorsOf(context);
    await showModalBottomSheet<void>(
      context: context,
      backgroundColor: colors.surfaceCard,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
      builder: (ctx) {
        return Padding(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'SHARE OR SAVE',
                style: Theme.of(ctx).textTheme.titleSmall?.copyWith(
                  color: colors.cyan,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                ),
              ),
              const SizedBox(height: 8),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: Container(
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: colors.surfaceHighlight,
                    borderRadius: BorderRadius.zero,
                  ),
                  child: Icon(Icons.receipt_long_outlined, color: colors.cyan),
                ),
                title: const Text(
                  'Thermal Roll (58mm / 80mm POS)',
                  style: TextStyle(fontWeight: FontWeight.w700),
                ),
                onTap: () {
                  Navigator.of(ctx).pop();
                  _run(
                    () => shareVoucherPdf(
                      widget.issue,
                      thermal: true,
                      orgName: _orgName,
                    ),
                  );
                },
              ),
              const Divider(),
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: Container(
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: colors.surfaceHighlight,
                    borderRadius: BorderRadius.zero,
                  ),
                  child: Icon(Icons.grid_on_outlined, color: colors.cyan),
                ),
                title: const Text(
                  'A4 Voucher Sheet (24-up Grid)',
                  style: TextStyle(fontWeight: FontWeight.w700),
                ),
                onTap: () {
                  Navigator.of(ctx).pop();
                  _run(
                    () => shareVoucherPdf(
                      widget.issue,
                      thermal: false,
                      orgName: _orgName,
                    ),
                  );
                },
              ),
            ],
          ),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final issue = widget.issue;
    final text = voucherText(
      planName: issue.planName,
      vouchers: issue.vouchers,
    );
    final single = issue.vouchers.length == 1 ? issue.vouchers.first : null;

    return Scaffold(
      appBar: AppBar(title: Text(l10n.vouchers)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        children: [
          Text(l10n.codesOnce, style: Theme.of(context).textTheme.bodyMedium),
          const SizedBox(height: 16),
          if (single != null) ...[
            Center(
              child: RepaintBoundary(
                key: _cardKey,
                child: VoucherTallCard(
                  voucher: single,
                  planName: issue.planName,
                  durationSec: issue.durationSec,
                  sharedUsers: issue.sharedUsers,
                  maxRedemptions: issue.maxRedemptions,
                  orgName: _orgName,
                  portalBaseUrl: 'https://connect.syntropy.com.ng',
                  onCopy: () {
                    if (mounted) setState(() => _notice = l10n.copied);
                  },
                ),
              ),
            ),
          ] else ...[
            PulseCard(
              padding: const EdgeInsets.all(20),
              borderColor: colors.cyan.withValues(alpha: 0.4),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    '${issue.planName.toUpperCase()} · ${issue.vouchers.length} VOUCHERS',
                    style: Theme.of(context).textTheme.labelSmall?.copyWith(
                      color: colors.cyan,
                      letterSpacing: 1.1,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(height: 12),
                  for (final voucher in issue.vouchers)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: colors.surfaceHighlight,
                          borderRadius: BorderRadius.zero,
                          border: Border.all(color: colors.borderSubtle),
                        ),
                        child: Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            SelectableText(
                              voucher.code,
                              style: Theme.of(context).textTheme.headlineMedium
                                  ?.copyWith(
                                    fontSize: 18,
                                    fontFamily: 'monospace',
                                  ),
                            ),
                            Text(
                              formatNaira(voucher.priceKobo),
                              style: Theme.of(context).textTheme.bodyMedium,
                            ),
                          ],
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ],
          if (_notice != null) ...[
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: colors.mint.withValues(alpha: 0.12),
                borderRadius: BorderRadius.zero,
                border: Border.all(color: colors.mint.withValues(alpha: 0.3)),
              ),
              child: Text(
                _notice!,
                style: Theme.of(
                  context,
                ).textTheme.bodyMedium?.copyWith(color: colors.mint),
              ),
            ),
          ],
          const SizedBox(height: 24),
          if (single != null) ...[
            FilledButton.icon(
              onPressed: () => _showSendToPhoneSheet(context, single),
              icon: const Icon(Icons.send_rounded, size: 18),
              label: const Text('Send to Phone Number'),
            ),
            const SizedBox(height: 10),
            OutlinedButton.icon(
              onPressed: () => _shareCardImage(single, text),
              icon: const Icon(Icons.image_outlined, size: 18),
              label: const Text('Share Card Image'),
            ),
            const SizedBox(height: 10),
          ],
          FilledButton.icon(
            onPressed: _shareWhatsAppImage,
            icon: const Icon(Icons.image_outlined, size: 18),
            label: Text(l10n.whatsapp),
          ),
          const SizedBox(height: 10),
          OutlinedButton.icon(
            onPressed: () => _run(() => openVoucherLink(telegramUri(text))),
            icon: const Icon(Icons.send_outlined, size: 18),
            label: Text(l10n.telegram),
          ),
          const SizedBox(height: 10),
          OutlinedButton.icon(
            onPressed: () => _showPrintOptionsSheet(context),
            icon: const Icon(Icons.ios_share_outlined, size: 18),
            label: const Text('Share or save'),
          ),
          const SizedBox(height: 10),
          Row(
            children: [
              Expanded(
                child: TextButton.icon(
                  onPressed: () => _run(() => shareVoucherText(text)),
                  icon: const Icon(Icons.share_outlined, size: 18),
                  label: Text(l10n.share),
                ),
              ),
              Expanded(
                child: TextButton.icon(
                  onPressed: () =>
                      _run(() => copyVoucherText(text), done: l10n.copied),
                  icon: const Icon(Icons.copy_outlined, size: 18),
                  label: const Text('Copy'),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
