import 'dart:convert';
import 'dart:io';

import 'package:path_provider/path_provider.dart';
import 'package:syntropy_pulse/features/home/domain/home_snapshot.dart';

abstract class HomeCacheStore {
  Future<HomeSnapshot?> read();
  Future<void> write(HomeSnapshot snapshot);
  Future<void> clear();
}

class FileHomeCacheStore implements HomeCacheStore {
  @override
  Future<void> clear() async {
    final file = await _file();
    if (file.existsSync()) await file.delete();
  }

  @override
  Future<HomeSnapshot?> read() async {
    final file = await _file();
    if (!file.existsSync()) return null;
    final raw = jsonDecode(await file.readAsString());
    if (raw is! Map || raw['version'] != 1) return null;
    return HomeSnapshot.fromJson(Map<String, Object?>.from(raw['snapshot'] as Map));
  }

  @override
  Future<void> write(HomeSnapshot snapshot) async {
    final file = await _file();
    await file.writeAsString(jsonEncode({'version': 1, 'snapshot': snapshot.toJson()}));
  }

  Future<File> _file() async {
    final dir = await getApplicationSupportDirectory();
    await dir.create(recursive: true);
    return File('${dir.path}/home_cache_v1.json');
  }
}

class MemoryHomeCache implements HomeCacheStore {
  HomeSnapshot? value;

  @override
  Future<void> clear() async => value = null;

  @override
  Future<HomeSnapshot?> read() async => value;

  @override
  Future<void> write(HomeSnapshot snapshot) async => value = snapshot;
}
