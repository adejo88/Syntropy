import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/app/theme.dart';
import 'package:syntropy_pulse/app/widgets.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_pages.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

enum DurationUnit { minutes, hours, days }

enum DataCapPreset { unlimited, mb500, gb1, gb2, gb5, custom }

class CreatePackagePage extends ConsumerStatefulWidget {
  const CreatePackagePage({super.key});

  @override
  ConsumerState<CreatePackagePage> createState() => _CreatePackagePageState();
}

class _CreatePackagePageState extends ConsumerState<CreatePackagePage> {
  final _formKey = GlobalKey<FormState>();
  final _nameController = TextEditingController();
  final _priceController = TextEditingController(text: '500');
  final _durationController = TextEditingController(text: '1');
  final _downloadController = TextEditingController(text: '5');
  final _uploadController = TextEditingController(text: '2');
  final _customCapMbController = TextEditingController();
  final _framedPoolController = TextEditingController();

  String _serviceType = 'hotspot';
  DurationUnit _durationUnit = DurationUnit.hours;
  DataCapPreset _dataCap = DataCapPreset.unlimited;
  int _sharedUsers = 1;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _nameController.dispose();
    _priceController.dispose();
    _durationController.dispose();
    _downloadController.dispose();
    _uploadController.dispose();
    _customCapMbController.dispose();
    _framedPoolController.dispose();
    super.dispose();
  }

  int _calculateDurationSec() {
    final value = int.tryParse(_durationController.text.trim()) ?? 1;
    switch (_durationUnit) {
      case DurationUnit.minutes:
        return value * 60;
      case DurationUnit.hours:
        return value * 3600;
      case DurationUnit.days:
        return value * 86400;
    }
  }

  int? _calculateDataBytes() {
    switch (_dataCap) {
      case DataCapPreset.unlimited:
        return null;
      case DataCapPreset.mb500:
        return 500 * 1024 * 1024;
      case DataCapPreset.gb1:
        return 1 * 1024 * 1024 * 1024;
      case DataCapPreset.gb2:
        return 2 * 1024 * 1024 * 1024;
      case DataCapPreset.gb5:
        return 5 * 1024 * 1024 * 1024;
      case DataCapPreset.custom:
        final mb = int.tryParse(_customCapMbController.text.trim()) ?? 0;
        return mb > 0 ? mb * 1024 * 1024 : null;
    }
  }

  String _composeRateLimit() {
    final down = double.tryParse(_downloadController.text.trim()) ?? 5.0;
    final up = double.tryParse(_uploadController.text.trim()) ?? 2.0;
    final downStr = down % 1 == 0 ? '${down.toInt()}M' : '${down}M';
    final upStr = up % 1 == 0 ? '${up.toInt()}M' : '${up}M';
    return '$downStr/$upStr';
  }

  Future<void> _submit() async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    if (!_formKey.currentState!.validate()) {
      setState(() => _error = l10n.fillRequiredFields);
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
        SnackBar(content: Text(l10n.packageCreated)),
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
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 40),
          children: [
            // Section 1: Basic Information
            Text(
              'SERVICE & IDENTITY',
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: colors.silver,
                    letterSpacing: 1.1,
                    fontWeight: FontWeight.w700,
                  ),
            ),
            const SizedBox(height: 8),
            PulseCard(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: _TypeChip(
                          label: l10n.hotspot,
                          icon: Icons.wifi,
                          selected: _serviceType == 'hotspot',
                          onTap: () => setState(() => _serviceType = 'hotspot'),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: _TypeChip(
                          label: l10n.pppoe,
                          icon: Icons.cable,
                          selected: _serviceType == 'pppoe',
                          onTap: () => setState(() => _serviceType = 'pppoe'),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 16),
                  TextFormField(
                    key: const Key('package-name'),
                    controller: _nameController,
                    decoration: InputDecoration(
                      labelText: l10n.packageName,
                      hintText: 'e.g. 1 Hour Turbo, 24h Unlimited',
                      prefixIcon: const Icon(Icons.label_outline),
                    ),
                    textInputAction: TextInputAction.next,
                    validator: (value) {
                      if (value == null || value.trim().isEmpty) {
                        return l10n.fillRequiredFields;
                      }
                      return null;
                    },
                  ),
                  if (_serviceType == 'pppoe') ...[
                    const SizedBox(height: 14),
                    TextFormField(
                      controller: _framedPoolController,
                      decoration: InputDecoration(
                        labelText: l10n.framedPool,
                        hintText: 'e.g. pool-pppoe-customers',
                        prefixIcon: const Icon(Icons.dns_outlined),
                      ),
                    ),
                  ],
                ],
              ),
            ),

            const SizedBox(height: 20),

            // Section 2: Pricing & Duration
            Text(
              'PRICE & DURATION',
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: colors.silver,
                    letterSpacing: 1.1,
                    fontWeight: FontWeight.w700,
                  ),
            ),
            const SizedBox(height: 8),
            PulseCard(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  TextFormField(
                    key: const Key('package-price'),
                    controller: _priceController,
                    decoration: InputDecoration(
                      labelText: l10n.priceNaira,
                      prefixText: '₦ ',
                      prefixIcon: const Icon(Icons.payments_outlined),
                    ),
                    keyboardType: const TextInputType.numberWithOptions(decimal: true),
                    textInputAction: TextInputAction.next,
                    validator: (value) {
                      final parsed = double.tryParse(value ?? '');
                      if (parsed == null || parsed < 50) {
                        return l10n.invalidPrice;
                      }
                      return null;
                    },
                  ),
                  const SizedBox(height: 12),
                  SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: Row(
                      children: [
                        for (final p in [100, 200, 500, 1000, 2500, 5000])
                          Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ActionChip(
                              label: Text('₦$p'),
                              backgroundColor: _priceController.text == '$p' ? colors.cyan.withValues(alpha: 0.2) : colors.deepSpace,
                              side: BorderSide(color: _priceController.text == '$p' ? colors.cyan : colors.borderSubtle),
                              labelStyle: TextStyle(
                                color: _priceController.text == '$p' ? colors.cyan : colors.silver,
                                fontWeight: FontWeight.w600,
                              ),
                              onPressed: () => setState(() => _priceController.text = '$p'),
                            ),
                          ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 16),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        flex: 3,
                        child: TextFormField(
                          key: const Key('package-duration'),
                          controller: _durationController,
                          decoration: InputDecoration(
                            labelText: l10n.duration,
                            prefixIcon: const Icon(Icons.schedule),
                          ),
                          keyboardType: TextInputType.number,
                          validator: (value) {
                            final parsed = int.tryParse(value ?? '');
                            if (parsed == null || parsed < 1) {
                              return '≥ 1';
                            }
                            return null;
                          },
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        flex: 4,
                        child: SegmentedButton<DurationUnit>(
                          segments: [
                            ButtonSegment(value: DurationUnit.minutes, label: Text(l10n.minutesUnit.substring(0, 3))),
                            ButtonSegment(value: DurationUnit.hours, label: Text(l10n.hoursUnit.substring(0, 3))),
                            ButtonSegment(value: DurationUnit.days, label: Text(l10n.daysUnit.substring(0, 3))),
                          ],
                          selected: {_durationUnit},
                          showSelectedIcon: false,
                          style: SegmentedButton.styleFrom(
                            selectedBackgroundColor: colors.cyan.withValues(alpha: 0.15),
                            selectedForegroundColor: colors.cyan,
                          ),
                          onSelectionChanged: (set) => setState(() => _durationUnit = set.first),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),

            const SizedBox(height: 20),

            // Section 3: Speed & Bandwidth
            Text(
              'BANDWIDTH LIMITS (MIKROTIK RATE)',
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: colors.silver,
                    letterSpacing: 1.1,
                    fontWeight: FontWeight.w700,
                  ),
            ),
            const SizedBox(height: 8),
            PulseCard(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: TextFormField(
                          key: const Key('package-download'),
                          controller: _downloadController,
                          decoration: InputDecoration(
                            labelText: l10n.downloadMbps,
                            suffixText: 'Mbps',
                            prefixIcon: const Icon(Icons.arrow_downward),
                          ),
                          keyboardType: const TextInputType.numberWithOptions(decimal: true),
                        ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: TextFormField(
                          key: const Key('package-upload'),
                          controller: _uploadController,
                          decoration: InputDecoration(
                            labelText: l10n.uploadMbps,
                            suffixText: 'Mbps',
                            prefixIcon: const Icon(Icons.arrow_upward),
                          ),
                          keyboardType: const TextInputType.numberWithOptions(decimal: true),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 12),
                  SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: Row(
                      children: [
                        for (final rate in [
                          (down: '2', up: '1', label: '2M / 1M'),
                          (down: '5', up: '2', label: '5M / 2M (Standard)'),
                          (down: '10', up: '5', label: '10M / 5M (Fast)'),
                          (down: '20', up: '10', label: '20M / 10M (Pro)'),
                        ])
                          Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ActionChip(
                              label: Text(rate.label),
                              backgroundColor: _downloadController.text == rate.down && _uploadController.text == rate.up
                                  ? colors.cyan.withValues(alpha: 0.2)
                                  : colors.deepSpace,
                              side: BorderSide(
                                color: _downloadController.text == rate.down && _uploadController.text == rate.up
                                    ? colors.cyan
                                    : colors.borderSubtle,
                              ),
                              labelStyle: TextStyle(
                                color: _downloadController.text == rate.down && _uploadController.text == rate.up
                                    ? colors.cyan
                                    : colors.silver,
                                fontWeight: FontWeight.w600,
                                fontSize: 12,
                              ),
                              onPressed: () {
                                setState(() {
                                  _downloadController.text = rate.down;
                                  _uploadController.text = rate.up;
                                });
                              },
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),

            const SizedBox(height: 20),

            // Section 4: Data Cap & Multi-device
            Text(
              'DATA CAP & MULTI-DEVICE',
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: colors.silver,
                    letterSpacing: 1.1,
                    fontWeight: FontWeight.w700,
                  ),
            ),
            const SizedBox(height: 8),
            PulseCard(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(l10n.dataCap, style: Theme.of(context).textTheme.titleMedium?.copyWith(fontSize: 14)),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      _CapChip(
                        label: l10n.unlimited,
                        selected: _dataCap == DataCapPreset.unlimited,
                        onTap: () => setState(() => _dataCap = DataCapPreset.unlimited),
                      ),
                      _CapChip(
                        label: '500 MB',
                        selected: _dataCap == DataCapPreset.mb500,
                        onTap: () => setState(() => _dataCap = DataCapPreset.mb500),
                      ),
                      _CapChip(
                        label: '1 GB',
                        selected: _dataCap == DataCapPreset.gb1,
                        onTap: () => setState(() => _dataCap = DataCapPreset.gb1),
                      ),
                      _CapChip(
                        label: '2 GB',
                        selected: _dataCap == DataCapPreset.gb2,
                        onTap: () => setState(() => _dataCap = DataCapPreset.gb2),
                      ),
                      _CapChip(
                        label: '5 GB',
                        selected: _dataCap == DataCapPreset.gb5,
                        onTap: () => setState(() => _dataCap = DataCapPreset.gb5),
                      ),
                      _CapChip(
                        label: 'Custom',
                        selected: _dataCap == DataCapPreset.custom,
                        onTap: () => setState(() => _dataCap = DataCapPreset.custom),
                      ),
                    ],
                  ),
                  if (_dataCap == DataCapPreset.custom) ...[
                    const SizedBox(height: 12),
                    TextFormField(
                      controller: _customCapMbController,
                      decoration: const InputDecoration(
                        labelText: 'Data limit (MB)',
                        hintText: 'e.g. 750 for 750MB',
                        suffixText: 'MB',
                        prefixIcon: Icon(Icons.data_usage),
                      ),
                      keyboardType: TextInputType.number,
                    ),
                  ],
                  const SizedBox(height: 18),
                  Text(l10n.sharedDevices, style: Theme.of(context).textTheme.titleMedium?.copyWith(fontSize: 14)),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      for (final count in [1, 2, 3, 5])
                        Expanded(
                          child: Padding(
                            padding: const EdgeInsets.symmetric(horizontal: 4),
                            child: InkWell(
                              borderRadius: BorderRadius.circular(10),
                              onTap: () => setState(() => _sharedUsers = count),
                              child: Container(
                                padding: const EdgeInsets.symmetric(vertical: 10),
                                decoration: BoxDecoration(
                                  color: _sharedUsers == count ? colors.cyan : colors.deepSpace,
                                  borderRadius: BorderRadius.circular(10),
                                  border: Border.all(
                                    color: _sharedUsers == count ? colors.cyan : colors.borderSubtle,
                                  ),
                                ),
                                alignment: Alignment.center,
                                child: Text(
                                  count == 1 ? '1 device' : '$count devs',
                                  style: TextStyle(
                                    color: _sharedUsers == count ? colors.voidBlack : Colors.white,
                                    fontWeight: FontWeight.w700,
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

            if (_error != null) ...[
              const SizedBox(height: 16),
              Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: colors.danger.withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: colors.danger.withValues(alpha: 0.3)),
                ),
                child: Row(
                  children: [
                    Icon(Icons.error_outline, color: colors.danger, size: 18),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(_error!, style: Theme.of(context).textTheme.labelMedium?.copyWith(color: colors.danger)),
                    ),
                  ],
                ),
              ),
            ],

            const SizedBox(height: 28),

            // Submit Button
            SizedBox(
              height: 54,
              child: FilledButton(
                key: const Key('create-package-submit'),
                onPressed: _busy ? null : _submit,
                child: _busy
                    ? SizedBox(
                        width: 22,
                        height: 22,
                        child: CircularProgressIndicator(strokeWidth: 2.2, color: colors.voidBlack),
                      )
                    : Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          const Icon(Icons.add_circle_outline, size: 20),
                          const SizedBox(width: 8),
                          Text(l10n.createPackage),
                        ],
                      ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _TypeChip extends StatelessWidget {
  const _TypeChip({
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
      borderRadius: BorderRadius.circular(12),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
        decoration: BoxDecoration(
          color: selected ? colors.cyan.withValues(alpha: 0.15) : colors.deepSpace,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(
            color: selected ? colors.cyan : colors.borderSubtle,
            width: selected ? 1.5 : 1,
          ),
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(icon, size: 18, color: selected ? colors.cyan : colors.silver),
            const SizedBox(width: 8),
            Text(
              label,
              style: TextStyle(
                color: selected ? colors.cyan : colors.silver,
                fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
                fontSize: 14,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _CapChip extends StatelessWidget {
  const _CapChip({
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
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
        decoration: BoxDecoration(
          color: selected ? colors.cyan.withValues(alpha: 0.15) : colors.deepSpace,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: selected ? colors.cyan : colors.borderSubtle,
          ),
        ),
        child: Text(
          label,
          style: TextStyle(
            color: selected ? colors.cyan : colors.silver,
            fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
            fontSize: 12,
          ),
        ),
      ),
    );
  }
}
