import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/core/clock/app_clock.dart';
import 'package:syntropy_pulse/core/http/access_memory.dart';
import 'package:syntropy_pulse/core/http/auth_interceptor.dart';
import 'package:syntropy_pulse/core/storage/token_store.dart';

class _Clock implements AppClock {
  @override
  DateTime now() => DateTime.utc(2026, 10, 17, 12);
}

class _Adapter implements HttpClientAdapter {
  _Adapter(this.handler);

  final Future<ResponseBody> Function(RequestOptions options) handler;

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(RequestOptions options, Stream<Uint8List>? requestStream, Future<void>? cancelFuture) {
    return handler(options);
  }
}

ResponseBody _json(int status, Object body) {
  return ResponseBody.fromString(
    jsonEncode(body),
    status,
    headers: {
      Headers.contentTypeHeader: ['application/json'],
    },
  );
}

void main() {
  test('a rejected refresh deletes the stored token and signs out', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    final memory = AccessMemory();
    final clock = _Clock();
    memory.apply(access: 'access-1', refresh: 'refresh-1', expiresIn: 3600, now: clock.now());
    var cleared = 0;
    final dio = Dio(BaseOptions(baseUrl: 'http://127.0.0.1:8088'));
    final refreshDio = Dio(BaseOptions(baseUrl: 'http://127.0.0.1:8088'));
    final adapter = _Adapter((options) async {
      if (options.uri.path.endsWith('/v1/auth/refresh')) {
        return _json(401, {
          'error': {'code': 'AUTH_UNAUTHORIZED', 'message': 'Invalid refresh token'},
        });
      }
      return _json(401, {});
    });
    dio.httpClientAdapter = adapter;
    refreshDio.httpClientAdapter = adapter;
    dio.interceptors.add(
      AuthInterceptor(
        dio: dio,
        refreshDio: refreshDio,
        memory: memory,
        tokens: tokens,
        clock: clock,
        onCleared: () => cleared++,
      ),
    );

    await expectLater(dio.get<dynamic>('/v1/home'), throwsA(isA<DioException>()));

    expect(cleared, 1);
    expect(await tokens.read(), isNull);
    expect(memory.refreshToken, isNull);
  });

  test('a network failure keeps the refresh token and the session', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    final memory = AccessMemory();
    final clock = _Clock();
    memory.apply(access: 'access-1', refresh: 'refresh-1', expiresIn: 3600, now: clock.now());
    var cleared = 0;
    final dio = Dio(BaseOptions(baseUrl: 'http://127.0.0.1:8088'));
    final refreshDio = Dio(BaseOptions(baseUrl: 'http://127.0.0.1:8088'));
    final adapter = _Adapter((options) async {
      if (options.uri.path.endsWith('/v1/auth/refresh')) {
        throw DioException(requestOptions: options, type: DioExceptionType.connectionError);
      }
      return _json(401, {});
    });
    dio.httpClientAdapter = adapter;
    refreshDio.httpClientAdapter = adapter;
    dio.interceptors.add(
      AuthInterceptor(
        dio: dio,
        refreshDio: refreshDio,
        memory: memory,
        tokens: tokens,
        clock: clock,
        onCleared: () => cleared++,
      ),
    );

    await expectLater(dio.get<dynamic>('/v1/home'), throwsA(isA<DioException>()));

    expect(cleared, 0);
    expect(await tokens.read(), 'refresh-1');
    expect(memory.refreshToken, 'refresh-1');
  });

  test('a successful refresh rotates the stored token and retries', () async {
    final tokens = MemoryTokenStore()..value = 'refresh-1';
    final memory = AccessMemory();
    final clock = _Clock();
    memory.apply(access: 'access-1', refresh: 'refresh-1', expiresIn: 3600, now: clock.now());
    var cleared = 0;
    final dio = Dio(BaseOptions(baseUrl: 'http://127.0.0.1:8088'));
    final refreshDio = Dio(BaseOptions(baseUrl: 'http://127.0.0.1:8088'));
    final adapter = _Adapter((options) async {
      if (options.uri.path.endsWith('/v1/auth/refresh')) {
        return _json(200, {
          'access_token': 'access-2',
          'refresh_token': 'refresh-2',
          'expires_in': 900,
        });
      }
      if (options.headers['Authorization'] == 'Bearer access-2') {
        return _json(200, {'ok': true});
      }
      return _json(401, {});
    });
    dio.httpClientAdapter = adapter;
    refreshDio.httpClientAdapter = adapter;
    dio.interceptors.add(
      AuthInterceptor(
        dio: dio,
        refreshDio: refreshDio,
        memory: memory,
        tokens: tokens,
        clock: clock,
        onCleared: () => cleared++,
      ),
    );

    final response = await dio.get<Map<String, dynamic>>('/v1/home');

    expect(response.data?['ok'], isTrue);
    expect(cleared, 0);
    expect(await tokens.read(), 'refresh-2');
    expect(memory.accessToken, 'access-2');
  });
}
