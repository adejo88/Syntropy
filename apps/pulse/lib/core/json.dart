int jsonInt(Object? value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return fallback;
}

int? jsonIntOrNull(Object? value) {
  if (value == null) return null;
  return jsonInt(value);
}

DateTime? parseTime(Object? raw) {
  if (raw is! String || raw.isEmpty) return null;
  return DateTime.tryParse(raw)?.toUtc();
}

Map<String, dynamic> asMap(Object? data) {
  if (data is Map<String, dynamic>) return data;
  if (data is Map) return Map<String, dynamic>.from(data);
  return {};
}

List<Map<String, dynamic>> asItems(Object? data) {
  final map = asMap(data);
  final items = map['items'];
  if (items is! List) return const [];
  return items.map(asMap).toList();
}
