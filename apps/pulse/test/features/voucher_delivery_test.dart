import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_delivery.dart';

void main() {
  group('voucher_delivery helpers', () {
    test(
      'formatPdfPrice formats kobo into safe NGN string without unicode missing glyphs',
      () {
        expect(formatPdfPrice(0), 'Free');
        expect(formatPdfPrice(-100), 'Free');
        expect(formatPdfPrice(50000), 'NGN 500');
        expect(formatPdfPrice(40000), 'NGN 400');
        expect(formatPdfPrice(45050), 'NGN 450.50');
      },
    );

    test('formatPdfSerial formats serial correctly with ASCII dots', () {
      expect(formatPdfSerial('B7K49MP2X5'), 'SN B7K4..X5');
      expect(formatPdfSerial('AB12'), 'SN AB12');
    });

    test('formatPdfExpiry formats compact expiry matching web app', () {
      expect(formatPdfExpiry(''), 'Exp 90d');
      expect(formatPdfExpiry(null), 'Exp 90d');
      expect(formatPdfExpiry('90 days'), 'Exp 90d');
      expect(formatPdfExpiry('24 hours'), 'Exp 24h');
      expect(formatPdfExpiry('7 days from issue'), 'Exp 7d');
      expect(formatPdfExpiry('30d'), 'Exp 30d');
    });

    test(
      'buildVouchersDocument generates valid A4 document with 3x8 table grid',
      () async {
        final vouchers = List.generate(
          24,
          (i) => IssuedVoucher(id: 'v$i', code: 'CODE$i', priceKobo: 50000),
        );
        final issue = VoucherIssue(
          batchId: 'b1',
          planName: '1-Day Unlimited',
          vouchers: vouchers,
        );

        final doc = buildVouchersDocument(
          issue,
          thermal: false,
          orgName: 'UCL Bauchi Park',
        );
        expect(doc.document.pdfPageList.pages, isNotEmpty);
        final bytes = await doc.save();
        expect(bytes, isNotEmpty);
      },
    );

    test(
      'writeVoucherXFile stores a named png so WhatsApp receives an image',
      () async {
        final dir = await Directory.systemTemp.createTemp('voucher-share');
        addTearDown(() => dir.delete(recursive: true));
        final bytes = Uint8List.fromList([137, 80, 78, 71, 13, 10, 26, 10]);

        final file = await writeVoucherXFile(
          bytes,
          fileName: 'syntropy-voucher.png',
          mimeType: 'image/png',
          directory: dir,
        );

        expect(file.name, 'syntropy-voucher.png');
        expect(file.mimeType, 'image/png');
        expect(file.path, endsWith('syntropy-voucher.png'));
        expect(await File(file.path).readAsBytes(), bytes);
      },
    );

    test(
      'buildVouchersDocument generates valid thermal roll document',
      () async {
        final vouchers = [
          const IssuedVoucher(id: 'v1', code: 'B7K49MP2X5', priceKobo: 20000),
        ];
        final issue = VoucherIssue(
          batchId: 'b1',
          planName: '1-Day Unlimited',
          vouchers: vouchers,
        );

        final doc = buildVouchersDocument(
          issue,
          thermal: true,
          orgName: 'UCL Bauchi Park',
        );
        expect(doc.document.pdfPageList.pages, isNotEmpty);
        final bytes = await doc.save();
        expect(bytes, isNotEmpty);
      },
    );
  });
}
