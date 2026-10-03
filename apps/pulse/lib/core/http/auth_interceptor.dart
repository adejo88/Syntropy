import 'package:dio/dio.dart';
import 'package:syntropy_pulse/core/clock/app_clock.dart';
import 'package:syntropy_pulse/core/http/access_memory.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';

class AuthInterceptor extends Interceptor {
  AuthInterceptor({
    required Dio dio,
    required Dio refreshDio,
    required this.memory,
    required this.tokens,
    required this.clock,
    required this.onCleared,
  }) : _dio = dio,
       _refreshDio = refreshDio;

  final Dio _dio;
  final Dio _refreshDio;
  final AccessMemory memory;
  final TokenStore tokens;
  final AppClock clock;
  final void Function() onCleared;
  Future<String?>? _flight;

  @override
  void onRequest(RequestOptions options, RequestInterceptorHandler handler) async {
    if (options.extra['skipAuth'] == true) {
      handler.next(options);
      return;
    }
    final exp = memory.expiresAt;
    if (memory.refreshToken != null && exp != null && exp.difference(clock.now()) < const Duration(seconds: 60)) {
      await _singleFlight();
    }
    final token = memory.accessToken;
    if (token != null) {
      options.headers['Authorization'] = 'Bearer $token';
    }
    handler.next(options);
  }

  @override
  void onError(DioException err, ErrorInterceptorHandler handler) async {
    final status = err.response?.statusCode;
    final skip = err.requestOptions.extra['skipAuth'] == true;
    final retried = err.requestOptions.extra['retried'] == true;
    if (status != 401 || skip || retried) {
      handler.next(err);
      return;
    }
    final access = await _singleFlight();
    if (access == null) {
      onCleared();
      handler.next(err);
      return;
    }
    final req = err.requestOptions;
    req.extra['retried'] = true;
    req.headers['Authorization'] = 'Bearer $access';
    try {
      handler.resolve(await _dio.fetch(req));
    } on DioException catch (error) {
      handler.next(error);
    }
  }

  Future<String?> _singleFlight() {
    final existing = _flight;
    if (existing != null) return existing;
    final future = _refresh();
    _flight = future;
    return future.whenComplete(() => _flight = null);
  }

  Future<String?> _refresh() async {
    final refresh = memory.refreshToken;
    if (refresh == null || refresh.isEmpty) return null;
    try {
      final response = await _refreshDio.post<Map<String, dynamic>>(
        '/v1/auth/refresh',
        data: {'refresh_token': refresh},
      );
      final body = response.data;
      if (body == null) return null;
      final access = body['access_token'] as String?;
      final next = body['refresh_token'] as String?;
      final expires = body['expires_in'];
      if (access == null || next == null || expires is! int) return null;
      memory.apply(access: access, refresh: next, expiresIn: expires, now: clock.now());
      await tokens.write(next);
      return access;
    } on DioException {
      memory.clear();
      await tokens.delete();
      return null;
    }
  }
}
