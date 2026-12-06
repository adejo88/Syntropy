import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/domain/phone.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';

String planLength(int durationSec) {
  if (durationSec <= 0) return '';
  if (durationSec % 86400 == 0) {
    final days = durationSec ~/ 86400;
    return days == 1 ? '1 day' : '$days days';
  }
  if (durationSec % 3600 == 0) {
    final hours = durationSec ~/ 3600;
    return hours == 1 ? '1 hour' : '$hours hours';
  }
  final minutes = (durationSec / 60).ceil();
  return minutes == 1 ? '1 minute' : '$minutes minutes';
}

String clockSpan(int seconds) {
  final hours = seconds ~/ 3600;
  final minutes = (seconds % 3600) ~/ 60;
  if (hours > 0) return '${hours}h ${minutes}m';
  if (minutes > 0) return '${minutes}m';
  return '${seconds}s';
}

/// Concurrent devices one grant may keep online. A missing or zero count is the
/// single-device default stored on packages.shared_users.
String deviceCountLabel(int count) => simultaneousDevicesLabel(count);

/// How many devices may redeem the printed code (max_redemptions).
String codeSeatsLabel(int count) {
  final n = count < 1 ? 1 : count;
  return n == 1 ? '1 device can use this code' : '$n devices can use this code';
}

/// How many devices may stay online on one grant (shared_users).
String simultaneousDevicesLabel(int count) {
  final n = count < 1 ? 1 : count;
  return n == 1 ? '1 device online at a time' : '$n online at the same time';
}

/// Guest print/ticket footer. Seats on the code are not concurrent sessions.
String voucherGuestFootnote({int? sharedUsers, int? maxRedemptions}) {
  final parts = <String>[];
  if (sharedUsers != null) {
    parts.add(simultaneousDevicesLabel(sharedUsers));
  }
  if (maxRedemptions != null) {
    parts.add(codeSeatsLabel(maxRedemptions));
  }
  return parts.isEmpty ? 'Wi-Fi access' : parts.join(' · ');
}

const kDefaultVoucherIssuer = 'Syntropy';

/// Tenant organisation on the voucher. Blank names fall back to the platform.
String voucherIssuerName(String? name) {
  final trimmed = name?.trim() ?? '';
  return trimmed.isEmpty ? kDefaultVoucherIssuer : trimmed;
}

/// Print/share mark. Thermal, A4, and the digital pass already uppercase the brand.
String voucherIssuerMark(String? name) => voucherIssuerName(name).toUpperCase();

/// Customer-facing copy. Core stores WhatsApp and Telegram credentials for the
/// org's own ops channel, not for handing a code to one customer, so the phone
/// sends this text through the operator's apps.
String voucherText({required String planName, required List<IssuedVoucher> vouchers}) {
  final codes = [for (final voucher in vouchers) voucher.code].where((code) => code.isNotEmpty).toList();
  final shown = codes.isEmpty ? '' : codes.join('\n');
  if (codes.length <= 1) {
    final plan = planName.isEmpty ? '' : ' for $planName';
    return 'Here is your Wi-Fi voucher$plan: $shown\nOpen the Wi-Fi portal and enter this code under "Voucher".';
  }
  final title = planName.isEmpty ? 'Wi-Fi vouchers' : 'Wi-Fi vouchers for $planName';
  return '$title\n$shown\nOpen the Wi-Fi portal and enter a code under "Voucher".';
}

/// Formatted digital ticket text for WhatsApp or Telegram message dispatch.
String formatTicketMessage({
  required String planName,
  required IssuedVoucher voucher,
  int durationSec = 0,
  int sharedUsers = 1,
  int maxRedemptions = 1,
  String portalUrl = 'https://connect.syntropy.com.ng',
  String? orgName,
}) {
  final code = voucher.code;
  final price = formatNaira(voucher.priceKobo);
  final dur = durationSec > 0 ? planLength(durationSec) : 'Active on login';
  final plan = planName.isEmpty ? 'Wi-Fi Access' : planName;
  return '🎟️ ${voucherIssuerMark(orgName)} WI-FI ACCESS PASS\n'
      '━━━━━━━━━━━━━━━━━━━━\n'
      'Plan: $plan\n'
      'Price: $price\n'
      'Duration: $dur\n'
      '${simultaneousDevicesLabel(sharedUsers)}\n'
      '${codeSeatsLabel(maxRedemptions)}\n\n'
      'VOUCHER CODE:\n'
      '$code\n\n'
      'Open the Wi-Fi portal and enter this code under "Voucher", or visit:\n'
      '$portalUrl?code=$code\n'
      '━━━━━━━━━━━━━━━━━━━━';
}

Uri whatsappUri({required String text, String phone = ''}) {
  final local = phone.isEmpty ? '' : normalizePhone(phone);
  final path = local.isEmpty ? '/' : '/234${local.substring(1)}';
  return Uri.https('wa.me', path, {'text': text});
}

Uri telegramUri(String text) {
  return Uri.https('t.me', '/share/url', {'text': text});
}
