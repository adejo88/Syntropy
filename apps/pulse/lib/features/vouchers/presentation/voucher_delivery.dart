import 'package:flutter/services.dart';
import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;
import 'package:printing/printing.dart';
import 'package:share_plus/share_plus.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_tall_card.dart';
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

Future<void> shareVoucherImage(Uint8List bytes, {String? text}) {
  return SharePlus.instance.share(
    ShareParams(
      files: [
        XFile.fromData(
          bytes,
          name: 'syntropy-voucher.png',
          mimeType: 'image/png',
        ),
      ],
      text: text,
    ),
  );
}

Future<void> copyVoucherText(String text) {
  return Clipboard.setData(ClipboardData(text: text));
}

/// Prints vouchers using a 24-up A4 grid or continuous thermal roll with
/// embedded compact QR codes and grouped Crockford codes.
Future<void> printVouchers(
  VoucherIssue issue, {
  bool thermal = false,
  String portalBaseUrl = 'https://connect.syntropy.com.ng',
  String? slug,
}) async {
  final doc = pw.Document();
  final base = portalBaseUrl.replaceAll(RegExp(r'/+$'), '');
  final path = (slug != null && slug.isNotEmpty) ? '/p/$slug' : '';

  if (thermal) {
    // 58mm continuous roll format
    doc.addPage(
      pw.MultiPage(
        pageFormat: const PdfPageFormat(58 * PdfPageFormat.mm, double.infinity, marginAll: 2 * PdfPageFormat.mm),
        build: (context) => [
          pw.Center(
            child: pw.Text('SYNTROPY ACCESS', style: pw.TextStyle(fontSize: 9, fontWeight: pw.FontWeight.bold)),
          ),
          pw.SizedBox(height: 4),
          for (final voucher in issue.vouchers) ...[
            pw.Container(
              padding: const pw.EdgeInsets.symmetric(vertical: 4),
              decoration: const pw.BoxDecoration(
                border: pw.Border(bottom: pw.BorderSide(color: PdfColors.grey500, style: pw.BorderStyle.dashed)),
              ),
              child: pw.Column(
                crossAxisAlignment: pw.CrossAxisAlignment.center,
                children: [
                  pw.Text(issue.planName.isEmpty ? 'Wi-Fi' : issue.planName, style: const pw.TextStyle(fontSize: 8)),
                  pw.SizedBox(height: 2),
                  pw.Text(formatVoucherCode(voucher.code), style: pw.TextStyle(fontSize: 12, fontWeight: pw.FontWeight.bold)),
                  pw.SizedBox(height: 4),
                  pw.BarcodeWidget(
                    barcode: pw.Barcode.qrCode(),
                    data: '$base$path?code=${voucher.code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '')}',
                    width: 22 * PdfPageFormat.mm,
                    height: 22 * PdfPageFormat.mm,
                  ),
                  pw.SizedBox(height: 2),
                  pw.Text(formatNaira(voucher.priceKobo), style: pw.TextStyle(fontSize: 9, fontWeight: pw.FontWeight.bold)),
                  pw.Text('Scan or enter at login portal', style: const pw.TextStyle(fontSize: 6, color: PdfColors.grey700)),
                ],
              ),
            ),
            pw.SizedBox(height: 4),
          ],
        ],
      ),
    );
  } else {
    // A4 24-up compact eco grid (3 columns x 8 rows)
    doc.addPage(
      pw.MultiPage(
        pageFormat: PdfPageFormat.a4,
        margin: const pw.EdgeInsets.all(6 * PdfPageFormat.mm),
        build: (context) => [
          pw.Row(
            mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
            children: [
              pw.Text('SYNTROPY WI-FI ACCESS VOUCHERS', style: pw.TextStyle(fontSize: 8, fontWeight: pw.FontWeight.bold, color: PdfColors.teal800)),
              pw.Text('${issue.vouchers.length} Vouchers · Plan: ${issue.planName.isEmpty ? "Standard" : issue.planName}', style: const pw.TextStyle(fontSize: 7, color: PdfColors.grey700)),
            ],
          ),
          pw.SizedBox(height: 3 * PdfPageFormat.mm),
          pw.GridView(
            crossAxisCount: 3,
            childAspectRatio: 1.82,
            crossAxisSpacing: 2 * PdfPageFormat.mm,
            mainAxisSpacing: 2 * PdfPageFormat.mm,
            children: [
              for (final voucher in issue.vouchers)
                pw.Container(
                  padding: const pw.EdgeInsets.symmetric(horizontal: 2.5 * PdfPageFormat.mm, vertical: 2 * PdfPageFormat.mm),
                  decoration: pw.BoxDecoration(
                    border: pw.Border.all(color: PdfColors.grey400, width: 0.5),
                    borderRadius: const pw.BorderRadius.all(pw.Radius.circular(3)),
                  ),
                  child: pw.Column(
                    crossAxisAlignment: pw.CrossAxisAlignment.stretch,
                    mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
                    children: [
                      // Header
                      pw.Row(
                        mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
                        children: [
                          pw.Text('SYNTROPY', style: pw.TextStyle(fontSize: 6.5, fontWeight: pw.FontWeight.bold, color: PdfColors.teal700)),
                          pw.Expanded(
                            child: pw.Text(
                              issue.planName.isEmpty ? 'Wi-Fi' : issue.planName,
                              textAlign: pw.TextAlign.center,
                              style: const pw.TextStyle(fontSize: 6.5, color: PdfColors.grey800),
                              maxLines: 1,
                            ),
                          ),
                          pw.Text(formatNaira(voucher.priceKobo), style: pw.TextStyle(fontSize: 7, fontWeight: pw.FontWeight.bold)),
                        ],
                      ),
                      // Body: Left QR, Right Details
                      pw.Row(
                        crossAxisAlignment: pw.CrossAxisAlignment.center,
                        children: [
                          pw.Column(
                            children: [
                              pw.BarcodeWidget(
                                barcode: pw.Barcode.qrCode(),
                                data: '$base$path?code=${voucher.code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '')}',
                                width: 17 * PdfPageFormat.mm,
                                height: 17 * PdfPageFormat.mm,
                              ),
                              pw.SizedBox(height: 0.5),
                              pw.Text('SCAN TO GO', style: const pw.TextStyle(fontSize: 4.2, color: PdfColors.grey600)),
                            ],
                          ),
                          pw.SizedBox(width: 2 * PdfPageFormat.mm),
                          pw.Expanded(
                            child: pw.Column(
                              crossAxisAlignment: pw.CrossAxisAlignment.start,
                              mainAxisAlignment: pw.MainAxisAlignment.center,
                              children: [
                                pw.Text(
                                  formatVoucherCode(voucher.code),
                                  style: pw.TextStyle(fontSize: 9.5, fontWeight: pw.FontWeight.bold, letterSpacing: 0.6),
                                ),
                                pw.SizedBox(height: 1 * PdfPageFormat.mm),
                                pw.Text('1 device · 90 days', style: const pw.TextStyle(fontSize: 5, color: PdfColors.grey700)),
                                pw.SizedBox(height: 0.8 * PdfPageFormat.mm),
                                pw.Text('Enter code at login portal', style: const pw.TextStyle(fontSize: 4.5, color: PdfColors.grey500)),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }

  await Printing.layoutPdf(name: 'syntropy-vouchers', onLayout: (_) => doc.save());
}
