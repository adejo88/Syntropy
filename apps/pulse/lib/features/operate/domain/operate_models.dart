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
  const VoucherIssue({required this.batchId, required this.planName, required this.vouchers, this.phone = ''});

  final String batchId;
  final String planName;
  final List<IssuedVoucher> vouchers;
  final String phone;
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
  });

  final String id;
  final String category;
  final String title;
  final int amountKobo;
  final String expenseDate;
  final String? notes;
  final DateTime? createdAt;
  final DateTime? voidedAt;
}
