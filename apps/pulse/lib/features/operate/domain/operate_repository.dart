import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';

abstract class OperateRepository {
  Future<FinanceSnapshot> financeSummary({required String from, required String to});
  Future<FinanceExceptionFeed> financeExceptions();
  Future<List<SiteRecord>> sites();
  Future<List<RouterNode>> routers({String? siteId});
  Future<RouterStatusRecord> routerStatus(String routerId);
  Future<List<SessionRecord>> sessions();
  Future<void> kick(String entitlementId);
  Future<List<PackageRecord>> packages();
  Future<PackageRecord> createPackage({
    required String name,
    required String serviceType,
    required int priceKobo,
    required int durationSec,
    required String rateLimit,
    int? dataBytes,
    int sharedUsers = 1,
    String? framedPool,
  });
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
    int maxRedemptions = 1,
  });
  Future<List<CustomerRecord>> customers(String phone);
  Future<List<EntitlementRecord>> entitlements(String phone);
  Future<void> extend(String id, int extendSec);
  Future<void> revoke(String id);
  Future<List<PaymentRecord>> payments();
  Future<String> orgName();
  Future<String> registerDevice({required String platform, required String token, required String appVersion});
  Future<void> deleteDevice(String id);
  Future<List<ExpenseRecord>> expenses();
  Future<ExpenseRecord> createExpense({
    required String category,
    required String title,
    required int amountKobo,
    required String expenseDate,
    required String evidenceReference,
    required String idempotencyKey,
    String? notes,
  });
  Future<void> voidExpense(String id, {required String reason});
}
