String formatNaira(int kobo) {
  final negative = kobo < 0;
  final abs = kobo.abs();
  final naira = abs ~/ 100;
  final rem = abs % 100;
  final body = rem == 0
      ? _group(naira)
      : '${_group(naira)}.${rem.toString().padLeft(2, '0')}';
  return negative ? '-₦$body' : '₦$body';
}

String _group(int value) {
  final digits = value.toString();
  final out = StringBuffer();
  for (var i = 0; i < digits.length; i++) {
    if (i > 0 && (digits.length - i) % 3 == 0) out.write(',');
    out.write(digits[i]);
  }
  return out.toString();
}

String formatBytes(int? bytes) {
  if (bytes == null || bytes <= 0) return '—';
  final gb = bytes / (1024 * 1024 * 1024);
  if (gb >= 1) {
    if (gb == gb.roundToDouble()) {
      return '${gb.toInt()} GB';
    }
    return '${gb.toStringAsFixed(gb >= 10 ? 0 : 1)} GB';
  }
  final mb = bytes / (1024 * 1024);
  if (mb >= 1) {
    if (mb == mb.roundToDouble()) {
      return '${mb.toInt()} MB';
    }
    return '${mb.toStringAsFixed(mb >= 10 ? 0 : 1)} MB';
  }
  return '${(bytes / 1024).round()} KB';
}
