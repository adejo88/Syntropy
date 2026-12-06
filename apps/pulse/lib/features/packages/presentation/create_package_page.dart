import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:syntropy_pulse/app/brand_logo.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_pages.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

enum DurationUnit {
  minutes('Minute(s)', 60),
  hours('Hour(s)', 3600),
  days('Day(s)', 86400);

  const DurationUnit(this.label, this.secondsMultiplier);
  final String label;
  final int secondsMultiplier;
}

enum ByteUnit {
  kb('KB', 1024),
  mb('MB', 1024 * 1024),
  gb('GB', 1024 * 1024 * 1024);

  const ByteUnit(this.label, this.bytesMultiplier);
  final String label;
  final int bytesMultiplier;
}

class CreatePackagePage extends ConsumerStatefulWidget {
  const CreatePackagePage({super.key});

  @override
  ConsumerState<CreatePackagePage> createState() => _CreatePackagePageState();
}

class _CreatePackagePageState extends ConsumerState<CreatePackagePage> {
  final _formKey = GlobalKey<FormState>();
  final _scrollController = ScrollController();

  // Service & Identity
  String _serviceType = 'hotspot';
  final _nameController = TextEditingController();
  int _sharedUsers = 1;
  final _framedPoolController = TextEditingController();
  final _notesController = TextEditingController();

  // Step 2: Price & Duration
  final _priceController = TextEditingController(text: '500');
  final _durationController = TextEditingController(text: '1');
  DurationUnit _durationUnit = DurationUnit.hours;
  bool _isDataCapped = false;
  final _byteLimitController = TextEditingController(text: '2048');
  ByteUnit _byteUnit = ByteUnit.mb;
  final _validityController = TextEditingController();
  DurationUnit _validityUnit = DurationUnit.days;

  // Step 3: Speed Limits (MikroTik Rate)
  final _downloadController = TextEditingController(text: '5');
  final _uploadController = TextEditingController(text: '2');

  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _scrollController.dispose();
    _nameController.dispose();
    _framedPoolController.dispose();
    _notesController.dispose();
    _priceController.dispose();
    _durationController.dispose();
    _byteLimitController.dispose();
    _validityController.dispose();
    _downloadController.dispose();
    _uploadController.dispose();
    super.dispose();
  }

  // --- Calculations matching Next.js package.ts ---

  int _calculateDurationSec() {
    final value = double.tryParse(_durationController.text.trim()) ?? 1.0;
    return (value * _durationUnit.secondsMultiplier).round();
  }

  int? _calculateDataBytes() {
    if (!_isDataCapped) return null;
    final value = double.tryParse(_byteLimitController.text.trim());
    if (value == null || value <= 0) return null;
    return (value * _byteUnit.bytesMultiplier).round();
  }

  String _composeRateLimit() {
    final down = double.tryParse(_downloadController.text.trim()) ?? 5.0;
    final up = double.tryParse(_uploadController.text.trim()) ?? 2.0;
    final downStr = down % 1 == 0 ? '${down.toInt()}M' : '${down}M';
    final upStr = up % 1 == 0 ? '${up.toInt()}M' : '${up}M';
    return '$downStr/$upStr';
  }

  String get _radiusEnforcementSummary {
    final rate = _composeRateLimit();
    final dur = _durationController.text.trim().isEmpty ? '0' : _durationController.text.trim();
    final durStr = '$dur ${_durationUnit.label}';
    final quotaStr = _isDataCapped && _byteLimitController.text.trim().isNotEmpty
        ? '${_byteLimitController.text.trim()} ${_byteUnit.label} cap'
        : 'Unlimited data';
    final devs = '$_sharedUsers device${_sharedUsers > 1 ? "s" : ""}';
    return '$rate · $durStr session · $quotaStr · $devs';
  }

  void _applyPlanPreset({
    required String name,
    required String price,
    required String duration,
    required DurationUnit durationUnit,
    required bool capped,
    required String download,
    required String upload,
    String? capAmount,
    ByteUnit capUnit = ByteUnit.gb,
    int devices = 1,
  }) {
    setState(() {
      _nameController.text = name;
      _priceController.text = price;
      _durationController.text = duration;
      _durationUnit = durationUnit;
      _isDataCapped = capped;
      if (capAmount != null) {
        _byteLimitController.text = capAmount;
        _byteUnit = capUnit;
      }
      _downloadController.text = download;
      _uploadController.text = upload;
      _sharedUsers = devices;
    });
    HapticFeedback.selectionClick();
  }

  bool _validateForm() {
    setState(() => _error = null);
    final name = _nameController.text.trim();
    if (name.length < 2) {
      setState(() => _error = 'Package name must be at least 2 characters');
      return false;
    }
    final price = double.tryParse(_priceController.text.trim());
    if (price == null || price < 50) {
      setState(() => _error = 'Minimum price is ₦50');
      return false;
    }
    final duration = double.tryParse(_durationController.text.trim());
    if (duration == null || duration <= 0) {
      setState(() => _error = 'Please enter a valid session duration');
      return false;
    }
    if (_isDataCapped) {
      final cap = double.tryParse(_byteLimitController.text.trim());
      if (cap == null || cap <= 0) {
        setState(() => _error = 'Please enter a valid data cap limit');
        return false;
      }
    }
    final down = double.tryParse(_downloadController.text.trim());
    final up = double.tryParse(_uploadController.text.trim());
    if (down == null || down <= 0 || up == null || up <= 0) {
      setState(() => _error = 'Please enter valid download and upload speeds (Mbps)');
      return false;
    }
    return true;
  }

  Future<void> _submit() async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;

    if (!_validateForm()) {
      if (_scrollController.hasClients) {
        _scrollController.jumpTo(0);
      }
      return;
    }

    final priceNaira = double.tryParse(_priceController.text.trim()) ?? 0;
    if (priceNaira < 50) {
      setState(() => _error = l10n.invalidPrice);
      return;
    }

    final priceKobo = (priceNaira * 100).round();
    final durationSec = _calculateDurationSec();
    final dataBytes = _calculateDataBytes();
    final rateLimit = _composeRateLimit();
    final name = _nameController.text.trim();
    final framedPool = _serviceType == 'pppoe' ? _framedPoolController.text.trim() : null;

    setState(() {
      _busy = true;
      _error = null;
    });

    try {
      await ref.read(operateRepositoryProvider).createPackage(
            name: name,
            serviceType: _serviceType,
            priceKobo: priceKobo,
            durationSec: durationSec,
            dataBytes: dataBytes,
            rateLimit: rateLimit,
            sharedUsers: _sharedUsers,
            framedPool: framedPool,
          );

      await HapticFeedback.mediumImpact();
      ref.invalidate(packagesProvider);

      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            'Package created · $rateLimit · ${durationSec}s session${dataBytes != null ? " · capped" : " · unlimited"}',
          ),
        ),
      );
      context.pop();
    } on ApiFailure catch (error) {
      if (mounted) setState(() => _error = error.message);
    } on Object catch (_) {
      if (mounted) setState(() => _error = l10n.unexpected);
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
        title: Text(l10n.createPackage),
      ),
      body: Form(
        key: _formKey,
        child: Column(
          children: [
            if (_error != null)
              Container(
                margin: const EdgeInsets.fromLTRB(16, 12, 16, 0),
                padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                decoration: BoxDecoration(
                  color: colors.danger.withValues(alpha: 0.12),
                  borderRadius: BorderRadius.zero,
                  border: Border.all(color: colors.danger.withValues(alpha: 0.4)),
                ),
                child: Row(
                  children: [
                    Icon(Icons.error_outline, color: colors.danger, size: 18),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        _error!,
                        style: TextStyle(
                          color: colors.danger,
                          fontSize: 12.5,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                  ],
                ),
              ),

            // Flat SingleChildScrollView showing all form sections
            Expanded(
              child: SingleChildScrollView(
                controller: _scrollController,
                padding: const EdgeInsets.fromLTRB(16, 14, 16, 24),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _buildSectionIdentity(colors, l10n),
                    const SizedBox(height: 20),
                    _buildSectionPricing(colors, l10n),
                    const SizedBox(height: 20),
                    _buildSectionLimits(colors, l10n),
                  ],
                ),
              ),
            ),

            // Fixed Flat Bottom Action
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
              decoration: BoxDecoration(
                color: colors.surfaceCard,
                border: Border(top: BorderSide(color: colors.borderSubtle)),
              ),
              child: SafeArea(
                top: false,
                child: SizedBox(
                  height: 52,
                  width: double.infinity,
                  child: FilledButton(
                    key: const Key('create-package-submit'),
                    onPressed: _busy ? null : _submit,
                    style: FilledButton.styleFrom(
                      backgroundColor: colors.brandCobalt,
                      foregroundColor: colors.onBrand,
                      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
                    ),
                    child: _busy
                        ? SizedBox(
                            width: 22,
                            height: 22,
                            child: CircularProgressIndicator(
                              strokeWidth: 2.2,
                              color: colors.onBrand,
                            ),
                          )
                        : Row(
                            mainAxisAlignment: MainAxisAlignment.center,
                            children: [
                              const Icon(Icons.add_circle_outline, size: 18),
                              const SizedBox(width: 8),
                              Flexible(
                                child: Text(
                                  l10n.createPackage,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15),
                                ),
                              ),
                            ],
                          ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  // ─────────────────────────────────────────────────────────────
  // SERVICE & IDENTITY
  // ─────────────────────────────────────────────────────────────
  Widget _buildSectionIdentity(PulseColors colors, AppLocalizations l10n) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // Section Header
        _SectionHeaderBanner(
          icon: Icons.layers_outlined,
          title: 'Service & Plan Identity',
          subtitle: 'Select service model, give the plan a clear name, and configure device concurrency.',
          badgeColor: colors.cyan,
        ),

        const SizedBox(height: 14),

        // Service Type Selector
        PulseCard(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'SERVICE TYPE',
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.mutedForeground,
                ),
              ),
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: _ServiceCard(
                      title: 'Hotspot',
                      subtitle: 'Wi-Fi captive portal',
                      icon: Icons.wifi,
                      selected: _serviceType == 'hotspot',
                      onTap: () => setState(() => _serviceType = 'hotspot'),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: _ServiceCard(
                      title: 'PPPoE',
                      subtitle: 'Broadband subscribers',
                      icon: Icons.cable,
                      selected: _serviceType == 'pppoe',
                      onTap: () => setState(() => _serviceType = 'pppoe'),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Package Name (Obvious High-Impact Input)
        Container(
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: colors.surfaceCard,
            borderRadius: BorderRadius.zero,
            border: Border.all(color: colors.cyan.withValues(alpha: 0.6), width: 1.5),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'PACKAGE NAME *',
                    style: TextStyle(
                      fontSize: 11,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 1.2,
                      color: colors.cyan,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                    decoration: BoxDecoration(
                      color: colors.cyan.withValues(alpha: 0.15),
                      borderRadius: BorderRadius.zero,
                    ),
                    child: Text(
                      'REQUIRED',
                      style: TextStyle(fontSize: 8.5, fontWeight: FontWeight.w700, color: colors.cyan),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              Text(
                'Visible to customers on the captive portal and printed vouchers',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 12),
              TextFormField(
                key: const Key('package-name'),
                controller: _nameController,
                style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
                decoration: InputDecoration(
                  hintText: 'e.g. 2GB Daily, 1-Day Unlimited, 1 Hour Turbo',
                  prefixIcon: Icon(Icons.label_outline, color: colors.cyan),
                  suffixIcon: _nameController.text.isNotEmpty
                      ? IconButton(
                          icon: const Icon(Icons.clear, size: 18),
                          onPressed: () => setState(_nameController.clear),
                        )
                      : null,
                ),
                textInputAction: TextInputAction.next,
                onChanged: (_) => setState(() {}),
              ),
              const SizedBox(height: 12),

              // Popular Presets for Instant 1-Tap Fill
              Text(
                'POPULAR TEMPLATES',
                style: TextStyle(fontSize: 9.5, fontWeight: FontWeight.w700, letterSpacing: 0.8, color: colors.mutedForeground),
              ),
              const SizedBox(height: 6),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    _PresetChip(
                      label: '1-Day Unlimited',
                      price: '₦500',
                      onTap: () => _applyPlanPreset(
                        name: '1-Day Unlimited',
                        price: '500',
                        duration: '24',
                        durationUnit: DurationUnit.hours,
                        capped: false,
                        download: '5',
                        upload: '2',
                      ),
                    ),
                    _PresetChip(
                      label: '2GB Daily',
                      price: '₦300',
                      onTap: () => _applyPlanPreset(
                        name: '2GB Daily',
                        price: '300',
                        duration: '24',
                        durationUnit: DurationUnit.hours,
                        capped: true,
                        capAmount: '2',
                        capUnit: ByteUnit.gb,
                        download: '5',
                        upload: '2',
                      ),
                    ),
                    _PresetChip(
                      label: '1 Hour Turbo',
                      price: '₦100',
                      onTap: () => _applyPlanPreset(
                        name: '1 Hour Turbo',
                        price: '100',
                        duration: '1',
                        durationUnit: DurationUnit.hours,
                        capped: false,
                        download: '10',
                        upload: '5',
                      ),
                    ),
                    _PresetChip(
                      label: '7-Day Weekly',
                      price: '₦2,000',
                      onTap: () => _applyPlanPreset(
                        name: '7-Day Weekly Pass',
                        price: '2000',
                        duration: '7',
                        durationUnit: DurationUnit.days,
                        capped: false,
                        download: '10',
                        upload: '5',
                      ),
                    ),
                    _PresetChip(
                      label: '30-Day Monthly',
                      price: '₦7,500',
                      onTap: () => _applyPlanPreset(
                        name: '30-Day Monthly Unlimited',
                        price: '7500',
                        duration: '30',
                        durationUnit: DurationUnit.days,
                        capped: false,
                        download: '15',
                        upload: '10',
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Simultaneous devices (shared_users) — not seats on a voucher code
        PulseCard(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'SIMULTANEOUS DEVICES',
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.mutedForeground,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                '1 = this login cannot be shared. Raise only if several devices may stay online on the same grant.',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  for (final count in [1, 2, 3, 5])
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 3),
                        child: InkWell(
                          borderRadius: BorderRadius.zero,
                          onTap: () {
                            setState(() => _sharedUsers = count);
                            HapticFeedback.selectionClick();
                          },
                          child: Container(
                            padding: const EdgeInsets.symmetric(vertical: 10),
                            decoration: BoxDecoration(
                              color: _sharedUsers == count ? colors.cyan.withValues(alpha: 0.15) : colors.surfaceHighlight,
                              borderRadius: BorderRadius.zero,
                              border: Border.all(
                                color: _sharedUsers == count ? colors.cyan : colors.borderSubtle,
                                width: _sharedUsers == count ? 1.5 : 1,
                              ),
                            ),
                            alignment: Alignment.center,
                            child: Text(
                              count == 1 ? '1 Device' : '$count Devices',
                              style: TextStyle(
                                color: _sharedUsers == count ? colors.cyan : colors.foreground,
                                fontWeight: _sharedUsers == count ? FontWeight.w800 : FontWeight.w600,
                                fontSize: 12,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                ],
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Notes or Framed Pool
        if (_serviceType == 'pppoe')
          PulseCard(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'FRAMED IP POOL (PPPoE)',
                  style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w800, letterSpacing: 1.1, color: colors.mutedForeground),
                ),
                const SizedBox(height: 8),
                TextFormField(
                  controller: _framedPoolController,
                  decoration: const InputDecoration(
                    labelText: 'Pool Name',
                    hintText: 'e.g. pppoe-pool-1',
                    prefixIcon: Icon(Icons.dns_outlined),
                  ),
                ),
              ],
            ),
          )
        else
          PulseCard(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'INTERNAL NOTES (OPTIONAL)',
                  style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w800, letterSpacing: 1.1, color: colors.mutedForeground),
                ),
                const SizedBox(height: 8),
                TextFormField(
                  controller: _notesController,
                  decoration: const InputDecoration(
                    labelText: 'Notes',
                    hintText: 'Internal note or campaign tag (not shown to customer)',
                    prefixIcon: Icon(Icons.notes_outlined),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }

  // ─────────────────────────────────────────────────────────────
  // PRICING & DURATION
  // ─────────────────────────────────────────────────────────────
  Widget _buildSectionPricing(PulseColors colors, AppLocalizations l10n) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // Section Header
        _SectionHeaderBanner(
          icon: Icons.payments_outlined,
          title: 'Pricing & Session Duration',
          subtitle: 'Define voucher retail price, active session countdown, and optional data quota cap.',
          badgeColor: colors.cyan,
        ),

        const SizedBox(height: 14),

        // Hero Price Card (Very Obvious Input)
        Container(
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: colors.surfaceCard,
            borderRadius: BorderRadius.zero,
            border: Border.all(color: colors.cyan.withValues(alpha: 0.6), width: 1.5),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'PACKAGE RETAIL PRICE (NGN ₦) *',
                    style: TextStyle(
                      fontSize: 11,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 1.2,
                      color: colors.cyan,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                    decoration: BoxDecoration(
                      color: colors.cyan.withValues(alpha: 0.15),
                      borderRadius: BorderRadius.zero,
                    ),
                    child: Text(
                      'MIN ₦50',
                      style: TextStyle(fontSize: 9, fontWeight: FontWeight.w800, color: colors.cyan),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              Text(
                'Retail price charged to customer per voucher code',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 14),

              // Single Unified Price Input with Currency Prefix (Consistent Background, No Nested Boxes)
              TextFormField(
                key: const Key('package-price'),
                controller: _priceController,
                style: TextStyle(
                  fontSize: 22,
                  fontWeight: FontWeight.w800,
                  color: colors.foreground,
                  fontFeatures: const [ui.FontFeature.tabularFigures()],
                ),
                keyboardType: const TextInputType.numberWithOptions(decimal: true),
                decoration: InputDecoration(
                  prefixIcon: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                    child: Text(
                      '₦',
                      style: TextStyle(
                        fontSize: 22,
                        fontWeight: FontWeight.w800,
                        color: colors.cyan,
                      ),
                    ),
                  ),
                  prefixIconConstraints: const BoxConstraints(minWidth: 0, minHeight: 0),
                  hintText: '500',
                  suffixIcon: _priceController.text.isNotEmpty
                      ? IconButton(
                          icon: const Icon(Icons.clear, size: 18),
                          onPressed: () => setState(_priceController.clear),
                        )
                      : null,
                ),
                onChanged: (_) => setState(() {}),
              ),

              const SizedBox(height: 12),

              // Quick-Select Price Chips
              Text(
                'QUICK AMOUNT SELECTOR',
                style: TextStyle(fontSize: 9.5, fontWeight: FontWeight.w700, letterSpacing: 0.8, color: colors.mutedForeground),
              ),
              const SizedBox(height: 6),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    for (final p in [100, 200, 500, 1000, 2500, 5000])
                      Padding(
                        padding: const EdgeInsets.only(right: 6),
                        child: ActionChip(
                          label: Text('₦$p'),
                          backgroundColor: _priceController.text == '$p'
                              ? colors.cyan.withValues(alpha: 0.15)
                              : colors.surfaceHighlight,
                          side: BorderSide(
                            color: _priceController.text == '$p' ? colors.cyan : colors.borderSubtle,
                            width: _priceController.text == '$p' ? 1.5 : 1,
                          ),
                          labelStyle: TextStyle(
                            color: _priceController.text == '$p' ? colors.cyan : colors.foreground,
                            fontWeight: FontWeight.w700,
                            fontSize: 12.5,
                          ),
                          onPressed: () {
                            setState(() => _priceController.text = '$p');
                            HapticFeedback.selectionClick();
                          },
                        ),
                      ),
                  ],
                ),
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Session Duration (Next.js Parity)
        PulseCard(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'SESSION DURATION *',
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.mutedForeground,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Online access time once customer authenticates on the portal',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 12),
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(
                    flex: 3,
                    child: TextFormField(
                      key: const Key('package-duration'),
                      controller: _durationController,
                      decoration: const InputDecoration(
                        labelText: 'Duration Value',
                        prefixIcon: Icon(Icons.schedule),
                      ),
                      keyboardType: const TextInputType.numberWithOptions(decimal: true),
                      onChanged: (_) => setState(() {}),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    flex: 4,
                    child: DropdownButtonFormField<DurationUnit>(
                      key: ValueKey(_durationUnit),
                      initialValue: _durationUnit,
                      decoration: const InputDecoration(labelText: 'Unit'),
                      items: DurationUnit.values
                          .map((u) => DropdownMenuItem(value: u, child: Text(u.label)))
                          .toList(),
                      onChanged: (u) {
                        if (u != null) setState(() => _durationUnit = u);
                      },
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    _DurationChip(
                      label: '30 Mins',
                      onTap: () => setState(() {
                        _durationController.text = '30';
                        _durationUnit = DurationUnit.minutes;
                      }),
                    ),
                    _DurationChip(
                      label: '1 Hour',
                      onTap: () => setState(() {
                        _durationController.text = '1';
                        _durationUnit = DurationUnit.hours;
                      }),
                    ),
                    _DurationChip(
                      label: '2 Hours',
                      onTap: () => setState(() {
                        _durationController.text = '2';
                        _durationUnit = DurationUnit.hours;
                      }),
                    ),
                    _DurationChip(
                      label: '12 Hours',
                      onTap: () => setState(() {
                        _durationController.text = '12';
                        _durationUnit = DurationUnit.hours;
                      }),
                    ),
                    _DurationChip(
                      label: '1 Day',
                      onTap: () => setState(() {
                        _durationController.text = '24';
                        _durationUnit = DurationUnit.hours;
                      }),
                    ),
                    _DurationChip(
                      label: '7 Days',
                      onTap: () => setState(() {
                        _durationController.text = '7';
                        _durationUnit = DurationUnit.days;
                      }),
                    ),
                    _DurationChip(
                      label: '30 Days',
                      onTap: () => setState(() {
                        _durationController.text = '30';
                        _durationUnit = DurationUnit.days;
                      }),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Data Quota / Byte Limit (Next.js Parity)
        PulseCard(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'DATA QUOTA (BYTE LIMIT)',
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.mutedForeground,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Leave as Unlimited for unmetered data, or set a hard bandwidth limit',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    child: _ModeTab(
                      label: 'Unlimited Data',
                      icon: Icons.all_inclusive,
                      selected: !_isDataCapped,
                      onTap: () => setState(() => _isDataCapped = false),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: _ModeTab(
                      label: 'Data Capped',
                      icon: Icons.data_usage,
                      selected: _isDataCapped,
                      onTap: () => setState(() => _isDataCapped = true),
                    ),
                  ),
                ],
              ),
              if (_isDataCapped) ...[
                const SizedBox(height: 14),
                Row(
                  children: [
                    Expanded(
                      flex: 3,
                      child: TextFormField(
                        controller: _byteLimitController,
                        decoration: const InputDecoration(
                          labelText: 'Data Cap',
                          hintText: 'e.g. 2048',
                          prefixIcon: Icon(Icons.speed),
                        ),
                        keyboardType: const TextInputType.numberWithOptions(decimal: true),
                        onChanged: (_) => setState(() {}),
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      flex: 2,
                      child: DropdownButtonFormField<ByteUnit>(
                        key: ValueKey(_byteUnit),
                        initialValue: _byteUnit,
                        decoration: const InputDecoration(labelText: 'Unit'),
                        items: ByteUnit.values
                            .map((u) => DropdownMenuItem(value: u, child: Text(u.label)))
                            .toList(),
                        onChanged: (u) {
                          if (u != null) setState(() => _byteUnit = u);
                        },
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: Row(
                    children: [
                      _QuotaChip(
                        label: '500 MB',
                        onTap: () => setState(() {
                          _byteLimitController.text = '500';
                          _byteUnit = ByteUnit.mb;
                        }),
                      ),
                      _QuotaChip(
                        label: '1 GB',
                        onTap: () => setState(() {
                          _byteLimitController.text = '1';
                          _byteUnit = ByteUnit.gb;
                        }),
                      ),
                      _QuotaChip(
                        label: '2 GB',
                        onTap: () => setState(() {
                          _byteLimitController.text = '2';
                          _byteUnit = ByteUnit.gb;
                        }),
                      ),
                      _QuotaChip(
                        label: '5 GB',
                        onTap: () => setState(() {
                          _byteLimitController.text = '5';
                          _byteUnit = ByteUnit.gb;
                        }),
                      ),
                      _QuotaChip(
                        label: '10 GB',
                        onTap: () => setState(() {
                          _byteLimitController.text = '10';
                          _byteUnit = ByteUnit.gb;
                        }),
                      ),
                    ],
                  ),
                ),
              ],
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Validity Time (Optional Wall-Clock Expiry - Next.js Parity)
        PulseCard(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'VALIDITY TIME (OPTIONAL)',
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.mutedForeground,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Optional wall-clock expiry window from issue (defaults to session duration)',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    flex: 3,
                    child: TextFormField(
                      controller: _validityController,
                      decoration: const InputDecoration(
                        labelText: 'Validity (Optional)',
                        hintText: 'e.g. 7',
                        prefixIcon: Icon(Icons.event_available_outlined),
                      ),
                      keyboardType: const TextInputType.numberWithOptions(decimal: true),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    flex: 4,
                    child: DropdownButtonFormField<DurationUnit>(
                      key: ValueKey(_validityUnit),
                      initialValue: _validityUnit,
                      decoration: const InputDecoration(labelText: 'Unit'),
                      items: DurationUnit.values
                          .map((u) => DropdownMenuItem(value: u, child: Text(u.label)))
                          .toList(),
                      onChanged: (u) {
                        if (u != null) setState(() => _validityUnit = u);
                      },
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ],
    );
  }

  // ─────────────────────────────────────────────────────────────
  // BANDWIDTH LIMITS (MIKROTIK RATE)
  // ─────────────────────────────────────────────────────────────
  Widget _buildSectionLimits(PulseColors colors, AppLocalizations l10n) {
    final rateLimit = _composeRateLimit();
    final priceNaira = double.tryParse(_priceController.text.trim()) ?? 500;
    final priceKobo = (priceNaira * 100).round();
    final name = _nameController.text.trim().isEmpty ? 'Wi-Fi Plan' : _nameController.text.trim();
    final durationLabel = '${_durationController.text.trim()} ${_durationUnit.label}';

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // Section Header
        _SectionHeaderBanner(
          icon: Icons.speed_outlined,
          title: 'Bandwidth Speeds & MikroTik Rate',
          subtitle: 'Configure download/upload speeds in Mbps and review RADIUS policy enforcement.',
          badgeColor: colors.brandCobalt,
        ),

        const SizedBox(height: 14),

        // Bandwidth Speeds
        PulseCard(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'SPEED LIMITS (MIKROTIK RATE) *',
                style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.mutedForeground,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Enforced via RADIUS WISPr rate-limit attribute on MikroTik hotspot',
                style: TextStyle(fontSize: 11.5, color: colors.mutedForeground),
              ),
              const SizedBox(height: 14),
              Row(
                children: [
                  Expanded(
                    child: TextFormField(
                      key: const Key('package-download'),
                      controller: _downloadController,
                      decoration: InputDecoration(
                        labelText: 'Download Limit',
                        suffixText: 'Mbps',
                        prefixIcon: Icon(Icons.arrow_downward, color: colors.cyan),
                      ),
                      keyboardType: const TextInputType.numberWithOptions(decimal: true),
                      onChanged: (_) => setState(() {}),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: TextFormField(
                      key: const Key('package-upload'),
                      controller: _uploadController,
                      decoration: InputDecoration(
                        labelText: 'Upload Limit',
                        suffixText: 'Mbps',
                        prefixIcon: Icon(Icons.arrow_upward, color: colors.cyan),
                      ),
                      keyboardType: const TextInputType.numberWithOptions(decimal: true),
                      onChanged: (_) => setState(() {}),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 12),

              // Speed Presets
              Text(
                'SPEED PRESETS',
                style: TextStyle(fontSize: 9.5, fontWeight: FontWeight.w700, letterSpacing: 0.8, color: colors.mutedForeground),
              ),
              const SizedBox(height: 6),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    _SpeedPresetChip(
                      label: '2M / 1M (Eco)',
                      selected: _downloadController.text == '2' && _uploadController.text == '1',
                      onTap: () => setState(() {
                        _downloadController.text = '2';
                        _uploadController.text = '1';
                      }),
                    ),
                    _SpeedPresetChip(
                      label: '5M / 2M (Standard)',
                      selected: _downloadController.text == '5' && _uploadController.text == '2',
                      onTap: () => setState(() {
                        _downloadController.text = '5';
                        _uploadController.text = '2';
                      }),
                    ),
                    _SpeedPresetChip(
                      label: '10M / 5M (Fast)',
                      selected: _downloadController.text == '10' && _uploadController.text == '5',
                      onTap: () => setState(() {
                        _downloadController.text = '10';
                        _uploadController.text = '5';
                      }),
                    ),
                    _SpeedPresetChip(
                      label: '20M / 10M (Ultra Pro)',
                      selected: _downloadController.text == '20' && _uploadController.text == '10',
                      onTap: () => setState(() {
                        _downloadController.text = '20';
                        _uploadController.text = '10';
                      }),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Live RADIUS Enforcement Box (Exact Match with Next.js)
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: colors.surfaceHighlight,
            borderRadius: BorderRadius.zero,
            border: Border.all(color: colors.borderSubtle),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const Icon(Icons.security, size: 15, color: Color(0xFF00B8A9)),
                  const SizedBox(width: 6),
                  Text(
                    'RADIUS ENFORCEMENT SUMMARY',
                    style: TextStyle(
                      fontSize: 10,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 1.1,
                      color: colors.foreground,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              SelectableText(
                _radiusEnforcementSummary,
                style: TextStyle(
                  fontFamily: 'monospace',
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: colors.cyan,
                  letterSpacing: 0.4,
                ),
              ),
            ],
          ),
        ),

        const SizedBox(height: 16),

        // Customer Catalog Card Preview
        Text(
          'CATALOG CARD PREVIEW',
          style: TextStyle(
            fontSize: 10.5,
            fontWeight: FontWeight.w800,
            letterSpacing: 1.1,
            color: colors.mutedForeground,
          ),
        ),
        const SizedBox(height: 8),
        Container(
          decoration: BoxDecoration(
            color: Colors.white,
            borderRadius: BorderRadius.zero,
            border: Border.all(color: const Color(0xFFE2E8F0), width: 1.2),
            boxShadow: const [
              BoxShadow(color: Color(0x0F000000), blurRadius: 8, offset: Offset(0, 2)),
            ],
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              // Top Accent Ribbon
              Container(
                height: 3.5,
                decoration: const BoxDecoration(
                  gradient: LinearGradient(
                    colors: [Color(0xFF0069A8), Color(0xFF00B8A9)],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        const Row(
                          children: [
                            SyntropyPulseIcon(size: 14),
                            SizedBox(width: 6),
                            Text(
                              'SYNTROPY',
                              style: TextStyle(
                                fontSize: 10,
                                fontWeight: FontWeight.w800,
                                letterSpacing: 1.2,
                                color: Color(0xFF0069A8),
                              ),
                            ),
                          ],
                        ),
                        Text(
                          formatNaira(priceKobo),
                          style: TextStyle(
                            fontSize: 20,
                            fontWeight: FontWeight.w900,
                            color: colors.cyan,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    Text(
                      name.toUpperCase(),
                      style: const TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w900,
                        color: Color(0xFF0F172A),
                      ),
                    ),
                    const SizedBox(height: 8),
                    Wrap(
                      spacing: 6,
                      runSpacing: 4,
                      children: [
                        _PreviewPill(icon: Icons.speed, text: rateLimit),
                        _PreviewPill(icon: Icons.timer_outlined, text: durationLabel),
                        _PreviewPill(
                          icon: Icons.data_usage,
                          text: _isDataCapped ? '${_byteLimitController.text} ${_byteUnit.label}' : 'Unlimited',
                        ),
                        _PreviewPill(
                          icon: Icons.devices_outlined,
                          text: '$_sharedUsers Device${_sharedUsers > 1 ? "s" : ""}',
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

// ─────────────────────────────────────────────────────────────
// REUSABLE SUB-WIDGETS & TOKENS
// ─────────────────────────────────────────────────────────────

class _SectionHeaderBanner extends StatelessWidget {
  const _SectionHeaderBanner({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.badgeColor,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final Color badgeColor;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          padding: const EdgeInsets.all(8),
          decoration: BoxDecoration(
            color: badgeColor.withValues(alpha: 0.15),
            borderRadius: BorderRadius.zero,
          ),
          child: Icon(icon, size: 18, color: badgeColor),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 1.1,
                  color: colors.foreground,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                subtitle,
                style: TextStyle(fontSize: 11, color: colors.mutedForeground, height: 1.3),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _ServiceCard extends StatelessWidget {
  const _ServiceCard({
    required this.title,
    required this.subtitle,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String title;
  final String subtitle;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return InkWell(
      borderRadius: BorderRadius.zero,
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: selected ? colors.cyan.withValues(alpha: 0.12) : colors.surfaceHighlight,
          borderRadius: BorderRadius.zero,
          border: Border.all(
            color: selected ? colors.cyan : colors.borderSubtle,
            width: selected ? 1.5 : 1,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, size: 20, color: selected ? colors.cyan : colors.silver),
            const SizedBox(height: 8),
            Text(
              title,
              style: TextStyle(
                fontSize: 13,
                fontWeight: FontWeight.w800,
                color: selected ? colors.cyan : colors.foreground,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              subtitle,
              style: TextStyle(fontSize: 10.5, color: colors.mutedForeground),
            ),
          ],
        ),
      ),
    );
  }
}

class _PresetChip extends StatelessWidget {
  const _PresetChip({
    required this.label,
    required this.price,
    required this.onTap,
  });

  final String label;
  final String price;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ActionChip(
        backgroundColor: colors.surfaceHighlight,
        side: BorderSide(color: colors.borderSubtle),
        label: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(label, style: TextStyle(fontSize: 11, fontWeight: FontWeight.w600, color: colors.foreground)),
            const SizedBox(width: 4),
            Text(price, style: TextStyle(fontSize: 11, fontWeight: FontWeight.w800, color: colors.cyan)),
          ],
        ),
        onPressed: onTap,
      ),
    );
  }
}

class _DurationChip extends StatelessWidget {
  const _DurationChip({required this.label, required this.onTap});

  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ActionChip(
        label: Text(label),
        backgroundColor: colors.surfaceHighlight,
        side: BorderSide(color: colors.borderSubtle),
        labelStyle: TextStyle(fontSize: 11, fontWeight: FontWeight.w600, color: colors.foreground),
        onPressed: onTap,
      ),
    );
  }
}

class _QuotaChip extends StatelessWidget {
  const _QuotaChip({required this.label, required this.onTap});

  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ActionChip(
        label: Text(label),
        backgroundColor: colors.surfaceHighlight,
        side: BorderSide(color: colors.borderSubtle),
        labelStyle: TextStyle(fontSize: 11, fontWeight: FontWeight.w600, color: colors.foreground),
        onPressed: onTap,
      ),
    );
  }
}

class _ModeTab extends StatelessWidget {
  const _ModeTab({
    required this.label,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return InkWell(
      borderRadius: BorderRadius.zero,
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 12),
        decoration: BoxDecoration(
          color: selected ? colors.cyan.withValues(alpha: 0.12) : colors.surfaceHighlight,
          borderRadius: BorderRadius.zero,
          border: Border.all(
            color: selected ? colors.cyan : colors.borderSubtle,
            width: selected ? 1.5 : 1,
          ),
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(icon, size: 16, color: selected ? colors.cyan : colors.silver),
            const SizedBox(width: 6),
            Text(
              label,
              style: TextStyle(
                fontSize: 12,
                fontWeight: selected ? FontWeight.w800 : FontWeight.w600,
                color: selected ? colors.cyan : colors.foreground,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SpeedPresetChip extends StatelessWidget {
  const _SpeedPresetChip({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = pulseColorsOf(context);
    return Padding(
      padding: const EdgeInsets.only(right: 6),
      child: ActionChip(
        label: Text(label),
        backgroundColor: selected ? colors.cyan.withValues(alpha: 0.2) : colors.surfaceHighlight,
        side: BorderSide(
          color: selected ? colors.cyan : colors.borderSubtle,
          width: selected ? 1.5 : 1,
        ),
        labelStyle: TextStyle(
          color: selected ? colors.cyan : colors.foreground,
          fontWeight: FontWeight.w700,
          fontSize: 11.5,
        ),
        onPressed: onTap,
      ),
    );
  }
}

class _PreviewPill extends StatelessWidget {
  const _PreviewPill({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: const Color(0xFFF1F5F9),
        borderRadius: BorderRadius.zero,
        border: Border.all(color: const Color(0xFFE2E8F0), width: 0.8),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 11, color: const Color(0xFF64748B)),
          const SizedBox(width: 3.5),
          Text(
            text,
            style: const TextStyle(
              fontSize: 10,
              fontWeight: FontWeight.w600,
              color: Color(0xFF334155),
            ),
          ),
        ],
      ),
    );
  }
}
