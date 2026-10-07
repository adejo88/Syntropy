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
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_tall_card.dart';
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
        error: (error, _) => Center(child: Text(error is ApiFailure ? error.message : l10n.unexpected)),
        data: (rows) {
          if (!canOperate) {
            return EmptyPane(message: l10n.voucherRole, icon: Icons.confirmation_number_outlined);
          }
          if (rows.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    EmptyPane(message: l10n.noPackages, icon: Icons.confirmation_number_outlined),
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
          final selected = rows.where((row) => row.id == _packageId).firstOrNull;
          final quantity = int.tryParse(_quantity.text.trim()) ?? 1;
          return ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
            children: [
              Text(l10n.issueHelp, style: Theme.of(context).textTheme.bodyMedium),
              const SizedBox(height: 16),
              Text(
                'SELECT PLAN',
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                      color: colors.silver,
                      letterSpacing: 1.1,
                      fontWeight: FontWeight.w700,
                    ),
              ),
              const SizedBox(height: 8),
              for (final plan in rows)
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: PulseCard(
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                    borderColor: plan.id == _packageId ? colors.cyan : null,
                    backgroundColor: plan.id == _packageId ? colors.cyan.withValues(alpha: 0.08) : null,
                    onTap: () => setState(() => _packageId = plan.id),
                    child: Row(
                      children: [
                        Container(
                          padding: const EdgeInsets.all(10),
                          decoration: BoxDecoration(
                            color: (plan.id == _packageId ? colors.cyan : colors.silver).withValues(alpha: 0.12),
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: Icon(
                            Icons.wifi_password,
                            color: plan.id == _packageId ? colors.cyan : colors.silver,
                            size: 20,
                          ),
                        ),
                        const SizedBox(width: 14),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(plan.name, style: Theme.of(context).textTheme.titleMedium),
                              const SizedBox(height: 2),
                              Text(
                                '${formatNaira(plan.priceKobo)} · ${planLength(plan.durationSec)}',
                                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                                      color: plan.id == _packageId ? colors.cyan : colors.silver,
                                      fontWeight: plan.id == _packageId ? FontWeight.w600 : FontWeight.w400,
                                    ),
                              ),
                            ],
                          ),
                        ),
                        if (plan.id == _packageId)
                          Container(
                            padding: const EdgeInsets.all(4),
                            decoration: BoxDecoration(color: colors.cyan, shape: BoxShape.circle),
                            child: Icon(Icons.check, color: colors.voidBlack, size: 14),
                          ),
                      ],
                    ),
                  ),
                ),
              if (selected != null) ...[
                const SizedBox(height: 20),
                Text(
                  'BATCH & RECIPIENT',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                        color: colors.silver,
                        letterSpacing: 1.1,
                        fontWeight: FontWeight.w700,
                      ),
                ),
                const SizedBox(height: 10),
                PulseCard(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          for (final q in [1, 5, 10, 20]) ...[
                            Expanded(
                              child: Padding(
                                padding: const EdgeInsets.symmetric(horizontal: 3),
                                child: InkWell(
                                  borderRadius: BorderRadius.circular(10),
                                  onTap: () => setState(() => _quantity.text = '$q'),
                                  child: Container(
                                    padding: const EdgeInsets.symmetric(vertical: 8),
                                    decoration: BoxDecoration(
                                      color: quantity == q ? colors.cyan : colors.deepSpace,
                                      borderRadius: BorderRadius.circular(10),
                                      border: Border.all(
                                        color: quantity == q ? colors.cyan : colors.borderSubtle.withValues(alpha: 0.6),
                                      ),
                                    ),
                                    alignment: Alignment.center,
                                    child: Text(
                                      '$q',
                                      style: TextStyle(
                                        color: quantity == q ? colors.voidBlack : Colors.white,
                                        fontWeight: FontWeight.w700,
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
                      const SizedBox(height: 14),
                      TextField(
                        key: const Key('voucher-quantity'),
                        controller: _quantity,
                        decoration: InputDecoration(
                          labelText: l10n.quantity,
                          prefixIcon: const Icon(Icons.pin_outlined),
                        ),
                        keyboardType: TextInputType.number,
                        onChanged: (_) => setState(() {}),
                      ),
                      if (quantity == 1) ...[
                        const SizedBox(height: 12),
                        TextField(
                          key: const Key('voucher-phone'),
                          controller: _phone,
                          decoration: InputDecoration(
                            labelText: l10n.customerPhone,
                            prefixIcon: const Icon(Icons.phone_outlined),
                          ),
                          keyboardType: TextInputType.phone,
                        ),
                      ],
                    ],
                  ),
                ),
                if (_error != null) ...[
                  const SizedBox(height: 12),
                  Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: colors.danger.withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(color: colors.danger.withValues(alpha: 0.3)),
                    ),
                    child: Text(_error!, style: Theme.of(context).textTheme.labelLarge?.copyWith(color: colors.danger)),
                  ),
                ],
                const SizedBox(height: 20),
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
  final GlobalKey _cardKey = GlobalKey();
  String? _notice;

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

  Future<void> _showSendToPhoneSheet(BuildContext context, IssuedVoucher single) async {
    final l10n = AppLocalizations.of(context)!;
    final colors = pulseColorsOf(context);
    final phoneController = TextEditingController(text: widget.issue.phone);
    final ticketText = formatTicketMessage(
      planName: widget.issue.planName,
      voucher: single,
    );

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: colors.surfaceCard,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (ctx) {
        return Padding(
          padding: EdgeInsets.fromLTRB(20, 20, 20, MediaQuery.of(ctx).viewInsets.bottom + 24),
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
                'Send digital access pass directly to client via WhatsApp or Telegram.',
                style: Theme.of(ctx).textTheme.bodySmall?.copyWith(color: colors.silver),
              ),
              const SizedBox(height: 16),
              TextField(
                controller: phoneController,
                keyboardType: TextInputType.phone,
                autofocus: widget.issue.phone.isEmpty,
                decoration: InputDecoration(
                  labelText: 'Customer Phone (e.g. 08031234567)',
                  prefixIcon: const Icon(Icons.phone_outlined),
                  border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
                ),
              ),
              const SizedBox(height: 18),
              FilledButton.icon(
                onPressed: () async {
                  Navigator.of(ctx).pop();
                  final phone = phoneController.text.trim();
                  final uri = whatsappUri(text: ticketText, phone: phone);
                  await _run(() => openVoucherLink(uri));
                },
                icon: const Icon(Icons.chat_bubble_outline, size: 18),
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
                          color: colors.deepSpace,
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            SelectableText(
                              voucher.code,
                              style: Theme.of(context).textTheme.headlineMedium?.copyWith(
                                    fontSize: 18,
                                    fontFamily: 'monospace',
                                  ),
                            ),
                            Text(formatNaira(voucher.priceKobo), style: Theme.of(context).textTheme.bodyMedium),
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
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: colors.mint.withValues(alpha: 0.3)),
              ),
              child: Text(
                _notice!,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: colors.mint),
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
            onPressed: () => _run(() => openVoucherLink(whatsappUri(text: text, phone: issue.phone))),
            icon: const Icon(Icons.chat_bubble_outline, size: 18),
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
            onPressed: () => _run(() => printVouchers(issue)),
            icon: const Icon(Icons.print_outlined, size: 18),
            label: Text(l10n.printVoucher),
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
                  onPressed: () => _run(() => copyVoucherText(text), done: l10n.copied),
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
