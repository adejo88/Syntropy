import 'package:dio/dio.dart';
import 'package:syntropy_pulse/core/failure/api_failure.dart';
import 'package:syntropy_pulse/core/json.dart';
import 'package:syntropy_pulse/domain/router_health.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_repository.dart';
import 'package:syntropy_pulse/features/session/domain/session_repository.dart';
import 'package:syntropy_pulse/features/session/domain/token_bundle.dart';

class CoreApi implements SessionRepository, OperateRepository {
  CoreApi(this._dio);

  final Dio _dio;

  Future<Map<String, dynamic>> _get(String path, [Map<String, dynamic>? query]) async {
    try {
      final response = await _dio.get<dynamic>(path, queryParameters: query);
      return asMap(response.data);
    } on DioException catch (error) {
      throw mapDio(error);
    }
  }

  Future<Map<String, dynamic>> _post(String path, Map<String, dynamic> body, {bool skipAuth = false, Map<String, dynamic>? headers}) async {
    try {
      final response = await _dio.post<dynamic>(path, data: body, options: Options(extra: {'skipAuth': skipAuth}, headers: headers));
      return asMap(response.data);
    } on DioException catch (error) {
      throw mapDio(error);
    }
  }

  TokenBundle _bundle(Map<String, dynamic> body) {
    final member = asMap(body['member']);
    return TokenBundle(
      accessToken: body['access_token'] as String? ?? '',
      refreshToken: body['refresh_token'] as String? ?? '',
      expiresIn: body['expires_in'] as int? ?? 0,
      userId: member['user_id'] as String? ?? '',
      orgId: member['org_id'] as String? ?? '',
      email: member['email'] as String? ?? '',
      roleRaw: member['role'] as String? ?? '',
    );
  }

  @override
  Future<TokenBundle> login(String email, String password) async {
    return _bundle(await _post('/v1/auth/login', {'email': email, 'password': password}, skipAuth: true));
  }

  @override
  Future<void> logout(String refreshToken) async {
    try {
      await _dio.post<dynamic>('/v1/auth/logout', data: {'refresh_token': refreshToken}, options: Options(extra: {'skipAuth': true}));
    } on DioException catch (error) {
      throw mapDio(error);
    }
  }

  @override
  Future<TokenBundle> refresh(String refreshToken) async {
    return _bundle(await _post('/v1/auth/refresh', {'refresh_token': refreshToken}, skipAuth: true));
  }

  @override
  Future<String> orgName() async {
    final body = await _get('/v1/orgs/me');
    return body['name'] as String? ?? '';
  }

  @override
  Future<FinanceSnapshot> financeSummary({required String from, required String to}) async {
    final body = await _get('/v1/finance/summary', {'from': from, 'to': to});
    return FinanceSnapshot.fromJson(body, from: from, to: to);
  }

  @override
  Future<FinanceExceptionFeed> financeExceptions() async {
    final body = await _get('/v1/finance/exceptions');
    final rows = asItems(body).map((row) {
      return FinanceExceptionRow(
        kind: row['kind'] as String? ?? '',
        subjectId: row['subject_id'] as String? ?? '',
        amountKobo: jsonInt(row['amount_kobo']),
        since: parseTime(row['since']),
        detail: row['detail'] as String? ?? '',
      );
    }).toList();
    return FinanceExceptionFeed(
      items: rows,
      truncated: body['truncated'] as bool? ?? false,
      generatedAt: parseTime(body['generated_at']),
    );
  }

  @override
  Future<List<SiteRecord>> sites() async {
    return asItems(await _get('/v1/sites')).map((row) => SiteRecord(id: row['id'] as String, name: row['name'] as String? ?? '')).toList();
  }

  @override
  Future<List<RouterNode>> routers({String? siteId}) async {
    final query = siteId == null ? null : {'site_id': siteId};
    return asItems(await _get('/v1/routers', query)).map((row) {
      return RouterNode(
        id: row['id'] as String,
        siteId: row['site_id'] as String? ?? '',
        name: row['name'] as String? ?? '',
        siteName: '',
        status: row['status'] as String? ?? '',
        lastHandshake: parseTime(row['last_handshake_at']),
        wgAllowedIp: row['wg_allowed_ip'] as String?,
      );
    }).toList();
  }

  @override
  Future<RouterStatusRecord> routerStatus(String routerId) async {
    final body = await _get('/v1/routers/$routerId/status');
    return RouterStatusRecord(
      routerId: routerId,
      status: body['status'] as String? ?? '',
      online: body['online'] as bool? ?? (body['status'] == 'online'),
      lastHandshakeAt: parseTime(body['last_handshake_at']),
      wgAllowedIp: body['wg_allowed_ip'] as String?,
      cpuLoadPct: (body['cpu_load_pct'] as num?)?.toDouble(),
      memoryUsedPct: (body['memory_used_pct'] as num?)?.toDouble(),
      diskUsedPct: (body['disk_used_pct'] as num?)?.toDouble(),
      temperatureC: (body['temperature_c'] as num?)?.toDouble(),
      uptimeSec: jsonIntOrNull(body['uptime_sec']),
      txBps: jsonIntOrNull(body['tx_bps']),
      rxBps: jsonIntOrNull(body['rx_bps']),
      osVersion: body['os_version'] as String?,
      boardName: body['board_name'] as String?,
      firmware: body['firmware'] as String?,
      telemetryAt: parseTime(body['telemetry_at']),
    );
  }

  @override
  Future<List<SessionRecord>> sessions() async {
    return asItems(await _get('/v1/sessions')).map((row) {
      final radius = row['radius_username'] as String? ?? '';
      final display = row['display_name'] as String? ?? '';
      return SessionRecord(
        entitlementId: row['entitlement_id'] as String? ?? '',
        username: radius.isNotEmpty ? radius : display,
        siteId: row['site_id'] as String?,
        siteName: row['site_name'] as String?,
        routerName: row['router_name'] as String?,
        uptimeSec: jsonIntOrNull(row['session_time_sec']),
        totalOctets: jsonInt(row['total_octets']),
        online: row['online'] as bool? ?? false,
        packageName: row['package_name'] as String? ?? '',
        phone: row['phone'] as String?,
        macAddress: row['mac_address'] as String?,
        framedIp: row['framed_ip'] as String?,
        status: row['status'] as String? ?? '',
        expiresAt: parseTime(row['expires_at']),
        bytesLimit: jsonIntOrNull(row['bytes_limit']),
        inputOctets: jsonIntOrNull(row['input_octets']),
        outputOctets: jsonIntOrNull(row['output_octets']),
        startedAt: parseTime(row['acct_start_time']),
        voucherCode: row['voucher_code'] as String?,
      );
    }).toList();
  }

  @override
  Future<void> kick(String entitlementId) async {
    await _post('/v1/sessions/$entitlementId/kick', {'reason': 'pulse'});
  }

  @override
  Future<List<PackageRecord>> packages() async {
    return asItems(await _get('/v1/packages', {'active': 'true'})).map((row) {
      return PackageRecord(
        id: row['id'] as String? ?? '',
        name: row['name'] as String? ?? '',
        priceKobo: jsonInt(row['price_kobo']),
        durationSec: jsonInt(row['duration_sec']),
        active: row['active'] as bool? ?? true,
        serviceType: row['service_type'] as String? ?? 'hotspot',
        rateLimit: row['rate_limit'] as String? ?? '5M/2M',
        dataBytes: jsonIntOrNull(row['data_bytes']),
        sharedUsers: jsonInt(row['shared_users'] ?? 1),
        framedPool: row['framed_pool'] as String?,
      );
    }).toList();
  }

  @override
  Future<PackageRecord> createPackage({
    required String name,
    required String serviceType,
    required int priceKobo,
    required int durationSec,
    required String rateLimit,
    int? dataBytes,
    int sharedUsers = 1,
    String? framedPool,
  }) async {
    final payload = <String, dynamic>{
      'name': name,
      'service_type': serviceType,
      'price_kobo': priceKobo,
      'duration_sec': durationSec,
      'data_bytes': dataBytes,
      'rate_limit': rateLimit,
      'shared_users': sharedUsers,
      'active': true,
      if (serviceType == 'pppoe' && framedPool != null && framedPool.isNotEmpty) 'framed_pool': framedPool,
    };
    final body = await _post('/v1/packages', payload);
    return PackageRecord(
      id: body['id'] as String? ?? '',
      name: body['name'] as String? ?? name,
      priceKobo: jsonInt(body['price_kobo']),
      durationSec: jsonInt(body['duration_sec']),
      active: body['active'] as bool? ?? true,
      serviceType: body['service_type'] as String? ?? serviceType,
      rateLimit: body['rate_limit'] as String? ?? rateLimit,
      dataBytes: jsonIntOrNull(body['data_bytes']),
      sharedUsers: jsonInt(body['shared_users'] ?? sharedUsers),
      framedPool: body['framed_pool'] as String?,
    );
  }

  @override
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
    int maxRedemptions = 1,
  }) async {
    final body = await _post('/v1/vouchers/batches', {
      'package_id': packageId,
      'quantity': quantity,
      'unit_price_kobo': unitPriceKobo,
      'max_redemptions': maxRedemptions < 1 ? 1 : maxRedemptions,
    });
    final raw = body['vouchers'];
    final vouchers = <IssuedVoucher>[];
    if (raw is List) {
      for (final item in raw) {
        final row = asMap(item);
        vouchers.add(IssuedVoucher(id: row['id'] as String? ?? '', code: row['code'] as String? ?? '', priceKobo: jsonInt(row['price_kobo'])));
      }
    }
    return VoucherIssue(
      batchId: body['batch_id'] as String? ?? '',
      planName: planName,
      vouchers: vouchers,
      maxRedemptions: maxRedemptions < 1 ? 1 : maxRedemptions,
    );
  }

  @override
  Future<List<CustomerRecord>> customers(String phone) async {
    return asItems(await _get('/v1/customers', {'q': phone})).map((row) {
      return CustomerRecord(id: row['id'] as String, phone: row['phone'] as String? ?? phone, name: row['name'] as String?);
    }).toList();
  }

  @override
  Future<List<EntitlementRecord>> entitlements(String phone) async {
    return asItems(await _get('/v1/entitlements', {'phone': phone})).map((row) {
      return EntitlementRecord(
        id: row['id'] as String,
        status: row['status'] as String? ?? '',
        packageName: row['package_name'] as String? ?? '',
        expiresAt: parseTime(row['expires_at']),
        bytesUsed: row['bytes_used'] as int? ?? 0,
        bytesLimit: row['bytes_limit'] as int?,
        phone: row['phone'] as String?,
      );
    }).toList();
  }

  @override
  Future<void> extend(String id, int extendSec) async {
    await _post('/v1/entitlements/$id/extend', {'extend_sec': extendSec});
  }

  @override
  Future<void> revoke(String id) async {
    await _post('/v1/entitlements/$id/revoke', {'reason': 'pulse'});
  }

  @override
  Future<List<PaymentRecord>> payments() async {
    return asItems(await _get('/v1/payments/recent')).map((row) {
      return PaymentRecord(
        id: row['id'] as String,
        status: row['status'] as String? ?? '',
        amountKobo: row['amount_kobo'] as int? ?? 0,
        packageName: row['package_name'] as String? ?? '',
        phone: row['phone'] as String?,
        createdAt: parseTime(row['created_at']) ?? DateTime.utc(1970),
      );
    }).toList();
  }

  @override
  Future<String> registerDevice({required String platform, required String token, required String appVersion}) async {
    final body = await _post('/v1/me/devices', {'platform': platform, 'push_token': token, 'app_version': appVersion});
    return body['id'] as String? ?? '';
  }

  @override
  Future<void> deleteDevice(String id) async {
    try {
      await _dio.delete<dynamic>('/v1/me/devices/$id');
    } on DioException catch (error) {
      throw mapDio(error);
    }
  }

  @override
  Future<List<ExpenseRecord>> expenses() async {
    return asItems(await _get('/v1/expenses')).map(parseExpense).toList();
  }

  ExpenseRecord parseExpense(Map<String, dynamic> row) {
    return ExpenseRecord(
      id: row['id'] as String? ?? '',
      category: row['category'] as String? ?? 'other',
      title: row['title'] as String? ?? '',
      amountKobo: jsonInt(row['amount_kobo']),
      expenseDate: row['expense_date'] as String? ?? '',
      notes: row['notes'] as String?,
      createdAt: parseTime(row['created_at']),
      voidedAt: parseTime(row['voided_at']),
      paidKobo: jsonInt(row['paid_kobo']),
      evidenceReference: row['evidence_reference'] as String? ?? '',
    );
  }

  @override
  Future<ExpenseRecord> createExpense({
    required String category,
    required String title,
    required int amountKobo,
    required String expenseDate,
    required String evidenceReference,
    required String idempotencyKey,
    String? notes,
  }) async {
    final payload = <String, dynamic>{
      'category': category,
      'title': title,
      'amount_kobo': amountKobo,
      'expense_date': expenseDate,
      'evidence_reference': evidenceReference,
      if (notes != null && notes.isNotEmpty) 'notes': notes,
    };
    final body = await _post('/v1/expenses', payload, headers: {'Idempotency-Key': idempotencyKey});
    return parseExpense(body);
  }

  @override
  Future<void> voidExpense(String id, {required String reason}) async {
    try {
      await _dio.delete<dynamic>('/v1/expenses/$id', data: {'reason': reason});
    } on DioException catch (error) {
      throw mapDio(error);
    }
  }
}
