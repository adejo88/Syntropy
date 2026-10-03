import 'package:flutter/services.dart';
import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;
import 'package:printing/printing.dart';
import 'package:share_plus/share_plus.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:url_launcher/url_launcher.dart';

Future<void> openVoucherLink(Uri uri) async {
  final opened = await launchUrl(uri, mode: LaunchMode.externalApplication);
  if (!opened) {
    throw StateError('Could not open ${uri.host}');
  }
}

Future<void> shareVoucherText(String text) {
  return SharePlus.instance.share(ShareParams(text: text));
}

Future<void> copyVoucherText(String text) {
  return Clipboard.setData(ClipboardData(text: text));
}

Future<void> printVouchers(VoucherIssue issue) async {
  final doc = pw.Document();
  doc.addPage(
    pw.MultiPage(
      pageFormat: PdfPageFormat.a4,
      build: (context) => [
        pw.Text('Syntropy', style: pw.TextStyle(fontSize: 12, color: PdfColors.grey700)),
        pw.SizedBox(height: 8),
        pw.Text(issue.planName.isEmpty ? 'Wi-Fi vouchers' : issue.planName, style: pw.TextStyle(fontSize: 22, fontWeight: pw.FontWeight.bold)),
        pw.SizedBox(height: 16),
        for (final voucher in issue.vouchers)
          pw.Container(
            margin: const pw.EdgeInsets.only(bottom: 12),
            padding: const pw.EdgeInsets.all(16),
            decoration: pw.BoxDecoration(border: pw.Border.all(color: PdfColors.grey400)),
            child: pw.Column(
              crossAxisAlignment: pw.CrossAxisAlignment.start,
              children: [
                pw.Text(issue.planName, style: const pw.TextStyle(fontSize: 12)),
                pw.SizedBox(height: 6),
                pw.Text(voucher.code, style: pw.TextStyle(fontSize: 28, fontWeight: pw.FontWeight.bold, letterSpacing: 1.2)),
                pw.SizedBox(height: 6),
                pw.Text(formatNaira(voucher.priceKobo)),
                pw.SizedBox(height: 8),
                pw.Text('Open the Wi-Fi portal and enter this code under Voucher.'),
              ],
            ),
          ),
      ],
    ),
  );
  await Printing.layoutPdf(name: 'syntropy-vouchers', onLayout: (_) => doc.save());
}
