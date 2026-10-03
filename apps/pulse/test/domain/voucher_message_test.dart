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
}
