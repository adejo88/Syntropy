import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';

void main() {
  const one = IssuedVoucher(id: 'v', code: 'ABCD-EFGH', priceKobo: 50000);

  test('one voucher names the plan and the portal step', () {
    final text = voucherText(planName: 'Daily', vouchers: const [one]);
    expect(text, contains('Daily'));
    expect(text, contains('ABCD-EFGH'));
    expect(text, contains('Voucher'));
  });

  test('whatsapp uses the customer number and telegram stays a share link', () {
    final text = voucherText(planName: 'Daily', vouchers: const [one]);
    expect(whatsappUri(text: text, phone: '08031234567').toString(), contains('wa.me/2348031234567'));
    expect(whatsappUri(text: text).toString(), contains('https://wa.me/?text='));
    expect(telegramUri(text).host, 't.me');
    expect(telegramUri(text).path, '/share/url');
  });

  test('plan length prefers whole days', () {
    expect(planLength(86400), '1 day');
    expect(planLength(7200), '2 hours');
  });

  test('voucherIssuerName uses the organisation name and falls back to Syntropy', () {
    expect(voucherIssuerName('UCL Bauchi Park'), 'UCL Bauchi Park');
    expect(voucherIssuerName('  Cafe WiFi  '), 'Cafe WiFi');
    expect(voucherIssuerName(null), 'Syntropy');
    expect(voucherIssuerName(''), 'Syntropy');
    expect(voucherIssuerName('   '), 'Syntropy');
  });

  test('voucherIssuerMark uppercases the organisation for print cards', () {
    expect(voucherIssuerMark('UCL Bauchi Park'), 'UCL BAUCHI PARK');
    expect(voucherIssuerMark(''), 'SYNTROPY');
  });

  test('code seats and simultaneous devices are different guest labels', () {
    expect(codeSeatsLabel(1), '1 device can use this code');
    expect(codeSeatsLabel(3), '3 devices can use this code');
    expect(simultaneousDevicesLabel(1), '1 device online at a time');
    expect(simultaneousDevicesLabel(4), '4 online at the same time');
    expect(
      voucherGuestFootnote(sharedUsers: 1, maxRedemptions: 1),
      '1 device online at a time · 1 device can use this code',
    );
    expect(
      voucherGuestFootnote(sharedUsers: 4, maxRedemptions: 25),
      '4 online at the same time · 25 devices can use this code',
    );
  });
}
