import 'package:flutter_riverpod/flutter_riverpod.dart';

final pulseLogProvider = Provider<PulseLog>((ref) => PulseLog());

class PulseLog {
  final lines = <String>[];

  void event(String name, {String? code}) {
    final raw = code == null ? name : '$name $code';
    lines.add(raw.replaceAll(RegExp(r'\d{7,}'), ''));
  }
}
