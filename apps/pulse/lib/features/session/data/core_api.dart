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

  Future<Map<String, dynamic>> _post(String path, Map<String, dynamic> body, {bool skipAuth = false}) async {
    try {
      final response = await _dio.post<dynamic>(path, data: body, options: Options(extra: {'skipAuth': skipAuth}));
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
  Future<int> revenueKobo(String date) async {
    final body = await _get('/v1/reports/revenue', {
      'from': date,
      'to': date,
      'group_by': 'day',
      'tz': 'Africa/Lagos',
    });
    return body['total_kobo'] as int? ?? 0;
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
      );
    }).toList();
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
      );
    }).toList();
  }

  @override
  Future<VoucherIssue> issueVouchers({
    required String packageId,
    required String planName,
    required int quantity,
    required int unitPriceKobo,
  }) async {
    final body = await _post('/v1/vouchers/batches', {
      'package_id': packageId,
      'quantity': quantity,
      'unit_price_kobo': unitPriceKobo,
    });
    final raw = body['vouchers'];
    final vouchers = <IssuedVoucher>[];
    if (raw is List) {
      for (final item in raw) {
        final row = asMap(item);
        vouchers.add(IssuedVoucher(id: row['id'] as String? ?? '', code: row['code'] as String? ?? '', priceKobo: jsonInt(row['price_kobo'])));
      }
    }
    return VoucherIssue(batchId: body['batch_id'] as String? ?? '', planName: planName, vouchers: vouchers);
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
}
