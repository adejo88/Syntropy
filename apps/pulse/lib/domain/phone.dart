String normalizePhone(String raw) {
  final digits = StringBuffer();
  for (final rune in raw.runes) {
    final char = String.fromCharCode(rune);
    if (char.codeUnitAt(0) >= 48 && char.codeUnitAt(0) <= 57) {
      digits.write(char);
    }
  }
  final d = digits.toString();
  final String out;
  if (d.length == 11 && d.startsWith('0')) {
    out = d;
  } else if (d.length == 13 && d.startsWith('234')) {
    out = '0${d.substring(3)}';
  } else if (d.length == 10 && !d.startsWith('0')) {
    out = '0$d';
  } else {
    return '';
  }
  if (out.length != 11) return '';
  return out;
}
