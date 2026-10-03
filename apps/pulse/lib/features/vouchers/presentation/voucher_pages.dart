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
import 'package:syntropy_pulse/features/operate/presentation/confirm_sheet.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_delivery.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

final packagesProvider = FutureProvider<List<PackageRecord>>((ref) {
  return ref.watch(operateRepositoryProvider).packages();
});

class VouchersPage extends ConsumerStatefulWidget {
  const VouchersPage({super.key});

  @override
  ConsumerState<VouchersPage> createState() => _VouchersPageState();
}

class _VouchersPageState extends ConsumerState<VouchersPage> {
  final _quantity = TextEditingController(text: '1');
  final _phone = TextEditingController();
  String? _packageId;
  var _busy = false;
  String? _error;

  @override
  void dispose() {
    _quantity.dispose();
    _phone.dispose();
    super.dispose();
  }

  Future<void> _issue(PackageRecord plan) async {
    if (_busy) return;
    final l10n = AppLocalizations.of(context)!;
    final quantity = int.tryParse(_quantity.text.trim()) ?? 0;
    if (quantity < 1 || quantity > 50) {
      setState(() => _error = l10n.badQuantity);
      return;
    }
    final typedPhone = _phone.text.trim();
    final phone = typedPhone.isEmpty ? '' : normalizePhone(typedPhone);
    if (quantity == 1 && typedPhone.isNotEmpty && phone.isEmpty) {
      setState(() => _error = l10n.badPhone);
      return;
    }
    final who = phone.isEmpty ? '' : ' for $phone';
    final noun = quantity == 1 ? 'voucher' : 'vouchers';
    final ok = await showConfirmSheet(
      context,
      title: l10n.generate,
      body: 'Issue $quantity ${plan.name} $noun$who.',
      action: l10n.generate,
      semanticsLabel: l10n.generate,
      destructive: false,
    );
    if (!ok || !mounted) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final issued = await ref.read(operateRepositoryProvider).issueVouchers(
            packageId: plan.id,
            planName: plan.name,
            quantity: quantity,
            unitPriceKobo: plan.priceKobo,
          );
      if (!mounted) return;
      await context.push(
        '/vouchers/issued',
        extra: VoucherIssue(batchId: issued.batchId, planName: issued.planName, vouchers: issued.vouchers, phone: phone),
      );
    } on ApiFailure catch (error) {
      if (mounted) setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final auth = ref.watch(sessionProvider);
    final canOperate = auth is AuthReady && auth.operate;
    final online = ref.watch(onlineProvider);
    final plans = ref.watch(packagesProvider);
    final colors = pulseColorsOf(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.vouchers)),
      body: plans.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (rows) {
          if (!canOperate) {
            return EmptyPane(message: l10n.voucherRole, icon: Icons.confirmation_number_outlined);
          }
          if (rows.isEmpty) return EmptyPane(message: l10n.noPackages, icon: Icons.confirmation_number_outlined);
          final selected = rows.where((row) => row.id == _packageId).firstOrNull;
          final quantity = int.tryParse(_quantity.text.trim()) ?? 1;
          return ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
            children: [
              Text(l10n.issueHelp, style: Theme.of(context).textTheme.bodyMedium),
              const SizedBox(height: 8),
              for (final plan in rows)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  selected: plan.id == _packageId,
                  title: Text(plan.name),
                  subtitle: Text('${formatNaira(plan.priceKobo)} · ${planLength(plan.durationSec)}'),
                  trailing: plan.id == _packageId ? Icon(Icons.check, color: colors.cyan) : null,
                  onTap: () => setState(() => _packageId = plan.id),
                ),
              if (selected != null) ...[
                const SizedBox(height: 16),
                TextField(
                  key: const Key('voucher-quantity'),
                  controller: _quantity,
                  decoration: InputDecoration(labelText: l10n.quantity),
                  keyboardType: TextInputType.number,
                  onChanged: (_) => setState(() {}),
                ),
                if (quantity == 1) ...[
                  const SizedBox(height: 12),
                  TextField(
                    key: const Key('voucher-phone'),
                    controller: _phone,
                    decoration: InputDecoration(labelText: l10n.customerPhone),
                    keyboardType: TextInputType.phone,
                  ),
                ],
                if (_error != null) ...[
                  const SizedBox(height: 12),
                  Text(_error!, style: Theme.of(context).textTheme.labelLarge?.copyWith(color: colors.danger)),
                ],
                const SizedBox(height: 16),
                FilledButton(
                  onPressed: _busy || !online ? null : () => _issue(selected),
                  child: Text(l10n.generate),
                ),
              ],
            ],
          );
        },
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
  String? _notice;

  Future<void> _run(Future<void> Function() action, {String? done}) async {
    try {
      await action();
      if (mounted && done != null) setState(() => _notice = done);
    } on Object catch (error) {
      if (mounted) setState(() => _notice = error.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final issue = widget.issue;
    final text = voucherText(planName: issue.planName, vouchers: issue.vouchers);
    final single = issue.vouchers.length == 1 ? issue.vouchers.first : null;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.vouchers)),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 32),
        children: [
          Text(l10n.codesOnce, style: Theme.of(context).textTheme.bodyMedium),
          const SizedBox(height: 20),
          if (single != null) ...[
            Text(issue.planName, style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 8),
            Text(single.code, style: Theme.of(context).textTheme.displaySmall),
            const SizedBox(height: 8),
            Text(formatNaira(single.priceKobo), style: Theme.of(context).textTheme.titleLarge?.copyWith(color: colors.cyan)),
            if (issue.phone.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(issue.phone, style: Theme.of(context).textTheme.bodyLarge),
            ],
          ] else
            for (final voucher in issue.vouchers) ...[
              Text(voucher.code, style: Theme.of(context).textTheme.headlineMedium),
              Text(formatNaira(voucher.priceKobo), style: Theme.of(context).textTheme.bodyMedium),
              const SizedBox(height: 12),
            ],
          if (_notice != null) ...[
            const SizedBox(height: 12),
            Text(_notice!, style: Theme.of(context).textTheme.bodyMedium),
          ],
          const SizedBox(height: 24),
          FilledButton(
            onPressed: () => _run(() => openVoucherLink(whatsappUri(text: text, phone: issue.phone))),
            child: Text(l10n.whatsapp),
          ),
          const SizedBox(height: 8),
          OutlinedButton(
            onPressed: () => _run(() => openVoucherLink(telegramUri(text))),
            child: Text(l10n.telegram),
          ),
          const SizedBox(height: 8),
          OutlinedButton(
            onPressed: () => _run(() => printVouchers(issue)),
            child: Text(l10n.printVoucher),
          ),
          const SizedBox(height: 8),
          TextButton(
            onPressed: () => _run(() => shareVoucherText(text)),
            child: Text(l10n.share),
          ),
          TextButton(
            onPressed: () => _run(() => copyVoucherText(text), done: l10n.copied),
            child: const Text('Copy'),
          ),
        ],
      ),
    );
  }
}
