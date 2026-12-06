import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_pages.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_tall_card.dart';
import 'package:syntropy_pulse/l10n/app_localizations.dart';

void main() {
  group('formatVoucherCode', () {
    test('groups 10-char Crockford code as 5-5', () {
      expect(formatVoucherCode('B7K49MP2X5'), 'B7K49-MP2X5');
    });

    test('groups 12-char code into 4-character chunks', () {
      expect(formatVoucherCode('SS1939546808'), 'SS19-3954-6808');
    });

    test('normalizes lowercase and removes existing separators', () {
      expect(formatVoucherCode('b7k49-mp2x5'), 'B7K49-MP2X5');
    });

    test('leaves short codes untouched', () {
      expect(formatVoucherCode('AB12'), 'AB12');
    });
  });

  group('formatTicketMessage', () {
    test('contains pass emojis, plan name, price, code and portal link', () {
      const voucher = IssuedVoucher(
        id: 'v1',
        code: 'B7K49MP2X5',
        priceKobo: 50000,
      );
      final msg = formatTicketMessage(
        planName: '1-Day Unlimited',
        voucher: voucher,
        durationSec: 86400,
        portalUrl: 'https://connect.syntropy.com.ng',
        orgName: 'UCL Bauchi Park',
      );

      expect(msg, contains('UCL BAUCHI PARK WI-FI ACCESS PASS'));
      expect(msg, isNot(contains('SYNTROPY WI-FI ACCESS PASS')));
      expect(msg, contains('1-Day Unlimited'));
      expect(msg, contains('₦500'));
      expect(msg, contains('1 day'));
      expect(msg, contains('1 device online at a time'));
      expect(msg, contains('1 device can use this code'));
      expect(msg, contains('B7K49MP2X5'));
      expect(msg, contains('https://connect.syntropy.com.ng?code=B7K49MP2X5'));
    });

    test('states seats on the code separately from simultaneous online devices', () {
      const voucher = IssuedVoucher(
        id: 'v1',
        code: 'B7K49MP2X5',
        priceKobo: 50000,
      );
      final msg = formatTicketMessage(
        planName: 'Family Week',
        voucher: voucher,
        sharedUsers: 1,
        maxRedemptions: 4,
      );
      expect(msg, contains('1 device online at a time'));
      expect(msg, contains('4 devices can use this code'));
      expect(msg, isNot(contains('4 redemptions')));
      expect(codeSeatsLabel(1), '1 device can use this code');
      expect(simultaneousDevicesLabel(1), '1 device online at a time');
    });

    test('falls back to Syntropy when organisation name is blank', () {
      const voucher = IssuedVoucher(
        id: 'v1',
        code: 'B7K49MP2X5',
        priceKobo: 50000,
      );
      final msg = formatTicketMessage(
        planName: 'Daily',
        voucher: voucher,
        orgName: '   ',
      );
      expect(msg, contains('SYNTROPY WI-FI ACCESS PASS'));
    });
  });

  group('VoucherTallCard Widget', () {
    testWidgets(
      'renders plan name, formatted price, grouped code, and QR painter',
      (tester) async {
        const voucher = IssuedVoucher(
          id: 'v1',
          code: 'B7K49MP2X5',
          priceKobo: 50000,
        );
        var copied = false;

        await tester.pumpWidget(
          MaterialApp(
            home: Scaffold(
              body: SingleChildScrollView(
                child: VoucherTallCard(
                  voucher: voucher,
                  planName: '1-Day Unlimited',
                  durationSec: 86400,
                  orgName: 'UCL Bauchi Park',
                  onCopy: () => copied = true,
                ),
              ),
            ),
          ),
        );

        expect(find.text('UCL BAUCHI PARK'), findsOneWidget);
        expect(find.text('SYNTROPY'), findsNothing);
        expect(find.text('SECURE PASS'), findsNothing);
        expect(find.text('1-DAY UNLIMITED'), findsOneWidget);
        expect(find.text('₦500'), findsOneWidget);
        expect(find.text('B7K49-MP2X5'), findsOneWidget);
        expect(find.text('1 device online at a time'), findsOneWidget);
        expect(find.text('1 device can use this code'), findsOneWidget);
        expect(find.text('SCAN TO AUTO-CONNECT'), findsOneWidget);
        expect(find.byType(CustomPaint), findsWidgets);
        expect(find.byIcon(Icons.copy), findsNothing);

        // Verify tapping centered voucher code box triggers copy callback
        await tester.tap(find.text('B7K49-MP2X5'));
        expect(copied, isTrue);
      },
    );
  });

  group('VoucherIssuedPage with Single Voucher', () {
    testWidgets('displays VoucherTallCard and Send to Phone Number button', (
      tester,
    ) async {
      const issue = VoucherIssue(
        batchId: 'b1',
        planName: '1-Day Pass',
        phone: '08031234567',
        vouchers: [
          IssuedVoucher(id: 'v1', code: 'SS1939546808', priceKobo: 20000),
        ],
      );

      await tester.pumpWidget(
        const ProviderScope(
          child: MaterialApp(
            localizationsDelegates: [
              AppLocalizations.delegate,
              GlobalMaterialLocalizations.delegate,
              GlobalWidgetsLocalizations.delegate,
              GlobalCupertinoLocalizations.delegate,
            ],
            supportedLocales: [Locale('en')],
            home: VoucherIssuedPage(issue: issue),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(VoucherTallCard), findsOneWidget);

      // Scroll down to reveal actions
      await tester.drag(find.byType(ListView), const Offset(0, -350));
      await tester.pumpAndSettle();

      final sendBtn = find.text('Send to Phone Number');
      expect(sendBtn, findsOneWidget);

      final shareBtn = find.text('Share Card Image');
      expect(shareBtn, findsOneWidget);
      expect(find.text('WhatsApp'), findsOneWidget);
      expect(find.text('Share or save'), findsOneWidget);
      expect(find.text('Print'), findsNothing);

      // Tap Send to Phone Number to open bottom sheet
      await tester.tap(sendBtn);
      await tester.pumpAndSettle();

      expect(find.text('SEND TO PHONE NUMBER'), findsOneWidget);
      expect(find.text('08031234567'), findsOneWidget);
      expect(find.text('Share Card Image'), findsWidgets);
    });
  });
}
