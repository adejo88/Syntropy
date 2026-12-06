class SiteRecord {
  const SiteRecord({required this.id, required this.name});
  final String id;
  final String name;
}

class SessionRecord {
  const SessionRecord({
    required this.entitlementId,
    required this.username,
    required this.siteId,
    required this.siteName,
    required this.routerName,
    required this.uptimeSec,
    required this.totalOctets,
    required this.online,
    this.packageName = '',
    this.phone,
    this.macAddress,
    this.framedIp,
    this.status = '',
    this.expiresAt,
    this.bytesLimit,
    this.inputOctets,
    this.outputOctets,
    this.startedAt,
    this.voucherCode,
  });

  final String entitlementId;
  final String username;
  final String? siteId;
  final String? siteName;
  final String? routerName;
  final int? uptimeSec;
  final int totalOctets;
  final bool online;
  final String packageName;
  final String? phone;
  final String? macAddress;
  final String? framedIp;
  final String status;
  final DateTime? expiresAt;
  final int? bytesLimit;
  final int? inputOctets;
  final int? outputOctets;
  final DateTime? startedAt;

  /// Masked voucher code for this entitlement, when the session was sold as a voucher.
  final String? voucherCode;

  /// Octets the access point sent to the device. RADIUS calls this Acct-Output-Octets.
  int get downloadOctets => outputOctets ?? 0;

  /// Octets the device sent to the access point. RADIUS calls this Acct-Input-Octets.
  int get uploadOctets => inputOctets ?? 0;
}

class PackageRecord {
  const PackageRecord({
    required this.id,
    required this.name,
    required this.priceKobo,
    required this.durationSec,
    required this.active,
    this.serviceType = 'hotspot',
    this.rateLimit = '5M/2M',
    this.dataBytes,
    this.sharedUsers = 1,
    this.framedPool,
  });

  final String id;
  final String name;
  final int priceKobo;
  final int durationSec;
  final bool active;
  final String serviceType;
  final String rateLimit;
  final int? dataBytes;
  final int sharedUsers;
  final String? framedPool;
}

class IssuedVoucher {
  const IssuedVoucher({required this.id, required this.code, required this.priceKobo});

  final String id;
  final String code;
  final int priceKobo;
}

class VoucherIssue {
  const VoucherIssue({
    required this.batchId,
    required this.planName,
    required this.vouchers,
    this.phone = '',
    this.durationSec = 0,
    this.sharedUsers = 1,
    this.maxRedemptions = 1,
  });

  final String batchId;
  final String planName;
  final List<IssuedVoucher> vouchers;
  final String phone;
  final int durationSec;

  /// Devices that may stay online at once on one grant (packages.shared_users).
  final int sharedUsers;

  /// Devices that may redeem this printed code (vouchers.max_redemptions).
  final int maxRedemptions;
}

class CustomerRecord {
  const CustomerRecord({required this.id, required this.phone, required this.name});
  final String id;
  final String phone;
  final String? name;
}

class EntitlementRecord {
  const EntitlementRecord({
    required this.id,
    required this.status,
    required this.packageName,
    required this.expiresAt,
    required this.bytesUsed,
    required this.bytesLimit,
    required this.phone,
  });

  final String id;
  final String status;
  final String packageName;
  final DateTime? expiresAt;
  final int bytesUsed;
  final int? bytesLimit;
  final String? phone;
}

class PaymentRecord {
  const PaymentRecord({
    required this.id,
    required this.status,
    required this.amountKobo,
    required this.packageName,
    required this.phone,
    required this.createdAt,
  });

  final String id;
  final String status;
  final int amountKobo;
  final String packageName;
  final String? phone;
  final DateTime createdAt;
}

class ExpenseRecord {
  const ExpenseRecord({
    required this.id,
    required this.category,
    required this.title,
    required this.amountKobo,
    required this.expenseDate,
    this.notes,
    this.createdAt,
    this.voidedAt,
    this.paidKobo = 0,
    this.evidenceReference = '',
  });

  final String id;
  final String category;
  final String title;
  final int amountKobo;
  final String expenseDate;
  final String? notes;
  final DateTime? createdAt;
  final DateTime? voidedAt;
  final int paidKobo;
  final String evidenceReference;

  bool get voided => voidedAt != null;
  int get payableKobo => (amountKobo - paidKobo).clamp(0, amountKobo);
  bool get fullyPaid => !voided && paidKobo >= amountKobo;
}

/// One `/v1/finance/summary` read: period flows plus standing balances.
///
/// `from`/`to` scoped figures are the *earned* (recognised) view under the
/// ledger's revenue policy; the balance fields are cumulative as of `to`.
class FinanceSnapshot {
  const FinanceSnapshot({
    required this.from,
    required this.to,
    required this.policy,
    required this.revenueKobo,
    required this.earnedKobo,
    required this.returnsKobo,
    required this.collectionsKobo,
    required this.agentTopupsKobo,
    required this.refundsKobo,
    required this.voucherSalesKobo,
    required this.expensesKobo,
    required this.feesKobo,
    required this.profitKobo,
    required this.deferredKobo,
    required this.agentCreditKobo,
    required this.customerCreditKobo,
    required this.unallocatedKobo,
    required this.unverifiedFundingKobo,
    required this.voucherCashKobo,
    required this.providerClearingKobo,
    required this.settlementTransitKobo,
    required this.bankKobo,
    required this.expensePayableKobo,
    required this.balanced,
    required this.closedThrough,
    required this.lastRecognitionAt,
    required this.legacyEntries,
    required this.unscheduledLegacyGrants,
    required this.generatedAt,
  });

  final String from;
  final String to;
  final String policy;

  final int revenueKobo;
  final int earnedKobo;
  final int returnsKobo;
  final int collectionsKobo;
  final int agentTopupsKobo;
  final int refundsKobo;
  final int voucherSalesKobo;
  final int expensesKobo;
  final int feesKobo;
  final int profitKobo;

  final int deferredKobo;
  final int agentCreditKobo;
  final int customerCreditKobo;
  final int unallocatedKobo;
  final int unverifiedFundingKobo;
  final int voucherCashKobo;
  final int providerClearingKobo;
  final int settlementTransitKobo;
  final int bankKobo;
  final int expensePayableKobo;

  final bool balanced;
  final String? closedThrough;
  final DateTime? lastRecognitionAt;
  final int legacyEntries;
  final int unscheduledLegacyGrants;
  final DateTime generatedAt;

  Map<String, Object?> toJson() => {
        'from': from,
        'to': to,
        'revenue_policy': policy,
        'revenue_kobo': revenueKobo,
        'earned_revenue_kobo': earnedKobo,
        'sales_returns_kobo': returnsKobo,
        'collections_kobo': collectionsKobo,
        'agent_topups_kobo': agentTopupsKobo,
        'refunds_kobo': refundsKobo,
        'voucher_sales_kobo': voucherSalesKobo,
        'expenses_kobo': expensesKobo,
        'fees_kobo': feesKobo,
        'profit_kobo': profitKobo,
        'deferred_revenue_kobo': deferredKobo,
        'agent_credit_kobo': agentCreditKobo,
        'customer_credit_kobo': customerCreditKobo,
        'unallocated_kobo': unallocatedKobo,
        'unverified_funding_kobo': unverifiedFundingKobo,
        'voucher_cash_kobo': voucherCashKobo,
        'provider_clearing_kobo': providerClearingKobo,
        'settlement_transit_kobo': settlementTransitKobo,
        'bank_kobo': bankKobo,
        'expense_payable_kobo': expensePayableKobo,
        'balanced': balanced,
        'closed_through': closedThrough,
        'last_recognition_at': lastRecognitionAt?.toUtc().toIso8601String(),
        'legacy_entries': legacyEntries,
        'unscheduled_legacy_grants': unscheduledLegacyGrants,
        'generated_at': generatedAt.toUtc().toIso8601String(),
      };

  /// Parses a `/v1/finance/summary` payload. The API does not echo the period,
  /// so [from]/[to] are supplied by the caller; cached payloads carry them.
  static FinanceSnapshot fromJson(
    Map<String, Object?> json, {
    String from = '',
    String to = '',
  }) {
    int amount(String key) => (json[key] as num?)?.toInt() ?? 0;
    String text(String key) => json[key] as String? ?? '';
    DateTime? timeAt(String key) {
      final raw = json[key];
      return raw is String ? DateTime.tryParse(raw)?.toUtc() : null;
    }

    return FinanceSnapshot(
      from: from.isNotEmpty ? from : text('from'),
      to: to.isNotEmpty ? to : text('to'),
      policy: text('revenue_policy'),
      revenueKobo: amount('revenue_kobo'),
      earnedKobo: amount('earned_revenue_kobo'),
      returnsKobo: amount('sales_returns_kobo'),
      collectionsKobo: amount('collections_kobo'),
      agentTopupsKobo: amount('agent_topups_kobo'),
      refundsKobo: amount('refunds_kobo'),
      voucherSalesKobo: amount('voucher_sales_kobo'),
      expensesKobo: amount('expenses_kobo'),
      feesKobo: amount('fees_kobo'),
      profitKobo: amount('profit_kobo'),
      deferredKobo: amount('deferred_revenue_kobo'),
      agentCreditKobo: amount('agent_credit_kobo'),
      customerCreditKobo: amount('customer_credit_kobo'),
      unallocatedKobo: amount('unallocated_kobo'),
      unverifiedFundingKobo: amount('unverified_funding_kobo'),
      voucherCashKobo: amount('voucher_cash_kobo'),
      providerClearingKobo: amount('provider_clearing_kobo'),
      settlementTransitKobo: amount('settlement_transit_kobo'),
      bankKobo: amount('bank_kobo'),
      expensePayableKobo: amount('expense_payable_kobo'),
      balanced: json['balanced'] as bool? ?? true,
      closedThrough: json['closed_through'] as String?,
      lastRecognitionAt: timeAt('last_recognition_at'),
      legacyEntries: amount('legacy_entries'),
      unscheduledLegacyGrants: amount('unscheduled_legacy_grants'),
      generatedAt: timeAt('generated_at') ?? DateTime.utc(1970),
    );
  }
}

class FinanceExceptionRow {
  const FinanceExceptionRow({
    required this.kind,
    required this.subjectId,
    required this.amountKobo,
    required this.since,
    required this.detail,
  });

  final String kind;
  final String subjectId;
  final int amountKobo;
  final DateTime? since;
  final String detail;
}

/// `/v1/finance/exceptions` caps the feed at 1000 rows and says whether it did.
class FinanceExceptionFeed {
  const FinanceExceptionFeed({required this.items, required this.truncated, this.generatedAt});

  final List<FinanceExceptionRow> items;
  final bool truncated;
  final DateTime? generatedAt;
}
