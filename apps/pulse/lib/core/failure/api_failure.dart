import 'package:dio/dio.dart';

sealed class ApiFailure implements Exception {
  const ApiFailure(this.message);
  final String message;
}

class ApiUnauthorized extends ApiFailure {
  const ApiUnauthorized([super.message = 'Invalid credentials']);
}

class ApiRateLimited extends ApiFailure {
  const ApiRateLimited([super.message = 'Too many login attempts']);
}

class ApiOffline extends ApiFailure {
  const ApiOffline([super.message = 'You are offline.']);
}

class ApiRejected extends ApiFailure {
  const ApiRejected(this.code, String message) : super(message);
  final String code;
}

class ApiUnexpected extends ApiFailure {
  const ApiUnexpected([super.message = 'Something went wrong.']);
}

ApiFailure mapDio(DioException error) {
  if (error.type == DioExceptionType.connectionError ||
      error.type == DioExceptionType.connectionTimeout ||
      error.type == DioExceptionType.sendTimeout ||
      error.type == DioExceptionType.receiveTimeout) {
    return const ApiOffline();
  }
  final status = error.response?.statusCode;
  final parsed = _body(error.response?.data);
  if (status == 401) return ApiUnauthorized(parsed?.$2 ?? 'Invalid credentials');
  if (status == 429) return ApiRateLimited(parsed?.$2 ?? 'Too many login attempts');
  if (parsed != null) return ApiRejected(parsed.$1, parsed.$2);
  return const ApiUnexpected();
}

(String, String)? _body(Object? data) {
  if (data is! Map) return null;
  final error = data['error'];
  if (error is! Map) return null;
  final code = error['code'];
  final message = error['message'];
  if (code is! String || message is! String || message.isEmpty) return null;
  return (code, message);
}
